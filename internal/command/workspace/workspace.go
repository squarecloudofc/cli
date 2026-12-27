// Package workspace implements `workspace` — team workspace management.
package workspace

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/squarecloudofc/cli/internal/cli"
	"github.com/squarecloudofc/cli/internal/cmdutil"
	"github.com/squarecloudofc/cli/internal/ui"
	"github.com/squarecloudofc/sdk-api-go/v4"
)

func NewCommand(squareCli cli.SquareCLI) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "workspace",
		Aliases: []string{"ws"},
		Short:   squareCli.I18n().T("metadata.commands.workspace.root.short"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(
		newListCommand(squareCli),
		newCreateCommand(squareCli),
		newInfoCommand(squareCli),
		newDeleteCommand(squareCli),
		newLeaveCommand(squareCli),
		newUpdateCommand(squareCli),
		newAppCommand(squareCli),
		newDatabaseCommand(squareCli),
		newMemberCommand(squareCli),
	)

	return cmd
}

func newListCommand(squareCli cli.SquareCLI) *cobra.Command {
	return &cobra.Command{
		Use:         "list",
		Short:       squareCli.I18n().T("metadata.commands.workspace.list.short"),
		Annotations: map[string]string{"json": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			workspaces, err := squareCli.API().Workspaces.List(cmd.Context())
			if err != nil {
				return err
			}

			if cmdutil.WantsJSON(cmd) {
				return cmdutil.PrintJSON(squareCli.Out(), workspaces)
			}

			if len(workspaces) == 0 {
				fmt.Fprintln(squareCli.Out(), squareCli.I18n().T("commands.workspace.list.empty"))
				return nil
			}

			w := cmdutil.NewTableWriter(squareCli.Out())
			t := squareCli.I18n()
			fmt.Fprintln(w, strings.Join([]string{t.T("ui.table.name"), t.T("ui.table.workspace_id"), t.T("ui.table.members"), t.T("ui.table.apps"), t.T("ui.table.databases"), t.T("ui.table.created")}, " \t "))
			for _, ws := range workspaces {
				fmt.Fprintf(w, "%s \t %s \t %d \t %d \t %d \t %s \t\n",
					ws.Name, ws.ID, len(ws.Members), len(ws.Applications), len(ws.Databases), ws.CreatedAt.Format(time.DateOnly))
			}
			w.Flush()

			// A locked workspace lists no applications or databases: say why.
			for _, ws := range workspaces {
				if ws.Locked == "two_factor" {
					fmt.Fprintf(squareCli.Err(), "%s %s: %s\n", ui.WarnMark, ws.Name, t.T("errors.api.two_factor_required"))
				}
			}
			return nil
		},
	}
}

func newCreateCommand(squareCli cli.SquareCLI) *cobra.Command {
	return &cobra.Command{
		Use:   "create <name>",
		Short: squareCli.I18n().T("metadata.commands.workspace.create.short"),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			created, err := squareCli.API().Workspaces.Create(cmd.Context(), args[0])
			if err != nil {
				return err
			}

			fmt.Fprintf(squareCli.Out(), "%s %s\n", ui.CheckMark, squareCli.I18n().T("commands.workspace.create.success", map[string]any{
				"Name": created.Name,
				"Id":   created.ID,
			}))
			return nil
		},
	}
}

func newInfoCommand(squareCli cli.SquareCLI) *cobra.Command {
	return &cobra.Command{
		Use:         "info <workspace id>",
		Short:       squareCli.I18n().T("metadata.commands.workspace.info.short"),
		Annotations: map[string]string{"json": "true"},
		Args:        cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ws, err := squareCli.API().Workspaces.Get(cmd.Context(), args[0])
			if err != nil {
				return err
			}

			if cmdutil.WantsJSON(cmd) {
				return cmdutil.PrintJSON(squareCli.Out(), ws)
			}

			t := squareCli.I18n()
			w := cmdutil.NewTableWriter(squareCli.Out())
			fmt.Fprintf(w, "%s\t%s\n", t.T("ui.field.id"), ws.ID)
			fmt.Fprintf(w, "%s\t%s\n", t.T("ui.field.name"), ws.Name)
			fmt.Fprintf(w, "%s\t%s\n", t.T("ui.field.owner"), ws.Owner)
			if ws.Icon != nil {
				fmt.Fprintf(w, "%s\t%s (%s)\n", t.T("ui.field.icon"), ws.Icon.Name, ws.Icon.Color)
			}
			fmt.Fprintf(w, "%s\t%s\n", t.T("ui.field.created_at"), ws.CreatedAt.Format(time.DateTime))
			w.Flush()

			if len(ws.Members) > 0 {
				fmt.Fprintf(squareCli.Out(), "\n%s\n", squareCli.I18n().T("commands.workspace.info.members"))

				w := cmdutil.NewTableWriter(squareCli.Out())
				fmt.Fprintln(w, strings.Join([]string{"  " + t.T("ui.table.name"), t.T("ui.table.member_id"), t.T("ui.table.group"), t.T("ui.table.joined"), t.T("ui.table.expires")}, " \t "))
				for _, member := range ws.Members {
					name, expires := "-", "-"
					if member.Name != nil {
						name = *member.Name
					}
					if member.ExpiresAt != nil {
						expires = member.ExpiresAt.Local().Format("2006-01-02 15:04")
					}
					fmt.Fprintf(w, "  %s \t %s \t %s \t %s \t %s \t\n",
						name, member.ID, member.Group, member.JoinedAt.Format(time.DateOnly), expires)
				}
				w.Flush()
			}

			if len(ws.Applications) > 0 {
				fmt.Fprintf(squareCli.Out(), "\n%s\n", squareCli.I18n().T("commands.workspace.info.applications"))

				w := cmdutil.NewTableWriter(squareCli.Out())
				fmt.Fprintln(w, strings.Join([]string{"  " + t.T("ui.table.name"), t.T("ui.table.app_id"), t.T("ui.table.lang"), t.T("ui.table.memory")}, " \t "))
				for _, app := range ws.Applications {
					fmt.Fprintf(w, "  %s \t %s \t %s \t %dMB \t\n", app.Name, app.ID, app.Lang, app.RAM)
				}
				w.Flush()
			}

			if len(ws.Databases) > 0 {
				fmt.Fprintf(squareCli.Out(), "\n%s\n", t.T("commands.workspace.info.databases"))

				w := cmdutil.NewTableWriter(squareCli.Out())
				fmt.Fprintln(w, strings.Join([]string{"  " + t.T("ui.table.name"), t.T("ui.table.db_id"), t.T("ui.table.type"), t.T("ui.table.memory")}, " \t "))
				for _, db := range ws.Databases {
					fmt.Fprintf(w, "  %s \t %s \t %s \t %dMB \t\n", db.Name, db.ID, db.Type, db.RAM)
				}
				w.Flush()
			}

			return nil
		},
	}
}

func newDeleteCommand(squareCli cli.SquareCLI) *cobra.Command {
	var yes bool

	cmd := &cobra.Command{
		Use:   "delete <workspace id>",
		Short: squareCli.I18n().T("metadata.commands.workspace.delete.short"),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			message := squareCli.I18n().T("commands.workspace.delete.confirm", map[string]any{"Id": args[0]})
			if err := cmdutil.Confirm(squareCli, message, yes); err != nil {
				return err
			}

			if err := squareCli.API().Workspaces.Delete(cmd.Context(), args[0]); err != nil {
				return err
			}

			fmt.Fprintf(squareCli.Out(), "%s %s\n", ui.CheckMark, squareCli.I18n().T("commands.workspace.delete.success"))
			return nil
		},
	}

	cmd.Flags().BoolVarP(&yes, "yes", "y", false, squareCli.I18n().T("metadata.flags.yes"))
	return cmd
}

func newLeaveCommand(squareCli cli.SquareCLI) *cobra.Command {
	var yes bool

	cmd := &cobra.Command{
		Use:   "leave <workspace id>",
		Short: squareCli.I18n().T("metadata.commands.workspace.leave.short"),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			message := squareCli.I18n().T("commands.workspace.leave.confirm", map[string]any{"Id": args[0]})
			if err := cmdutil.Confirm(squareCli, message, yes); err != nil {
				return err
			}

			if err := squareCli.API().Workspaces.Leave(cmd.Context(), args[0]); err != nil {
				return err
			}

			fmt.Fprintf(squareCli.Out(), "%s %s\n", ui.CheckMark, squareCli.I18n().T("commands.workspace.leave.success"))
			return nil
		},
	}

	cmd.Flags().BoolVarP(&yes, "yes", "y", false, squareCli.I18n().T("metadata.flags.yes"))
	return cmd
}

func newUpdateCommand(squareCli cli.SquareCLI) *cobra.Command {
	var options squarecloud.WorkspaceUpdate

	cmd := &cobra.Command{
		Use:   "update <workspace id>",
		Short: squareCli.I18n().T("metadata.commands.workspace.update.short"),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if options == (squarecloud.WorkspaceUpdate{}) {
				return cmd.Help()
			}

			if err := squareCli.API().Workspaces.Update(cmd.Context(), args[0], options); err != nil {
				return err
			}

			fmt.Fprintf(squareCli.Out(), "%s %s\n", ui.CheckMark, squareCli.I18n().T("commands.workspace.update.success"))
			return nil
		},
	}

	cmd.Flags().StringVar(&options.Name, "name", "", squareCli.I18n().T("metadata.flags.workspace_name"))
	cmd.Flags().StringVar(&options.Icon.Name, "icon", "", squareCli.I18n().T("metadata.flags.workspace_icon"))
	cmd.Flags().StringVar(&options.Icon.Color, "color", "", squareCli.I18n().T("metadata.flags.workspace_color"))
	cmd.Flags().BoolVar(&options.ClearIcon, "no-icon", false, squareCli.I18n().T("metadata.flags.workspace_no_icon"))
	cmd.MarkFlagsRequiredTogether("icon", "color")
	cmd.MarkFlagsMutuallyExclusive("icon", "no-icon")
	return cmd
}

func newAppCommand(squareCli cli.SquareCLI) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "app",
		Short: squareCli.I18n().T("metadata.commands.workspace.app.root.short"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}

	add := &cobra.Command{
		Use:   "add <workspace id> <app id>...",
		Short: squareCli.I18n().T("metadata.commands.workspace.app.add.short"),
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := squareCli.API().Workspaces.Apps.AddMany(cmd.Context(), args[0], args[1:]...); err != nil {
				return err
			}

			fmt.Fprintf(squareCli.Out(), "%s %s\n", ui.CheckMark, squareCli.I18n().T("commands.workspace.app.add.success", map[string]any{"Count": len(args) - 1}))
			return nil
		},
	}

	remove := &cobra.Command{
		Use:   "remove <workspace id> <app id>",
		Short: squareCli.I18n().T("metadata.commands.workspace.app.remove.short"),
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := squareCli.API().Workspaces.Apps.Remove(cmd.Context(), args[0], args[1]); err != nil {
				return err
			}

			fmt.Fprintf(squareCli.Out(), "%s %s\n", ui.CheckMark, squareCli.I18n().T("commands.workspace.app.remove.success"))
			return nil
		},
	}

	cmd.AddCommand(add, remove)
	return cmd
}

func newDatabaseCommand(squareCli cli.SquareCLI) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "database",
		Aliases: []string{"db"},
		Short:   squareCli.I18n().T("metadata.commands.workspace.database.root.short"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}

	add := &cobra.Command{
		Use:   "add <workspace id> <db id>...",
		Short: squareCli.I18n().T("metadata.commands.workspace.database.add.short"),
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := squareCli.API().Workspaces.Databases.Add(cmd.Context(), args[0], args[1:]...); err != nil {
				return err
			}

			fmt.Fprintf(squareCli.Out(), "%s %s\n", ui.CheckMark, squareCli.I18n().T("commands.workspace.database.add.success", map[string]any{"Count": len(args) - 1}))
			return nil
		},
	}

	remove := &cobra.Command{
		Use:   "remove <workspace id> <db id>",
		Short: squareCli.I18n().T("metadata.commands.workspace.database.remove.short"),
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := squareCli.API().Workspaces.Databases.Remove(cmd.Context(), args[0], args[1]); err != nil {
				return err
			}

			fmt.Fprintf(squareCli.Out(), "%s %s\n", ui.CheckMark, squareCli.I18n().T("commands.workspace.database.remove.success"))
			return nil
		},
	}

	cmd.AddCommand(add, remove)
	return cmd
}

// parseExpiry reads --expires: a date, which means the start of that day in
// local time, or an RFC 3339 time.
func parseExpiry(squareCli cli.SquareCLI, value string) (time.Time, error) {
	if expiry, err := time.ParseInLocation(time.DateOnly, value, time.Local); err == nil {
		return expiry, nil
	}
	if expiry, err := time.Parse(time.RFC3339, value); err == nil {
		return expiry, nil
	}
	return time.Time{}, errors.New(squareCli.I18n().T("commands.workspace.member.invalid_expires", map[string]any{"Value": value}))
}

func newMemberCommand(squareCli cli.SquareCLI) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "member",
		Short: squareCli.I18n().T("metadata.commands.workspace.member.root.short"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}

	var addExpires string
	add := &cobra.Command{
		Use:   "add <workspace id> <invite code> <group>",
		Short: squareCli.I18n().T("metadata.commands.workspace.member.add.short"),
		Args:  cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			var expiresAt time.Time
			if addExpires != "" {
				var err error
				if expiresAt, err = parseExpiry(squareCli, addExpires); err != nil {
					return err
				}
			}

			group := squarecloud.WorkspaceGroup(args[2])
			if err := squareCli.API().Workspaces.Members.AddUntil(cmd.Context(), args[0], args[1], group, expiresAt); err != nil {
				return err
			}

			fmt.Fprintf(squareCli.Out(), "%s %s\n", ui.CheckMark, squareCli.I18n().T("commands.workspace.member.add.success"))
			return nil
		},
	}

	add.Flags().StringVar(&addExpires, "expires", "", squareCli.I18n().T("metadata.flags.member_expires"))

	var updateExpires string
	var options squarecloud.WorkspaceMemberUpdate
	update := &cobra.Command{
		Use:   "update <workspace id> <member id> [group]",
		Short: squareCli.I18n().T("metadata.commands.workspace.member.update.short"),
		Args:  cobra.RangeArgs(2, 3),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 3 {
				options.Group = squarecloud.WorkspaceGroup(args[2])
			}
			if updateExpires != "" {
				var err error
				if options.ExpiresAt, err = parseExpiry(squareCli, updateExpires); err != nil {
					return err
				}
			}
			if cmd.Flags().Changed("alerts") {
				alerts, _ := cmd.Flags().GetBool("alerts")
				options.Alerts = &alerts
			}
			if options.Group == "" && options.ExpiresAt.IsZero() && !options.ClearExpiresAt && options.Alerts == nil {
				return cmd.Help()
			}

			if err := squareCli.API().Workspaces.Members.UpdateWith(cmd.Context(), args[0], args[1], options); err != nil {
				return err
			}

			fmt.Fprintf(squareCli.Out(), "%s %s\n", ui.CheckMark, squareCli.I18n().T("commands.workspace.member.update.success"))
			return nil
		},
	}

	update.Flags().StringVar(&updateExpires, "expires", "", squareCli.I18n().T("metadata.flags.member_expires"))
	update.Flags().BoolVar(&options.ClearExpiresAt, "no-expiry", false, squareCli.I18n().T("metadata.flags.member_no_expiry"))
	update.Flags().Bool("alerts", false, squareCli.I18n().T("metadata.flags.member_alerts"))
	update.MarkFlagsMutuallyExclusive("expires", "no-expiry")

	var yes bool
	remove := &cobra.Command{
		Use:   "remove <workspace id> <member id>",
		Short: squareCli.I18n().T("metadata.commands.workspace.member.remove.short"),
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			message := squareCli.I18n().T("commands.workspace.member.remove.confirm", map[string]any{"Id": args[1]})
			if err := cmdutil.Confirm(squareCli, message, yes); err != nil {
				return err
			}

			if err := squareCli.API().Workspaces.Members.Remove(cmd.Context(), args[0], args[1]); err != nil {
				return err
			}

			fmt.Fprintf(squareCli.Out(), "%s %s\n", ui.CheckMark, squareCli.I18n().T("commands.workspace.member.remove.success"))
			return nil
		},
	}
	remove.Flags().BoolVarP(&yes, "yes", "y", false, squareCli.I18n().T("metadata.flags.yes"))

	inviteCode := &cobra.Command{
		Use:   "invite-code",
		Short: squareCli.I18n().T("metadata.commands.workspace.member.invite_code.short"),
		RunE: func(cmd *cobra.Command, args []string) error {
			code, err := squareCli.API().Workspaces.Members.InviteCode(cmd.Context())
			if err != nil {
				return err
			}

			fmt.Fprintln(squareCli.Out(), squareCli.I18n().T("commands.workspace.member.invite_code.success"))
			fmt.Fprintf(squareCli.Out(), "  %s\n", code)
			return nil
		},
	}

	cmd.AddCommand(add, update, remove, inviteCode)
	return cmd
}
