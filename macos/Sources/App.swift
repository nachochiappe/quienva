import SwiftUI
import Carbon.HIToolbox
import UserNotifications

@main
@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate, NSPopoverDelegate, UNUserNotificationCenterDelegate {
    private let core = Core()
    private let settings = Preferences()
    private let popover = NSPopover()
    private lazy var status = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
    private let notifications = UNUserNotificationCenter.current()
    private var askedPermission = false
    private var showSetupOnLaunch = true
    private var fallback: FloatingPanel?
    private let shortcut = Shortcut()

    static func main() {
        let app = NSApplication.shared
        let delegate = AppDelegate()
        app.delegate = delegate
        withExtendedLifetime(delegate) { app.run() }
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        guard let button = status.button else { return }
        let launch = NSAppleEventManager.shared().currentAppleEvent
        showSetupOnLaunch = launch?.paramDescriptor(forKeyword: AEKeyword(keyAELaunchedAsLogInItem)) == nil
        settings.configureLogin()
        settings.onLanguageChange = { [weak self] in self?.installEditMenu() }
        installEditMenu()
        notifications.delegate = self
        button.target = self
        button.action = #selector(toggle)
        button.setAccessibilityLabel("Quién va")
        button.toolTip = "Quién va"
        shortcut.onChange = { [weak button] label in
            button?.toolTip = "Quién va" + (label.map { "  " + $0 } ?? "")
        }
        registerShortcut()
        updateIcon(active: false)

        popover.delegate = self
        popover.behavior = .transient
        let view = Panel(core: core, settings: settings, shortcut: shortcut)
        let controller = NSHostingController(rootView: view)
        controller.sizingOptions = .preferredContentSize
        popover.contentViewController = controller
        core.onUpdate = { [weak self] in self?.update($0) }
        core.start()
        if core.failed { openPanel() }
    }

    // A menu-bar app has no default Edit menu to route standard shortcuts.
    private func installEditMenu() {
        let main = NSMenu()
        let app = NSMenu()
        app.addItem(withTitle: settings.text("quit"), action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
        main.addItem(withTitle: "", action: nil, keyEquivalent: "").submenu = app
        let edit = NSMenu(title: settings.text("edit"))
        edit.addItem(withTitle: settings.text("cut"), action: #selector(NSText.cut(_:)), keyEquivalent: "x")
        edit.addItem(withTitle: settings.text("copy"), action: #selector(NSText.copy(_:)), keyEquivalent: "c")
        edit.addItem(withTitle: settings.text("paste"), action: #selector(NSText.paste(_:)), keyEquivalent: "v")
        edit.addItem(withTitle: settings.text("selectAll"), action: #selector(NSText.selectAll(_:)), keyEquivalent: "a")
        main.addItem(withTitle: "", action: nil, keyEquivalent: "").submenu = edit
        NSApp.mainMenu = main
    }

    private func updateIcon(active: Bool) {
        let symbol = active ? "bell.badge.fill" : "bell"
        let image = NSImage(systemSymbolName: symbol, accessibilityDescription: "Quién va")
        image?.isTemplate = true
        status.button?.image = image
    }

    private func update(_ value: Snapshot) {
        updateIcon(active: value.active)
        if showSetupOnLaunch && value.state == "setup" {
            DispatchQueue.main.async { [weak self] in self?.openPanel() }
        }
        showSetupOnLaunch = false
        if value.paired && !askedPermission {
            askedPermission = true
            notifications.requestAuthorization(options: [.alert, .sound]) { _, _ in }
        }
        if !value.active {
            notifications.removeDeliveredNotifications(withIdentifiers: ["timbre"])
        }
        if !value.notice.isEmpty {
            let content = UNMutableNotificationContent()
            content.title = "Quién va"
            content.body = value.active ? settings.text(value.notice, value.peer) : value.notice
            content.sound = .default
            notifications.add(UNNotificationRequest(identifier: "timbre", content: content, trigger: nil))
        }
    }

    func popoverDidClose(_ notification: Notification) { shortcut.cancel() }

    func applicationDidResignActive(_ notification: Notification) { shortcut.cancel() }

    @objc private func toggle() {
        if shortcut.recording { shortcut.cancel(); return }
        if popover.isShown {
            popover.performClose(nil)
        } else if fallback?.isVisible == true {
            fallback?.orderOut(nil)
        } else {
            openPanel()
        }
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        openPanel()
        return false
    }

    func applicationDidBecomeActive(_ notification: Notification) {
        settings.refreshLogin()
    }

    private func openPanel() {
        settings.refreshLogin()
        NSApp.activate()
        if let button = status.button, let anchor = button.window, anchor.isVisible,
           anchor.screen != nil, !anchor.frame.isEmpty {
            fallback?.orderOut(nil)
            popover.show(relativeTo: button.bounds, of: button, preferredEdge: .minY)
            if popover.isShown {
                popover.contentViewController?.view.window?.makeKey()
                return
            }
        }

        // macOS can hide a status item when there isn't enough menu bar space.
        if fallback == nil {
            fallback = FloatingPanel(content: Panel(core: core, settings: settings, shortcut: shortcut))
        }
        fallback?.center()
        fallback?.makeKeyAndOrderFront(nil)
    }

    private func registerShortcut() {
        var event = EventTypeSpec(eventClass: OSType(kEventClassKeyboard), eventKind: UInt32(kEventHotKeyPressed))
        let installed = InstallEventHandler(GetApplicationEventTarget(), { _, _, _ in
            Task { @MainActor in (NSApp.delegate as? AppDelegate)?.toggle() }
            return noErr
        }, 1, &event, nil, nil)
        guard installed == noErr else { return }
        shortcut.start()
    }

    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter,
        willPresent notification: UNNotification,
        withCompletionHandler completionHandler: @escaping (UNNotificationPresentationOptions) -> Void
    ) {
        completionHandler([.banner, .sound])
    }

    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter,
        didReceive response: UNNotificationResponse,
        withCompletionHandler completionHandler: @escaping () -> Void
    ) {
        Task { @MainActor in self.openPanel() }
        completionHandler()
    }

    func applicationWillTerminate(_ notification: Notification) {
        shortcut.stop()
        core.stop()
    }
}

private final class FloatingPanel: NSPanel {
    override var canBecomeKey: Bool { true }
    override func cancelOperation(_ sender: Any?) { orderOut(nil) }

    init(content: Panel) {
        super.init(contentRect: .zero, styleMask: [.borderless], backing: .buffered, defer: false)
        title = "Quién va"
        isOpaque = false
        backgroundColor = .clear
        hasShadow = true
        isMovableByWindowBackground = true
        hidesOnDeactivate = true
        level = .floating
        collectionBehavior = [.moveToActiveSpace, .fullScreenAuxiliary]
        let view = NSHostingView(rootView: content
            .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 18))
            .onGeometryChange(for: CGSize.self) { $0.size } action: { [weak self] size in
                self?.setContentSize(size)
            })
        contentView = view
        setContentSize(view.fittingSize)
    }
}
