import Foundation

/// A macflock process the app keeps running: the worker (`macflock run`) or
/// the pool server (`macflock server`).
///
/// They run as the app's children on purpose. macOS 15+ asks before an app
/// talks to other devices on the local network, and a child process is covered
/// by its app's permission; background launch agents are not reliably allowed.
@MainActor
final class Child {
    let name: String
    let args: [String]
    private var process: Process?
    private var wanted = false

    init(name: String, args: [String]) {
        self.name = name
        self.args = args
    }

    var isRunning: Bool { process?.isRunning ?? false }

    /// Starts the process if it should run and isn't running; stops it if
    /// it shouldn't. `external` means another copy already runs (Terminal).
    func ensure(_ want: Bool, external: Bool = false) {
        wanted = want
        if !want {
            stop()
        } else if !isRunning && !external {
            spawn()
        }
    }

    func stop() {
        wanted = false
        if let p = process, p.isRunning { p.terminate() }
        process = nil
    }

    private func spawn() {
        guard let bin = Binary.url else { return }
        let home = FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent(".macflock/logs")
        try? FileManager.default.createDirectory(at: home, withIntermediateDirectories: true)
        let logURL = home.appendingPathComponent("\(name).log")
        if !FileManager.default.fileExists(atPath: logURL.path) {
            FileManager.default.createFile(atPath: logURL.path, contents: nil)
        }
        let log = try? FileHandle(forWritingTo: logURL)
        _ = try? log?.seekToEnd()

        let p = Process()
        p.executableURL = bin
        p.arguments = args
        p.standardOutput = log ?? FileHandle.nullDevice
        p.standardError = log ?? FileHandle.nullDevice
        let id = ObjectIdentifier(p)
        p.terminationHandler = { [weak self] _ in
            Task { @MainActor in
                guard let self, let cur = self.process, ObjectIdentifier(cur) == id else { return }
                self.process = nil
                // It stopped on its own (crash, pool gone): try again shortly.
                try? await Task.sleep(nanoseconds: 3_000_000_000)
                if self.wanted && !self.isRunning { self.spawn() }
            }
        }
        do {
            try p.run()
            process = p
        } catch {
            process = nil
        }
    }
}
