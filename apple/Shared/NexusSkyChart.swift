// The Nexus as the app draws it: an engraved star chart — paper, graticule, ink specks, the rim's degree and hour scales,
// the ecliptic, a double rule — with each topic's dotted ring, the links as hairlines, and the notes as dots (rounded
// squares for a notebook). The app's NexusView draws this live and adds its picks, paths and tour on top; the widget draws
// the same chart from the snapshot the app shares, so the two cannot drift apart.
import StyliKit
import SwiftUI
import UIKit

struct NexusSkyChart: View {
    let snapshot: NexusSnapshot
    /// How many hubs get their names. The app names them once the map is zoomed in; a widget has no zoom, so it names the
    /// best connected instead — or none of them.
    var labels: Int = 4
    /// Whether the plate carries its engraved rim: the degree scale, the hour band and the double rule. The app keeps it;
    /// a widget is too small for the numerals to be anything but a band between the map and its edge, so the widget asks
    /// for a hairline instead.
    var rim: Bool = true
    /// Whether the plate has its rounded frame. The widget asks for none: the map runs to the widget's own edges.
    var framed: Bool = true

    /// The scheme the chart is drawn in, from the view's own environment: a widget's Canvas is not a UIKit view whose
    /// trait collection could be asked instead.
    @Environment(\.colorScheme) private var scheme

    /// The speck field is the app's own (NexusSky.speckField, as NexusView uses it), worked out once.
    private static let specks = NexusSky.speckField(7, 260, 1500.0)

    var body: some View {
        Canvas { context, size in draw(context, size) }
    }

    private var dark: Bool { scheme == .dark }

    /// The chart's paper: the page darkened a quarter in the dark theme, warmed towards sand in the light one (nexus.js
    /// paperOf, as NexusView mixes it).
    private var paper: Color {
        var r: CGFloat = 0, g: CGFloat = 0, b: CGFloat = 0, a: CGFloat = 0
        let page = StyThemes.palette(dark: dark).bg
        _ = page.getRed(&r, green: &g, blue: &b, alpha: &a)
        let br = Double(r) * 255, bg = Double(g) * 255, bb = Double(b) * 255
        func mix(_ rr: Double, _ gg: Double, _ b2: Double, _ t: Double) -> Color {
            Color(.sRGB, red: (br + (rr - br) * t).rounded() / 255,
                  green: (bg + (gg - bg) * t).rounded() / 255,
                  blue: (bb + (b2 - bb) * t).rounded() / 255)
        }
        return dark ? mix(0, 0, 0, 0.25) : mix(214, 196, 160, 0.35)
    }

    /// A topic's colour: the Nexus palette's five stops, shaded by the topic's tone (NexusPalette.shade).
    private func topicColour(_ topic: Int) -> Color {
        let palette = NexusPalette.ALL[0] // the app's default palette (AppSettings.nexusPalette starts at 0)
        let stops = dark ? palette.dark : palette.light
        let tone = topic < snapshot.topicTones.count ? snapshot.topicTones[topic] : 0.5
        return Color(argb: NexusPalette.shade(stops, tone))
    }

    private func draw(_ context: GraphicsContext, _ size: CGSize) {
        let w = size.width, h = size.height
        guard w > 0, h > 0, !snapshot.nodes.isEmpty else { return }
        let dark = self.dark
        let ink = Color(StyThemes.palette(dark: dark).ink)
        let nodes = snapshot.nodes

        // The camera: the whole cloud fitted into the frame with the app's own rule (NexusMap.fit), a little air round it.
        // The app clamps that scale to its map units (0.15...6); a shared snapshot is normalized to 0...1, where the same
        // clamp would flatten every note into the middle of the plate.
        let pad = Swift.max(10.0, Swift.min(w, h) * 0.04)
        let xs = nodes.map(\.x), ys = nodes.map(\.y)
        let x0 = xs.min() ?? 0, x1 = xs.max() ?? 1, y0 = ys.min() ?? 0, y1 = ys.max() ?? 1
        let s = Swift.max(0.85 * Swift.min(Swift.max(Double(w) - 2 * Double(pad), 1) / Swift.max(x1 - x0, 0.05),
                                           Swift.max(Double(h) - 2 * Double(pad), 1) / Swift.max(y1 - y0, 0.05)), 1)
        let ox = Double(w) / 2 - (x0 + x1) / 2 * s
        let oy = Double(h) / 2 - (y0 + y1) / 2 * s
        func at(_ i: Int) -> CGPoint { CGPoint(x: ox + nodes[i].x * s, y: oy + nodes[i].y * s) }

        // Each topic of two or more notes gets its dotted ring: at its notes' centre, reaching a little past its furthest.
        var members: [Int: [Int]] = [:]
        for (i, node) in nodes.enumerated() where node.topicIndex >= 0 { members[node.topicIndex, default: []].append(i) }
        let rings: [NexusSkyDraw.Ring] = members.compactMap { topic, list in
            guard list.count >= 2 else { return nil }
            let cx = list.map { nodes[$0].x }.reduce(0, +) / Double(list.count)
            let cy = list.map { nodes[$0].y }.reduce(0, +) / Double(list.count)
            let reach = list.map { hypot(nodes[$0].x - cx, nodes[$0].y - cy) }.max() ?? 0
            let air = 0.04 // the app's 28 map units of air from a note to its ring
            return NexusSkyDraw.Ring(x: CGFloat(ox + cx * s), y: CGFloat(oy + cy * s),
                                     r: CGFloat((reach + air) * s), color: topicColour(topic))
        }

        // The plate is engraved in map units (rings at 240...1200, the rim just past them), and a normalized snapshot has
        // no map units to scale it by: give it the reach it has on the app's screen at rest (its first ring a quarter of
        // the way out), so the graticule rounds the map as it does there instead of opening out past the frame.
        let plateScale = CGFloat(0.26 * Double(Swift.min(w, h)) / 240)
        NexusSkyDraw.drawChart(context, w: w, h: h, paper: paper, line: ink, dark: dark,
                               cx: w / 2, cy: h / 2, scale: plateScale,
                               specks: Self.specks, rings: rings, rimmed: rim, framed: framed)

        var c = context
        c.clip(to: framed ? NexusSkyDraw.plate(6, 6, w - 12, h - 12) : Path(CGRect(x: 0, y: 0, width: w, height: h))) // inside the frame, or every edge
        let hair: CGFloat = 1

        // Links: the app's alpha for a link's strength (nexus.js), grouped by strength so a web of them is a few strokes.
        var byAlpha: [Int: Path] = [:]
        for (e, edge) in snapshot.edges.enumerated() where edge.count >= 2 {
            guard nodes.indices.contains(edge[0]), nodes.indices.contains(edge[1]) else { continue }
            let strength = (e < snapshot.edgeStrengths.count ? snapshot.edgeStrengths[e] : 0.5).coerceIn(0, 1)
            let alpha = 0.12 + 0.68 * strength // no density fade: the shared map is at most 48 notes
            let k = Int((alpha * 20).rounded())
            var path = byAlpha[k] ?? Path()
            path.move(to: at(edge[0]))
            path.addLine(to: at(edge[1]))
            byAlpha[k] = path
        }
        for (k, path) in byAlpha { c.stroke(path, with: .color(ink.opacity(Double(k) / 20)), lineWidth: hair) }

        // The notes: a dot sized by how connected it is (NexusMap.dot), a rounded square for a notebook, in its topic's
        // colour; a note with no topic is drawn in ink. The app draws its dots in the map's own units, so a hub is about
        // a twentieth of the plate across; at a widget's size that is a blob, so the dots scale with the plate instead
        // and a hub stays what it is on the app's screen: a mark, not a moon.
        var dots: [Int: Path] = [:]
        let dotScale: CGFloat = plateScale * 1.9
        for (i, node) in nodes.enumerated() {
            let r = CGFloat(NexusMap.dot(node.degree)) * dotScale
            guard r > 0 else { continue }
            let p = at(i)
            if node.notebook {
                let side = r * 1.2
                dots[node.topicIndex, default: Path()].addPath(
                    Path(roundedRect: CGRect(x: p.x - side, y: p.y - side, width: 2 * side, height: 2 * side),
                         cornerRadius: side * 0.4))
            } else {
                dots[node.topicIndex, default: Path()].addEllipse(
                    in: CGRect(x: p.x - r, y: p.y - r, width: 2 * r, height: 2 * r))
            }
        }
        for (topic, path) in dots { c.fill(path, with: .color(topic >= 0 ? topicColour(topic) : ink)) }

        // The best connected notes, named as the app names them: its own type, just past the dot.
        let hubs = nodes.indices.sorted {
            nodes[$0].degree != nodes[$1].degree ? nodes[$0].degree > nodes[$1].degree : $0 < $1
        }
        for i in hubs.prefix(Swift.max(0, labels)) {
            let p = at(i)
            guard p.x > 12, p.y > 12, p.x < w - 12, p.y < h - 12 else { continue }
            let title = nodes[i].title.count > 22 ? String(nodes[i].title.prefix(21)) + "…" : nodes[i].title
            let size: CGFloat = Swift.min(w, h) < 200 ? 11 : 12 // the app's name size, a point smaller where the map is
            let text = c.resolve(Text(title).font(.custom("Inter", size: size)).foregroundColor(ink))
            let r = CGFloat(NexusMap.dot(nodes[i].degree)) * dotScale
            c.draw(text, at: CGPoint(x: p.x + r + 4, y: p.y), anchor: .leading)
        }
    }
}
