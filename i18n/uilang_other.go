//go:build !windows && !darwin

package i18n

import (
	"os"
	"path/filepath"
)

// systemLanguages is the locale of the first locale.conf there is, the
// user's ($XDG_CONFIG_HOME or ~/.config) or the system's: Linux has no
// display language apart from the locale variables, which a cron job or a
// service may lack.
func systemLanguages() []string {
	paths := []string{"/etc/locale.conf"}
	if dir, err := os.UserConfigDir(); err == nil {
		paths = append([]string{filepath.Join(dir, "locale.conf")}, paths...)
	}
	for _, path := range paths {
		if content, err := os.ReadFile(path); err == nil {
			return []string{parseLocaleConf(string(content))}
		}
	}
	return nil
}
