package main

import (
	"strings"
	"syscall"
	"time"
	"unsafe"

	"quienva/internal/pair"
)

const (
	width  = 360
	margin = 20
	inner  = width - 2*margin
)

var (
	statusLabel                                                               uintptr
	statusText                                                                string
	dpi, height                                                               int
	regular, bold, titleFont, codeFont                                        uintptr
	surfaceBrush, fieldBrush, primaryBrush, pressedBrush                      uintptr
	palette                                                                   = colors{0xffffff, 0xf6f5f4, 0x22201f, 0x675e58, 0xbb590c, 0x2720ba, 0x4c7610, 0x005f9b}
	controls                                                                  []uintptr
	actions                                                                   = map[uintptr]string{}
	inks                                                                      = map[uintptr]uintptr{}
	primary, focus, nameField, codeField, addressField, invitation, noteField uintptr
	manual                                                                    bool
	name, code, address                                                       string
)

type colors struct{ surface, field, text, muted, accent, warning, positive, pending uintptr }

func initColors() {
	var key syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, utf(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`), 0, syscall.KEY_QUERY_VALUE, &key) == nil {
		defer syscall.RegCloseKey(key)
		var light [4]byte
		size := uint32(len(light))
		if syscall.RegQueryValueEx(key, utf("AppsUseLightTheme"), nil, nil, &light[0], &size) == nil && light[0] == 0 {
			palette = colors{0x242221, 0x393635, 0xffffff, 0xc7bfbb, 0xb95308, 0x8a94fe, 0xa6dd86, 0x7bcbfc}
		}
	}
	surfaceBrush, _, _ = createBrush.Call(palette.surface)
	fieldBrush, _, _ = createBrush.Call(palette.field)
	primaryBrush, _, _ = createBrush.Call(palette.accent)
	pressedBrush, _, _ = createBrush.Call(0x8e430b)
}

func px(v int) uintptr { return uintptr((v*dpi + 48) / 96) }

func initPanel() {
	d, _, _ := getDpi.Call(window)
	dpi = int(d)
	font := func(face string, size int, weight uintptr) uintptr {
		f, _, _ := createFont.Call(-px(size), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(utf(face))))
		return f
	}
	regular = font("Segoe UI", 14, 400)
	bold = font("Segoe UI", 14, 600)
	titleFont = font("Segoe UI", 21, 600)
	codeFont = font("Consolas", 36, 600)
	rounded := uint32(2)
	dwmSet.Call(window, 33, uintptr(unsafe.Pointer(&rounded)), 4)
	if palette.surface != 0xffffff {
		dark := uint32(1)
		dwmSet.Call(window, 20, uintptr(unsafe.Pointer(&dark)), 4)
	}
}

func visible() bool { v, _, _ := isVisible.Call(window); return v != 0 }

func position() {
	var p point
	getCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	monitor, _, _ := monitorFromPoint.Call(*(*uintptr)(unsafe.Pointer(&p)), 2)
	var info monitorInfo
	info.Size = uint32(unsafe.Sizeof(info))
	getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info)))
	x := uintptr(info.Work.Right) - px(width+12)
	y := uintptr(info.Work.Bottom) - px(height+12)
	setWindowPos.Call(window, 0, x, y, px(width), px(height), 0x14)
}

func openPanel() {
	if current.State == "" {
		return
	}
	tray.Icon = normalBell
	refreshTray(1, "")
	position()
	showWindow.Call(window, 5)
	setForeground.Call(window)
	setFocus.Call(focus)
}

func control(kind, text string, style, font uintptr, x, y, w, h int) uintptr {
	hwnd, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(utf(kind))), uintptr(unsafe.Pointer(utf(text))),
		0x50000000|style, px(x), px(y), px(w), px(h), window, uintptr(100+len(controls)), instance, 0)
	controls = append(controls, hwnd)
	sendMessage.Call(hwnd, 0x30, font, 1) // WM_SETFONT
	return hwnd
}

func label(text string, font, color uintptr, x, y, w, h int, align uintptr) {
	hwnd := control("STATIC", text, 0x80|align, font, x, y, w, h)
	inks[hwnd] = color
}

func button(action, text string, x, y, w int, isPrimary bool) {
	hwnd := control("BUTTON", text, 0x1000b, bold, x, y, w, 38) // WS_TABSTOP | BS_OWNERDRAW
	actions[hwnd] = action
	if isPrimary {
		primary = hwnd
		focus = hwnd
	}
}

func field(labelText, text string, y, limit int) uintptr {
	label(labelText, bold, palette.muted, margin, y, inner, 20, 0)
	hwnd := control("EDIT", text, 0x810080, regular, margin, y+23, inner, 27)
	sendMessage.Call(hwnd, 0xc5, uintptr(limit), 0)
	sendMessage.Call(hwnd, 0xd3, 3, px(8)*65537)
	return hwnd
}

func paintControl(dc, hwnd uintptr) uintptr {
	if hwnd == nameField || hwnd == codeField || hwnd == addressField || hwnd == noteField {
		setTextColor.Call(dc, palette.text)
		setBackground.Call(dc, palette.field)
		return fieldBrush
	}
	color, ok := inks[hwnd]
	if !ok {
		color = palette.text
	}
	setTextColor.Call(dc, color)
	setBackground.Call(dc, palette.surface)
	return surfaceBrush
}

func paintButton(item *drawItem) {
	dc, r := item.DC, item.Area
	brush, bg, fg := fieldBrush, palette.field, palette.text
	if item.Window == primary {
		brush, bg, fg = primaryBrush, palette.accent, 0xffffff
	}
	if item.State&1 != 0 {
		brush, bg, fg = pressedBrush, 0x8e430b, 0xffffff
	}
	pen, _, _ := getStockObject.Call(8) // NULL_PEN
	oldPen, _, _ := selectObject.Call(dc, pen)
	oldBrush, _, _ := selectObject.Call(dc, brush)
	oldFont, _, _ := selectObject.Call(dc, bold)
	defer selectObject.Call(dc, oldPen)
	defer selectObject.Call(dc, oldBrush)
	defer selectObject.Call(dc, oldFont)
	roundRect.Call(dc, 0, 0, uintptr(r.Right), uintptr(r.Bottom), px(16), px(16))
	setTextColor.Call(dc, fg)
	setBackground.Call(dc, bg)
	drawText.Call(dc, uintptr(unsafe.Pointer(utf(value(item.Window)))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x825)
	if item.State&0x110 == 0x10 {
		r.Left += 4
		r.Top += 4
		r.Right -= 4
		r.Bottom -= 4
		drawFocus.Call(dc, uintptr(unsafe.Pointer(&r)))
	}
}

func capture() {
	if nameField == 0 {
		return
	}
	name, code = value(nameField), value(codeField)
	if manual {
		address = value(addressField)
	}
}

func enter() {
	hwnd, _, _ := getFocus.Call()
	if actions[hwnd] != "" {
		activate(hwnd)
		return
	}
	if noteField != 0 && hwnd == noteField {
		send("clear")
		return
	}
	if current.State == "setup" {
		if hwnd == codeField || hwnd == addressField || value(codeField) != "" {
			send("join")
		} else {
			send("create")
		}
	}
}

func activate(hwnd uintptr) {
	action := actions[hwnd]
	switch action {
	case "":
		return
	case "menu":
		menu()
	case "resetShortcut":
		saveShortcut(defaultCombo)
	case "cancelShortcut":
		endShortcut()
	case "manual":
		capture()
		manual = !manual
		redraw()
		if manual {
			setFocus.Call(addressField)
		}
	case "copy":
		sendMessage.Call(invitation, 0xb1, 0, ^uintptr(0))
		sendMessage.Call(invitation, 0x301, 0, 0)
		caption(hwnd, tr("copied"))
	default:
		send(action)
	}
}

func send(action string) {
	cmd := pair.Command{Action: action}
	if action == "clear" && noteField != 0 {
		cmd.Note = value(noteField)
	}
	if action == "create" || action == "join" {
		capture()
		cmd.Name = strings.TrimSpace(name)
		if action == "join" {
			cmd.Code = strings.TrimSpace(code)
			if manual {
				cmd.Address = strings.TrimSpace(address)
			}
		}
	}
	submit(cmd)
}

// Rebuild controls only on state changes. Text entry stays local until submit.
func redraw() {
	wasOpen := visible()
	if wasOpen {
		sendMessage.Call(window, 0xb, 0, 0)
	}
	for _, hwnd := range controls {
		destroyWindow.Call(hwnd)
	}
	controls = controls[:0]
	clear(actions)
	clear(inks)
	nameField, codeField, addressField, noteField, primary, focus = 0, 0, 0, 0, 0, 0
	statusLabel = 0
	if shortcut.recording {
		shortcutPanel()
	} else {
		mainPanel(current)
	}
	if wasOpen {
		position()
		sendMessage.Call(window, 0xb, 1, 0)
		user.NewProc("RedrawWindow").Call(window, 0, 0, 0x85)
		setFocus.Call(focus)
	}
}

func mainPanel(s pair.Snapshot) {
	label("Quién va", bold, palette.text, margin, 22, 95, 22, 0)
	status, color := tr("unpaired"), palette.muted
	switch s.State {
	case "online":
		status, color = "●  "+tr("online"), palette.positive
	case "offline":
		status = tr("offline")
	case "joining":
		status = tr("searching")
	case "inviting":
		status = tr("waiting")
	}
	label(status, regular, color, 123, 22, 160, 22, 2)
	statusLabel, statusText = controls[len(controls)-1], status
	button("menu", "···", 298, 12, 42, false)
	focus = controls[len(controls)-1]

	switch s.State {
	case "setup":
		label(tr("pairTitle"), titleFont, palette.text, margin, 64, inner, 31, 0)
		label(tr("sameNetwork"), regular, palette.muted, margin, 96, inner, 24, 0)
		nameField = field(tr("yourName"), name, 137, 24)
		button("create", tr("createCode"), margin, 199, inner, true)
		label(tr("or"), regular, palette.muted, margin, 246, inner, 22, 1)
		codeField = field(tr("codeField"), code, 272, 6)
		y := 333
		if manual {
			addressField = field(tr("address"), address, y, 15)
			y += 62
		}
		button("join", tr("connect"), margin, y, inner, false)
		toggle := tr("manual")
		if manual {
			toggle = tr("automatic")
		}
		button("manual", toggle, margin, y+46, inner, false)
		focus = nameField
		height = y + 104
	case "inviting":
		label(tr("share"), titleFont, palette.text, margin, 70, inner, 33, 1)
		invitation = control("EDIT", s.Code, 0x801, codeFont, margin, 117, inner, 51)
		label(tr("expiresAt")+" "+time.Unix(s.Expires, 0).Format("15:04"), regular, palette.muted, margin, 177, inner, 23, 1)
		label(tr("ip")+"  ·  "+s.Address, regular, palette.muted, margin, 200, inner, 23, 1)
		button("copy", tr("copyCode"), margin, 241, 155, true)
		button("cancel", tr("cancel"), 185, 241, 155, false)
		height = 299
	case "joining":
		label(tr("looking"), titleFont, palette.text, margin, 78, inner, 62, 1)
		button("cancel", tr("cancel"), margin, 151, inner, true)
		height = 209
	case "offline":
		label(tr("waitingFor"), titleFont, palette.text, margin, 72, inner, 64, 1)
		label(tr("reconnect"), regular, palette.muted, margin, 149, inner, 42, 1)
		height = 203
	case "online":
		code, address, manual = "", "", false
		onlinePanel(s)
	}
	if s.Error != "" {
		label(tr(s.Error), regular, palette.warning, margin, height, inner, 62, 1)
		height += 72
	}
}

func onlinePanel(s pair.Snapshot) {
	title, color := tr("idleTitle"), palette.text
	switch {
	case s.Mine == "going":
		title, color = tr("mine"), palette.positive
	case s.Theirs == "going":
		title, color = tr("theirs"), palette.positive
	case s.Mine == "busy" && s.Theirs == "busy":
		title, color = tr("bothBusy"), palette.pending
	case s.Mine == "busy":
		title, color = tr("myBusy"), palette.pending
	case s.Theirs == "busy":
		title, color = tr("theirBusy"), palette.pending
	}
	label(tr("connected"), regular, palette.muted, margin, 65, inner, 39, 1)
	y := 179
	if s.Mine == "idle" && s.Theirs == "idle" && s.Notice != "" {
		label(tr("closed"), titleFont, palette.positive, margin, 105, inner, 32, 1)
		label(s.Notice, regular, palette.text, margin, 143, inner, 120, 1)
		y = 269
	} else {
		label(title, titleFont, color, margin, 105, inner, 62, 1)
	}
	if s.Mine == "going" || s.Theirs == "going" {
		noteField = field(tr("note"), "", y-8, pair.MaxNoteLength)
		y += 58
	}
	height = y + 58
	switch {
	case s.Theirs == "going":
		button("clear", tr("done"), margin, y, inner, true)
	case s.Mine == "going":
		button("clear", tr("done"), margin, y, 155, true)
		button("busy", tr("busy"), 185, y, 155, false)
	case s.Mine == "busy":
		button("going", tr("going"), margin, y, 155, true)
		button("clear", tr("clear"), 185, y, 155, false)
	default:
		button("going", tr("going"), margin, y, 155, true)
		button("busy", tr("busy"), 185, y, 155, false)
		if s.Theirs == "busy" {
			button("clear", tr("clear"), margin, y+46, inner, false)
			height += 46
		}
	}
}
