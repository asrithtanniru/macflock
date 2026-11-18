// FlockBar — ModelHub-style menu-bar panel for macflock.
// MenuBarExtra in .window style: tabs (Pool / Jobs / Settings), row lists
// with badges and right-aligned numbers, totals footer.
//
// Build & run:   cd FlockBar && swift run -c release

import SwiftUI
import AppKit

// MARK: - API models

struct ExecInfo: Decodable {
    var chip: String?
    var ram_gb: Int?
    var free_gb: Double?
    var state: String?
}
struct Executor: Decodable, Identifiable {
    var name: String
    var busy: Bool
    var info: ExecInfo
    var id: String { name }
}
struct Counts: Decodable { var queued = 0; var running = 0; var done = 0; var failed = 0 }
struct Stats: Decodable { var subtasks = Counts(); var executors: [Executor] = [] }
struct JobRow: Decodable, Identifiable {
    var id: String
    var kind: String
    var model: String
    var n_items: Int
    var done: Int
    var failed: Int
    var running: Int
    var total: Int
}
struct LocalState: Decodable {
    var status: String = "unknown"
    var reason: String?
    var model: String?
    var ts: Double?
}

// MARK: - Store

@MainActor
final class Store: ObservableObject {
    @Published var stats = Stats()
    @Published var jobs: [JobRow] = []
    @Published var local = LocalState(status: "not running")
    @Published var paused = false
    @Published var serverOK = false

    let dir = FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent(".macflock")
    var server = ""
    var token = ""
    var myName = Host.current().localizedName ?? "this mac"
    private var timer: Timer?

    init() {
        loadConfig()
        Task { await refresh() }
        timer = Timer.scheduledTimer(withTimeInterval: 3, repeats: true) { _ in
            Task { @MainActor in await self.refresh() }
        }
    }

    func loadConfig() {
        let cfg = dir.appendingPathComponent("config.json")
        guard let d = try? Data(contentsOf: cfg),
              let o = try? JSONSerialization.jsonObject(with: d) as? [String: Any] else { return }
        server = (o["server"] as? String ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        token = o["token"] as? String ?? ""
        if let n = o["name"] as? String, !n.isEmpty { myName = n }
    }

    func refresh() async {
        paused = FileManager.default.fileExists(atPath: dir.appendingPathComponent("paused").path)
        if let d = try? Data(contentsOf: dir.appendingPathComponent("state.json")),
           let s = try? JSONDecoder().decode(LocalState.self, from: d),
           let ts = s.ts, Date().timeIntervalSince1970 - ts < 60 {
            local = s
        } else {
            local = LocalState(status: "not running")
        }
        guard !server.isEmpty else { serverOK = false; return }
        stats = (try? await get("/stats", Stats.self)) ?? stats
        jobs = (try? await get("/jobs?limit=12", [JobRow].self)) ?? jobs
        serverOK = (try? await get("/stats", Stats.self)) != nil
    }

    private func get<T: Decodable>(_ path: String, _ type: T.Type) async throws -> T {
        var req = URLRequest(url: URL(string: server + path)!)
        req.setValue(token, forHTTPHeaderField: "X-Pool-Token")
        req.timeoutInterval = 5
        let (data, _) = try await URLSession.shared.data(for: req)
        return try JSONDecoder().decode(T.self, from: data)
    }

    func togglePause() {
        let p = dir.appendingPathComponent("paused")
        if paused { try? FileManager.default.removeItem(at: p) }
        else {
            try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
            FileManager.default.createFile(atPath: p.path, contents: nil)
        }
        Task { await refresh() }
    }

    var menuIcon: String {
        if paused { return "pause.circle" }
        switch local.status {
        case "busy": return "bird.fill"
        case "idle": return "bird"
        case "blocked": return "moon.zzz"
        default: return "exclamationmark.circle"
        }
    }
}

// MARK: - Panel

struct Panel: View {
    @ObservedObject var store: Store
    @State private var tab = 0

    var body: some View {
        VStack(spacing: 0) {
            Picker("", selection: $tab) {
                Text("Pool").tag(0); Text("Jobs").tag(1); Text("Settings").tag(2)
            }
            .pickerStyle(.segmented).labelsHidden()
            .padding(.horizontal, 12).padding(.top, 12).padding(.bottom, 8)

            Divider()

            Group {
                switch tab {
                case 0: PoolTab(store: store)
                case 1: JobsTab(store: store)
                default: SettingsTab(store: store)
                }
            }
            .frame(maxHeight: 340)

            Divider()
            HStack {
                let free = store.stats.executors.compactMap(\.info.free_gb).reduce(0, +)
                let ram = store.stats.executors.compactMap(\.info.ram_gb).reduce(0, +)
                Text("Pool").foregroundStyle(.secondary)
                Spacer()
                Text(String(format: "%.1f GB free / %d GB", free, ram))
                    .monospacedDigit().fontWeight(.semibold)
            }
            .font(.system(size: 11))
            .padding(.horizontal, 14).padding(.vertical, 8)
            Divider()
            Button { NSApplication.shared.terminate(nil) } label: {
                HStack { Text("Quit FlockBar"); Spacer(); Text("⌘Q").foregroundStyle(.secondary) }
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain).keyboardShortcut("q")
            .font(.system(size: 12))
            .padding(.horizontal, 14).padding(.vertical, 9)
        }
        .frame(width: 330)
    }
}

struct Badge: View {
    let text: String; let color: Color
    var body: some View {
        Text(text).font(.system(size: 9.5, weight: .semibold))
            .padding(.horizontal, 7).padding(.vertical, 2.5)
            .background(color.opacity(0.18)).foregroundStyle(color)
            .clipShape(Capsule())
    }
}

struct PoolTab: View {
    @ObservedObject var store: Store

    func badge(_ e: Executor) -> (String, Color) {
        if e.busy { return ("working", .orange) }
        if let s = e.info.state, s.hasPrefix("standing by") { return ("standing by", .secondary) }
        return ("idle", .green)
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                HStack {
                    Text(store.paused ? "Paused" : store.local.status == "busy"
                         ? "This Mac · working" : "This Mac · \(store.local.status)")
                        .font(.system(size: 10.5, weight: .semibold))
                        .foregroundStyle(.secondary).textCase(.uppercase)
                    Spacer()
                    if let me = store.stats.executors.first(where: { $0.name == store.myName }),
                       let chip = me.info.chip, let ram = me.info.ram_gb {
                        Text("\(chip) · \(ram) GB").font(.system(size: 10.5)).foregroundStyle(.secondary)
                    }
                }
                .padding(.horizontal, 14).padding(.vertical, 8)

                if store.stats.executors.isEmpty {
                    Text(store.serverOK ? "No Macs online in the last 5 min"
                                        : "Can't reach the pool server")
                        .font(.system(size: 12)).foregroundStyle(.secondary)
                        .padding(14)
                }
                ForEach(store.stats.executors) { e in
                    let (txt, col) = badge(e)
                    VStack(spacing: 4) {
                        HStack {
                            Text(e.name).font(.system(size: 12.5, weight: .semibold))
                            Badge(text: txt, color: col)
                            Spacer()
                            if let f = e.info.free_gb {
                                Text(String(format: "%.1f GB free", f))
                                    .font(.system(size: 11)).monospacedDigit()
                                    .foregroundStyle(.secondary)
                            }
                        }
                        if let f = e.info.free_gb, let r = e.info.ram_gb, r > 0 {
                            ProgressView(value: f, total: Double(r))
                                .progressViewStyle(.linear).controlSize(.small)
                        }
                    }
                    .padding(.horizontal, 14).padding(.vertical, 7)
                    Divider().padding(.leading, 14)
                }
            }
        }
    }
}

struct JobsTab: View {
    @ObservedObject var store: Store
    var body: some View {
        ScrollView {
            VStack(spacing: 0) {
                if store.jobs.isEmpty {
                    Text("No jobs yet — macflock submit embed -m <model> -i file.jsonl")
                        .font(.system(size: 11.5)).foregroundStyle(.secondary)
                        .multilineTextAlignment(.center).padding(16)
                }
                ForEach(store.jobs) { j in
                    VStack(spacing: 4) {
                        HStack {
                            Badge(text: j.kind, color: j.kind == "embed" ? .blue : .purple)
                            Text(j.model).font(.system(size: 12, weight: .semibold))
                                .lineLimit(1)
                            Spacer()
                            if j.failed > 0 { Badge(text: "\(j.failed) failed", color: .red) }
                            Text("\(j.done)/\(j.total)")
                                .font(.system(size: 11)).monospacedDigit()
                                .foregroundStyle(j.done == j.total ? .green : .secondary)
                        }
                        ProgressView(value: Double(j.done), total: Double(max(j.total, 1)))
                            .progressViewStyle(.linear).controlSize(.small)
                            .tint(j.running > 0 ? .orange : .green)
                    }
                    .padding(.horizontal, 14).padding(.vertical, 7)
                    Divider().padding(.leading, 14)
                }
            }
        }
    }
}

struct SettingsTab: View {
    @ObservedObject var store: Store
    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Toggle(isOn: Binding(get: { !store.paused }, set: { _ in store.togglePause() })) {
                Text("Pull jobs when this Mac is idle").font(.system(size: 12))
            }
            .toggleStyle(.switch).controlSize(.small)

            Button("Open Web Dashboard") {
                if let u = URL(string: "\(store.server)/?token=\(store.token)") {
                    NSWorkspace.shared.open(u)
                }
            }
            .font(.system(size: 12))

            Divider()
            Group {
                row("Server", store.server.isEmpty ? "not joined" : store.server)
                row("Executor", store.local.status + (store.local.reason.map { " — \($0)" } ?? ""))
                row("This Mac", store.myName)
            }
        }
        .padding(14)
        Spacer()
    }
    func row(_ k: String, _ v: String) -> some View {
        HStack(alignment: .top) {
            Text(k).foregroundStyle(.secondary).frame(width: 64, alignment: .leading)
            Text(v).textSelection(.enabled)
            Spacer()
        }
        .font(.system(size: 11))
    }
}

// MARK: - App

@main
struct FlockBarApp: App {
    @StateObject private var store = Store()

    init() { NSApplication.shared.setActivationPolicy(.accessory) }

    var body: some Scene {
        MenuBarExtra {
            Panel(store: store)
        } label: {
            Image(systemName: store.menuIcon)
        }
        .menuBarExtraStyle(.window)
    }
}
