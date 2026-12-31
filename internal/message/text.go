package message

import (
	"embed"
	"encoding/json"
	"strings"
)

// language is the only language in use. A choice per person would select
// another file here, without any change in the services.
const language = "en"

// Each file holds the texts of the e-mails and notifications in one language.
//
//go:embed locales/*.json
var localeFiles embed.FS

var locales = loadLocales()

func loadLocales() map[string]map[string]string {
	entries, err := localeFiles.ReadDir("locales")
	if err != nil {
		panic(err)
	}

	result := make(map[string]map[string]string, len(entries))

	for _, entry := range entries {
		content, err := localeFiles.ReadFile("locales/" + entry.Name())
		if err != nil {
			panic(err)
		}

		var texts map[string]string
		if err := json.Unmarshal(content, &texts); err != nil {
			panic("language file " + entry.Name() + ": " + err.Error())
		}

		result[strings.TrimSuffix(entry.Name(), ".json")] = texts
	}

	return result
}

// Text returns the text of an e-mail or a notification.
func Text(key string, values map[string]string) string {
	return Render(lookup(language, key), values)
}

// lookup falls back to English for a missing text.
func lookup(language, key string) string {
	if text := locales[language][key]; text != "" {
		return text
	}

	return locales["en"][key]
}
