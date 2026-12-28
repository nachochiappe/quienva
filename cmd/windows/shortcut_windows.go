package main

import (
	"strconv"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	modAlt   = 1
	modCtrl  = 2
	modShift = 4
	noRepeat = 0x4000
)

type combo struct {
	modifiers, vk uintptr
}

var defaultCombo = combo{modCtrl | modAlt, 'T'}

var shortcut struct {
	active    combo
	id        uintptr
	recording bool
	problem   string
	draft     string
}

func (c combo) key() string {
	switch {
	case c.vk >= 'A' && c.vk <= 'Z', c.vk >= '0' && c.vk <= '9':
		return string(rune(c.vk))
	case c.vk >= 0x70 && c.vk <= 0x87:
		return "F" + strconv.Itoa(int(c.vk)-0x70+1)
	case c.vk == 0x20:
		return "␣"
	case c.vk >= 0x25 && c.vk <= 0x28:
		return []string{"←", "↑", "→", "↓"}[c.vk-0x25]
	}
	return ""
}

func (c combo) valid() bool {
	if c.modifiers&(modCtrl|modAlt) == 0 || c.modifiers > 7 || c.key() == "" {
		return false
	}
	if c.modifiers == modCtrl && strings.Contains("ACVWXZY", c.key()) {
		return false
	}
	return c.modifiers != modAlt || c.vk != 0x73 // Alt+F4
}

func (c combo) label() string {
	var label string
	if c.modifiers&modCtrl != 0 {
		label += "Ctrl+"
	}
	if c.modifiers&modAlt != 0 {
		label += "Alt+"
	}
	if c.modifiers&modShift != 0 {
		label += "Shift+"
	}
	return label + c.key()
}

func startShortcut() {
	c := defaultCombo
	key, err := registry.OpenKey(registry.CURRENT_USER, preferencesKey, registry.QUERY_VALUE)
	if err == nil {
		defer key.Close()
		n, _, err := key.GetIntegerValue("Shortcut")
		saved := combo{uintptr(n >> 8), uintptr(n & 255)}
		if err == nil && saved.valid() {
			c = saved
		}
	}
	registerCombo(c, false)
}

func stopShortcut() {
	if shortcut.id != 0 {
		unregisterHotKey.Call(window, shortcut.id)
	}
}

// Register the candidate under a different ID first. A failed change never
// leaves the user without their current shortcut.
func registerCombo(c combo, save bool) string {
	if !c.valid() {
		return "shortcutInvalidWin"
	}
	if shortcut.id != 0 && c == shortcut.active {
		return ""
	}
	id := shortcut.id%2 + 1
	ok, _, _ := registerHotKey.Call(window, id, c.modifiers|noRepeat, c.vk)
	if ok == 0 {
		return "shortcutUnavailable"
	}
	if save {
		key, _, err := registry.CreateKey(registry.CURRENT_USER, preferencesKey, registry.SET_VALUE)
		if err == nil {
			err = key.SetDWordValue("Shortcut", uint32(c.modifiers<<8|c.vk))
			key.Close()
		}
		if err != nil {
			unregisterHotKey.Call(window, id)
			return "settingsError"
		}
	}
	stopShortcut()
	shortcut.id = id
	shortcut.active = c
	return ""
}

func beginShortcut() {
	if shortcut.recording {
		return
	}
	capture()
	if noteField != 0 {
		shortcut.draft = value(noteField)
	}
	shortcut.recording = true
	shortcut.problem = ""
	if shortcut.id == 0 {
		shortcut.problem = "shortcutUnavailable"
	}
	redraw()
	openPanel()
}

func endShortcut() {
	if !shortcut.recording {
		return
	}
	shortcut.recording = false
	redraw()
	if noteField != 0 {
		caption(noteField, shortcut.draft)
	}
	shortcut.draft = ""
}

func saveShortcut(c combo) {
	shortcut.problem = registerCombo(c, true)
	if shortcut.problem != "" {
		redraw()
		return
	}
	endShortcut()
	refreshTray(1, "")
	caption(statusLabel, tr("shortcutSaved"))
	user.NewProc("SetTimer").Call(window, 1, 2000, 0)
}

func shortcutKey(msg message) bool {
	key := msg.WParam
	if key == 27 {
		endShortcut()
		return true
	}
	if key == 9 || key == 13 {
		return false
	}
	if key == 16 || key == 17 || key == 18 || msg.LParam&(1<<30) != 0 {
		return true
	}
	down := func(vk uintptr) bool {
		v, _, _ := getKeyState.Call(vk)
		return v&0x8000 != 0
	}
	var mods uintptr
	if down(17) {
		mods |= modCtrl
	}
	if down(18) {
		mods |= modAlt
	}
	if down(16) {
		mods |= modShift
	}
	if key == 32 && mods == 0 {
		return false
	}
	saveShortcut(combo{mods, key})
	return true
}

func shortcutPanel() {
	label(tr("shortcutPress"), titleFont, palette.text, margin, 26, inner, 38, 1)
	active := tr("shortcutNone")
	if shortcut.id != 0 {
		active = shortcut.active.label()
	}
	label(tr("shortcutCurrent")+"   "+active, bold, palette.text, margin, 76, inner, 28, 1)
	hint, color := tr("shortcutHintWin"), palette.muted
	if shortcut.problem != "" {
		hint, color = tr(shortcut.problem), palette.warning
	}
	label(hint, regular, color, margin, 118, inner, 50, 1)
	button("resetShortcut", tr("shortcutReset")+" "+defaultCombo.label(), margin, 176, 190, false)
	button("cancelShortcut", tr("cancel"), 220, 176, 120, false)
	focus = controls[len(controls)-1]
	height = 234
}
