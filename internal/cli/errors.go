package cli

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/squarecloudofc/cli/internal/config"
	"github.com/squarecloudofc/cli/internal/ui"
	"github.com/squarecloudofc/cli/internal/ui/selector"
	"github.com/squarecloudofc/sdk-api-go/v4"
)

type AuthError struct {
	err error
}

func (ae *AuthError) Error() string {
	if ae.err == nil {
		return "not logged in"
	}
	return ae.err.Error()
}

// codeHints maps API error codes the person can act on to their hint. They
// come before the generic 401 and 429 hints: a daily limit is not "wait a
// moment".
var codeHints = map[string]string{
	squarecloud.CodeRestoreInProgress:          "errors.api.restore_in_progress",
	squarecloud.CodeSnapshotInProgress:         "errors.api.snapshot_in_progress",
	squarecloud.CodeEnvBusy:                    "errors.api.env_busy",
	squarecloud.CodeSnapshotsUnavailable:       "errors.api.snapshots_unavailable",
	squarecloud.CodeClusterMaintenanceTryLater: "errors.api.cluster_maintenance",
	squarecloud.CodeDailyRestoresLimitReached:  "errors.api.daily_restores_limit",
	squarecloud.CodeDailySnapshotsLimitReached: "errors.api.daily_snapshots_limit",
	squarecloud.CodeDestinationExists:          "errors.api.destination_exists",
	squarecloud.CodeSnapshotTooLarge:           "errors.api.snapshot_too_large",
	squarecloud.CodeTwoFactorRequired:          "errors.api.two_factor_required",
	// A key from before the CLI asked for a scope (blob:* came in 3.2).
	squarecloud.CodeMissingScope: "errors.api.missing_scope",
	// Blob's answer to an upload past the included storage plus overage.
	"STORAGE_QUOTA_EXCEEDED": "errors.api.storage_quota_exceeded",
}

// PrintError reports a command's error. API errors with a known remedy (an
// expired or revoked key, a rate limit, a busy resource) get a localized hint instead of the
// raw error text.
func PrintError(squareCli SquareCLI, err error) {
	var authErr *AuthError
	if errors.As(err, &authErr) {
		return // already explained by the auth check
	}

	if hint := Hint(squareCli, err); hint != "" {
		fmt.Fprintf(squareCli.Err(), "%s %s\n", ui.XMark, hint)
		return
	}

	fmt.Fprintln(squareCli.Err(), err)
}

// Hint is the localized explanation of an error the person can act on (sign
// in again, slow down, set HOME), or "" for any other error.
func Hint(squareCli SquareCLI, err error) string {
	if errors.Is(err, config.ErrNoConfigDir) {
		return squareCli.I18n().T("errors.config.no_dir")
	}
	if errors.Is(err, selector.ErrCanceled) {
		return squareCli.I18n().T("errors.common.selection_canceled")
	}

	var apiErr *squarecloud.APIError
	if !errors.As(err, &apiErr) {
		return ""
	}

	// Only Blob sends 401 PERMISSION_DENIED, to an account without an active
	// plan: signing in again does not help. The API's PERMISSION_DENIED is a
	// 403 for a workspace role, and keeps its own message.
	if apiErr.Status == http.StatusUnauthorized && apiErr.Code == squarecloud.CodePermissionDenied {
		return squareCli.I18n().T("errors.api.blob_no_plan")
	}
	// The message holds the TXT record to create, which no translation can.
	if apiErr.Code == squarecloud.CodeDomainNotVerified {
		return squareCli.I18n().T("errors.api.domain_not_verified", map[string]any{"Message": apiErr.Message})
	}
	if key, ok := codeHints[apiErr.Code]; ok {
		return squareCli.I18n().T(key)
	}

	switch {
	case apiErr.Status == http.StatusUnauthorized || apiErr.Code == squarecloud.CodeAccessDenied:
		return squareCli.I18n().T("errors.api.unauthorized")
	case apiErr.Status == http.StatusTooManyRequests || apiErr.Code == squarecloud.CodeRateLimited || apiErr.Code == squarecloud.CodeKeepCalm:
		return squareCli.I18n().T("errors.api.rate_limited")
	}
	return ""
}
