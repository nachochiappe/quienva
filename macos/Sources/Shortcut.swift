import AppKit
import Carbon.HIToolbox
import Combine

struct KeyCombo: Codable, Equatable {
    let code: UInt32
    let modifiers: UInt32
    let key: String

    static let standard = KeyCombo(code: UInt32(kVK_ANSI_T), modifiers: UInt32(optionKey | shiftKey), key: "T")

    var label: String {
        var result = ""
        for (flag, symbol) in [(controlKey, "⌃"), (optionKey, "⌥"), (shiftKey, "⇧"), (cmdKey, "⌘")] {
            if modifiers & UInt32(flag) != 0 { result += symbol }
        }
        return result + key
    }

    static func from(_ event: NSEvent) -> KeyCombo? {
        let flags = event.modifierFlags
        var mask: UInt32 = 0
        if flags.contains(.command) { mask |= UInt32(cmdKey) }
        if flags.contains(.option) { mask |= UInt32(optionKey) }
        if flags.contains(.control) { mask |= UInt32(controlKey) }
        guard mask != 0 else { return nil }
        if flags.contains(.shift) { mask |= UInt32(shiftKey) }

        let key: String
        switch Int(event.keyCode) {
        case kVK_Space: key = "␣"
        case kVK_LeftArrow: key = "←"
        case kVK_RightArrow: key = "→"
        case kVK_UpArrow: key = "↑"
        case kVK_DownArrow: key = "↓"
        default:
            guard let character = event.characters(byApplyingModifiers: [])?.first else { return nil }
            if character.isLetter || character.isNumber {
                key = character.uppercased()
            } else if let code = event.charactersIgnoringModifiers?.unicodeScalars.first?.value,
                      (NSF1FunctionKey...NSF20FunctionKey).contains(Int(code)) {
                key = "F" + String(Int(code) - NSF1FunctionKey + 1)
            } else { return nil }
        }
        // Keep standard editing and application commands available.
        if mask == UInt32(cmdKey) && ["A","C","H","M","Q","V","W","X","Z"].contains(key) { return nil }
        return KeyCombo(code: UInt32(event.keyCode), modifiers: mask, key: key)
    }
}

@MainActor
final class Shortcut: ObservableObject {
    @Published private(set) var active: KeyCombo?
    @Published private(set) var recording = false
    @Published private(set) var problem: String?
    @Published private(set) var justSaved = false

    private var registration: EventHotKeyRef?
    private var identifier: UInt32 = 0
    private var monitor: Any?
    private var confirmation: Task<Void, Never>?
    private let defaults: UserDefaults
    var onChange: ((String?) -> Void)?

    init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
    }

    func start() {
        let saved = defaults.data(forKey: "shortcut").flatMap { try? JSONDecoder().decode(KeyCombo.self, from: $0) }
        register(saved ?? .standard)
    }

    func begin() {
        guard !recording else { return }
        confirmation?.cancel()
        justSaved = false
        problem = active == nil ? "shortcutUnavailable" : nil
        recording = true
        // Listen only in this app, while its shortcut editor is visible.
        monitor = NSEvent.addLocalMonitorForEvents(matching: .keyDown) { [weak self] event in
            guard let self, self.recording, NSApp.keyWindow != nil else { return event }
            if event.isARepeat { return nil }
            if event.keyCode == kVK_Escape {
                self.cancel()
                return nil
            }
            if event.keyCode == kVK_Tab || event.keyCode == kVK_Return ||
                (event.keyCode == kVK_Space && event.modifierFlags.intersection([.control, .command, .option]).isEmpty) {
                return event
            }
            guard let combo = KeyCombo.from(event) else {
                self.problem = "shortcutInvalidMac"
                return nil
            }
            self.save(combo)
            return nil
        }
    }

    func cancel() {
        guard recording else { return }
        if let monitor { NSEvent.removeMonitor(monitor) }
        monitor = nil
        recording = false
        problem = nil
    }

    func save(_ combo: KeyCombo) {
        guard register(combo) else {
            problem = "shortcutUnavailable"
            return
        }
        defaults.set(try? JSONEncoder().encode(combo), forKey: "shortcut")
        cancel()
        justSaved = true
        confirmation?.cancel()
        confirmation = Task { [weak self] in
            try? await Task.sleep(for: .seconds(2))
            if !Task.isCancelled { self?.justSaved = false }
        }
    }

    @discardableResult
    private func register(_ combo: KeyCombo) -> Bool {
        if let active, active.code == combo.code && active.modifiers == combo.modifiers { return true }
        var next: EventHotKeyRef?
        let id = EventHotKeyID(signature: 0x51564131, id: identifier + 1)
        guard RegisterEventHotKey(combo.code, combo.modifiers, id, GetApplicationEventTarget(), UInt32(kEventHotKeyExclusive), &next) == noErr,
              let next else { return false }
        if let registration { UnregisterEventHotKey(registration) }
        registration = next
        identifier = id.id
        active = combo
        onChange?(combo.label)
        return true
    }

    func stop() {
        cancel()
        if let registration { UnregisterEventHotKey(registration) }
        registration = nil
        active = nil
    }
}
