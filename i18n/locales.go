package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
)

var SupportedLanguages = []string{"en", "pt", "es", "zh", "de", "fr", "it", "ja"}

//go:embed resources/*.json
var localeData embed.FS

var LocaleContents = make(map[string]map[string]any)

func init() {
	data, err := localeData.ReadDir("resources")
	if err != nil {
		panic(fmt.Errorf("failed to read locale directory: %w", err))
	}

	for _, d := range data {
		localeName := strings.Split(d.Name(), ".")[0]

		lang, err := localeData.ReadFile("resources/" + d.Name())
		if err != nil {
			fmt.Printf("failed to read locale file %s: %v\n", d.Name(), err)
			continue
		}

		var langData map[string]any
		if err := json.Unmarshal(lang, &langData); err != nil {
			fmt.Printf("failed to parse locale file %s: %v\n", d.Name(), err)
			continue
		}

		LocaleContents[localeName] = toFlatMap(langData)
	}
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
