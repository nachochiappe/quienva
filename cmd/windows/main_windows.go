package main

import (
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"quienva/internal/pair"
)

const (
	trayEvent   = 0x8001
	updateEvent = 0x8002
)

var (
	window, instance, explorerRestart uintptr
	tray                              notification
	normalBell, activeBell            uintptr
	modal                             bool
	current                           pair.Snapshot
	submit                            func(pair.Command)
	updates                           = make(chan pair.Snapshot, 64)
)

func main() {
	runtime.LockOSThread()
	loadLanguage()
	mutex, _, err := createMutex.Call(0, 0, uintptr(unsafe.Pointer(utf(`Local\QuienVa.Tray`))))
	if err == syscall.ERROR_ALREADY_EXISTS {
		dialog(0, tr("alreadyRunning"), 0x40)
		return
	}
	defer syscall.CloseHandle(syscall.Handle(mutex))

	client, err := pair.Open()
	if err != nil {
		dialog(0, tr("startError")+"\n"+err.Error(), 0x10)
		return
	}
	defer client.Close()
	submit = func(cmd pair.Command) { client.Send(cmd) }
	instance, _, _ = getModuleHandle.Call(0)
	normalBell = icon(2)
	activeBell = icon(10) // manifest, first icon group, seven images, second group
	cursor, _, _ := loadCursor.Call(0, 32512)
	initColors()
	class := windowClass{Proc: syscall.NewCallback(windowProc), Class: utf("QuienVaPanel"),
		Instance: instance, Cursor: cursor, Icon: normalBell, Background: surfaceBrush}
	registerClass.Call(uintptr(unsafe.Pointer(&class)))
	// WS_EX_TOOLWINDOW | WS_EX_TOPMOST, WS_POPUP | WS_CLIPCHILDREN
	window, _, err = createWindow.Call(0x88, uintptr(unsafe.Pointer(class.Class)), uintptr(unsafe.Pointer(utf("Quién va"))),
		0x82000000, 0, 0, 0, 0, 0, 0, instance, 0)
	if window == 0 {
		dialog(0, tr("startError")+"\n"+err.Error(), 0x10)
		return
	}
	initPanel()
	explorerRestart, _, _ = registerMessage.Call(uintptr(unsafe.Pointer(utf("TaskbarCreated"))))
	startShortcut()
	defer stopShortcut()

	tray = notification{Window: window, ID: 1, Callback: trayEvent, Icon: normalBell}
	tray.Size = uint32(unsafe.Sizeof(tray))
	if !refreshTray(0, "") {
		dialog(0, tr("trayError"), 0x10)
		return
	}
	defer notifyIcon.Call(2, uintptr(unsafe.Pointer(&tray)))
	if configureLogin() != nil {
		dialog(window, tr("loginError"), 0x30)
	}

	done := make(chan struct{})
	defer close(done)
	go func() {
		for snapshot := range client.Updates() {
			select {
			case updates <- snapshot:
				postMessage.Call(window, updateEvent, 0, 0)
			case <-done:
				return
			}
		}
	}()
	var msg message
	for {
		result, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(result) <= 0 {
			return
		}
		if shortcut.recording && (msg.ID == 0x100 || msg.ID == 0x104) && shortcutKey(msg) {
			continue
		}
		if msg.ID == 0x100 { // WM_KEYDOWN
			switch msg.WParam {
			case 27:
				showWindow.Call(window, 0)
				continue
			case 13:
				enter()
				continue
			}
		}
		handled, _, _ := isDialogMessage.Call(window, uintptr(unsafe.Pointer(&msg)))
		if handled == 0 {
			translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}
}

func icon(id uintptr) uintptr {
	h, _, _ := loadImage.Call(instance, id, 1, 32, 32, 0x8000)
	if h == 0 {
		h, _, _ = user.NewProc("LoadIconW").Call(0, 32512)
	}
	return h
}

func refreshTray(op uintptr, notice string) bool {
	tray.Flags = 7 // NIF_MESSAGE | NIF_ICON | NIF_TIP
	tip := "Quién va"
	if shortcut.id != 0 {
		tip += "  ·  " + shortcut.active.label()
	}
	copy(tray.Tip[:], syscall.StringToUTF16(tip))
	if notice != "" {
		tray.Flags |= 0x10 | 0x40 // NIF_INFO | NIF_REALTIME
		copy(tray.Title[:], syscall.StringToUTF16("Quién va"))
		copy(tray.Info[:], syscall.StringToUTF16(notice))
		tray.InfoFlags = 1
	}
	ok, _, _ := notifyIcon.Call(op, uintptr(unsafe.Pointer(&tray)))
	return ok != 0
}

func windowProc(hwnd, id, w, l uintptr) uintptr {
	switch id {
	case updateEvent:
		first := current.State == ""
		select {
		case current = <-updates:
		default:
			return 0
		}
		if current.State == "setup" && name == "" {
			name = current.Name
		}
		if current.Mine != "going" && current.Theirs != "going" {
			shortcut.draft = ""
		}
		if !shortcut.recording {
			redraw()
		}
		if current.Notice != "" && !visible() {
			tray.Icon = activeBell
		}
		if current.State != "online" || current.Mine == "idle" && current.Theirs == "idle" {
			tray.Icon = normalBell
		}
		notice := current.Notice
		if notice != "" && (current.Mine != "idle" || current.Theirs != "idle") {
			notice = tr(notice)
		}
		refreshTray(1, notice)
		if first && current.State == "setup" && !(len(os.Args) > 1 && os.Args[1] == "--login") {
			openPanel()
		}
	case trayEvent:
		switch l {
		case 0x202, 0x405:
			openPanel() // mouse up or notification click
		case 0x205:
			menu()
		}
	case 0x113: // WM_TIMER
		user.NewProc("KillTimer").Call(window, 1)
		if statusLabel != 0 {
			caption(statusLabel, statusText)
		}
	case 0x312: // WM_HOTKEY
		if w != shortcut.id {
			return 0
		}
		if shortcut.recording {
			endShortcut()
		} else if visible() {
			showWindow.Call(window, 0)
		} else {
			openPanel()
		}
	case 0x6: // WM_ACTIVATE
		if uint16(w) == 0 && !modal {
			showWindow.Call(hwnd, 0)
			endShortcut()
		}
	case 0x10:
		showWindow.Call(hwnd, 0) // WM_CLOSE hides the panel
		endShortcut()
	case 0x111: // WM_COMMAND
		if w>>16 == 0 {
			activate(l)
		}
	case 0x2b: // WM_DRAWITEM
		// USER32 owns the structure only for the duration of this callback.
		var item drawItem
		copyMemory.Call(uintptr(unsafe.Pointer(&item)), l, unsafe.Sizeof(item))
		paintButton(&item)
		return 1
	case 0x138, 0x133, 0x135: // WM_CTLCOLORSTATIC, WM_CTLCOLOREDIT, WM_CTLCOLORBTN
		return paintControl(w, l)
	default:
		if explorerRestart != 0 && id == explorerRestart {
			refreshTray(0, "")
			return 0
		}
		v, _, _ := defWindowProc.Call(hwnd, id, w, l)
		return v
	}
	return 0
}

func menu() {
	modal = true
	defer func() { modal = false }()
	m, _, _ := createPopupMenu.Call()
	defer destroyMenu.Call(m)
	const (
		checked   = 8
		popup     = 0x10
		separator = 0x800
	)
	add := func(menu, flags, id uintptr, title string) {
		appendMenu.Call(menu, flags, id, uintptr(unsafe.Pointer(utf(title))))
	}
	openTitle := tr("open")
	if shortcut.id != 0 {
		openTitle += "\t" + shortcut.active.label()
	}
	add(m, 0, 1, openTitle)
	add(m, 0, 5, tr("shortcutChange"))
	add(m, separator, 0, "")
	submenu, _, _ := createPopupMenu.Call()
	titles := []string{tr("system"), "Español", "English"}
	for i, choice := range languageChoices {
		var flags uintptr
		if language == choice {
			flags = checked
		}
		add(submenu, flags, uintptr(10+i), titles[i])
	}
	add(m, popup, submenu, tr("language"))
	loginEnabled := loginCommand() != ""
	var flags uintptr
	if loginEnabled {
		flags = checked
	}
	add(m, flags, 4, tr("login"))
	add(m, separator, 0, "")
	if current.State == "offline" || current.State == "online" {
		add(m, 0, 2, tr("unpairMenu"))
	}
	add(m, 0, 3, tr("quit"))
	var p point
	getCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	setForeground.Call(window)
	choice, _, _ := trackPopupMenu.Call(m, 0x102, uintptr(p.X), uintptr(p.Y), 0, window, 0)
	postMessage.Call(window, 0, 0, 0)
	switch choice {
	case 1:
		openPanel()
	case 2:
		if dialog(window, tr("unpairQuestion")+"\n"+tr("unpairDetail"), 0x124) == 6 {
			submit(pair.Command{Action: "unlink"})
			openPanel()
		}
	case 3:
		postQuit.Call(0)
	case 4:
		if setLogin(!loginEnabled) != nil {
			dialog(window, tr("loginError"), 0x30)
		}
	case 5:
		beginShortcut()
	case 10, 11, 12:
		changeLanguage(languageChoices[choice-10])
	}
}
