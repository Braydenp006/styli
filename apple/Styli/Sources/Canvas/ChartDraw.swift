// Untested: written on Linux from ChartDraw.kt; not compiled or run until it is built on a Mac.
import UIKit
import StyliKit

/// Draws a chart in its own frame: the context is already at the chart's top left, turned, in page units. What goes where
/// comes from [ChartMaths]; this only paints it. A "3D" chart is the same drawing with depth added by an oblique
/// extrusion (bars, areas and lines) or a tilted disc with a rim (pies and donuts): still a flat picture.
enum ChartDraw {
    enum Align { case left, center, right }

    typealias P = (Double, Double)

    // The context being drawn into; set for the length of [draw] (Android keeps the Canvas and its Paints the same way).
    private static var ctx: CGContext!

    private static func shade(_ color: UInt32, _ k: Double) -> UInt32 {
        func ch(_ s: UInt32) -> UInt32 { UInt32(min(max(Int(Double((color >> s) & 0xFF) * k), 0), 255)) }
        return (color & 0xFF00_0000) | (ch(16) << 16) | (ch(8) << 8) | ch(0)
    }

    private static func font(_ size: Float, _ bold: Bool) -> UIFont { bold ? UIFont.boldSystemFont(ofSize: CGFloat(size)) : UIFont.systemFont(ofSize: CGFloat(size)) }

    private static func textWidth(_ s: String, _ size: Float, _ bold: Bool = false) -> Double {
        Double((s as NSString).size(withAttributes: [.font: font(size, bold)]).width)
    }

    /// Text with its baseline at [y] (as Android's drawText), lined up on [x] by [align].
    private static func label(_ s: String, _ x: Double, _ y: Double, _ size: Float, _ align: Align, _ color: UInt32, bold: Bool = false, halo: Bool = false) {
        let f = font(size, bold)
        let w = textWidth(s, size, bold)
        let ox: Double = align == .center ? w / 2 : (align == .right ? w : 0)
        let at = CGPoint(x: x - ox, y: y - Double(f.ascender))
        if halo { // a white outline so the text reads over ribbons or fills
            (s as NSString).draw(at: at, withAttributes: [.font: f, .strokeColor: uiColor(0xE6FF_FFFF), .strokeWidth: 28])
        }
        (s as NSString).draw(at: at, withAttributes: [.font: f, .foregroundColor: uiColor(color)])
    }

    /// Like [label], with a white outline so the text reads over ribbons or fills.
    private static func haloLabel(_ s: String, _ x: Double, _ y: Double, _ size: Float, _ align: Align, _ color: UInt32, bold: Bool = false) {
        label(s, x, y, size, align, color, bold: bold, halo: true)
    }

    /// [s] cut short with an ellipsis so that it is no wider than [max] at text size [size].
    private static func fitted(_ s: String, _ maxW: Double, _ size: Float, bold: Bool = false) -> String {
        if textWidth(s, size, bold) <= maxW { return s }
        var n = s.count
        while n > 1 && textWidth(String(s.prefix(n)) + "\u{2026}", size, bold) > maxW { n -= 1 }
        return String(s.prefix(n)).trimmingCharacters(in: .whitespaces) + "\u{2026}"
    }

    // ---- Painting primitives (Paint fill / line / solid on Android) ----

    private static func fillRect(_ l: Double, _ t: Double, _ r: Double, _ b: Double, _ color: UInt32) {
        ctx.setFillColor(cgColor(color)); ctx.fill(CGRect(x: l, y: t, width: r - l, height: b - t))
    }

    private static func strokeRect(_ l: Double, _ t: Double, _ r: Double, _ b: Double, _ color: UInt32, _ w: Double) {
        ctx.setStrokeColor(cgColor(color)); ctx.setLineWidth(CGFloat(w)); ctx.stroke(CGRect(x: l, y: t, width: r - l, height: b - t))
    }

    /// A line with round caps; [dash] is (on, off) or nil.
    private static func line(_ x0: Double, _ y0: Double, _ x1: Double, _ y1: Double, _ color: UInt32, _ w: Double, dash: (Double, Double)? = nil, cap: CGLineCap = .round) {
        ctx.saveGState()
        ctx.setStrokeColor(cgColor(color)); ctx.setLineWidth(CGFloat(w)); ctx.setLineCap(cap)
        if let d = dash { ctx.setLineDash(phase: 0, lengths: [CGFloat(d.0), CGFloat(d.1)]) }
        ctx.move(to: CGPoint(x: x0, y: y0)); ctx.addLine(to: CGPoint(x: x1, y: y1)); ctx.strokePath()
        ctx.restoreGState()
    }

    private static func fillPath(_ path: CGPath, _ color: UInt32) { ctx.setFillColor(cgColor(color)); ctx.addPath(path); ctx.fillPath() }

    private static func strokePath(_ path: CGPath, _ color: UInt32, _ w: Double, cap: CGLineCap = .round) {
        ctx.saveGState()
        ctx.setStrokeColor(cgColor(color)); ctx.setLineWidth(CGFloat(w)); ctx.setLineCap(cap); ctx.setLineJoin(.round)
        ctx.addPath(path); ctx.strokePath()
        ctx.restoreGState()
    }

    private static func circle(_ x: Double, _ y: Double, _ r: Double, _ color: UInt32) {
        ctx.setFillColor(cgColor(color)); ctx.fillEllipse(in: CGRect(x: x - r, y: y - r, width: 2 * r, height: 2 * r))
    }

    private static func ring(_ x: Double, _ y: Double, _ r: Double, _ color: UInt32, _ w: Double) {
        ctx.setStrokeColor(cgColor(color)); ctx.setLineWidth(CGFloat(w)); ctx.strokeEllipse(in: CGRect(x: x - r, y: y - r, width: 2 * r, height: 2 * r))
    }

    private static func poly(_ pts: [P]) -> CGMutablePath {
        let p = CGMutablePath()
        for (k, q) in pts.enumerated() { if k == 0 { p.move(to: CGPoint(x: q.0, y: q.1)) } else { p.addLine(to: CGPoint(x: q.0, y: q.1)) } }
        p.closeSubpath()
        return p
    }

    /// [px] is how long about one screen pixel is in page units (for hairlines).
    static func draw(_ context: CGContext, _ c: Chart, _ px: Float, _ dark: Bool = false) {
        ctx = context
        ctx.saveGState()
        defer { ctx.restoreGState(); ctx = nil }
        let px = Double(px)
        let f = c.textSize
        let ink = TextRender.ink(c.textColor, dark)
        let lay = ChartMaths.layout(c)
        fillRect(0, 0, Double(c.width), Double(c.height), 0xFFFF_FFFF)
        if c.kind != .sparkline { strokeRect(0, 0, Double(c.width), Double(c.height), 0xFFBD_BDBD, px) }
        if let t = lay.title { label(fitted(c.title, t.r - t.l, f * 1.2, bold: true), (t.l + t.r) / 2, t.b - Double(f) * 0.4, f * 1.2, .center, ink, bold: true) }
        let p = lay.plot
        switch c.kind {
        case .pie, .donut: pie(c, p, ink)
        case .radar: radar(c, p, ink, px)
        case .polar: polar(c, p, ink, px)
        case .funnel: funnel(c, p)
        case .gauge: gauge(c, p, ink)
        case .sparkline: sparkline(c, p, px)
        case .scatter, .bubble: scatter(c, p, ink, px)
        case .histogram: histogram(c, p, ink, px)
        case .boxplot: boxplot(c, p, ink, px)
        case .heatmap: heatmap(c, p, ink)
        case .treemap: treemap(c, p)
        case .gantt: gantt(c, p, ink, px)
        case .sankey: sankey(c, p, ink)
        case .sunburst: sunburst(c, p, ink)
        case .timeline: timeline(c, p, ink, px)
        case .calendar: calendar(c, p, ink)
        case .function: function(c, p, ink, px)
        case .map: geoMap(c, p, ink, px)
        default: axesChart(c, lay, ink, px)
        }
        if let l = lay.legend { legend(c, l, ink, lay.legendSide, px) }
        if let x = lay.xLabel { label(fitted(c.xLabel, x.r - x.l, f), (x.l + x.r) / 2, x.b - Double(f) * 0.3, f, .center, ink) }
        if let y = lay.yLabel {
            let cx = (y.l + y.r) / 2, cy = (y.t + y.b) / 2
            ctx.saveGState()
            ctx.translateBy(x: cx, y: cy); ctx.rotate(by: -.pi / 2); ctx.translateBy(x: -cx, y: -cy)
            label(fitted(c.yLabel, y.b - y.t, f), cx, cy + Double(f) * 0.35, f, .center, ink)
            ctx.restoreGState()
        }
    }

    // ---- the charts with a value axis: bar, line, area, waterfall, combo, candlestick ----

    private static let GRID: UInt32 = 0xFFE0_E0E0

    private static func axesChart(_ c0: Chart, _ lay: ChartMaths.Layout, _ ink: UInt32, _ px: Double) {
        let c = ChartMaths.effective(c0)
        let f = Double(c.textSize), fs = c.textSize
        let p = lay.plot
        let scale = ChartMaths.scaleFor(c0)
        let has2 = c.kind == .combo && c.series.contains { $0.secondary }
        let scale2 = has2 ? ChartMaths.scaleFor(c0, secondary: true) : scale
        let side = c.horizontal && c.kind == .bar
        let d = c.threeD ? f * 0.9 : 0.0
        let n = c.categories.count
        // grid, numbers and names
        let comboLeft = c.kind == .combo && has2 ? c.series.first { !$0.secondary }?.color : nil
        let comboRight = has2 ? c.series.first { $0.secondary }?.color : nil
        for t in scale.ticks {
            let shown = ChartMaths.format(c0.pyramid ? abs(t) : t)
            if side {
                let x = ChartMaths.xOf(p, scale, t)
                if !c.hideGrid { line(x, p.t, x, p.b, GRID, px) }
                label(shown, x, p.b + f * 1.2, fs * 0.8, .center, ink)
            } else {
                let y = ChartMaths.yOf(p, scale, t)
                if !c.hideGrid { line(p.l, y, p.r, y, GRID, px) }
                label(shown, p.l - f * 0.4, y + f * 0.3, fs * 0.8, .right, comboLeft ?? ink)
            }
        }
        if has2 { for t in scale2.ticks { label(ChartMaths.format(t), p.r + f * 0.4, ChartMaths.yOf(p, scale2, t) + f * 0.3, fs * 0.8, .left, comboRight ?? ink) } }
        if side {
            let slot = (p.b - p.t) / Double(max(1, n))
            let room = ChartMaths.sideRoom(c0) - f * 0.5
            for (i, name) in c.categories.enumerated() { label(fitted(name, room, fs * 0.8), p.l - f * 0.4, p.t + slot * (Double(i) + 0.5) + f * 0.3, fs * 0.8, .right, ink) }
        } else {
            let slot = (p.r - p.l) / Double(max(1, n))
            for (i, name) in c.categories.enumerated() {
                let x = p.l + slot * (Double(i) + 0.5)
                if lay.slant > 0 {
                    // Too long to sit flat: written on a slant, ending under its slot.
                    ctx.saveGState()
                    ctx.translateBy(x: x, y: p.b + f * 0.9)
                    ctx.rotate(by: -.pi / 4)
                    label(fitted(name, (lay.slant - f * 0.9) / 0.71, fs * 0.8), f * 0.3, f * 0.3, fs * 0.8, .right, ink)
                    ctx.restoreGState()
                } else { label(fitted(name, slot * 0.95, fs * 0.8), x, p.b + f * 1.2, fs * 0.8, .center, ink) }
            }
        }
        switch c.kind {
        case .waterfall: waterfall(c, p, scale, d, ink)
        case .candlestick: candles(c, p, scale, px, ink)
        default:
            areas(c, p, scale, scale2, d)
            bars(c, p, scale, scale2, d, ink, side)
            lines(c, p, scale, scale2, d, ink)
            errorBars(c0, p, scale, scale2, ink, px)
        }
        if side {
            let zero = min(max(ChartMaths.xOf(p, scale, 0.0), p.l), p.r)
            line(zero, p.t, zero, p.b, ink, px * 1.5)
            line(p.l, p.b, p.r, p.b, ink, px * 1.5)
        } else {
            let zero = min(max(ChartMaths.yOf(p, scale, 0.0), p.t), p.b)
            line(p.l, zero, p.r, zero, ink, px * 1.5)
            line(p.l, p.t, p.l, p.b, ink, px * 1.5)
            if has2 { line(p.r, p.t, p.r, p.b, ink, px * 1.5) }
        }
        if c.kind != .candlestick && c.kind != .waterfall && !side { trendlines(c, p, scale, scale2, px) }
    }

    private static func box3d(_ b: Box, _ color: UInt32, _ d: Double) {
        fillRect(b.l, b.t, b.r, b.b, color)
        if d > 0 {
            let o = d * 0.6, u = d * 0.6
            fillPath(poly([(b.r, b.t), (b.r + o, b.t - u), (b.r + o, b.b - u), (b.r, b.b)]), shade(color, 0.7)) // the side
            fillPath(poly([(b.l, b.t), (b.l + o, b.t - u), (b.r + o, b.t - u), (b.r, b.t)]), shade(color, 1.2)) // the top
        }
    }

    private static func bars(_ c: Chart, _ p: Box, _ scale: ChartMaths.Scale, _ scale2: ChartMaths.Scale, _ d: Double, _ ink: UInt32, _ side: Bool) {
        let f = Double(c.textSize), fs = c.textSize
        let rows = ChartMaths.bars(c, p, scale, scale2: scale2)
        // far bars first, so a nearer one's side does not hide a farther one's front
        for (j, row) in rows.enumerated() {
            let colour = c.series[j].color
            for (i, bo) in row.enumerated() {
                guard let b = bo else { continue }
                box3d(b, colour, d)
                if c.showValues, let v = c.series[j].at(i) {
                    if side { label(ChartMaths.format(v), v >= 0 ? b.r + f * 0.2 : b.l - f * 0.2, (b.t + b.b) / 2 + f * 0.3, fs * 0.7, v >= 0 ? .left : .right, ink) }
                    else { label(ChartMaths.format(v), (b.l + b.r) / 2, v >= 0 ? b.t - f * 0.2 - d * 0.6 : b.b + f * 0.9, fs * 0.7, .center, ink) }
                }
            }
        }
    }

    /// The points of a line as it is drawn: the curve sampled for a smooth one, the corners added for a stepped one.
    private static func polyline(_ pts: [P], _ curve: Curve) -> [P] {
        switch curve {
        case .smooth:
            if pts.count < 2 { return pts }
            return [pts[0]] + ChartMaths.smooth(pts).flatMap { g in
                (1...10).map { k -> P in
                    let t = Double(k) / 10.0, u = 1 - t
                    return (u * u * u * g.x0 + 3 * u * u * t * g.c1x + 3 * u * t * t * g.c2x + t * t * t * g.x1,
                            u * u * u * g.y0 + 3 * u * u * t * g.c1y + 3 * u * t * t * g.c2y + t * t * t * g.y1)
                }
            }
        case .step: return ChartMaths.steps(pts)
        default: return pts
        }
    }

    /// One piece of a ribbon: the segment from a to b swept by (o, -o), drawn with a thin edge in its own colour so no seam shows between pieces.
    private static func ribbonQuad(_ a: P, _ b: P, _ o: Double, _ colour: UInt32, _ seam: Double) {
        let path = poly([a, b, (b.0 + o, b.1 - o), (a.0 + o, a.1 - o)])
        fillPath(path, colour)
        strokePath(path, colour, seam)
    }

    private static func addCurve(_ path: CGMutablePath, _ pts: [P], _ curve: Curve) {
        if pts.isEmpty { return }
        if curve == .smooth {
            path.move(to: CGPoint(x: pts[0].0, y: pts[0].1))
            for s in ChartMaths.smooth(pts) { path.addCurve(to: CGPoint(x: s.x1, y: s.y1), control1: CGPoint(x: s.c1x, y: s.c1y), control2: CGPoint(x: s.c2x, y: s.c2y)) }
        } else {
            let q = curve == .step ? ChartMaths.steps(pts) : pts
            path.move(to: CGPoint(x: q[0].0, y: q[0].1))
            for k in 1..<max(q.count, 1) { path.addLine(to: CGPoint(x: q[k].0, y: q[k].1)) }
        }
    }

    /// The runs of consecutive points that exist (a blank value breaks a line or area).
    private static func runs<T>(_ pts: [T?]) -> [[(Int, T)]] {
        var out: [[(Int, T)]] = [], cur: [(Int, T)] = []
        for (i, q) in pts.enumerated() { if let q = q { cur.append((i, q)) } else if !cur.isEmpty { out.append(cur); cur = [] } }
        if !cur.isEmpty { out.append(cur) }
        return out
    }

    private static func areas(_ c: Chart, _ p: Box, _ scale: ChartMaths.Scale, _ scale2: ChartMaths.Scale, _ d: Double) {
        let bands = ChartMaths.areas(c, p, scale, scale2: scale2)
        for (j, bo) in bands.enumerated() {
            guard let band = bo else { continue }
            let colour = c.series[j].color
            let o = d * 0.6
            for run in runs(band.top) {
                let top = run.map { $0.1 }
                let bottom = run.compactMap { band.bottom[$0.0] }
                if d > 0 { // a ribbon behind, so the area looks like a slab
                    let edge = polyline(top, c.curve)
                    for k in 0..<max(edge.count - 1, 0) { ribbonQuad(edge[k], edge[k + 1], o, shade(colour, 0.6), Double(c.textSize) * 0.04) }
                }
                let path = CGMutablePath()
                addCurve(path, top, c.curve)
                for q in bottom.reversed() { path.addLine(to: CGPoint(x: q.0, y: q.1)) }
                path.closeSubpath()
                fillPath(path, (colour & 0x00FF_FFFF) | 0xB300_0000) // a little see-through, so stacked areas can be told apart
            }
        }
    }

    private static func lines(_ c: Chart, _ p: Box, _ scale: ChartMaths.Scale, _ scale2: ChartMaths.Scale, _ d: Double, _ ink: UInt32) {
        let f = Double(c.textSize), fs = c.textSize
        let all = ChartMaths.linePoints(c, p, scale, scale2: scale2)
        for (j, pts) in all.enumerated() {
            if c.kindOf(c.series[j]) != .line { continue }
            let colour = c.series[j].color
            let o = d * 0.6
            for run in runs(pts) {
                let q = run.map { $0.1 }
                let edge = polyline(q, c.curve)
                if d > 0 && edge.count > 1 { // a ribbon: the line with depth behind it
                    for k in 0..<(edge.count - 1) { ribbonQuad(edge[k], edge[k + 1], o, shade(colour, 0.6), f * 0.04) }
                }
                let path = CGMutablePath()
                addCurve(path, q, c.curve)
                strokePath(path, colour, f * 0.2)
            }
            for (i, pto) in pts.enumerated() {
                guard let pt = pto else { continue }
                if !c.hideMarkers { circle(pt.0, pt.1, f * 0.3, colour) }
                if c.showValues, let v = c.series[j].at(i) { label(ChartMaths.format(v), pt.0, pt.1 - f * 0.5, fs * 0.7, .center, ink) }
            }
        }
    }

    private static func trendlines(_ c: Chart, _ p: Box, _ scale: ChartMaths.Scale, _ scale2: ChartMaths.Scale, _ px: Double) {
        let f = Double(c.textSize)
        for s in c.series where s.trendline {
            guard let e = ChartMaths.trendEnds(c, s, p, s.secondary ? scale2 : scale) else { continue }
            line(e.0.0, e.0.1, e.1.0, e.1.1, s.color, px * 2, dash: (f * 0.6, f * 0.4))
        }
    }

    private static func waterfall(_ c: Chart, _ p: Box, _ scale: ChartMaths.Scale, _ d: Double, _ ink: UInt32) {
        let f = Double(c.textSize), fs = c.textSize
        let bars = ChartMaths.waterfall(c, p, scale)
        var prev: ChartMaths.StepBar?
        for b in bars {
            let colour = b.kind == ChartMaths.StepBar.UP ? Chart.UP : (b.kind == ChartMaths.StepBar.DOWN ? Chart.DOWN : Chart.TOTAL)
            if let it = prev { // the thin link from the last level to this bar
                let y = ChartMaths.yOf(p, scale, it.level)
                line(it.box.r, y, b.box.l, y, 0xFF9E_9E9E, f * 0.05)
            }
            box3d(b.box, colour, d)
            if c.showValues { label(ChartMaths.format(b.level), (b.box.l + b.box.r) / 2, b.box.t - f * 0.2, fs * 0.7, .center, ink) }
            prev = b
        }
    }

    private static func candles(_ c: Chart, _ p: Box, _ scale: ChartMaths.Scale, _ px: Double, _ ink: UInt32) {
        for ko in ChartMaths.candles(c, p, scale) {
            guard let k = ko else { continue }
            let colour = k.up ? Chart.UP : Chart.DOWN
            line(k.x, k.high, k.x, k.low, colour, max(px * 1.5, Double(c.textSize) * 0.1))
            let top = min(k.open, k.close)
            box3d(Box(k.x - k.width / 2, top, k.x + k.width / 2, max(max(k.open, k.close), top + px)), colour, c.threeD ? Double(c.textSize) * 0.9 : 0.0)
        }
    }

    // ---- the value axes the second batch share: numbers up the side (and, where there are two, along the bottom) ----

    private static func yAxis(_ c: Chart, _ p: Box, _ scale: ChartMaths.Scale, _ ink: UInt32, _ px: Double) {
        let f = Double(c.textSize)
        for t in scale.ticks {
            let y = ChartMaths.yOf(p, scale, t)
            if !c.hideGrid { line(p.l, y, p.r, y, GRID, px) }
            label(ChartMaths.format(t), p.l - f * 0.4, y + f * 0.3, c.textSize * 0.8, .right, ink)
        }
    }

    private static func xAxis(_ c: Chart, _ p: Box, _ scale: ChartMaths.Scale, _ ink: UInt32, _ px: Double, date: Bool = false) {
        let f = Double(c.textSize)
        for t in scale.ticks {
            let x = ChartMaths.xOf(p, scale, t)
            if !c.hideGrid { line(x, p.t, x, p.b, GRID, px) }
            label(date ? ChartMaths.dateLabel(t) : ChartMaths.format(t), x, p.b + f * 1.2, c.textSize * 0.8, x > p.r - f * 1.5 ? .right : .center, ink)
        }
    }

    private static func frame(_ p: Box, _ ink: UInt32, _ px: Double) {
        line(p.l, p.b, p.r, p.b, ink, px * 1.5)
        line(p.l, p.t, p.l, p.b, ink, px * 1.5)
    }

    // ---- scatter and bubble ----

    private static func scatter(_ c: Chart, _ p: Box, _ ink: UInt32, _ px: Double) {
        let f = Double(c.textSize), fs = c.textSize
        let (sx, sy) = ChartMaths.scatterScales(c)
        yAxis(c, p, sy, ink, px); xAxis(c, p, sx, ink, px); frame(p, ink, px)
        let bubble = c.kind == .bubble
        let all = ChartMaths.dots(c, p, sx, sy)
        for (j, s) in c.series.enumerated() {
            if s.trendline, let e = ChartMaths.trendXYEnds(s, p, sx, sy) {
                line(e.0.0, e.0.1, e.1.0, e.1.1, s.color, px * 2, dash: (f * 0.6, f * 0.4))
                if c.showValues, let t = ChartMaths.trendXY(s) {
                    label("R\u{00B2} " + ChartMaths.format((t.2 * 100).rounded() / 100.0), e.1.0, e.1.1 - f * 0.5, fs * 0.8, .right, s.color)
                }
            }
            let bar = max(px * 1.5, f * 0.08)
            for d in all[j].compactMap({ $0 }) { // error bars sit behind the points
                guard let e = s.errAt(d.index), let v = s.at(d.index) else { continue }
                let yt = ChartMaths.yOf(p, sy, v + e), yb = ChartMaths.yOf(p, sy, v - e)
                line(d.x, yt, d.x, yb, ink, bar); cap(d.x, yt, f * 0.3, ink, bar); cap(d.x, yb, f * 0.3, ink, bar)
            }
            for d in all[j].compactMap({ $0 }) {
                let r = bubble ? max(d.r, f * 0.2) : f * 0.35
                if c.threeD { ball(d.x, d.y, r, s.color, bubble ? 0xE6 : 0xFF) }
                else {
                    circle(d.x, d.y, r, bubble ? (s.color & 0x00FF_FFFF) | 0xA600_0000 : s.color)
                    if bubble { ring(d.x, d.y, r, s.color, px) }
                }
                if c.showValues, d.index < c.categories.count, !c.categories[d.index].trimmingCharacters(in: .whitespaces).isEmpty {
                    label(c.categories[d.index], d.x + r + f * 0.2, d.y + f * 0.3, fs * 0.7, .left, ink)
                }
            }
        }
    }

    /// A ball standing on the plot: a flat shadow down and to the right, then a lit sphere with a bright spot. [alpha] below 255 lets the page show through a little.
    private static func ball(_ x: Double, _ y: Double, _ r: Double, _ colour: UInt32, _ alpha: UInt32 = 0xFF) {
        ctx.setFillColor(cgColor(0x3000_0000))
        ctx.fillEllipse(in: CGRect(x: x - r * 0.4, y: y + r * 0.75, width: r * 1.8, height: r * 0.5))
        let body = (colour & 0x00FF_FFFF) | (alpha << 24)
        let colours = [cgColor(shade(body, 1.35)), cgColor(body), cgColor(shade(body, 0.55))] as CFArray
        if let g = CGGradient(colorsSpace: CGColorSpaceCreateDeviceRGB(), colors: colours, locations: [0, 0.5, 1]) {
            ctx.saveGState()
            ctx.addEllipse(in: CGRect(x: x - r, y: y - r, width: 2 * r, height: 2 * r))
            ctx.clip()
            let c0 = CGPoint(x: x - r * 0.35, y: y - r * 0.4)
            ctx.drawRadialGradient(g, startCenter: c0, startRadius: 0, endCenter: c0, endRadius: CGFloat(r * 1.45), options: [.drawsAfterEndLocation])
            ctx.restoreGState()
        }
        circle(x - r * 0.38, y - r * 0.42, r * 0.2, 0x99FF_FFFF)
    }

    // ---- error bars ----

    private static func cap(_ x: Double, _ y: Double, _ half: Double, _ color: UInt32, _ w: Double) { line(x - half, y, x + half, y, color, w) }

    private static func errorBars(_ c: Chart, _ p: Box, _ scale: ChartMaths.Scale, _ scale2: ChartMaths.Scale, _ ink: UInt32, _ px: Double) {
        let f = Double(c.textSize)
        let w = max(px * 1.5, f * 0.08)
        for spans in ChartMaths.errorBars(c, p, scale, scale2: scale2) {
            for e in spans.compactMap({ $0 }) {
                line(e.x, e.top, e.x, e.bottom, ink, w)
                cap(e.x, e.top, f * 0.3, ink, w); cap(e.x, e.bottom, f * 0.3, ink, w)
            }
        }
    }

    // ---- histogram ----

    private static func histogram(_ c: Chart, _ p: Box, _ ink: UInt32, _ px: Double) {
        let f = Double(c.textSize), fs = c.textSize
        guard let h = ChartMaths.histogram(c), let e0 = h.edges.first, let e1 = h.edges.last else { return }
        let sy = ChartMaths.niceScale(0.0, Double(h.counts.max() ?? 1))
        yAxis(c, p, sy, ink, px)
        func x(_ e: Double) -> Double { p.l + (e - e0) / (e1 - e0) * (p.r - p.l) }
        let d = c.threeD ? f * 0.9 : 0.0
        let colour = c.series.first?.color ?? Chart.colourFor(0)
        for (k, n) in h.counts.enumerated() {
            box3d(Box(x(h.edges[k]) + px, ChartMaths.yOf(p, sy, Double(n)), x(h.edges[k + 1]) - px, ChartMaths.yOf(p, sy, 0.0)), colour, d)
            if c.showValues && n > 0 { label(String(n), (x(h.edges[k]) + x(h.edges[k + 1])) / 2, ChartMaths.yOf(p, sy, Double(n)) - f * 0.2 - d * 0.6, fs * 0.7, .center, ink) }
        }
        let every = max(1, Int(ceil(Double(h.edges.count) / 8.0)))
        for (k, e) in h.edges.enumerated() where k % every == 0 { label(ChartMaths.formatShort(e), x(e), p.b + f * 1.2, fs * 0.8, .center, ink) }
        frame(p, ink, px)
    }

    // ---- box plot ----

    private static func boxplot(_ c: Chart, _ p: Box, _ ink: UInt32, _ px: Double) {
        let f = Double(c.textSize), fs = c.textSize
        let sy = ChartMaths.boxScale(c)
        yAxis(c, p, sy, ink, px)
        let d = c.threeD ? f * 0.9 : 0.0
        for (j, bo) in ChartMaths.boxes(c, p, sy).enumerated() {
            let colour = c.series[j].color
            label(c.series[j].name, bo?.x ?? p.l + (p.r - p.l) / Double(2 * c.series.count) * Double(2 * j + 1), p.b + f * 1.2, fs * 0.8, .center, ink)
            guard let b = bo else { continue }
            line(b.x, b.low, b.x, b.q1, ink, f * 0.12); line(b.x, b.q3, b.x, b.high, ink, f * 0.12)
            line(b.x - b.w / 4, b.low, b.x + b.w / 4, b.low, ink, f * 0.12); line(b.x - b.w / 4, b.high, b.x + b.w / 4, b.high, ink, f * 0.12)
            box3d(Box(b.x - b.w / 2, b.q3, b.x + b.w / 2, b.q1), colour, d)
            line(b.x - b.w / 2, b.median, b.x + b.w / 2, b.median, 0xFFFF_FFFF, f * 0.22)
            if c.showMean { circle(b.x, b.mean, f * 0.28, ink); circle(b.x, b.mean, f * 0.14, 0xFFFF_FFFF) }
            if !c.hideOutliers { for o in b.outliers { ring(b.x, o, f * 0.3, colour, f * 0.1) } }
        }
        frame(p, ink, px)
    }

    // ---- heatmap ----

    private static func heatmap(_ c: Chart, _ p: Box, _ ink: UInt32) {
        let f = Double(c.textSize), fs = c.textSize
        let d = c.threeD ? f * 0.9 : 0.0
        for cell in ChartMaths.heatCells(c, p) {
            let b = cell.box
            guard let v = cell.value else { fillRect(b.l, b.t, b.r, b.b, 0xFFF0_F0F0); continue }
            box3d(b, ChartMaths.heatColour(c, cell.t), d * (0.25 + 0.75 * cell.t)) // a hotter cell stands higher
            if c.showValues { label(ChartMaths.format(v), (b.l + b.r) / 2, (b.t + b.b) / 2 + f * 0.3, fs * 0.8, .center, cell.t > 0.55 ? 0xFFFF_FFFF : 0xFF00_0000) }
        }
        let rows = c.categories.count, cols = c.series.count
        for r in 0..<rows { label(fitted(c.categories[r], ChartMaths.sideRoom(c) - f * 0.5, fs * 0.8), p.l - f * 0.4, p.t + (p.b - p.t) / Double(rows) * (Double(r) + 0.5) + f * 0.3, fs * 0.8, .right, ink) }
        for k in 0..<cols { label(fitted(c.series[k].name, (p.r - p.l) / Double(cols) * 0.95, fs * 0.8), p.l + (p.r - p.l) / Double(cols) * (Double(k) + 0.5), p.b + f * 1.2, fs * 0.8, .center, ink) }
    }
    // ---- treemap ----

    private static func treemap(_ c: Chart, _ p: Box) {
        let f = Double(c.textSize), fs = c.textSize
        let d = c.threeD ? f * 0.5 : 0.0
        let s0 = c.series.first
        for t in ChartMaths.treemap(c, p) {
            let colour = Chart.colourFor(t.group >= 0 ? t.group : t.index)
            let b = Box(t.box.l + f * 0.1, t.box.t + f * 0.1, t.box.r - f * 0.1 - d * 0.6, t.box.b - f * 0.1)
            if b.r <= b.l || b.b <= b.t { continue }
            box3d(b, t.group >= 0 ? shade(colour, 0.85 + 0.3 * Double(t.index % 4) / 4) : colour, d)
            let name = c.categories[t.index] + "  " + ChartMaths.format(s0?.at(t.index) ?? 0.0)
            if textWidth(name, fs * 0.85, true) <= (b.r - b.l) - f * 0.4 && b.b - b.t > f * 1.4 { label(name, b.l + f * 0.3, b.t + f * 1.1, fs * 0.85, .left, 0xFFFF_FFFF, bold: true) }
        }
    }

    /// A dashed upright line at the chart's marker value, with its value beside it (Gantt and timeline).
    private static func marker(_ c: Chart, _ p: Box, _ x: Double, _ v: Double) {
        let f = Double(c.textSize)
        line(x, p.t, x, p.b, Chart.DOWN, f * 0.12, dash: (f * 0.5, f * 0.3))
        label(c.dateAxis ? ChartMaths.dateLabel(v) : ChartMaths.format(v), x + f * 0.25, p.t + f * 0.9, c.textSize * 0.75, .left, Chart.DOWN)
    }

    // ---- Gantt ----

    private static func gantt(_ c: Chart, _ p: Box, _ ink: UInt32, _ px: Double) {
        let f = Double(c.textSize)
        let scale = ChartMaths.ganttScale(c)
        xAxis(c, p, scale, ink, px, date: c.dateAxis)
        let n = c.categories.count
        let slot = (p.b - p.t) / Double(max(1, n))
        for i in 0..<n { label(fitted(c.categories[i], ChartMaths.sideRoom(c) - f * 0.5, c.textSize * 0.8), p.l - f * 0.4, p.t + slot * (Double(i) + 0.5) + f * 0.3, c.textSize * 0.8, .right, ink) }
        let colour = c.series.first?.color ?? Chart.colourFor(0)
        let d = c.threeD ? f * 0.9 : 0.0
        for bo in ChartMaths.gantt(c, p, scale) {
            guard let b = bo else { continue }
            fillRect(b.box.l, b.box.t, b.box.r, b.box.b, (colour & 0x00FF_FFFF) | 0x5500_0000) // the whole span, faint
            let done = Box(b.box.l, b.box.t, b.box.l + (b.box.r - b.box.l) * b.done, b.box.b)
            if b.done > 0.0 { box3d(done, colour, d) }
            strokeRect(b.box.l, b.box.t, b.box.r, b.box.b, colour, px)
        }
        if c.marker != 0 { let v = Double(c.marker) / 1000.0; marker(c, p, ChartMaths.xOf(p, scale, v), v) }
        frame(p, ink, px)
    }

    // ---- Sankey ----

    private static func sankey(_ c: Chart, _ p: Box, _ ink: UInt32) {
        let f = Double(c.textSize), fs = c.textSize
        guard let lay = ChartMaths.sankey(c, p), let last = lay.nodes.map({ $0.level }).max() else { return }
        let d = c.threeD ? f * 0.5 : 0.0
        for l in lay.links { // the ribbons first, under the nodes
            let colour = Chart.colourFor(l.from)
            let mx = (l.x0 + l.x1) / 2
            func ribbon(_ dx: Double, _ dy: Double, _ argb: UInt32) {
                let path = CGMutablePath()
                path.move(to: CGPoint(x: l.x0 + dx, y: l.y0 + dy))
                path.addCurve(to: CGPoint(x: l.x1 + dx, y: l.y1 + dy), control1: CGPoint(x: mx + dx, y: l.y0 + dy), control2: CGPoint(x: mx + dx, y: l.y1 + dy))
                path.addLine(to: CGPoint(x: l.x1 + dx, y: l.y1 + l.thickness + dy))
                path.addCurve(to: CGPoint(x: l.x0 + dx, y: l.y0 + l.thickness + dy), control1: CGPoint(x: mx + dx, y: l.y1 + l.thickness + dy), control2: CGPoint(x: mx + dx, y: l.y0 + l.thickness + dy))
                path.closeSubpath()
                fillPath(path, argb)
            }
            if d > 0 { ribbon(d * 0.6, -(d * 0.6), (shade(colour, 0.6) & 0x00FF_FFFF) | 0x6600_0000) }
            ribbon(0, 0, (colour & 0x00FF_FFFF) | 0x8000_0000)
            if c.showValues && l.thickness > f * 0.9 { haloLabel(ChartMaths.format(l.value), (l.x0 + l.x1) / 2, (l.y0 + l.y1 + l.thickness) / 2 + f * 0.3, fs * 0.7, .center, ink) }
        }
        for (i, n) in lay.nodes.enumerated() {
            box3d(n.box, Chart.colourFor(i), d)
            if n.level == last && lay.nodes.contains(where: { $0.level != last }) {
                haloLabel(n.name, n.box.l - f * 0.3, (n.box.t + n.box.b) / 2 + f * 0.3, fs * 0.85, .right, ink, bold: true)
            } else {
                haloLabel(n.name, n.box.r + f * 0.3 + d * 0.6, (n.box.t + n.box.b) / 2 + f * 0.3, fs * 0.85, .left, ink, bold: true)
            }
        }
    }

    // ---- sunburst ----

    /// Squashes up and down about (cx, cy): the tilted disc of a 3D pie (canvas.scale(1, tilt, cx, cy) on Android).
    private static func tiltAbout(_ cx: Double, _ cy: Double, _ tilt: Double) {
        ctx.translateBy(x: cx, y: cy); ctx.scaleBy(x: 1, y: CGFloat(tilt)); ctx.translateBy(x: -cx, y: -cy)
    }

    private static func sunburst(_ c: Chart, _ p: Box, _ ink: UInt32) {
        let f = Double(c.textSize), fs = c.textSize
        let arcs = ChartMaths.sunburst(c)
        guard let deepest = arcs.map({ $0.depth }).max() else { return }
        let rings = Double(deepest + 1)
        let tilt = c.threeD ? 0.6 : 1.0
        let depth = c.threeD ? f * 1.2 : 0.0
        let r = min(p.r - p.l, (p.b - p.t - depth) / tilt) / 2 * 0.95
        let cx = (p.l + p.r) / 2, cy = (p.t + p.b - depth) / 2
        let r0 = r * 0.16
        let rw = (r - r0) / rings
        func colour(_ a: ChartMaths.Arc) -> UInt32 { shade(Chart.colourFor(a.top), 1 + 0.14 * Double(a.depth)) }
        func drawAll(_ shadeBy: Double, _ dy: Double) {
            ctx.saveGState(); ctx.translateBy(x: 0, y: dy)
            for a in arcs { fillPath(annulus(cx, cy, r0 + rw * Double(a.depth + 1) - rw * 0.04, r0 + rw * Double(a.depth), a.start, a.sweep), shade(colour(a), shadeBy)) }
            ctx.restoreGState()
        }
        ctx.saveGState()
        tiltAbout(cx, cy, tilt)
        if depth > 0 { for k in stride(from: 14, through: 1, by: -1) { drawAll(0.65, depth / tilt * Double(k) / 14) } }
        drawAll(1, 0)
        ctx.restoreGState()
        for a in arcs {
            let mid = a.start + a.sweep / 2
            let rr = r0 + rw * (Double(a.depth) + 0.5)
            guard let name = a.path.last else { continue }
            let fits = a.sweep * rr > textWidth(name, fs * 0.75) * 1.15 && rw > f * 0.9
            if !fits || (tilt < 1 && a.depth > 0) { continue }
            let x = cx + rr * cos(mid), y = cy + rr * sin(mid) * tilt
            ctx.saveGState()
            ctx.translateBy(x: x, y: y)
            if tilt >= 1 { ctx.rotate(by: CGFloat(sin(mid) > 0 ? mid - .pi / 2 : mid + .pi / 2)) }
            label(name, 0, f * 0.25, fs * 0.75, .center, 0xFFFF_FFFF, bold: true)
            ctx.restoreGState()
        }
    }

    // ---- timeline ----

    private static func timeline(_ c: Chart, _ p: Box, _ ink: UInt32, _ px: Double) {
        let f = Double(c.textSize), fs = c.textSize
        let scale = ChartMaths.timelineScale(c)
        let axisY = (p.t + p.b) / 2
        let events = ChartMaths.timeline(c, p, scale) { textWidth($0, fs * 0.85) + f * 0.6 }
        for t in ChartMaths.axisTicks(scale.lo, scale.hi, maxTicks: 8) {
            let x = p.l + scale.fraction(t) * (p.r - p.l)
            if !c.hideGrid { line(x, p.t, x, p.b, GRID, px) }
            line(x, axisY - f * 0.2, x, axisY + f * 0.2, ink, px * 1.5)
            label(c.dateAxis ? ChartMaths.dateLabel(t) : ChartMaths.format(t), x, p.b + f * 1.2, fs * 0.8, x > p.r - f * 1.5 ? .right : .center, ink)
        }
        line(p.l, axisY, p.r, axisY, ink, f * 0.14)
        for eo in events {
            guard let e = eo else { continue }
            let colour = Chart.colourFor(e.index)
            let reach = f * 1.4 + Double(e.lane) * f * 1.9
            let y = e.above ? axisY - reach : axisY + reach
            if let x2 = e.x2 { fillRect(e.x, axisY - f * 0.25, max(x2, e.x + 2), axisY + f * 0.25, (colour & 0x00FF_FFFF) | 0xAA00_0000) }
            line(e.x, axisY, e.x, y, colour, px)
            if c.threeD { ball(e.x, axisY, f * 0.4, colour) } else { circle(e.x, axisY, f * 0.35, colour); ring(e.x, axisY, f * 0.35, 0xFFFF_FFFF, px * 1.5) }
            label(c.categories[e.index], e.x, e.above ? y - f * 0.25 : y + f * 0.95, fs * 0.85, .center, ink)
            if c.showValues, let v = c.series.first?.at(e.index) {
                label(c.dateAxis ? ChartMaths.dateLabel(v) : ChartMaths.format(v), e.x, e.above ? y - f * 1.1 : y + f * 1.75, fs * 0.65, .center, 0xFF75_7575)
            }
        }
        if c.marker != 0 { let v = Double(c.marker) / 1000.0; marker(c, p, p.l + scale.fraction(v) * (p.r - p.l), v) }
    }

    // ---- calendar heatmap ----

    private static func calendar(_ c: Chart, _ p: Box, _ ink: UInt32) {
        let f = Double(c.textSize), fs = c.textSize
        guard let cal = ChartMaths.calendar(c, p) else { return }
        let left = p.l + f * 2.6, top = p.t + f * 1.6
        for (row, name) in [(0, "Mon"), (2, "Wed"), (4, "Fri")] { label(name, left - f * 0.3, top + cal.cell * (Double(row) + 0.5) + f * 0.25, fs * 0.65, .right, 0xFF75_7575) }
        for m in cal.months { label(m.name, left + cal.cell * Double(m.col), top - f * 0.35, fs * 0.75, .left, ink) }
        let d = c.threeD ? min(f * 0.9, cal.cell * 0.5) : 0.0
        for day in cal.days {
            let b = day.box
            guard let v = day.value else { fillRect(b.l, b.t, b.r, b.b, 0xFFF0_F0F0); continue }
            box3d(b, ChartMaths.heatColour(c, day.t), d * (0.25 + 0.75 * day.t))
            if c.showValues && cal.cell > f * 1.6 { label(ChartMaths.format(v), (b.l + b.r) / 2, (b.t + b.b) / 2 + f * 0.25, fs * 0.6, .center, day.t > 0.55 ? 0xFFFF_FFFF : 0xFF00_0000) }
        }
    }

    // ---- function graph ----

    private static func function(_ c: Chart, _ p: Box, _ ink: UInt32, _ px: Double) {
        let f = Double(c.textSize), fs = c.textSize
        let (x0, x1) = ChartMaths.functionX(c), (y0, y1) = ChartMaths.functionY(c)
        func sx(_ x: Double) -> Double { p.l + (x - x0) / (x1 - x0) * (p.r - p.l) }
        func sy(_ y: Double) -> Double { p.b - (y - y0) / (y1 - y0) * (p.b - p.t) }
        let xAxisY = y0 <= 0.0 && y1 >= 0.0 ? sy(0.0) : p.b // axes cross at zero when it is on show, otherwise sit on the edge
        let yAxisX = x0 <= 0.0 && x1 >= 0.0 ? sx(0.0) : p.l
        for t in ChartMaths.axisTicks(x0, x1) {
            if !c.hideGrid { line(sx(t), p.t, sx(t), p.b, GRID, px) }
            if t != 0.0 || yAxisX == p.l { label(ChartMaths.format(t), sx(t), xAxisY + f * 1.1, fs * 0.7, .center, ink) }
        }
        for t in ChartMaths.axisTicks(y0, y1) {
            if !c.hideGrid { line(p.l, sy(t), p.r, sy(t), GRID, px) }
            if t != 0.0 || xAxisY == p.b { label(ChartMaths.format(t), yAxisX - f * 0.3, sy(t) + f * 0.25, fs * 0.7, .right, ink) }
        }
        line(p.l, xAxisY, p.r, xAxisY, ink, px * 1.5)
        line(yAxisX, p.t, yAxisX, p.b, ink, px * 1.5)
        ctx.saveGState()
        ctx.clip(to: CGRect(x: p.l, y: p.t, width: p.r - p.l + (c.threeD ? f : 0), height: p.b - p.t))
        let o = c.threeD ? f * 0.5 * 0.6 : 0.0
        for (j, pieces) in ChartMaths.curves(c, p).enumerated() {
            let colour = c.series[j].color
            for piece in pieces {
                if o > 0 { for k in 0..<max(piece.count - 1, 0) { ribbonQuad(piece[k], piece[k + 1], o, shade(colour, 0.6), f * 0.04) } }
                let path = CGMutablePath()
                for (k, q) in piece.enumerated() { if k == 0 { path.move(to: CGPoint(x: q.0, y: q.1)) } else { path.addLine(to: CGPoint(x: q.0, y: q.1)) } }
                strokePath(path, colour, f * 0.2)
            }
        }
        ctx.restoreGState()
    }

    // ---- pie and donut ----

    /// A slice of a ring from [start] through [sweep] radians (clockwise on the screen, as on Android), or of a disc if [hole] is 0.
    private static func annulus(_ cx: Double, _ cy: Double, _ r: Double, _ hole: Double, _ start: Double, _ sweep: Double) -> CGPath {
        let path = CGMutablePath()
        let centre = CGPoint(x: cx, y: cy)
        if hole <= 0 {
            path.move(to: centre)
            path.addRelativeArc(center: centre, radius: CGFloat(r), startAngle: CGFloat(start), delta: CGFloat(sweep))
            path.closeSubpath()
            return path
        }
        path.addRelativeArc(center: centre, radius: CGFloat(r), startAngle: CGFloat(start), delta: CGFloat(sweep))
        path.addRelativeArc(center: centre, radius: CGFloat(hole), startAngle: CGFloat(start + sweep), delta: CGFloat(-sweep))
        path.closeSubpath()
        return path
    }

    private static func pie(_ c: Chart, _ p: Box, _ ink: UInt32) {
        let f = Double(c.textSize), fs = c.textSize
        let tilt = c.threeD ? 0.6 : 1.0
        let depth = c.threeD ? f * 1.2 : 0.0
        let r = min(p.r - p.l, (p.b - p.t - depth) / tilt) / 2 * 0.95
        let cx = (p.l + p.r) / 2, cy = (p.t + p.b - depth) / 2
        let hole = c.kind == .donut ? r * c.holeFraction : 0.0
        let slices = ChartMaths.pie(c)
        ctx.saveGState()
        tiltAbout(cx, cy, tilt)
        if depth > 0 { // the rim: the same slices stacked downwards, darker
            let layers = 14
            for k in stride(from: layers, through: 1, by: -1) {
                ctx.saveGState(); ctx.translateBy(x: 0, y: depth / tilt * Double(k) / Double(layers))
                for s in slices { fillPath(annulus(cx, cy, r, hole, s.start, s.sweep), shade(Chart.colourFor(s.index), 0.65)) }
                ctx.restoreGState()
            }
        }
        for s in slices { fillPath(annulus(cx, cy, r, hole, s.start, s.sweep), Chart.colourFor(s.index)) }
        ctx.restoreGState()
        let s0 = c.series.first
        for s in slices {
            if s.share < 0.05 && !c.showValues { continue }
            let mid = s.start + s.sweep / 2
            let rr = hole > 0 ? (r + hole) / 2 : r * 0.65
            let shown = c.showValues ? ChartMaths.format(s0?.at(s.index) ?? 0.0) : "\(Int((s.share * 100).rounded()))%"
            label(shown, cx + rr * cos(mid), cy + rr * sin(mid) * tilt + f * 0.3, fs * 0.9, .center, 0xFFFF_FFFF, bold: true)
        }
    }

    // ---- radar, polar area, funnel, gauge, sparkline ----

    private static func radar(_ c: Chart, _ p: Box, _ ink: UInt32, _ px: Double) {
        let n = c.categories.count
        if n < 3 { return }
        let f = Double(c.textSize), fs = c.textSize
        let r = min(p.r - p.l, p.b - p.t) / 2 - f * 1.6
        let cx = (p.l + p.r) / 2, cy = (p.t + p.b) / 2
        let (scale, series) = ChartMaths.radar(c, cx, cy, r)
        func angle(_ i: Int) -> Double { -Double.pi / 2 + 2 * Double.pi * Double(i) / Double(n) }
        for t in scale.ticks.dropFirst() { // the rings
            let rr = r * scale.fraction(t)
            strokePath(poly((0..<n).map { (cx + rr * cos(angle($0)), cy + rr * sin(angle($0))) }), GRID, px)
        }
        for i in 0..<n {
            let a = angle(i)
            line(cx, cy, cx + r * cos(a), cy + r * sin(a), GRID, px)
            let align: Align = cos(a) > 0.3 ? .left : (cos(a) < -0.3 ? .right : .center)
            label(c.categories[i], cx + (r + f * 0.5) * cos(a), cy + (r + f * 0.5) * sin(a) + f * 0.3, fs * 0.8, align, ink)
        }
        let o = c.threeD ? f * 0.9 * 0.6 : 0.0
        for (j, pts) in series.enumerated() {
            let colour = c.series[j].color
            if o > 0 { // the walls of the slab, behind the front face
                for i in pts.indices {
                    let a = pts[i], b = pts[(i + 1) % pts.count]
                    fillPath(poly([a, b, (b.0 + o, b.1 - o), (a.0 + o, a.1 - o)]), shade(colour, 0.65))
                }
            }
            let path = poly(pts)
            if c.filled { fillPath(path, (colour & 0x00FF_FFFF) | 0x6600_0000) }
            strokePath(path, colour, f * 0.18)
            if !c.hideMarkers { for q in pts { circle(q.0, q.1, f * 0.28, colour) } }
        }
    }

    private static func polar(_ c: Chart, _ p: Box, _ ink: UInt32, _ px: Double) {
        let f = Double(c.textSize), fs = c.textSize
        let tilt = c.threeD ? 0.6 : 1.0
        let depth = c.threeD ? f * 1.2 : 0.0
        let r = min(p.r - p.l, (p.b - p.t - depth) / tilt) / 2 - f * 1.4
        let cx = (p.l + p.r) / 2, cy = (p.t + p.b - depth) / 2
        let wedges = ChartMaths.polar(c)
        ctx.saveGState()
        tiltAbout(cx, cy, tilt)
        if depth > 0 { // the rim: the same wedges stacked downwards, darker
            for k in stride(from: 14, through: 1, by: -1) {
                ctx.saveGState(); ctx.translateBy(x: 0, y: depth / tilt * Double(k) / 14)
                for w in wedges { fillPath(annulus(cx, cy, r * w.radius, 0, w.start, w.sweep), shade(Chart.colourFor(w.index), 0.65)) }
                ctx.restoreGState()
            }
        }
        for k in 1...4 { ring(cx, cy, r * Double(k) / 4, GRID, px) }
        for w in wedges { fillPath(annulus(cx, cy, r * w.radius, 0, w.start, w.sweep), Chart.colourFor(w.index)) }
        ctx.restoreGState()
        for w in wedges {
            let mid = w.start + w.sweep / 2
            label(c.categories[w.index], cx + (r + f * 0.6) * cos(mid), cy + (r + f * 0.6) * sin(mid) * tilt + f * 0.3, fs * 0.8, .center, ink)
        }
    }

    private static func funnel(_ c: Chart, _ p: Box) {
        let f = Double(c.textSize), fs = c.textSize
        let cx = (p.l + p.r) / 2
        let s0 = c.series.first
        for st in ChartMaths.funnel(c, p) {
            let tl = cx - st.topW / 2, tr = cx + st.topW / 2, br = cx + st.bottomW / 2, bl = cx - st.bottomW / 2
            fillPath(poly([(tl, st.top), (tr, st.top), (br, st.bottom), (bl, st.bottom)]), Chart.colourFor(st.index))
            if c.threeD { // the right side and the top of each stage
                let o = f * 0.9 * 0.6
                fillPath(poly([(tr, st.top), (tr + o, st.top - o), (br + o, st.bottom - o), (br, st.bottom)]), shade(Chart.colourFor(st.index), 0.7))
                fillPath(poly([(tl, st.top), (tl + o, st.top - o), (tr + o, st.top - o), (tr, st.top)]), shade(Chart.colourFor(st.index), 1.2))
            }
            let name = c.categories[st.index] + "  " + ChartMaths.format(s0?.at(st.index) ?? 0.0)
            let narrow = textWidth(name, fs * 0.85, true) > min(st.topW, st.bottomW) * 0.9 // too tight to read inside: put it beside, in ink
            if narrow { label(name, cx + max(st.topW, st.bottomW) / 2 + f * 0.4, (st.top + st.bottom) / 2 + f * 0.3, fs * 0.85, .left, 0xFF44_4444, bold: true) }
            else { label(name, cx, (st.top + st.bottom) / 2 + f * 0.3, fs * 0.85, .center, 0xFFFF_FFFF, bold: true) }
        }
    }

    private static func gauge(_ c: Chart, _ p: Box, _ ink: UInt32) {
        let f = Double(c.textSize), fs = c.textSize
        guard let dial = ChartMaths.gauge(c) else { return }
        let depth = c.threeD ? f : 0.0
        let r = min((p.r - p.l) / 2, (p.b - p.t - depth) * 0.9)
        let cx = (p.l + p.r) / 2, cy = (p.t + p.b - depth) / 2 + r / 2
        let w = r * 0.22
        let valueColour = c.series.first?.color ?? Chart.colourFor(0)
        func arc(_ sweep: Double, _ colour: UInt32, _ dy: Double) {
            let path = CGMutablePath()
            path.addRelativeArc(center: CGPoint(x: cx, y: cy + dy), radius: CGFloat(r - w / 2), startAngle: .pi, delta: CGFloat(sweep))
            strokePath(path, colour, w, cap: .butt)
        }
        if depth > 0 { // the thickness of the dial: the arcs again, lower down and darker
            for k in stride(from: 30, through: 1, by: -1) {
                arc(.pi, shade(0xFFE0_E0E0, 0.7), depth * Double(k) / 30)
                arc(.pi * dial.fraction, shade(valueColour, 0.65), depth * Double(k) / 30)
            }
        }
        arc(.pi, 0xFFE0_E0E0, 0)
        arc(.pi * dial.fraction, valueColour, 0)
        if let t = dial.target {
            let a = Double.pi + Double.pi * t
            line(cx + (r - w * 1.1) * cos(a), cy + (r - w * 1.1) * sin(a), cx + (r + w * 0.1) * cos(a), cy + (r + w * 0.1) * sin(a), ink, f * 0.2)
        }
        label(ChartMaths.format(dial.value), cx, cy - r * 0.15, fs * 2, .center, ink, bold: true)
        let (lo, hi) = c.gaugeRange
        label(ChartMaths.format(lo), cx - r + w / 2, cy + f * 1.2, fs * 0.8, .center, ink)
        label(ChartMaths.format(hi), cx + r - w / 2, cy + f * 1.2, fs * 0.8, .center, ink)
    }

    private static func sparkline(_ c: Chart, _ p: Box, _ px: Double) {
        let f = Double(c.textSize)
        guard let s = c.series.first else { return }
        var one = c
        one.series = [s]
        guard let (lo, hi) = ChartMaths.valueRange(one) else { return }
        let scale = ChartMaths.niceScale(lo, hi, maxTicks: 3, zero: false)
        let pts = ChartMaths.linePoints(one, p, scale)[0]
        let colour = s.color
        let o = c.threeD ? f * 0.9 * 0.6 : 0.0
        for run in runs(pts) {
            let q = run.map { $0.1 }
            let edge = polyline(q, c.curve)
            if o > 0 && edge.count > 1 { for k in 0..<(edge.count - 1) { ribbonQuad(edge[k], edge[k + 1], o, shade(colour, 0.6), f * 0.04) } }
            let path = CGMutablePath()
            addCurve(path, q, c.curve)
            strokePath(path, colour, f * 0.25)
        }
        let have = pts.compactMap { $0 }
        if let last = have.last, !c.hideMarkers {
            circle(last.0, last.1, f * 0.4, colour)
            if let low = have.max(by: { $0.1 < $1.1 }) { circle(low.0, low.1, f * 0.28, Chart.DOWN) } // the lowest value is the furthest down
            if let high = have.min(by: { $0.1 < $1.1 }) { circle(high.0, high.1, f * 0.28, Chart.UP) }
        }
    }

    // ---- map ----

    private static let MAP_NO_VALUE: UInt32 = 0xFFE6_E6E6
    private static let MAP_SHADOW: UInt32 = 0xFFB0_B0B0

    private static func regionPath(_ r: ChartMaps.Region, _ s: Double, _ ox: Double, _ oy: Double, _ dx: Double, _ dy: Double) -> CGMutablePath {
        let path = CGMutablePath()
        for ring in r.rings {
            var i = 0
            while i + 1 < ring.count {
                let pt = CGPoint(x: ox + ring[i] * s + dx, y: oy + ring[i + 1] * s + dy)
                if i == 0 { path.move(to: pt) } else { path.addLine(to: pt) }
                i += 2
            }
            path.closeSubpath()
        }
        return path
    }

    /// Regions shaded by their value (as the core's chartmap.go draws them): grey with no value, white edges between.
    private static func geoMap(_ c: Chart, _ p: Box, _ ink: UInt32, _ px: Double) {
        let f = Double(c.textSize), fs = c.textSize
        let d = ChartMaps.data(c)
        let (s, ox, oy) = ChartMaps.fit(d.map, p)
        if c.threeD { // the whole map lifted off the panel, with its shadow down and to the right
            let dd = f * 0.35
            for r in d.map.regions { fillPath(regionPath(r, s, ox, oy, dd, dd), MAP_SHADOW) }
        }
        for (i, r) in d.map.regions.enumerated() {
            let rp = regionPath(r, s, ox, oy, 0, 0)
            fillPath(rp, d.value[i].map { ChartMaths.heatColour(c, d.shadeOf($0)) } ?? MAP_NO_VALUE)
            strokePath(rp, 0xFFFF_FFFF, max(px, f * 0.06))
        }
        if c.showValues { for (i, r) in d.map.regions.enumerated() { if let v = d.value[i] { haloLabel(ChartMaths.format(v), ox + r.lx * s, oy + r.ly * s + f * 0.25, fs * 0.7, .center, ink) } } }
    }

    /// A map's legend: the colour ramp from the lowest value to the highest, numbered at both ends.
    private static func mapRamp(_ c: Chart, _ box: Box, _ column: Bool, _ ink: UInt32, _ px: Double) {
        let f = Double(c.textSize)
        let d = ChartMaps.data(c)
        if d.value.isEmpty { return }
        let steps = 24
        let lo = ChartMaths.format(d.lo), hi = ChartMaths.format(d.hi)
        let size = c.textSize * 0.8
        if column { // upright, the highest at the top, the numbers beside it
            let h = min(box.b - box.t, f * 10.0)
            let t = (box.t + box.b) / 2 - h / 2
            for k in 0..<steps {
                let y0 = t + h * Double(k) / Double(steps)
                fillRect(box.l, y0, box.l + f * 0.8, y0 + h / Double(steps) + px, ChartMaths.heatColour(c, 1 - Double(k) / Double(steps - 1)))
            }
            label(hi, box.l + f * 1.2, t + f * 0.3, size, .left, ink)
            label(lo, box.l + f * 1.2, t + h, size, .left, ink)
            return
        }
        let w = min((box.r - box.l) * 0.5, f * 12.0)
        let l = (box.l + box.r) / 2 - w / 2
        let y = (box.t + box.b) / 2
        for k in 0..<steps {
            let x0 = l + w * Double(k) / Double(steps)
            fillRect(x0, y - f * 0.4, x0 + w / Double(steps) + px, y + f * 0.4, ChartMaths.heatColour(c, Double(k) / Double(steps - 1)))
        }
        label(lo, l - f * 0.4, y + f * 0.3, size, .right, ink)
        label(hi, l + w + f * 0.4, y + f * 0.3, size, .left, ink)
    }

    /// The legend: a row of names under or over the plot, or a [column] beside it; long names are cut short to fit.
    private static func legend(_ c: Chart, _ box: Box, _ ink: UInt32, _ column: Bool, _ px: Double) {
        let f = Double(c.textSize), fs = c.textSize
        if c.kind == .map { mapRamp(c, box, column, ink, px); return }
        let all = ChartMaths.legendNames(c)
        let colours: [UInt32]
        switch c.kind {
        case .pie, .donut, .polar, .funnel: colours = c.categories.indices.map { Chart.colourFor($0) }
        case .treemap: colours = all.indices.map { Chart.colourFor($0) } // one colour for each group, in the order the groups first appear
        default: colours = c.series.map { $0.color }
        }
        let names = Array(all.prefix(colours.count))
        let sw = f * 0.8
        let size = fs * 0.9
        if column {
            // One name under another, the column centred on the plot's height, names cut short to fit its width.
            let row = f * 1.4
            let fit = min(max(1, min(names.count, Int((box.b - box.t) / row))), names.count)
            var y = (box.t + box.b) / 2 - row * Double(fit) / 2 + row / 2
            for k in 0..<fit {
                fillRect(box.l, y - sw / 2, box.l + sw, y + sw / 2, colours[k])
                label(fitted(names[k], box.r - box.l - sw - f * 0.4, size), box.l + sw + f * 0.4, y + f * 0.3, size, .left, ink)
                y += row
            }
            return
        }
        let widths = names.map { textWidth($0, size) }
        let cap = ChartMaths.legendCap(widths, box.r - box.l, sw + f * 1.6, f * 2.0)
        let total = widths.reduce(0.0) { $0 + sw + f * 0.4 + min($1, cap) + f * 1.2 }
        var x = max((box.l + box.r) / 2 - total / 2, box.l)
        let y = (box.t + box.b) / 2
        for (k, name) in names.enumerated() {
            let w = sw + f * 0.4 + min(widths[k], cap) + f * 1.2
            if x + w > box.r + f { break } // no room for the rest, even cut short
            fillRect(x, y - sw / 2, x + sw, y + sw / 2, colours[k])
            label(fitted(name, cap, size), x + sw + f * 0.4, y + f * 0.3, size, .left, ink)
            x += w
        }
    }
}
