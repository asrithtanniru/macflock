import AppKit

/// The menu bar icon: the macflock mark (six Macs around a core), drawn as a
/// template image so macOS tints it for light and dark menu bars.
///
///   resting  outlined Macs, hollow core, dimmed   (not working: standing by, paused, not in a pool)
///   ready    outlined Macs, solid core            (in the pool, waiting for work)
///   working  filled Macs linked to a solid core   (running a job)
enum MenuIcon {
    enum State { case resting, ready, working }

    private static var cache: [State: NSImage] = [:]

    static func image(_ state: State) -> NSImage {
        if let img = cache[state] { return img }
        let img = NSImage(size: NSSize(width: 18, height: 18), flipped: true) { _ in
            draw(state)
            return true
        }
        img.isTemplate = true
        img.accessibilityDescription = "macflock"
        cache[state] = img
        return img
    }

    private static func draw(_ state: State) {
        let c = NSPoint(x: 9, y: 9)
        let r: CGFloat = 6.4
        let w: CGFloat = 3.9, h: CGFloat = 2.9
        let alpha: CGFloat = state == .resting ? 0.45 : 1
        let ink = NSColor.black.withAlphaComponent(alpha)

        let points = (0..<6).map { i -> NSPoint in
            let a = (90 + 60 * Double(i)) * .pi / 180
            return NSPoint(x: c.x + r * CGFloat(cos(a)), y: c.y - r * CGFloat(sin(a)))
        }

        if state == .working {
            NSColor.black.withAlphaComponent(0.55).setStroke()
            for p in points {
                let link = NSBezierPath()
                link.move(to: c)
                link.line(to: p)
                link.lineWidth = 0.9
                link.stroke()
            }
        }

        ink.setStroke()
        ink.setFill()
        for p in points {
            let mac = NSBezierPath(roundedRect: NSRect(x: p.x - w / 2, y: p.y - h / 2, width: w, height: h),
                                   xRadius: 0.9, yRadius: 0.9)
            mac.lineWidth = 1.1
            if state == .working { mac.fill() }
            mac.stroke()
        }

        if state == .resting {
            let core = NSBezierPath(ovalIn: NSRect(x: c.x - 2, y: c.y - 2, width: 4, height: 4))
            core.lineWidth = 1.1
            core.stroke()
        } else {
            NSBezierPath(ovalIn: NSRect(x: c.x - 2.4, y: c.y - 2.4, width: 4.8, height: 4.8)).fill()
        }
    }
}
