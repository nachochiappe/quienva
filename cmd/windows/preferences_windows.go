package main

import (
	"errors"
	"os"
	"strings"
	"syscall"

	"golang.org/x/sys/windows/registry"
	"quienva/internal/i18n"
)

const (
	preferencesKey = `Software\QuienVa`
	runKey         = `Software\Microsoft\Windows\CurrentVersion\Run`
	loginItem      = "QuienVa"
)

var language = "system"
var systemLanguage = "en"
var languageChoices = []string{"system", "es", "en"}

func tr(key string) string {
	return i18n.Text(i18n.Resolve(language, systemLanguage), key, current.Peer)
}

func loadLanguage() {
	// PRIMARYLANGID groups all regional Spanish UI languages under LANG_SPANISH.
	id, _, _ := kernel.NewProc("GetUserDefaultUILanguage").Call()
	if id&0x3ff == 0x0a {
		systemLanguage = "es"
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, preferencesKey, registry.QUERY_VALUE)
	if err != nil {
		return
	}
	defer key.Close()
	if saved, _, err := key.GetStringValue("Language"); err == nil && (saved == "es" || saved == "en") {
		language = saved
	}
}

func changeLanguage(choice string) {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, preferencesKey, registry.SET_VALUE)
	if err != nil {
		dialog(window, tr("settingsError"), 0x10)
		return
	}
	defer key.Close()
	if key.SetStringValue("Language", choice) != nil {
		dialog(window, tr("settingsError"), 0x10)
		return
	}
	language = choice
	capture()
	var draft string
	if noteField != 0 {
		draft = value(noteField)
	}
	redraw()
	if noteField != 0 {
		caption(noteField, draft)
	}
}

func loginCommand() string {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	cmd, _, _ := key.GetStringValue(loginItem)
	return cmd
}

func setLogin(enabled bool) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if !enabled {
		err = key.DeleteValue(loginItem)
		if errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) {
			return nil
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return key.SetStringValue(loginItem, `"`+exe+`" --login`)
}

// Default to on once. Respect removal in Windows, even after app updates.
func configureLogin() error {
	if os.Getenv("QUIENVA_HOME") != "" {
		return nil
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, preferencesKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	configured, _, err := key.GetIntegerValue("LoginConfigured")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	cmd := loginCommand()
	if configured == 1 && cmd == "" {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if !strings.EqualFold(cmd, `"`+exe+`" --login`) {
		if err := setLogin(true); err != nil {
			return err
		}
	}
	if configured == 1 {
		return nil
	}
	return key.SetDWordValue("LoginConfigured", 1)
}
