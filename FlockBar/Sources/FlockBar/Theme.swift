import CoreText
import SwiftUI

// The landing page's design language in SwiftUI: white ground, quiet ink
// colours, a serif for headings, orange for activity, violet for memory.

extension Color {
    init(hex: UInt32, opacity: Double = 1) {
        self.init(.sRGB,
                  red: Double((hex >> 16) & 0xFF) / 255,
                  green: Double((hex >> 8) & 0xFF) / 255,
                  blue: Double(hex & 0xFF) / 255,
                  opacity: opacity)
    }

    static let ink = Color(hex: 0x2A2733)
    static let ink2 = Color(hex: 0x5E5B69)
    static let ink3 = Color(hex: 0x9794A3)
    static let line = Color(hex: 0xECEBF1)
    static let line2 = Color(hex: 0xE2E1EA)
    static let soft = Color(hex: 0xF6F6F9)
    static let sidebar = Color(hex: 0xF8F8FB)
    static let brand = Color(hex: 0xFF6A2B)
    static let brandDeep = Color(hex: 0xFF5A1F)
    static let ok = Color(hex: 0x22A06B)
}

enum Theme {
    static let activity = LinearGradient(colors: [Color(hex: 0xFFB27A), .brand], startPoint: .leading, endPoint: .trailing)
    static let memory = LinearGradient(colors: [Color(hex: 0x8EA0FF), Color(hex: 0xA58CF0)], startPoint: .leading, endPoint: .trailing)
    static let done = LinearGradient(colors: [Color(hex: 0x6FD3A2), .ok], startPoint: .leading, endPoint: .trailing)
    static let button = LinearGradient(colors: [Color(hex: 0xFF7D41), .brandDeep], startPoint: .top, endPoint: .bottom)

    /// Newsreader for headings, as on the website.
    static func serif(_ size: CGFloat) -> Font { .custom("Newsreader-Regular", size: size) }

    /// Manrope for everything else.
    static func sans(_ size: CGFloat, _ weight: Font.Weight = .regular) -> Font {
        let name: String
        switch weight {
        case .medium: name = "Manrope-Medium"
        case .semibold: name = "Manrope-SemiBold"
        case .bold, .heavy, .black: name = "Manrope-Bold"
        default: name = "Manrope-Regular"
        }
        return .custom(name, size: size)
    }

    static func mono(_ size: CGFloat) -> Font { .system(size: size, design: .monospaced) }

    /// Registers the bundled fonts for this process. Looks inside the app
    /// bundle first, then next to the package for `swift run`.
    static func registerFonts() {
        let exe = Bundle.main.executableURL ?? URL(fileURLWithPath: CommandLine.arguments[0])
        let candidates = [
            Bundle.main.resourceURL?.appendingPathComponent("Fonts"),
            exe.deletingLastPathComponent().appendingPathComponent("../../../Fonts").standardized,
        ].compactMap { $0 }
        for dir in candidates {
            guard let files = try? FileManager.default.contentsOfDirectory(at: dir, includingPropertiesForKeys: nil) else { continue }
            for f in files where f.pathExtension == "ttf" {
                CTFontManagerRegisterFontsForURL(f as CFURL, .process, nil)
            }
            return
        }
    }
}

// MARK: - Building blocks

struct Card<Content: View>: View {
    var padding: CGFloat = 14
    var highlighted = false
    @ViewBuilder var content: Content

    var body: some View {
        content
            .padding(padding)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(highlighted ? Color(hex: 0xFFFDFB) : .white, in: RoundedRectangle(cornerRadius: 12))
            .overlay(
                RoundedRectangle(cornerRadius: 12)
                    .strokeBorder(highlighted ? Color.brand.opacity(0.55) : Color.line, lineWidth: highlighted ? 1.5 : 1)
            )
            .shadow(color: Color(hex: 0x1E183C, opacity: 0.04), radius: 6, y: 2)
    }
}

/// A thin rounded progress bar, like the site's job and memory bars.
struct Bar: View {
    var value: Double // 0...1
    var fill: LinearGradient = Theme.activity
    var height: CGFloat = 5

    var body: some View {
        GeometryReader { g in
            ZStack(alignment: .leading) {
                Capsule().fill(Color(hex: 0xF0EFF4))
                Capsule().fill(fill)
                    .frame(width: max(height, g.size.width * min(max(value, 0), 1)))
                    .animation(.easeOut(duration: 0.5), value: value)
            }
        }
        .frame(height: height)
    }
}

enum ChipStyle {
    case working, idle, standby, done, queued, failed, embed, chat

    var colors: (Color, Color) { // (background, text)
        switch self {
        case .working: return (Color(hex: 0xFFF0E8), Color(hex: 0xE0561A))
        case .idle, .done: return (Color(hex: 0xE7F6EE), .ok)
        case .standby, .queued: return (Color(hex: 0xF2F1F6), .ink2)
        case .failed: return (Color(hex: 0xFDECEC), Color(hex: 0xC93636))
        case .embed: return (Color(hex: 0xEAF0FF), Color(hex: 0x4A63D8))
        case .chat: return (Color(hex: 0xF3ECFF), Color(hex: 0x7A55D6))
        }
    }
}

struct Chip: View {
    var text: String
    var style: ChipStyle

    var body: some View {
        let (bg, fg) = style.colors
        Text(text)
            .font(Theme.sans(10.5, .semibold))
            .lineLimit(1)
            .padding(.horizontal, 8)
            .padding(.vertical, 2.5)
            .background(bg, in: Capsule())
            .foregroundStyle(fg)
    }
}

/// Small status dot; the working one pulses.
struct StatusDot: View {
    var status: Executor.Status
    @State private var pulse = false

    var body: some View {
        let color: Color = status == .working ? .brand : status == .idle ? .ok : Color(hex: 0xC9C7D3)
        Circle()
            .fill(color)
            .frame(width: 8, height: 8)
            .overlay(
                Circle()
                    .stroke(color.opacity(status == .working ? 0.35 : 0), lineWidth: 3)
                    .scaleEffect(pulse ? 2 : 1)
                    .opacity(pulse ? 0 : 1)
            )
            .onAppear {
                guard status == .working else { return }
                withAnimation(.easeOut(duration: 1.6).repeatForever(autoreverses: false)) { pulse = true }
            }
    }
}

struct Spinner: View {
    @State private var spin = false

    var body: some View {
        Circle()
            .trim(from: 0, to: 0.75)
            .stroke(Color.brand, style: StrokeStyle(lineWidth: 1.6, lineCap: .round))
            .background(Circle().stroke(Color.brand.opacity(0.2), lineWidth: 1.6))
            .frame(width: 11, height: 11)
            .rotationEffect(.degrees(spin ? 360 : 0))
            .onAppear {
                withAnimation(.linear(duration: 0.9).repeatForever(autoreverses: false)) { spin = true }
            }
    }
}

struct SectionLabel: View {
    var text: String
    var body: some View {
        Text(text)
            .font(Theme.sans(11, .semibold))
            .foregroundStyle(Color.ink3)
    }
}

struct OrangeButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(Theme.sans(13, .semibold))
            .foregroundStyle(.white)
            .padding(.horizontal, 16)
            .frame(height: 32)
            .background(Theme.button, in: Capsule())
            .shadow(color: Color.brandDeep.opacity(configuration.isPressed ? 0.15 : 0.3), radius: 8, y: 3)
            .scaleEffect(configuration.isPressed ? 0.98 : 1)
    }
}

struct GhostButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(Theme.sans(13, .semibold))
            .foregroundStyle(Color.ink)
            .padding(.horizontal, 14)
            .frame(height: 32)
            .background(configuration.isPressed ? Color.soft : .white, in: Capsule())
            .overlay(Capsule().strokeBorder(Color.line2))
    }
}

/// The macflock mark: one orange node with six peers around it.
struct LogoMark: View {
    var size: CGFloat = 20

    /// Six Macs linked to one orange core, drawn on a 32-point grid.
    var body: some View {
        Canvas { ctx, sz in
            let s = sz.width / 32
            let c = CGPoint(x: 16 * s, y: 16 * s)
            let w = 5.8 * s, h = 4.3 * s
            for i in 0..<6 {
                let a = Double(i) * .pi / 3 - .pi / 2
                let p = CGPoint(x: c.x + 12 * s * cos(a), y: c.y + 12 * s * sin(a))
                var link = Path()
                link.move(to: c)
                link.addLine(to: p)
                ctx.stroke(link, with: .color(Color.ink.opacity(0.25)), style: StrokeStyle(lineWidth: 0.9 * s, lineCap: .round))
                let screen = Path(roundedRect: CGRect(x: p.x - w / 2, y: p.y - h / 2, width: w, height: h), cornerRadius: 1.1 * s)
                ctx.fill(screen, with: .color(Color(hex: 0xFFF7EF)))
                ctx.stroke(screen, with: .color(.ink), lineWidth: 1.3 * s)
            }
            let r = 4.6 * s
            ctx.fill(Path(ellipseIn: CGRect(x: c.x - r, y: c.y - r, width: r * 2, height: r * 2)), with: .color(.brand))
        }
        .frame(width: size, height: size)
    }
}

/// The site's blurred dawn glow, used sparingly behind headers.
struct DawnGlow: View {
    var body: some View {
        ZStack {
            Ellipse().fill(Color(hex: 0xFFB478, opacity: 0.45)).frame(width: 260, height: 200).offset(x: 40, y: -20)
            Ellipse().fill(Color(hex: 0xF59AD8, opacity: 0.18)).frame(width: 220, height: 120).offset(x: -60, y: 40)
        }
        .blur(radius: 50)
        .allowsHitTesting(false)
    }
}
