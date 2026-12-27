package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/squarecloudofc/cli/i18n"
	"github.com/squarecloudofc/cli/internal/config"
	"github.com/squarecloudofc/cli/internal/ui/selector"
	"github.com/squarecloudofc/sdk-api-go/v4"
)

type fakeCLI struct{ err bytes.Buffer }

func (f *fakeCLI) Config() *config.Config   { return &config.Config{} }
func (f *fakeCLI) API() *squarecloud.Client { return nil }
func (f *fakeCLI) I18n() i18n.Localizer     { return i18n.NewLocalizer("en") }
func (f *fakeCLI) Err() io.Writer           { return &f.err }
func (f *fakeCLI) In() io.ReadCloser        { return nil }
func (f *fakeCLI) Out() io.Writer           { return io.Discard }

func TestPrintError(t *testing.T) {
	en := i18n.NewLocalizer("en")
	cases := []struct {
		err  error
		want string
	}{
		{fmt.Errorf("wrapped: %w", &squarecloud.APIError{Status: 401, Code: squarecloud.CodeAccessDenied}), en.T("errors.api.unauthorized")},
		{&squarecloud.APIError{Status: 429, Code: squarecloud.CodeKeepCalm}, en.T("errors.api.rate_limited")},
		{&squarecloud.APIError{Status: 404, Code: "APP_NOT_FOUND"}, "APP_NOT_FOUND"},
		{errors.New("plain"), "plain"},
		{fmt.Errorf("save: %w", config.ErrNoConfigDir), en.T("errors.config.no_dir")},
		{selector.ErrCanceled, en.T("errors.common.selection_canceled")},
		{&squarecloud.APIError{Status: 409, Code: squarecloud.CodeRestoreInProgress}, en.T("errors.api.restore_in_progress")},
		{&squarecloud.APIError{Status: 409, Code: squarecloud.CodeSnapshotInProgress}, en.T("errors.api.snapshot_in_progress")},
		{&squarecloud.APIError{Status: 409, Code: squarecloud.CodeEnvBusy}, en.T("errors.api.env_busy")},
		{&squarecloud.APIError{Status: 503, Code: squarecloud.CodeSnapshotsUnavailable}, en.T("errors.api.snapshots_unavailable")},
		{&squarecloud.APIError{Status: 503, Code: squarecloud.CodeClusterMaintenanceTryLater}, en.T("errors.api.cluster_maintenance")},
		{&squarecloud.APIError{Status: 403, Code: squarecloud.CodeMissingScope}, en.T("errors.api.missing_scope")},
		// A daily limit is a 429, but waiting a moment does not lift it.
		{&squarecloud.APIError{Status: 429, Code: squarecloud.CodeDailyRestoresLimitReached}, en.T("errors.api.daily_restores_limit")},
		{&squarecloud.APIError{Status: 429, Code: squarecloud.CodeDailySnapshotsLimitReached}, en.T("errors.api.daily_snapshots_limit")},
		{&squarecloud.APIError{Status: 409, Code: squarecloud.CodeDestinationExists}, en.T("errors.api.destination_exists")},
		{&squarecloud.APIError{Status: 404, Code: squarecloud.CodeSnapshotTooLarge}, en.T("errors.api.snapshot_too_large")},
		{&squarecloud.APIError{Status: 403, Code: squarecloud.CodeTwoFactorRequired}, en.T("errors.api.two_factor_required")},
		// The TXT record to create is only in the API's message.
		{&squarecloud.APIError{Status: 403, Code: squarecloud.CodeDomainNotVerified, Message: "Create the TXT record _x.example.com"}, "Create the TXT record _x.example.com"},
		// Blob without a plan is a 401, but signing in again does not help.
		{&squarecloud.APIError{Status: 401, Code: squarecloud.CodePermissionDenied}, en.T("errors.api.blob_no_plan")},
		{&squarecloud.APIError{Status: 403, Code: squarecloud.CodePermissionDenied}, "PERMISSION_DENIED"},
		{&squarecloud.APIError{Status: 403, Code: "STORAGE_QUOTA_EXCEEDED"}, en.T("errors.api.storage_quota_exceeded")},
	}

	for _, c := range cases {
		f := &fakeCLI{}
		PrintError(f, c.err)
		if !strings.Contains(f.err.String(), c.want) {
			t.Errorf("PrintError(%v) = %q, want it to contain %q", c.err, f.err.String(), c.want)
		}
	}

	f := &fakeCLI{}
	PrintError(f, &AuthError{})
	if f.err.Len() != 0 {
		t.Errorf("AuthError printed %q", f.err.String())
	}
}
