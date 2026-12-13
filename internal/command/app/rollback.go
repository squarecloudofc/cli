package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/squarecloudofc/cli/internal/cli"
	"github.com/squarecloudofc/cli/internal/cmdutil"
	"github.com/squarecloudofc/sdk-api-go/v4"
)

// NewRollbackCommand restores the newest snapshot taken on request (else the
// newest automatic one), or the one --version-id names, after a confirmation:
// `app snapshot restore` without looking up the snapshot and version IDs.
func NewRollbackCommand(squareCli cli.SquareCLI) *cobra.Command {
	var yes, noWait bool
	var versionID string

	cmd := &cobra.Command{
		Use:   "rollback [app id]",
		Short: squareCli.I18n().T("metadata.commands.app.rollback.short"),
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			t := squareCli.I18n()
			appID, err := cmdutil.ResolveAppID(cmd.Context(), squareCli, args)
			if err != nil {
				return err
			}

			snapshots := squareCli.API().Apps.Snapshots
			list, err := snapshots.List(cmd.Context(), appID)
			if err != nil {
				return err
			}

			snap, ok := pickSnapshot(list, versionID)
			switch {
			case !ok && versionID != "":
				return errors.New(t.T("commands.app.rollback.version_not_found", map[string]any{"Id": appID, "Version": versionID}))
			case !ok:
				return errors.New(t.T("commands.app.rollback.none", map[string]any{"Id": appID}))
			}

			// Printed even with --yes, so a CI log says what was restored.
			// UTC, named: `app snapshot list` prints the same clock.
			fmt.Fprintln(squareCli.Out(), t.T("commands.app.rollback.snapshot", map[string]any{
				"Name":    snap.Name,
				"Version": snap.VersionID,
				"Date":    snap.Modified.UTC().Format("2006-01-02 15:04:05 MST"),
				"Size":    cmdutil.FormatBytes(snap.Size),
			}))

			message := t.T("commands.snapshot.restore.confirm", map[string]any{"Id": appID})
			if err := cmdutil.Confirm(squareCli, message, yes); err != nil {
				return err
			}

			return cmdutil.RestoreSnapshot(cmd.Context(), squareCli, snapshots, appID, snap.Name, snap.VersionID, noWait)
		},
	}

	cmd.Flags().StringVar(&versionID, "version-id", "", squareCli.I18n().T("metadata.flags.rollback_version_id"))
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, squareCli.I18n().T("metadata.flags.yes"))
	cmd.Flags().BoolVar(&noWait, "no-wait", false, squareCli.I18n().T("metadata.flags.no_wait"))
	return cmd
}

// pickSnapshot returns the snapshot with versionID or, when versionID is "",
// the newest one taken on request (commit --snapshot, snapshot create, the
// dashboard), else the newest of any origin. A daily automatic snapshot taken
// after a bad commit holds that commit: picked as the newest, rollback restored
// what it was meant to undo. The listing is not in date order: storage lists
// by name, and an app has one name per runtime and origin (manual, automatic,
// legacy).
func pickSnapshot(snaps []squarecloud.Snapshot, versionID string) (squarecloud.Snapshot, bool) {
	if versionID != "" {
		i := slices.IndexFunc(snaps, func(s squarecloud.Snapshot) bool { return s.VersionID == versionID })
		if i < 0 {
			return squarecloud.Snapshot{}, false
		}
		return snaps[i], true
	}
	if len(snaps) == 0 {
		return squarecloud.Snapshot{}, false
	}
	if manual := slices.DeleteFunc(slices.Clone(snaps), func(s squarecloud.Snapshot) bool { return !isManual(s) }); len(manual) > 0 {
		snaps = manual
	}
	return slices.MaxFunc(snaps, func(a, b squarecloud.Snapshot) int { return a.Modified.Compare(b.Modified) }), true
}

// isManual: a snapshot taken on request. Names are "<id>_<runtime>_<origin>",
// and legacy ones carry no origin.
func isManual(s squarecloud.Snapshot) bool { return strings.HasSuffix(s.Name, "_manual") }
