package i18n

import (
	"embed"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"sync"
)

var SupportedLanguages = []string{"en", "pt", "es", "zh", "de", "fr", "it", "ja"}

//go:embed resources/*.json
var localeData embed.FS

// locales reads each resource file, flattened, on first use: a run needs one
// or two of them, and parsing all eight took 8 ms of every start.
var locales = map[string]func() map[string]any{}

func init() {
	for _, lang := range SupportedLanguages {
		locales[lang] = sync.OnceValue(func() map[string]any { return readLocale(lang) })
	}
}

// readLocale is empty for a file that is missing or broken, which T answers
// in English; TestLocaleParity fails on one.
func readLocale(lang string) map[string]any {
	var nested map[string]any
	if data, err := localeData.ReadFile("resources/" + lang + ".json"); err == nil {
		_ = json.Unmarshal(data, &nested)
	}
	return toFlatMap(nested)
}

// DetectSystemLanguage picks the language of the CLI's messages: the locale
// variables when set (LANGUAGE is a gettext list such as "pt_BR:en"), else
// the OS display language (systemLanguages). Not the Windows regional
// format, which only says how dates and numbers look: English Windows with
// Brazilian formats is still English.
func DetectSystemLanguage() string {
	if v := os.Getenv("LANGUAGE"); v != "" {
		return matchLanguage(strings.Split(v, ":"))
	}
	for _, env := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(env); v != "" {
			return matchLanguage([]string{v})
		}
	}
	return matchLanguage(systemLanguages())
}

// matchLanguage returns the first supported language among tags such as
// "pt-BR", "zh-Hans-CN" or "de_DE.UTF-8@euro", in the user's order of
// preference.
func matchLanguage(tags []string) string {
	for _, tag := range tags {
		base := strings.ToLower(tag)
		if i := strings.IndexAny(base, "-_.@"); i >= 0 {
			base = base[:i]
		}
		if slices.Contains(SupportedLanguages, base) {
			return base
		}
	}
	return "en"
}

// parseAppleLanguages reads `defaults read -g AppleLanguages`, a list such as
// `(\n    en,\n    "pt-BR"\n)`.
func parseAppleLanguages(out string) []string {
	var langs []string
	for _, line := range strings.Split(out, "\n") {
		if lang := strings.Trim(line, " \t\r\",()"); lang != "" {
			langs = append(langs, lang)
		}
	}
	return langs
}

// parseLocaleConf returns the locale a locale.conf sets for messages: its
// LC_ALL, LC_MESSAGES or LANG line, in that order, as the variables go.
func parseLocaleConf(content string) string {
	values := map[string]string{}
	for _, line := range strings.Split(content, "\n") {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			values[key] = strings.Trim(value, `"`)
		}
	}
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if values[key] != "" {
			return values[key]
		}
	}
	return ""
}
