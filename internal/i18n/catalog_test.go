package i18n

import (
	"strings"
	"testing"
)

func TestLanguageChoice(t *testing.T) {
	for _, tc := range []struct{ choice, system, want string }{
		{"system", "en", "en"}, {"system", "es", "es"}, {"system", "de", "en"},
		{"es", "en", "es"}, {"en", "es", "en"}, {"", "es", "es"},
	} {
		if got := Resolve(tc.choice, tc.system); got != tc.want {
			t.Errorf("%+v got %q", tc, got)
		}
	}
}

func TestCatalog(t *testing.T) {
	for key, translations := range messages {
		if len(translations) != 2 || translations["es"] == "" || translations["en"] == "" {
			t.Errorf("missing translation for %s", key)
		}
		if strings.Count(translations["es"], "{name}") != strings.Count(translations["en"], "{name}") {
			t.Errorf("mismatched placeholder in %s", key)
		}
	}
	if Text("en", "notice.going", "José") != "José is getting the door." ||
		Text("es", "notice.busy", "Ana") != "Ana no puede ir. ¿Vas vos?" {
		t.Fatal("notification language")
	}
}
