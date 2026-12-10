package i18n

import (
	"os/exec"
	"strings"
)

// systemLanguages is AppleLocale, the display language with the region
// ("en_BR"), else the preferred languages in order.
func systemLanguages() []string {
	if out, err := exec.Command("defaults", "read", "-g", "AppleLocale").Output(); err == nil {
		if locale := strings.TrimSpace(string(out)); locale != "" {
			return []string{locale}
		}
	}
	out, _ := exec.Command("defaults", "read", "-g", "AppleLanguages").Output()
	return parseAppleLanguages(string(out))
}
