import Foundation
import Combine
import ServiceManagement

@MainActor
final class Preferences: ObservableObject {
    private let defaults = UserDefaults.standard
    private let login = SMAppService.mainApp
    private let messages: [String: [String: String]]
    @Published private(set) var loginStatus = SMAppService.mainApp.status
    @Published private(set) var loginFailed = false
    @Published var language: String {
        didSet {
            defaults.set(language, forKey: "language")
            onLanguageChange?()
        }
    }
    var onLanguageChange: (() -> Void)?

    init() {
        language = defaults.string(forKey: "language") ?? "system"
        guard let url = Bundle.main.url(forResource: "messages", withExtension: "json"),
              let data = try? Data(contentsOf: url),
              let catalog = try? JSONDecoder().decode([String: [String: String]].self, from: data)
        else { fatalError("Missing or invalid messages.json") }
        messages = catalog
    }

    var resolvedLanguage: String {
        if language == "es" || language == "en" { return language }
        let first = Locale.preferredLanguages.first ?? "en"
        return Locale(identifier: first).language.languageCode?.identifier == "es" ? "es" : "en"
    }

    func text(_ key: String, _ name: String = "") -> String {
        let value = messages[key]?[resolvedLanguage] ?? key
        return value.replacingOccurrences(of: "{name}", with: name)
    }

    func configureLogin() {
        // Isolated test instances must never register themselves at login.
        guard ProcessInfo.processInfo.environment["QUIENVA_HOME"] == nil,
              !defaults.bool(forKey: "loginConfigured") else { return }
        if login.status == .enabled || login.status == .requiresApproval {
            defaults.set(true, forKey: "loginConfigured")
        } else {
            setLogin(true)
        }
    }

    func refreshLogin() {
        loginStatus = login.status
    }

    func setLogin(_ enabled: Bool) {
        do {
            if enabled { try login.register() }
            else { try login.unregister() }
            defaults.set(true, forKey: "loginConfigured")
            loginFailed = false
        } catch {
            loginFailed = true
        }
        refreshLogin()
    }

    func showLoginSettings() {
        SMAppService.openSystemSettingsLoginItems()
    }
}
