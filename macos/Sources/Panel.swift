import SwiftUI

struct Panel: View {
    @ObservedObject var core: Core
    @ObservedObject var settings: Preferences
    @ObservedObject var shortcut: Shortcut
    @State private var name = ""
    @State private var code = ""
    @State private var address = ""
    @State private var manual = false
    @State private var confirmUnlink = false

    private var cleanName: String { name.trimmingCharacters(in: .whitespacesAndNewlines) }
    private var validName: Bool { (1...24).contains(cleanName.unicodeScalars.count) }

    var body: some View {
        VStack(spacing: 18) {
            header
            if settings.loginFailed {
                Button(settings.text("loginError")) { settings.showLoginSettings() }
                    .font(.callout).buttonStyle(.link).fixedSize(horizontal: false, vertical: true)
            }
            if shortcut.recording {
                shortcutEditor
            } else if core.failed {
                hero("exclamationmark.triangle", .orange, settings.text("connectionLost"),
                     settings.text("restart"))
            } else if let value = core.snapshot {
                switch value.state {
                case "setup":
                    setup
                case "inviting":
                    invitation(value)
                case "joining":
                    ProgressView().controlSize(.small)
                    Text(settings.text("looking")).font(.headline)
                    cancel
                case "offline":
                    hero("wifi.slash", .secondary, settings.text("waitingFor", value.peer),
                         settings.text("offlineDetail"))
                case "online":
                    round(value)
                default:
                    ProgressView().controlSize(.small)
                }
                if !value.error.isEmpty {
                    Label(settings.text(value.error), systemImage: "exclamationmark.circle")
                        .foregroundStyle(.red)
                        .font(.callout)
                        .fixedSize(horizontal: false, vertical: true)
                }
            } else {
                ProgressView().controlSize(.small)
            }
        }
        .environment(\.locale, Locale(identifier: settings.resolvedLanguage))
        .padding(18)
        .frame(width: 338)
        .fixedSize(horizontal: false, vertical: true)
        .onChange(of: core.snapshot?.name, initial: true) {
            if let saved = core.snapshot?.name, !saved.isEmpty, name.isEmpty { name = saved }
        }
        .onChange(of: core.snapshot?.paired) {
            if core.snapshot?.paired == true {
                code = ""
                address = ""
                manual = false
            }
        }
        .confirmationDialog(settings.text("unpairQuestion", core.snapshot?.peer ?? ""), isPresented: $confirmUnlink,
                            titleVisibility: .visible) {
            Button(settings.text("unpair"), role: .destructive) { core.send("unlink") }
            Button(settings.text("cancel"), role: .cancel) {}
        } message: {
            Text(settings.text("unpairDetail"))
        }
    }

    private var header: some View {
        HStack(spacing: 8) {
            Text("Quién va").font(.headline)
            Spacer()
            if shortcut.justSaved, let combo = shortcut.active {
                Label(settings.text("shortcutSaved") + "  " + combo.label, systemImage: "checkmark")
                    .font(.caption).foregroundStyle(.green)
            } else if let state = core.snapshot?.state, !core.failed, core.snapshot?.paired == true {
                HStack(spacing: 5) {
                    Circle().fill(state == "online" ? Color.green : Color.secondary)
                        .frame(width: 7, height: 7)
                    Text(state == "online" ? settings.text("online") : settings.text("offline"))
                        .font(.caption).foregroundStyle(.secondary)
                }
            }
            Menu {
                Button(settings.text("shortcutChange") + "    " + (shortcut.active?.label ?? settings.text("shortcutNone"))) {
                    shortcut.begin()
                }
                Divider()
                Menu(settings.text("language")) {
                    Picker(settings.text("language"), selection: $settings.language) {
                        Text(settings.text("system")).tag("system")
                        Text("Español").tag("es")
                        Text("English").tag("en")
                    }.pickerStyle(.inline)
                }
                if settings.loginStatus == .requiresApproval {
                    Button(settings.text("loginApproval")) { settings.showLoginSettings() }
                } else {
                    Toggle(settings.text("login"), isOn: Binding(
                        get: { settings.loginStatus == .enabled },
                        set: { settings.setLogin($0) }
                    ))
                }
                Divider()
                if core.snapshot?.paired == true {
                    Button(settings.text("unpairMenu")) { confirmUnlink = true }
                    Divider()
                }
                Button(settings.text("quit")) { NSApp.terminate(nil) }
                    .keyboardShortcut("q")
            } label: {
                Label(settings.text("options"), systemImage: "ellipsis.circle")
                    .font(.system(size: 17))
                    .labelStyle(.iconOnly)
            }
            .menuStyle(.borderlessButton)
            .menuIndicator(.hidden)
            .fixedSize()
            .help(settings.text("options"))
            .disabled(shortcut.recording)
        }
    }

    private var shortcutEditor: some View {
        VStack(spacing: 16) {
            hero("keyboard", .accentColor, settings.text("shortcutPress"),
                 settings.text("shortcutCurrent") + "  " + (shortcut.active?.label ?? settings.text("shortcutNone")))
            Text(settings.text(shortcut.problem ?? "shortcutHintMac"))
                .foregroundStyle(shortcut.problem == nil ? Color.secondary : Color.orange)
                .multilineTextAlignment(.center)
                .fixedSize(horizontal: false, vertical: true)
            HStack(spacing: 10) {
                Button(settings.text("shortcutReset") + " " + KeyCombo.standard.label) { shortcut.save(.standard) }
                    .buttonStyle(ActionStyle(primary: false))
                Button(settings.text("cancel")) { shortcut.cancel() }
                    .buttonStyle(ActionStyle(primary: false))
            }
        }
    }

    private func hero(_ symbol: String, _ tint: Color, _ title: String, _ detail: String) -> some View {
        VStack(spacing: 6) {
            Image(systemName: symbol)
                .font(.system(size: 24, weight: .medium))
                .foregroundStyle(tint)
                .frame(width: 48, height: 48)
                .background(tint.opacity(0.12), in: Circle())
                .padding(.bottom, 5)
                .accessibilityHidden(true)
            Text(title).font(.system(size: 20, weight: .semibold)).accessibilityAddTraits(.isHeader)
            Text(detail).font(.body).foregroundStyle(.secondary)
        }
        .multilineTextAlignment(.center)
        .fixedSize(horizontal: false, vertical: true)
    }

    @ViewBuilder
    private var setup: some View {
        hero("link", .accentColor, settings.text("pairTitle"), settings.text("sameNetwork"))
        VStack(spacing: 10) {
            TextField(settings.text("yourName"), text: $name)
                .onChange(of: name) { name = String(name.unicodeScalars.prefix(24)) }
            Button(settings.text("createCode")) { core.send("create", name: cleanName) }
                .buttonStyle(ActionStyle(primary: true))
                .disabled(!validName)
            HStack(spacing: 12) {
                Rectangle().frame(height: 1)
                Text(settings.text("or"))
                Rectangle().frame(height: 1)
            }
            .foregroundStyle(.tertiary)
            HStack(spacing: 8) {
                TextField(settings.text("codeField"), text: $code)
                    .monospacedDigit()
                    .onChange(of: code) { code = String(code.filter { $0.isASCII && $0.isNumber }.prefix(6)) }
                    .onSubmit { if validName && code.count == 6 { join() } }
                Button(settings.text("connect"), action: join)
                    .buttonStyle(ActionStyle(primary: false))
                    .frame(width: 103)
                    .disabled(!validName || code.count != 6)
            }
            DisclosureGroup(settings.text("manual"), isExpanded: $manual) {
                TextField(settings.text("address"), text: $address).padding(.top, 6)
            }
            .font(.callout)
            .foregroundStyle(.secondary)
        }
        .controlSize(.large)
        .textFieldStyle(.roundedBorder)
    }

    private func join() {
        core.send("join", name: cleanName, code: code,
                  address: manual ? address.trimmingCharacters(in: .whitespacesAndNewlines) : "")
    }

    @ViewBuilder
    private func invitation(_ value: Snapshot) -> some View {
        hero("link", .accentColor, settings.text("share"), settings.text("enterOther"))
        VStack(spacing: 8) {
            HStack(spacing: 14) {
                Text(value.code)
                    .font(.system(size: 34, weight: .semibold, design: .monospaced))
                    .tracking(3)
                    .textSelection(.enabled)
                Button {
                    NSPasteboard.general.clearContents()
                    NSPasteboard.general.setString(value.code, forType: .string)
                } label: {
                    Label(settings.text("copyCode"), systemImage: "doc.on.doc").labelStyle(.iconOnly)
                }
                .help(settings.text("copyCode"))
            }
            let end = Date(timeIntervalSince1970: TimeInterval(value.expires))
            Text("\(settings.text("expiresIn")) \(end, style: .timer)").monospacedDigit()
            if !value.address.isEmpty {
                Text(settings.text("ip") + "  " + value.address).textSelection(.enabled)
            }
        }
        .font(.callout)
        cancel
    }

    private var cancel: some View {
        Button(settings.text("cancel")) { core.send("cancel") }.buttonStyle(ActionStyle(primary: false))
    }

    @ViewBuilder
    private func round(_ value: Snapshot) -> some View {
        let mine = value.mine == "going"
        let theirs = value.theirs == "going"
        if mine {
            hero("checkmark", .green, settings.text("mine"), settings.text("mineDetail"))
        } else if theirs {
            hero("checkmark", .green, settings.text("theirs", value.peer), settings.text("theirsDetail"))
        } else if value.mine == "busy" && value.theirs == "busy" {
            hero("exclamationmark", .orange, settings.text("bothBusy"), settings.text("changeMind"))
        } else if value.mine == "busy" {
            hero("clock", .orange, settings.text("myBusy"), settings.text("waitingFor", value.peer))
        } else if value.theirs == "busy" {
            hero("bell.badge", .orange, settings.text("theirBusy", value.peer), settings.text("canYou"))
        } else if !value.notice.isEmpty {
            hero("checkmark", .green, settings.text("closed"), value.notice)
        } else {
            hero("bell", .accentColor, settings.text("idleTitle"), settings.text("connected", value.peer))
        }
        if mine || theirs {
            TextField(settings.text("note"), text: $core.closingNote)
                .textFieldStyle(.roundedBorder)
                .controlSize(.large)
                .onChange(of: core.closingNote) {
                    core.closingNote = String(core.closingNote.unicodeScalars.prefix(96))
                }
                .onSubmit { core.send("clear") }
        }
        HStack(spacing: 10) {
            if mine || theirs {
                Button(settings.text("done")) { core.send("clear") }.buttonStyle(ActionStyle(primary: true))
            } else {
                Button(settings.text("going")) { core.send("going") }.buttonStyle(ActionStyle(primary: true))
            }
            if !theirs && value.mine != "busy" {
                Button(settings.text("busy")) { core.send("busy") }.buttonStyle(ActionStyle(primary: false))
            }
        }
        if value.active && !mine && !theirs {
            Button(settings.text("clear")) { core.send("clear") }.buttonStyle(.link)
        }
    }
}

private struct ActionStyle: ButtonStyle {
    let primary: Bool
    @Environment(\.isEnabled) private var enabled

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.body.weight(.semibold))
            .frame(maxWidth: .infinity, minHeight: 38)
            .foregroundStyle(primary ? Color.white : Color.primary)
            .background(primary ? Color.accentColor : Color.primary.opacity(0.08),
                        in: RoundedRectangle(cornerRadius: 10, style: .continuous))
            .contentShape(Rectangle())
            .opacity(!enabled ? 0.45 : configuration.isPressed ? 0.72 : 1)
    }
}
