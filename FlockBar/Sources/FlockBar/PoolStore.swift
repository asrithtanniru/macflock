import AppKit
import Foundation
import ServiceManagement

/// Everything the menu bar shows, refreshed every two seconds, plus the
/// actions. All changes go through the bundled `macflock` binary, so the app
/// and the terminal always agree.
@MainActor
final class PoolStore: ObservableObject {
    @Published var stats = Stats()
    @Published var jobs: [JobRow] = []
    @Published var local = LocalState()
    @Published var config = ConfigView()
    @Published var ollamaUp = false
    @Published var paused = false
    @Published var serverOK = false

    @Published var busyAction: String?   // non-nil while a binary call runs
    @Published var message = ""          // result of the last action, if worth showing
    @Published var openAtLogin = false

    let home = FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent(".macflock")
    let worker = Child(name: "worker", args: ["run"])
    let server = Child(name: "server", args: ["server"])
    private var hostIntent: URL { home.appendingPathComponent("host-pool") } // "keep hosting" across launches
    private var migrated = false
    private var timer: Timer?
    private var tick = 0
    private var serverURL = ""
    private var token = ""

    init() {
        openAtLogin = SMAppService.mainApp.status == .enabled
        NotificationCenter.default.addObserver(forName: NSApplication.willTerminateNotification, object: nil, queue: .main) { [weak self] _ in
            MainActor.assumeIsolated {
                self?.worker.stop()
                self?.server.stop()
            }
        }
        Task { await refresh() }
        timer = Timer.scheduledTimer(withTimeInterval: 2, repeats: true) { [weak self] _ in
            Task { @MainActor in await self?.refresh() }
        }
    }

    // MARK: - Derived values

    var joined: Bool { config.joined }
    var hosting: Bool { config.hosting }
    var executors: [Executor] { stats.executors }

    /// A worker runs for this Mac: the app's own, or one started in Terminal.
    var workerUp: Bool { worker.isRunning || config.worker_running }
    var myName: String { config.name }

    var menuIcon: MenuIcon.State {
        if paused { return .resting }
        switch local.status {
        case "busy": return .working
        case "idle": return .ready
        case "blocked": return .resting
        default: return hosting || (joined && workerUp) ? .ready : .resting
        }
    }

    var localLabel: String {
        if !joined { return hosting ? "Hosting a pool" : "Not in a pool" }
        if paused { return "Paused" }
        switch local.status {
        case "busy":
            let n = local.items.map { " · \($0) items" } ?? ""
            return "Working on \(local.model ?? "a job")\(n)"
        case "idle": return "Ready, waiting for jobs"
        case "blocked": return "Standing by: \(local.reason ?? "settings")"
        case "error": return "Can't reach the pool"
        default: return "Worker not running"
        }
    }

    /// Short status for the panel header; the full reason is in This Mac.
    var headerLabel: String {
        if joined && !paused && local.status == "blocked" { return "Standing by" }
        return localLabel
    }

    /// The command another Mac runs to join the pool hosted here.
    var joinCommand: String? {
        guard hosting, let t = config.host_token, !t.isEmpty else { return nil }
        return "macflock join \(t)"
    }

    // MARK: - Polling

    func refresh() async {
        tick += 1
        paused = FileManager.default.fileExists(atPath: home.appendingPathComponent("paused").path)
        loadLocalState()
        if tick % 3 == 1 { await loadConfig() } // every ~6s
        if joined {
            if let s: Stats = try? await get("/stats") {
                stats = s
                serverOK = true
            } else {
                serverOK = false
            }
            if let j: [JobRow] = try? await get("/jobs?limit=10") { jobs = j }
        } else {
            stats = Stats()
            jobs = []
        }
        if tick % 5 == 1 { await loadOllama() }
    }

    func loadConfig() async {
        guard let bin = Binary.url else { return }
        let r = await Shell.run(bin.path, ["config", "--json"])
        guard r.status == 0, let v = try? JSONDecoder().decode(ConfigView.self, from: Data(r.output.utf8)) else { return }
        guard savesInFlight == 0 else { return } // a newer change is on its way; keep what's shown
        config = v
        serverURL = (v.server ?? "").hasSuffix("/") ? String(v.server!.dropLast()) : (v.server ?? "")
        await reconcile()
        if let data = try? Data(contentsOf: home.appendingPathComponent("config.json")),
           let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
            token = obj["token"] as? String ?? ""
        }
    }

    /// Keeps the worker and the pool server running exactly when they should.
    private func reconcile() async {
        if !migrated {
            migrated = true
            // Earlier builds ran these as launch agents, which macOS 15+ keeps
            // off the local network. Take them over as the app's own children.
            if config.server_installed {
                markHosting()
                await runBinary(label: "Moving the pool into the app", ["server", "--stop"], quiet: true)
            }
            if config.worker_installed {
                await runBinary(label: "Moving the worker into the app", ["run", "--stop"], quiet: true)
            }
            if config.server_installed || config.worker_installed {
                try? await Task.sleep(nanoseconds: 1_000_000_000)
                await loadConfig()
                return
            }
        }
        let host = FileManager.default.fileExists(atPath: hostIntent.path)
        server.ensure(host, external: config.hosting && !server.isRunning)
        worker.ensure(config.joined, external: config.worker_running && !worker.isRunning)
    }

    private func loadLocalState() {
        let url = home.appendingPathComponent("state.json")
        guard let data = try? Data(contentsOf: url),
              let s = try? JSONDecoder().decode(LocalState.self, from: data),
              let ts = s.ts, Date().timeIntervalSince1970 - ts < 60
        else { local = LocalState(); return }
        local = s
    }

    private func loadOllama() async {
        var req = URLRequest(url: URL(string: "http://127.0.0.1:11434/api/tags")!)
        req.timeoutInterval = 2
        let ok = (try? await URLSession.shared.data(for: req)).map { ($0.1 as? HTTPURLResponse)?.statusCode == 200 } ?? false
        ollamaUp = ok
    }

    private func get<T: Decodable>(_ path: String) async throws -> T {
        guard !serverURL.isEmpty, let url = URL(string: serverURL + path) else { throw URLError(.badURL) }
        var req = URLRequest(url: url)
        req.setValue(token, forHTTPHeaderField: "X-Pool-Token")
        req.timeoutInterval = 4
        let (data, resp) = try await URLSession.shared.data(for: req)
        guard (resp as? HTTPURLResponse)?.statusCode == 200 else { throw URLError(.badServerResponse) }
        return try JSONDecoder().decode(T.self, from: data)
    }

    // MARK: - Settings

    /// Sets one of this Mac's own settings. The panel shows the new value at
    /// once; the change is saved in the background, in click order.
    func setMine(_ key: SettingKey, _ value: String) async {
        var o = config.overrides
        key.write(value, to: &o)
        config.overrides = o
        config.effective = o.apply(to: config.pool)
        save(["config", "set", key.rawValue, value])
    }

    /// Makes this Mac follow the pool's default again.
    func followPool(_ key: SettingKey) async {
        var o = config.overrides
        key.clear(&o)
        config.overrides = o
        config.effective = o.apply(to: config.pool)
        save(["config", "unset", key.rawValue])
    }

    /// Changes the pool's default for every Mac (host only).
    func setPool(_ key: SettingKey, _ value: String) async {
        var p = SettingOverrides()
        key.write(value, to: &p)
        config.pool = p.apply(to: config.pool)
        config.effective = config.overrides.apply(to: config.pool)
        save(["config", "--pool", "set", key.rawValue, value])
    }

    private var saveChain: Task<Void, Never>?
    private var savesInFlight = 0

    /// Runs a settings change after any earlier ones, without blocking the
    /// panel, then re-reads the real state once the last one is done.
    private func save(_ args: [String]) {
        savesInFlight += 1
        let previous = saveChain
        saveChain = Task { @MainActor in
            await previous?.value
            let r = await Shell.run(Binary.url?.path ?? "/usr/bin/false", args)
            if r.status != 0 {
                self.message = Shell.stripANSI(r.output).trimmingCharacters(in: .whitespacesAndNewlines)
                    .replacingOccurrences(of: "error: ", with: "")
            }
            self.savesInFlight -= 1
            if self.savesInFlight == 0 { await self.loadConfig() }
        }
    }

    // MARK: - Actions

    func togglePause() {
        let p = home.appendingPathComponent("paused")
        if paused {
            try? FileManager.default.removeItem(at: p)
        } else {
            try? FileManager.default.createDirectory(at: home, withIntermediateDirectories: true)
            FileManager.default.createFile(atPath: p.path, contents: nil)
        }
        paused.toggle()
    }

    func openDashboard() {
        guard !serverURL.isEmpty, let url = URL(string: "\(serverURL)/?token=\(token)") else { return }
        NSWorkspace.shared.open(url)
    }

    func copyJoinCommand() {
        guard let cmd = joinCommand else { return }
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(cmd, forType: .string)
        message = "Copied. Run it on the other Mac."
    }

    /// Joins an existing pool. With no address, the binary finds it nearby.
    func join(token: String, address: String) async {
        var args = ["join"]
        let a = address.trimmingCharacters(in: .whitespaces)
        if !a.isEmpty { args.append(a) }
        args.append(token.trimmingCharacters(in: .whitespaces))
        await runBinary(label: "Joining the pool", args)
        await loadConfig()
        if joined { setOpenAtLogin(true) } // so this Mac keeps working after a restart
    }

    /// Remembers that this Mac hosts a pool. ~/.macflock may not exist yet
    /// on a fresh install, so make it first.
    private func markHosting() {
        try? FileManager.default.createDirectory(at: home, withIntermediateDirectories: true)
        FileManager.default.createFile(atPath: hostIntent.path, contents: nil)
    }

    /// Hosts a pool on this Mac (run by the app, and again at every launch
    /// until stopped) and joins this Mac to it.
    func startPool() async {
        markHosting()
        busyAction = "Starting a pool on this Mac"
        await loadConfig() // reconcile starts the server
        for _ in 0..<30 { // wait for it to come up
            if config.hosting { break }
            try? await Task.sleep(nanoseconds: 300_000_000)
            await loadConfig()
        }
        busyAction = nil
        guard config.hosting, let t = config.host_token, let port = config.host_port else {
            message = "The pool didn't start. See ~/.macflock/logs/server.log"
            return
        }
        await runBinary(label: "Joining this Mac", ["join", "http://127.0.0.1:\(port)", t])
        await loadConfig()
        setOpenAtLogin(true)
        message = "Pool is up. Copy the join command for your other Macs."
    }

    /// Starts this Mac's worker if it isn't running (reconcile does the work).
    func startWorker() async {
        message = ""
        await loadConfig()
        try? await Task.sleep(nanoseconds: 1_500_000_000)
        if !worker.isRunning && !config.worker_running {
            message = "The worker didn't start. See ~/.macflock/logs/worker.log"
        }
    }

    func stopPool() async {
        try? FileManager.default.removeItem(at: hostIntent)
        server.stop()
        await runBinary(label: "Stopping the pool", ["server", "--stop"], quiet: true)
        await loadConfig()
    }

    func leavePool() async {
        worker.stop()
        await runBinary(label: "Leaving the pool", ["leave"])
        await loadConfig()
    }

    func setOpenAtLogin(_ on: Bool) {
        do {
            if on { try SMAppService.mainApp.register() } else { try SMAppService.mainApp.unregister() }
        } catch {
            message = "Couldn't change Open at Login: \(error.localizedDescription)"
        }
        openAtLogin = SMAppService.mainApp.status == .enabled
    }

    private func runBinary(label: String, _ args: [String], quiet: Bool = false) async {
        guard let bin = Binary.url else { message = Binary.missingMessage; return }
        busyAction = label
        defer { busyAction = nil }
        let r = await Shell.run(bin.path, args)
        let out = Shell.stripANSI(r.output).trimmingCharacters(in: .whitespacesAndNewlines)
        if r.status != 0 {
            message = out.replacingOccurrences(of: "error: ", with: "")
        } else if !quiet {
            message = out.split(separator: "\n").last.map(String.init)?.trimmingCharacters(in: .whitespaces) ?? ""
        }
    }
}

/// Finds the macflock binary: inside the app bundle first, then common
/// install locations, so `swift run` during development also works.
enum Binary {
    static var url: URL? {
        if let u = Bundle.main.url(forResource: "macflock", withExtension: nil) { return u }
        let home = FileManager.default.homeDirectoryForCurrentUser.path
        for p in ["/opt/homebrew/bin/macflock", "/usr/local/bin/macflock", "\(home)/.local/bin/macflock", "\(home)/Developer/macflock/bin/macflock"]
        where FileManager.default.isExecutableFile(atPath: p) {
            return URL(fileURLWithPath: p)
        }
        return nil
    }

    static let missingMessage = "The macflock binary wasn't found. Reinstall with the curl command from the README."
}

enum Shell {
    struct Result { var status: Int32; var output: String }

    static func run(_ path: String, _ args: [String]) async -> Result {
        await withCheckedContinuation { cont in
            let p = Process()
            p.executableURL = URL(fileURLWithPath: path)
            p.arguments = args
            let pipe = Pipe()
            p.standardOutput = pipe
            p.standardError = pipe
            p.terminationHandler = { proc in
                let data = pipe.fileHandleForReading.readDataToEndOfFile()
                cont.resume(returning: Result(status: proc.terminationStatus,
                                              output: String(decoding: data, as: UTF8.self)))
            }
            do { try p.run() } catch {
                cont.resume(returning: Result(status: -1, output: error.localizedDescription))
            }
        }
    }

    static func stripANSI(_ s: String) -> String {
        s.replacingOccurrences(of: "\u{1B}\\[[0-9;]*m", with: "", options: .regularExpression)
            .replacingOccurrences(of: "\r", with: "\n")
    }
}
