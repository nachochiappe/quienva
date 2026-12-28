// Package i18n reads the same bilingual catalog bundled with the Mac app.
package i18n

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed messages.json
var source []byte

var messages map[string]map[string]string

func init() {
	if err := json.Unmarshal(source, &messages); err != nil {
		panic(err)
	}
}

func Resolve(choice, system string) string {
	if choice == "es" || choice == "en" {
		return choice
	}
	if system == "es" {
		return "es"
	}
	return "en"
}

func Text(language, key, name string) string {
	text := messages[key][language]
	if text == "" {
		return key
	}
	return strings.ReplaceAll(text, "{name}", name)
}
