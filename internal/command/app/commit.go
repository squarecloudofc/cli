package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
	"github.com/squarecloudofc/cli/internal/cli"
	"github.com/squarecloudofc/cli/internal/cmdutil"
	"github.com/squarecloudofc/cli/internal/ui"
	"github.com/squarecloudofc/cli/pkg/squareconfig"
	"github.com/squarecloudofc/sdk-api-go/v4"
)

// maxCommitBytes is the API's zip cap (the SDK's maxUploadSize). The SDK checks
// it inside Apps.Commit, after the snapshot: an oversized zip spent one of the
// day's snapshots for a commit that could not go.
const maxCommitBytes = 100 << 20

// How long commit --snapshot follows a snapshot the API answered as still being
// taken (it refreshes the listing at about 2 and 4 minutes), and how often.
var snapshotWait, snapshotPoll = 5 * time.Minute, 10 * time.Second

type CommitOptions struct {
	File          *os.File
	FileName      string
	ApplicationID string
	Path          string
	Restart       bool
	Snapshot      bool
}

func NewCommitCommand(squareCli cli.SquareCLI) *cobra.Command {
	options := CommitOptions{}

	cmd := &cobra.Command{
		Use:     "commit [app id]",
		Short:   squareCli.I18n().T("metadata.commands.app.commit.short"),
		Aliases: []string{"push"},
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := squareconfig.Load()
			if err != nil {
				return err
			}

			if len(args) > 0 {
				options.ApplicationID = args[0]
			} else {
				if config.ID == "" {
					return errors.New(squareCli.I18n().T("commands.app.commit.arguments.missing") + "\n" +
						squareCli.I18n().T("commands.app.commit.arguments.missing_2"))
				}

				options.ApplicationID = config.ID
			}

			return runCommitCommand(cmd.Context(), squareCli, &options)
		},
	}

	cmd.Flags().BoolVarP(&options.Restart, "restart", "r", false, squareCli.I18n().T("metadata.flags.restart"))
	cmd.Flags().StringVar(&options.FileName, "file", "", squareCli.I18n().T("metadata.flags.file"))
	cmd.Flags().StringVar(&options.Path, "path", "", squareCli.I18n().T("metadata.flags.path"))
	cmd.Flags().BoolVar(&options.Snapshot, "snapshot", false, squareCli.I18n().T("metadata.flags.commit_snapshot"))
	return cmd
}

func runCommitCommand(ctx context.Context, squareCli cli.SquareCLI, options *CommitOptions) error {
	var err error

	if options.FileName != "" {
		fmt.Fprintln(squareCli.Out(), squareCli.I18n().T("commands.app.commit.states.loading_file", map[string]any{
			"Filename": filepath.Base(options.FileName),
		}))

		options.File, err = openCommitFile(options.FileName)
	} else {
		fmt.Fprintln(squareCli.Out(), squareCli.I18n().T("commands.app.commit.states.compressing"))

		options.File, err = cmdutil.ZipProject(squareCli, ".")
	}
	if err != nil {
		return err
	}

	if options.FileName == "" { // our temp zip, never the user's --file
		defer os.Remove(options.File.Name())
	}
	defer options.File.Close() // runs first: Windows cannot remove an open file

	// After the zip, so a local error doesn't spend a snapshot of the day.
	if options.Snapshot {
		info, err := options.File.Stat()
		if err != nil {
			return err
		}
		if info.Size() > maxCommitBytes {
			return errors.New(squareCli.I18n().T("commands.app.commit.too_large", map[string]any{"Size": cmdutil.FormatBytes(info.Size())}))
		}
		if err := snapshotBeforeCommit(ctx, squareCli, options.ApplicationID); err != nil {
			return err
		}
	}

	fmt.Fprintln(squareCli.Out(), squareCli.I18n().T("commands.app.commit.states.uploading", map[string]any{
		"Appid": options.ApplicationID,
	}))

	if err := squareCli.API().Apps.Commit(ctx, options.ApplicationID, options.File, options.Path, ""); err != nil {
		return err
	}

	if options.Restart {
		if err := squareCli.API().Apps.Restart(ctx, options.ApplicationID); err != nil {
			return err
		}
	}

	fmt.Fprintln(squareCli.Out(), squareCli.I18n().T("commands.app.commit.success"))
	return nil
}

// snapshotBeforeCommit takes the snapshot `commit --snapshot` asks for. Any
// failure stops the commit: the flag is there to keep a way back.
func snapshotBeforeCommit(ctx context.Context, squareCli cli.SquareCLI, appID string) error {
	t := squareCli.I18n()
	fmt.Fprintln(squareCli.Out(), t.T("commands.app.commit.states.snapshot"))

	snapshots := squareCli.API().Apps.Snapshots
	result, err := snapshots.Create(ctx, appID)
	if err != nil {
		fmt.Fprintf(squareCli.Err(), "%s %s\n", ui.XMark, t.T("commands.app.commit.snapshot.failed"))
		return err
	}
	// The link's query names the version; the link itself is a bearer URL, and
	// CI logs keep what is printed. "" without the snapshots:read scope.
	query, _ := url.ParseQuery(result.Key)
	version := query.Get("versionId")
	// Still being zipped after the API's ~90s: the commit waits for it, since
	// committing would change the files under it.
	if result.Pending {
		fmt.Fprintln(squareCli.Out(), t.T("commands.app.commit.states.snapshot_wait"))
		snap, err := waitSnapshot(ctx, snapshots, appID)
		if err != nil {
			// The listing could not be read (a key without snapshots:read) or
			// Ctrl+C: the cause alone would not say what became of the commit.
			fmt.Fprintf(squareCli.Err(), "%s %s\n", ui.XMark, t.T("commands.app.commit.snapshot.pending"))
			return err
		}
		if snap.VersionID == "" {
			return errors.New(t.T("commands.app.commit.snapshot.pending"))
		}
		version = snap.VersionID
	}

	if version == "" {
		fmt.Fprintf(squareCli.Out(), "%s %s\n", ui.CheckMark, t.T("commands.app.commit.snapshot.taken"))
		return nil
	}
	fmt.Fprintf(squareCli.Out(), "%s %s\n", ui.CheckMark, t.T("commands.app.commit.snapshot.taken_version", map[string]any{"Id": appID, "Version": version}))
	return nil
}

// waitSnapshot follows a snapshot the API answered as still being taken. The
// first listing is the baseline, read before the API refreshes it: the manual
// snapshot newer than its newest one is this one. The zero Snapshot when none
// shows up within snapshotWait; a listing that fails is read again.
// The API (14.91.2+) refreshes its cached listing when it answers 202, so the
// baseline holds every snapshot that landed before: an older cache would hide
// an earlier one, then taken for this one. Comparing with the time of the ask
// instead would trust this machine's clock.
func waitSnapshot(ctx context.Context, snapshots squarecloud.SnapshotsAPI, appID string) (squarecloud.Snapshot, error) {
	newest := func(list []squarecloud.Snapshot) (s squarecloud.Snapshot) {
		for _, snap := range list {
			if isManual(snap) && snap.Modified.After(s.Modified) {
				s = snap
			}
		}
		return s
	}
	list, err := snapshots.List(ctx, appID)
	if err != nil {
		return squarecloud.Snapshot{}, err
	}
	base := newest(list).Modified
	for deadline := time.Now().Add(snapshotWait); time.Now().Before(deadline); {
		select {
		case <-ctx.Done():
			return squarecloud.Snapshot{}, ctx.Err()
		case <-time.After(snapshotPoll):
		}
		if list, err := snapshots.List(ctx, appID); err == nil {
			if snap := newest(list); snap.Modified.After(base) {
				return snap, nil
			}
		}
	}
	return squarecloud.Snapshot{}, nil
}

func openCommitFile(filename string) (*os.File, error) {
	return os.Open(filename) // relative to the cwd; absolute paths too
}

// Commit sends the current folder to appID, like `squarecloud commit`.
func Commit(ctx context.Context, squareCli cli.SquareCLI, appID string) error {
	return runCommitCommand(ctx, squareCli, &CommitOptions{ApplicationID: appID})
}
