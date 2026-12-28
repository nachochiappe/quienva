import Foundation
import Combine

struct Snapshot: Decodable {
    let state, name, peer, code, address: String
    let expires: Int64
    let mine, theirs, error, notice: String

    var paired: Bool { state == "online" || state == "offline" }
    var active: Bool { state == "online" && (mine != "idle" || theirs != "idle") }
}

@MainActor
final class Core: ObservableObject {
    @Published private(set) var snapshot: Snapshot?
    @Published private(set) var failed = false
    @Published var closingNote = ""
    var onUpdate: ((Snapshot) -> Void)?

    private let process = Process()
    private let input = Pipe()
    private let output = Pipe()

    func start() {
        signal(SIGPIPE, SIG_IGN)
        process.executableURL = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/quienva-core")
        process.standardInput = input
        process.standardOutput = output
        do {
            try process.run()
        } catch {
            failed = true
            return
        }
        Task {
            let decoder = JSONDecoder()
            do {
                for try await line in output.fileHandleForReading.bytes.lines {
                    let value = try decoder.decode(Snapshot.self, from: Data(line.utf8))
                    if value.mine != "going" && value.theirs != "going" { closingNote = "" }
                    snapshot = value
                    onUpdate?(value)
                }
            } catch {
                stop()
            }
            failed = true
        }
    }

    func send(_ action: String, name: String = "", code: String = "", address: String = "") {
        do {
            let note = action == "clear" ? closingNote : ""
            var data = try JSONEncoder().encode(["action": action, "name": name, "code": code,
                                                 "address": address, "note": note])
            data.append(0x0A)
            try input.fileHandleForWriting.write(contentsOf: data)
        } catch {
            failed = true
        }
    }

    func stop() {
        try? input.fileHandleForWriting.close()
    }
}
