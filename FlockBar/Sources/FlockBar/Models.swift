import Foundation

// Wire types for the macflock server's /stats and /jobs, and the worker's
// ~/.macflock/state.json. Every field is optional-tolerant so an older or
// newer server never breaks decoding.

struct ExecInfo: Decodable, Hashable {
    var chip: String?
    var ram_gb: Int?
    var free_gb: Double?
    var os: String?
    var state: String?
    var power: String?          // "charger" or "battery 64%"
    var settings: PoolSettings? // the rules this Mac follows right now
    var engines: [String]?      // "ollama", "mlx"
}

struct Executor: Decodable, Identifiable, Hashable {
    var name: String
    var busy: Bool
    var info: ExecInfo
    var last_seen: String?
    var id: String { name }

    enum Status { case working, idle, standby }

    var status: Status {
        if busy { return .working }
        if let s = info.state, s.hasPrefix("standing by") { return .standby }
        return .idle
    }

    /// "user active", "paused", "on battery" … without the "standing by: " prefix.
    var standbyReason: String? {
        guard let s = info.state, s.hasPrefix("standing by") else { return nil }
        return s.replacingOccurrences(of: "standing by: ", with: "")
    }

    var ramGB: Int { info.ram_gb ?? 0 }
    var freeGB: Double { info.free_gb ?? 0 }
    var chipName: String {
        let c = info.chip ?? ""
        return c.isEmpty ? "Apple Silicon" : c
    }
}

struct Counts: Decodable, Hashable {
    var queued = 0, running = 0, done = 0, failed = 0
}

struct Stats: Decodable, Hashable {
    var subtasks = Counts()
    var executors: [Executor] = []
}

struct JobRow: Decodable, Identifiable, Hashable {
    var id: String
    var kind: String
    var model: String
    var n_items: Int
    var done: Int
    var failed: Int
    var running: Int
    var total: Int

    var progress: Double { total == 0 ? 0 : Double(done) / Double(total) }
    var isFinished: Bool { done + failed == total }
    var isRunning: Bool { running > 0 }
    var isQueued: Bool { !isFinished && running == 0 && done == 0 }
}

struct LocalState: Decodable {
    var status: String = "not running"
    var reason: String?
    var model: String?
    var items: Int?
    var ts: Double?
}

struct OllamaModel: Decodable, Hashable, Identifiable {
    var name: String
    var size: Int64?
    var id: String { name }
    var sizeGB: Double { Double(size ?? 0) / 1_073_741_824 }
}

/// When a Mac may take work. The pool's host sets defaults for every Mac;
/// each Mac can override any of them. Mirrors api.Settings in Go.
struct PoolSettings: Codable, Hashable {
    var idle_min_s: Int = 180
    var require_ac: Bool = true
    var battery_floor: Int = 50
    var min_free_gb: Double = 6
    var pause_when_hot: Bool = true

    var idleMinutes: Double { Double(idle_min_s) / 60 }

    /// One line, e.g. "after 3 min idle · charger only · keeps 6 GB free".
    var summary: String {
        var parts: [String] = []
        parts.append(idle_min_s == 0 ? "any time" : "after \(Fmt.minutes(idleMinutes)) min idle")
        parts.append(require_ac ? "charger only" : "battery to \(battery_floor)%")
        parts.append("keeps \(Fmt.gb(min_free_gb)) GB free")
        return parts.joined(separator: " · ")
    }
}

/// This Mac's own choices; nil follows the pool.
struct SettingOverrides: Codable, Hashable {
    var idle_min_s: Int?
    var require_ac: Bool?
    var battery_floor: Int?
    var min_free_gb: Double?
    var pause_when_hot: Bool?
}

extension SettingOverrides {
    /// These overrides on top of the pool's settings (mirrors Overrides.Apply in Go).
    func apply(to s: PoolSettings) -> PoolSettings {
        var r = s
        if let v = idle_min_s { r.idle_min_s = v }
        if let v = require_ac { r.require_ac = v }
        if let v = battery_floor { r.battery_floor = v }
        if let v = min_free_gb { r.min_free_gb = v }
        if let v = pause_when_hot { r.pause_when_hot = v }
        return r
    }
}

/// `macflock config --json`.
struct ConfigView: Codable {
    var joined = false
    var server: String?
    var name = ""
    var effective = PoolSettings()
    var pool = PoolSettings()
    var pool_live = false
    var overrides = SettingOverrides()
    var gate = ""
    var hosting = false
    var host_port: Int?
    var host_token: String?
    var worker_installed = false
    var worker_running = false
    var server_installed = false
}

/// The settings people can change, with the keys `macflock config` takes.
enum SettingKey: String, CaseIterable, Identifiable {
    case idle = "idle-minutes"
    case charger = "charger-only"
    case battery = "battery-floor"
    case memory = "min-free-gb"
    case heat = "pause-when-hot"

    var id: String { rawValue }

    var title: String {
        switch self {
        case .idle: return "Start after I'm away for"
        case .charger: return "Only on the charger"
        case .battery: return "On battery, stop below"
        case .memory: return "Keep memory free for me"
        case .heat: return "Pause when the Mac runs hot"
        }
    }

    /// Records a value as typed for `macflock config set` (minutes, on/off, %, GB).
    func write(_ value: String, to o: inout SettingOverrides) {
        switch self {
        case .idle: o.idle_min_s = Int((Double(value) ?? 0) * 60)
        case .charger: o.require_ac = value == "on"
        case .battery: o.battery_floor = Int(value) ?? 50
        case .memory: o.min_free_gb = Double(value) ?? 6
        case .heat: o.pause_when_hot = value == "on"
        }
    }

    func clear(_ o: inout SettingOverrides) {
        switch self {
        case .idle: o.idle_min_s = nil
        case .charger: o.require_ac = nil
        case .battery: o.battery_floor = nil
        case .memory: o.min_free_gb = nil
        case .heat: o.pause_when_hot = nil
        }
    }

    func isOverridden(_ o: SettingOverrides) -> Bool {
        switch self {
        case .idle: return o.idle_min_s != nil
        case .charger: return o.require_ac != nil
        case .battery: return o.battery_floor != nil
        case .memory: return o.min_free_gb != nil
        case .heat: return o.pause_when_hot != nil
        }
    }

    static let idleChoices: [Double] = [0, 1, 3, 5, 10, 15, 30, 60]
    static let batteryChoices = [10, 20, 30, 40, 50, 60, 70, 80, 90]
    static let memoryChoices: [Double] = [2, 3, 4, 6, 8, 12, 16]
}

enum Fmt {
    static func minutes(_ m: Double) -> String {
        m == m.rounded() ? String(Int(m)) : String(format: "%.1f", m)
    }
    static func gb(_ g: Double) -> String {
        g == g.rounded() ? String(Int(g)) : String(format: "%.1f", g)
    }
    static func onOff(_ b: Bool) -> String { b ? "on" : "off" }
}
