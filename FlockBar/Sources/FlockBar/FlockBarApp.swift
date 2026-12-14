import AppKit
import SwiftUI

// macflock lives in the menu bar: no window, no Dock icon. The panel shows
// the pool, and every setting (this Mac's and, on the host, the pool's) is
// changed right here. The bundled `macflock` binary does the work.

@main
struct FlockBarApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    @StateObject private var store = PoolStore()

    init() { Theme.registerFonts() }

    var body: some Scene {
        MenuBarExtra {
            MenuPanel()
                .environmentObject(store)
        } label: {
            Image(nsImage: MenuIcon.image(store.menuIcon))
        }
        .menuBarExtraStyle(.window)
    }
}

final class AppDelegate: NSObject, NSApplicationDelegate {
    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.setActivationPolicy(.accessory) // menu bar only, even when run outside the bundle
    }
}

enum PanelTab: String, CaseIterable, Identifiable {
    case pool = "Pool"
    case mine = "This Mac"
    case host = "Host"
    var id: String { rawValue }
}

struct MenuPanel: View {
    @EnvironmentObject var store: PoolStore
    @State private var tab: PanelTab = .pool

    private var tabs: [PanelTab] { store.hosting ? PanelTab.allCases : [.pool, .mine] }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            header
            Divider().overlay(Color.line)

            if !store.joined && !store.hosting {
                SetupView()
            } else {
                TabBar(tabs: tabs, selection: $tab).padding(.horizontal, 12).padding(.top, 10)
                // Every tab is laid out and the hidden ones are invisible, so the
                // panel is always as tall as the tallest tab and switching tabs
                // never resizes the window.
                let shown = tabs.contains(tab) ? tab : .pool
                ZStack(alignment: .topLeading) {
                    ForEach(tabs) { t in
                        Group {
                            switch t {
                            case .pool: PoolTab()
                            case .mine: ThisMacTab()
                            case .host: HostTab()
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .opacity(t == shown ? 1 : 0)
                        .allowsHitTesting(t == shown)
                        .accessibilityHidden(t != shown)
                    }
                }
            }

            StatusLine()
            Divider().overlay(Color.line)
            footer
        }
        .frame(width: 340)
        .background(Color.white)
        .foregroundStyle(Color.ink)
        .preferredColorScheme(.light)
        .disabled(store.busyAction != nil)
        .background(TopAnchor())
        .onAppear { Task { await store.loadConfig() } }
    }

    private var header: some View {
        HStack(spacing: 8) {
            LogoMark(size: 18)
            Text("macflock").font(Theme.serif(17))
            Spacer()
            Text(store.headerLabel)
                .font(Theme.sans(11)).foregroundStyle(Color.ink3).lineLimit(1).truncationMode(.tail)
        }
        .padding(.horizontal, 14).padding(.top, 12).padding(.bottom, 10)
    }

    private var footer: some View {
        HStack(spacing: 12) {
            Toggle(isOn: Binding(get: { store.openAtLogin }, set: { store.setOpenAtLogin($0) })) {
                Text("Open at login").font(Theme.sans(11.5))
            }
            .toggleStyle(.checkbox)
            Spacer()
            Button {
                NSApplication.shared.terminate(nil)
            } label: {
                Text("Quit").font(Theme.sans(11.5, .semibold))
            }
            .buttonStyle(.plain).foregroundStyle(Color.ink2).keyboardShortcut("q")
        }
        .padding(.horizontal, 14).padding(.vertical, 9)
    }
}

// MARK: - Tabs

struct TabBar: View {
    var tabs: [PanelTab]
    @Binding var selection: PanelTab

    var body: some View {
        HStack(spacing: 4) {
            ForEach(tabs) { t in
                Button { selection = t } label: {
                    Text(t.rawValue)
                        .font(Theme.sans(12, .semibold))
                        .foregroundStyle(selection == t ? Color.ink : Color.ink3)
                        .frame(maxWidth: .infinity).frame(height: 26)
                        .background(selection == t ? Color.white : Color.clear, in: RoundedRectangle(cornerRadius: 7))
                        .shadow(color: .black.opacity(selection == t ? 0.06 : 0), radius: 2, y: 1)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
            }
        }
        .padding(3)
        .background(Color.soft, in: RoundedRectangle(cornerRadius: 9))
        .onAppear { if !tabs.contains(selection) { selection = .pool } }
    }
}

/// The Macs in the pool and the job running now.
struct PoolTab: View {
    @EnvironmentObject var store: PoolStore

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if store.joined && !store.workerUp {
                HStack(alignment: .center, spacing: 10) {
                    Text("This Mac is in the pool but isn't working for it yet.")
                        .font(Theme.sans(11.5)).foregroundStyle(Color.ink2)
                        .fixedSize(horizontal: false, vertical: true)
                    Spacer(minLength: 4)
                    Button("Start working") { Task { await store.startWorker() } }
                        .buttonStyle(OrangeButtonStyle())
                }
                .padding(.horizontal, 14).padding(.vertical, 10)
                Divider().overlay(Color.line).padding(.horizontal, 14)
            }
            if !store.joined {
                Note("This Mac hosts the pool but doesn't work for it. Join it from the Host tab.")
            } else if store.executors.isEmpty {
                Note(store.serverOK ? "No Macs online yet." : "Can't reach the pool right now.")
            } else {
                ForEach(store.executors) { m in MacRow(mac: m, isMe: m.name == store.myName) }
            }

            if let job = store.jobs.first(where: { !$0.isFinished }) {
                Divider().overlay(Color.line).padding(.horizontal, 14)
                VStack(alignment: .leading, spacing: 6) {
                    HStack(spacing: 7) {
                        Chip(text: job.kind, style: job.kind == "embed" ? .embed : .chat)
                        Text(job.model).font(Theme.sans(12, .semibold)).lineLimit(1)
                        Spacer()
                        Text("\(job.done)/\(job.total)").font(Theme.mono(11)).foregroundStyle(Color.ink3)
                    }
                    Bar(value: job.progress, height: 4)
                }
                .padding(14)
            }

            if store.joined {
                Divider().overlay(Color.line).padding(.horizontal, 14)
                HStack {
                    Toggle(isOn: Binding(get: { !store.paused }, set: { _ in store.togglePause() })) {
                        Text("This Mac works when idle").font(Theme.sans(12))
                    }
                    .toggleStyle(.switch).controlSize(.mini).tint(Color.brand)
                    Spacer()
                    Button("Dashboard") { store.openDashboard() }
                        .buttonStyle(.plain).font(Theme.sans(11.5, .semibold)).foregroundStyle(Color.brandDeep)
                }
                .padding(.horizontal, 14).padding(.vertical, 10)
            }
        }
        .padding(.vertical, 4)
    }
}

struct MacRow: View {
    var mac: Executor
    var isMe: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            HStack(spacing: 7) {
                StatusDot(status: mac.status)
                Text(mac.name).font(Theme.sans(12.5, .semibold)).lineLimit(1)
                if isMe { Text("this Mac").font(Theme.sans(10.5)).foregroundStyle(Color.ink3) }
                Spacer()
                Text(String(format: "%.1f GB free", mac.freeGB))
                    .font(Theme.mono(10.5)).foregroundStyle(Color.ink3)
            }
            Bar(value: mac.ramGB > 0 ? mac.freeGB / Double(mac.ramGB) : 0, fill: Theme.memory, height: 4)
            Text(detail).font(Theme.sans(10.5)).foregroundStyle(Color.ink3).lineLimit(1)
        }
        .padding(.horizontal, 14).padding(.vertical, 7)
    }

    private var detail: String {
        var parts = [mac.chipName]
        if let e = mac.info.engines, !e.isEmpty { parts.append(e.joined(separator: " + ")) }
        if let p = mac.info.power { parts.append(p) }
        if let r = mac.standbyReason { parts.append("standing by: \(r)") }
        else if let s = mac.info.settings { parts.append(s.summary) }
        return parts.joined(separator: " · ")
    }
}

/// This Mac's settings. Each follows the pool's default until changed here.
struct ThisMacTab: View {
    @EnvironmentObject var store: PoolStore

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            SettingsEditor(
                values: store.config.effective,
                pool: store.config.pool,
                overrides: store.config.overrides,
                onSet: { k, v in Task { await store.setMine(k, v) } },
                onReset: { k in Task { await store.followPool(k) } }
            )
            Text(store.config.gate.isEmpty ? "Right now: this Mac would take work." : "Right now: standing by, \(store.config.gate).")
                .font(Theme.sans(11)).foregroundStyle(Color.ink3)
                .padding(.horizontal, 14).padding(.top, 6)
            if store.joined {
                HStack {
                    Spacer()
                    Button("Leave pool") { Task { await store.leavePool() } }
                        .buttonStyle(.plain).font(Theme.sans(11.5, .semibold)).foregroundStyle(Color.ink2)
                }
                .padding(.horizontal, 14).padding(.vertical, 8)
            }
        }
        .padding(.top, 8)
    }
}

/// On the Mac that hosts the pool: defaults for every Mac, and joining.
struct HostTab: View {
    @EnvironmentObject var store: PoolStore

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            if let cmd = store.joinCommand {
                VStack(alignment: .leading, spacing: 6) {
                    SectionLabel(text: "ADD A MAC")
                    HStack(spacing: 8) {
                        Text(cmd).font(Theme.mono(11)).lineLimit(1).truncationMode(.middle)
                            .padding(.horizontal, 8).frame(height: 26)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(Color.soft, in: RoundedRectangle(cornerRadius: 7))
                        Button("Copy") { store.copyJoinCommand() }.buttonStyle(GhostButtonStyle()).controlSize(.small)
                    }
                    Text("Install macflock on the other Mac, then run this there, or paste the token into its menu.")
                        .font(Theme.sans(10.5)).foregroundStyle(Color.ink3).fixedSize(horizontal: false, vertical: true)
                }
                .padding(.horizontal, 14).padding(.top, 10)
            }

            SectionLabel(text: "DEFAULTS FOR EVERY MAC").padding(.horizontal, 14).padding(.top, 6)
            SettingsEditor(
                values: store.config.pool,
                pool: nil,
                overrides: SettingOverrides(),
                onSet: { k, v in Task { await store.setPool(k, v) } },
                onReset: { _ in }
            )
            Text("A Mac that changed a setting in its own This Mac tab keeps its choice.")
                .font(Theme.sans(10.5)).foregroundStyle(Color.ink3).padding(.horizontal, 14)

            HStack {
                if !store.joined {
                    Button("Join this Mac too") {
                        Task { await store.join(token: store.config.host_token ?? "", address: "http://127.0.0.1:\(store.config.host_port ?? 8000)") }
                    }
                    .buttonStyle(.plain).font(Theme.sans(11.5, .semibold)).foregroundStyle(Color.brandDeep)
                }
                Spacer()
                Button("Stop pool") { Task { await store.stopPool() } }
                    .buttonStyle(.plain).font(Theme.sans(11.5, .semibold)).foregroundStyle(Color.ink2)
            }
            .padding(.horizontal, 14).padding(.vertical, 8)
        }
    }
}

// MARK: - Settings editor

/// Rows for the five settings. With `pool` set, rows show whether a value is
/// this Mac's own or the pool's, and can go back to the pool's.
struct SettingsEditor: View {
    var values: PoolSettings
    var pool: PoolSettings?
    var overrides: SettingOverrides
    var onSet: (SettingKey, String) -> Void
    var onReset: (SettingKey) -> Void

    var body: some View {
        VStack(spacing: 0) {
            row(.idle) {
                ValueStepper(choices: SettingKey.idleChoices, value: values.idleMinutes,
                             label: { Self.show(.idle, idle: $0) }) { onSet(.idle, Fmt.minutes($0)) }
            }
            row(.charger) {
                Toggle("", isOn: Binding(get: { values.require_ac }, set: { onSet(.charger, Fmt.onOff($0)) }))
                    .toggleStyle(.switch).controlSize(.mini).tint(Color.brand).labelsHidden()
            }
            row(.battery, dimmed: values.require_ac) {
                ValueStepper(choices: SettingKey.batteryChoices, value: values.battery_floor,
                             label: { "\($0)%" }) { onSet(.battery, String($0)) }
            }
            row(.memory) {
                ValueStepper(choices: SettingKey.memoryChoices, value: values.min_free_gb,
                             label: { "\(Fmt.gb($0)) GB" }) { onSet(.memory, Fmt.gb($0)) }
            }
            row(.heat) {
                Toggle("", isOn: Binding(get: { values.pause_when_hot }, set: { onSet(.heat, Fmt.onOff($0)) }))
                    .toggleStyle(.switch).controlSize(.mini).tint(Color.brand).labelsHidden()
            }
        }
    }

    static func show(_ key: SettingKey, idle: Double = 0) -> String {
        idle == 0 ? "Don't wait" : "\(Fmt.minutes(idle)) min"
    }

    /// The pool's value for key, as shown next to "Pool default".
    private func poolValue(_ key: SettingKey, _ p: PoolSettings) -> String {
        switch key {
        case .idle: return Self.show(.idle, idle: p.idleMinutes)
        case .charger: return p.require_ac ? "on" : "off"
        case .battery: return "\(p.battery_floor)%"
        case .memory: return "\(Fmt.gb(p.min_free_gb)) GB"
        case .heat: return p.pause_when_hot ? "on" : "off"
        }
    }

    @ViewBuilder
    private func row<C: View>(_ key: SettingKey, dimmed: Bool = false, @ViewBuilder control: () -> C) -> some View {
        HStack(alignment: .center, spacing: 8) {
            VStack(alignment: .leading, spacing: 1) {
                Text(key.title).font(Theme.sans(12))
                if let pool {
                    if key.isOverridden(overrides) {
                        HStack(spacing: 4) {
                            Text("This Mac's choice").foregroundStyle(Color.brandDeep)
                            Button("use pool's (\(poolValue(key, pool)))") { onReset(key) }
                                .buttonStyle(.plain).foregroundStyle(Color.ink3).underline()
                        }
                        .font(Theme.sans(10))
                    } else {
                        Text("Pool default · change it to choose your own")
                            .font(Theme.sans(10)).foregroundStyle(Color.ink3)
                    }
                }
            }
            Spacer(minLength: 8)
            control()
        }
        .padding(.horizontal, 14).padding(.vertical, 6)
        .opacity(dimmed ? 0.45 : 1)
    }
}

/// − value + : steps through a list of sensible choices. Always visible,
/// unlike a pop-up menu, and one click to undo.
struct ValueStepper<T: Comparable & Hashable>: View {
    var choices: [T]
    var value: T
    var label: (T) -> String
    var onChange: (T) -> Void

    private var list: [T] { choices.contains(value) ? choices : (choices + [value]).sorted() }
    private var index: Int { list.firstIndex(of: value) ?? 0 }

    var body: some View {
        HStack(spacing: 0) {
            step("minus", enabled: index > 0) { onChange(list[index - 1]) }
            Text(label(value))
                .font(Theme.sans(11.5, .semibold)).monospacedDigit()
                .lineLimit(1).frame(width: 66)
            step("plus", enabled: index < list.count - 1) { onChange(list[index + 1]) }
        }
        .frame(height: 24)
        .background(Color.soft, in: RoundedRectangle(cornerRadius: 7))
        .overlay(RoundedRectangle(cornerRadius: 7).stroke(Color.line2, lineWidth: 1))
    }

    private func step(_ icon: String, enabled: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Image(systemName: icon)
                .font(.system(size: 9, weight: .bold))
                .frame(width: 24, height: 24)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .foregroundStyle(enabled ? Color.ink2 : Color.ink3.opacity(0.4))
        .disabled(!enabled)
    }
}

// MARK: - Setup

/// Shown until this Mac hosts or joins a pool.
struct SetupView: View {
    @EnvironmentObject var store: PoolStore
    @State private var token = ""
    @State private var address = ""
    @State private var byAddress = false

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            VStack(alignment: .leading, spacing: 4) {
                Text("Put this Mac in a flock.").font(Theme.serif(20))
                Text("It only works while you're away from it, on your terms.")
                    .font(Theme.sans(11.5)).foregroundStyle(Color.ink2)
            }

            VStack(alignment: .leading, spacing: 8) {
                SectionLabel(text: "JOIN A POOL")
                Field(label: "Pool token", hint: "from the host's menu, e.g. 6fd9aa86…", text: $token)
                if byAddress {
                    Field(label: "Pool address", hint: "e.g. my-macbook.local:8000", text: $address)
                } else {
                    Button("Not on the same Wi-Fi? Join by address") { byAddress = true }
                        .buttonStyle(.plain).font(Theme.sans(11)).foregroundStyle(Color.ink3).underline()
                }
                Button("Join") { Task { await store.join(token: token, address: byAddress ? address : "") } }
                    .buttonStyle(OrangeButtonStyle())
                    .disabled(token.trimmingCharacters(in: .whitespaces).isEmpty)
                    .padding(.top, 2)
            }

            Divider().overlay(Color.line)

            VStack(alignment: .leading, spacing: 6) {
                SectionLabel(text: "OR HOST ONE HERE")
                Text("This Mac keeps the queue and joins it. Other Macs on your Wi-Fi find it by themselves.")
                    .font(Theme.sans(11.5)).foregroundStyle(Color.ink2).fixedSize(horizontal: false, vertical: true)
                Button("Start a pool") { Task { await store.startPool() } }
                    .buttonStyle(GhostButtonStyle())
            }

            if !store.ollamaUp {
                Text("Ollama isn't running. Install it: brew install ollama && brew services start ollama")
                    .font(Theme.sans(10.5)).foregroundStyle(Color.ink3).textSelection(.enabled)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        .padding(14)
    }
}

/// A labelled text box with a visible border, so it reads as a field.
struct Field: View {
    var label: String
    var hint: String
    @Binding var text: String

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(label).font(Theme.sans(11.5, .semibold)).foregroundStyle(Color.ink2)
            TextField("", text: $text, prompt: Text(hint).foregroundColor(Color.ink3))
                .textFieldStyle(.plain)
                .font(Theme.mono(12))
                .padding(.horizontal, 10)
                .frame(height: 30)
                .background(Color.soft, in: RoundedRectangle(cornerRadius: 8))
                .overlay(RoundedRectangle(cornerRadius: 8).stroke(Color.line2, lineWidth: 1))
        }
    }
}

// MARK: - Small pieces

struct Note: View {
    var text: String
    init(_ text: String) { self.text = text }
    var body: some View {
        Text(text).font(Theme.sans(12)).foregroundStyle(Color.ink2)
            .padding(14).fixedSize(horizontal: false, vertical: true)
    }
}

/// What the last action did, or a spinner while it runs.
struct StatusLine: View {
    @EnvironmentObject var store: PoolStore

    var body: some View {
        if let busy = store.busyAction {
            HStack(spacing: 8) { Spinner(); Text(busy + "…").font(Theme.sans(11)).foregroundStyle(Color.ink2) }
                .padding(.horizontal, 14).padding(.vertical, 8)
        } else if !store.message.isEmpty {
            HStack(alignment: .top) {
                Text(store.message).font(Theme.sans(11)).foregroundStyle(Color.ink2)
                    .textSelection(.enabled).fixedSize(horizontal: false, vertical: true)
                Spacer()
                Button { store.message = "" } label: { Image(systemName: "xmark").font(.system(size: 9, weight: .semibold)) }
                    .buttonStyle(.plain).foregroundStyle(Color.ink3)
            }
            .padding(.horizontal, 14).padding(.vertical, 8)
        }
    }
}

// MARK: - Window

/// Keeps the menu bar panel hanging from the menu bar when its height changes.
/// macOS resizes the window from its bottom edge, which would leave a gap
/// between the menu bar and the panel.
struct TopAnchor: NSViewRepresentable {
    func makeNSView(context: Context) -> AnchorView { AnchorView() }
    func updateNSView(_ nsView: AnchorView, context: Context) {}

    final class AnchorView: NSView {
        private var top: CGFloat?
        private var observers: [NSObjectProtocol] = []

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            observers.forEach(NotificationCenter.default.removeObserver)
            observers = []
            guard let window else { return }
            let nc = NotificationCenter.default
            // Shown: macOS has just placed it under the icon, so remember that top.
            observers.append(nc.addObserver(forName: NSWindow.didBecomeKeyNotification, object: window, queue: .main) { [weak self] _ in
                guard let self, let w = self.window else { return }
                self.top = w.frame.maxY
            })
            observers.append(nc.addObserver(forName: NSWindow.didResignKeyNotification, object: window, queue: .main) { [weak self] _ in
                self?.top = nil
            })
            observers.append(nc.addObserver(forName: NSWindow.didResizeNotification, object: window, queue: .main) { [weak self] _ in
                guard let self, let w = self.window, let top = self.top, abs(w.frame.maxY - top) > 0.5 else { return }
                w.setFrameOrigin(NSPoint(x: w.frame.minX, y: top - w.frame.height))
            })
            if window.isKeyWindow { top = window.frame.maxY }
        }

        deinit { observers.forEach(NotificationCenter.default.removeObserver) }
    }
}
