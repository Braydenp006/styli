// Untested: written on Linux from NexusSky.kt; not compiled until it is built on a Mac.
import SwiftUI
import StyliKit

// Engraved star chart: paper, graticule, ink specks, dotted topic rings, double-rule frame. The speck field is StyliKit's
// (NexusSky.speckField); this draws the chart with SwiftUI's Canvas, in points (the Kotlin's dp).

enum NexusSkyDraw {
    static let CHART_RINGS: [CGFloat] = [240, 480, 720, 960, 1200]
    static let DOTTED_RING = 2

    // The rim of the plate, outside the outer circle, in map units (it zooms with the map): a degree scale, a band of
    // alternating blocks every 5 degrees, the 24 hours in Roman numerals, and a double rule round it all.
    enum RIM {
        static let ticks: CGFloat = 18
        static let blocks: CGFloat = 26
        static let hours: CGFloat = 62
        static let rule: CGFloat = 66
    }

    private static let ROMAN = [
        "I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X", "XI", "XII", "XIII", "XIV", "XV", "XVI",
        "XVII", "XVIII", "XIX", "XX", "XXI", "XXII", "XXIII", "XXIV",
    ]

    struct Ring { let x: CGFloat; let y: CGFloat; let r: CGFloat; let color: Color? }

    /// The plate's corners: rounded like the iPhone's own frame, so the chart's square edges do not look alien on it.
    /// Also the shape the map's content is clipped to (NexusView's draw), so nothing draws over the rounded border.
    static let CORNER: CGFloat = 48
    static func plate(_ x: CGFloat, _ y: CGFloat, _ w: CGFloat, _ h: CGFloat) -> Path {
        Path(roundedRect: CGRect(x: x, y: y, width: w, height: h), cornerRadius: min(CORNER, min(w, h) / 3))
    }

    private static func circle(_ cx: CGFloat, _ cy: CGFloat, _ r: CGFloat) -> Path {
        Path(ellipseIn: CGRect(x: cx - r, y: cy - r, width: 2 * r, height: 2 * r))
    }

    static func drawChart(_ c: GraphicsContext, w: CGFloat, h: CGFloat, paper: Color, line: Color, dark: Bool,
                          cx: CGFloat, cy: CGFloat, scale: CGFloat, specks: [NexusSky.Speck], rings: [Ring],
                          rimmed: Bool = true, framed: Bool = true) {
        guard w > 0, h > 0 else { return }
        let whole = Path(CGRect(x: 0, y: 0, width: w, height: h))
        c.fill(framed ? plate(0, 0, w, h) : whole, with: .color(paper))

        // The chart stays inside its frame, as on a printed plate; unframed (the widget) it runs to every edge.
        var g = c
        g.clip(to: framed ? plate(6, 6, w - 12, h - 12) : whole)
        let grid = line.opacity(dark ? 0.14 : 0.2)
        for (i, r) in CHART_RINGS.enumerated() {
            let style = i == DOTTED_RING ? StrokeStyle(lineWidth: 1, lineCap: .round, dash: [1, 5]) : StrokeStyle(lineWidth: 1)
            g.stroke(circle(cx, cy, r * scale), with: .color(grid), style: style)
        }

        let outer = CHART_RINGS[CHART_RINGS.count - 1] * scale
        var spokes = Path()
        for i in 0..<12 {
            let a = Double(i) * .pi / 6
            spokes.move(to: CGPoint(x: cx, y: cy))
            spokes.addLine(to: CGPoint(x: cx + CGFloat(cos(a)) * outer, y: cy + CGFloat(sin(a)) * outer))
        }
        g.stroke(spokes, with: .color(grid), lineWidth: 1)
        if rimmed { rim(g, cx, cy, outer, scale, line, dark) }
        ecliptic(g, cx, cy, outer, line, dark)

        // Specks share one path per (rounded) brightness: a handful of fills, not one per speck.
        var levels: [Int: Path] = [:]
        for s in specks {
            let x = cx + CGFloat(s.x) * scale, y = cy + CGFloat(s.y) * scale
            if x < -4 || x > w + 4 || y < -4 || y > h + 4 { continue }
            let a = Int((s.a * (dark ? 0.8 : 1.0) * 10).rounded())
            let r = CGFloat(s.r)
            levels[a, default: Path()].addEllipse(in: CGRect(x: x - r, y: y - r, width: 2 * r, height: 2 * r))
        }
        for (a, p) in levels { g.fill(p, with: .color(line.opacity(Double(a) / 10))) }

        for ring in rings where ring.r > 0 {
            g.stroke(circle(ring.x, ring.y, ring.r), with: .color((ring.color ?? line).opacity(dark ? 0.45 : 0.55)), style: StrokeStyle(lineWidth: 1, dash: [2, 4]))
        }

        // The plate's frame: the engraved double rule, or — where the plate is too small for the rim's scales to be read
        // — one hairline, so the map keeps its edge without a band of print round it.
        if !framed {
            // No frame at all: the map is the whole surface.
        } else if rimmed {
            c.stroke(plate(3, 3, w - 6, h - 6), with: .color(line.opacity(0.5)), lineWidth: 1.5)
            c.stroke(plate(6, 6, w - 12, h - 12), with: .color(line.opacity(0.5)), lineWidth: 0.75)
        } else {
            c.stroke(plate(3, 3, w - 6, h - 6), with: .color(line.opacity(dark ? 0.4 : 0.5)), lineWidth: 1)
        }
    }

    // Fine meridians every 15 degrees between the first circle and the rim, the degree scale and the rim's circles.
    private static func rim(_ c: GraphicsContext, _ cx: CGFloat, _ cy: CGFloat, _ outer: CGFloat, _ scale: CGFloat, _ line: Color, _ dark: Bool) {
        let o = Double(outer), s = Double(scale)
        func k(_ u: CGFloat) -> Double { o + Double(u) * s }
        func at(_ r: Double, _ a: Double) -> CGPoint { CGPoint(x: Double(cx) + cos(a) * r, y: Double(cy) + sin(a) * r) }

        let inner = Double(CHART_RINGS[0] * scale)
        var path = Path()
        for i in 0..<24 where i % 2 != 0 { // the 12 spokes already cover every other one
            let a = Double(i) * .pi / 12
            path.move(to: at(inner, a)); path.addLine(to: at(o, a))
        }
        c.stroke(path, with: .color(line.opacity(dark ? 0.08 : 0.11)), lineWidth: 1)

        path = Path()
        for r in [RIM.ticks, RIM.blocks, RIM.hours, RIM.rule] { path.addPath(circle(cx, cy, CGFloat(k(r)))) }
        if scale * 6 > 1.5 { // a degree scale too fine to see is left out
            for d in 0..<360 {
                let a = Double(d) * .pi / 180
                let len: CGFloat = d % 10 == 0 ? RIM.ticks : d % 5 == 0 ? 10 : 5
                path.move(to: at(o, a)); path.addLine(to: at(k(len), a))
            }
        }
        for i in 0..<24 { // the hour band's divisions, halfway between numerals
            let a = (Double(i) + 0.5) * .pi / 12
            path.move(to: at(k(RIM.blocks), a)); path.addLine(to: at(k(RIM.hours), a))
        }
        c.stroke(path, with: .color(line.opacity(dark ? 0.3 : 0.42)), lineWidth: 1)

        path = Path()
        let ticks = k(RIM.ticks), blocks = k(RIM.blocks)
        let centre = CGPoint(x: cx, y: cy)
        for i in stride(from: 0, to: 72, by: 2) {
            let a0 = Double(i) * .pi / 36, a1 = Double(i + 1) * .pi / 36
            // On a y-down canvas, clockwise: false runs the way the angle grows, as Android's positive sweep does.
            path.move(to: at(ticks, a0))
            path.addArc(center: centre, radius: blocks, startAngle: .radians(a0), endAngle: .radians(a1), clockwise: false)
            path.addArc(center: centre, radius: ticks, startAngle: .radians(a1), endAngle: .radians(a0), clockwise: true)
            path.closeSubpath()
        }
        c.fill(path, with: .color(line.opacity(dark ? 0.22 : 0.3)))

        let size = 24 * scale
        if size < 5 { return } // numerals too small to read are left out
        let ink = line.opacity(dark ? 0.5 : 0.62)
        let mid = k((RIM.blocks + RIM.hours) / 2)
        for i in 0..<24 {
            let a = Double(i) * .pi / 12 - .pi / 2 // I at the top, running clockwise
            var t = c
            t.translateBy(x: at(mid, a).x, y: at(mid, a).y)
            t.rotate(by: .radians(a + .pi / 2))
            t.draw(Text(ROMAN[i]).font(.custom("Marcellus", size: size)).foregroundColor(ink), at: .zero, anchor: .center)
        }
    }

    // The ecliptic: an off-centre circle in a double rule with a tick every 10 degrees, as on an old hemisphere plate.
    private static func ecliptic(_ c: GraphicsContext, _ cx: CGFloat, _ cy: CGFloat, _ outer: CGFloat, _ line: Color, _ dark: Bool) {
        let ex = cx + outer * 0.2, ey = cy - outer * 0.08
        let r = outer * 0.8
        let gap = max(1.5, outer * 0.004)
        var path = circle(ex, ey, r)
        path.addPath(circle(ex, ey, r + gap))
        for d in stride(from: 0, to: 360, by: 10) {
            let a = Double(d) * .pi / 180
            path.move(to: CGPoint(x: ex + CGFloat(cos(a)) * r, y: ey + CGFloat(sin(a)) * r))
            path.addLine(to: CGPoint(x: ex + CGFloat(cos(a)) * (r + gap), y: ey + CGFloat(sin(a)) * (r + gap)))
        }
        c.stroke(path, with: .color(line.opacity(dark ? 0.16 : 0.22)), lineWidth: 1)
    }
}
