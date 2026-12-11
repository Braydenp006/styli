// Untested: written on Linux from Paper.kt's draw; not compiled or run until it is built on a Mac.
import UIKit
import StyliKit

/// Draws a page's paper (Paper.draw on Android). The constants and colours are StyliKit's Paper.
enum PaperDraw {
    private static let LINED_TOP = Paper.LINED_TOP, MAX_DOTS = Paper.MAX_DOTS
    private static func rule(_ dark: Bool) -> UInt32 { Paper.rule(dark) }
    private static func grid(_ dark: Bool) -> UInt32 { Paper.grid(dark) }
    private static func dot(_ dark: Bool) -> UInt32 { Paper.dot(dark) }

    /// Draws the paper of [t] for the part of a [pageW] by [pageH] page that shows ([vl], [vt])-([vr], [vb]) in page units, where a page unit
    /// is [scale] points and the page's corner is at ([ox], [oy]) in [ctx]. [infinite] pages have no edges, so only what shows is drawn.
    /// [px] is one line's width (an Android pixel, in points).
    static func draw(
        _ ctx: CGContext, _ t: Template, _ pageW: Int, _ pageH: Int, _ infinite: Bool, _ vl: Double, _ vt: Double, _ vr: Double, _ vb: Double,
        _ ox: Double, _ oy: Double, _ scale: Double, _ dark: Bool, px: CGFloat
    ) {
        if t == .blank { return }
        let top = infinite ? vt : max(vt, 0.0), bottom = infinite ? vb : min(vb, Double(pageH))
        let left = infinite ? vl : max(vl, 0.0), right = infinite ? vr : min(vr, Double(pageW))
        func sx(_ x: Double) -> CGFloat { CGFloat(ox + x * scale) }
        func sy(_ y: Double) -> CGFloat { CGFloat(oy + y * scale) }
        let path = CGMutablePath()
        func h(_ y: Double, _ x0: Double = left, _ x1: Double = right) { path.move(to: CGPoint(x: sx(x0), y: sy(y))); path.addLine(to: CGPoint(x: sx(x1), y: sy(y))) }
        func v(_ x: Double, _ y0: Double = top, _ y1: Double = bottom) { path.move(to: CGPoint(x: sx(x), y: sy(y0))); path.addLine(to: CGPoint(x: sx(x), y: sy(y1))) }
        var color = grid(dark)
        let step = Paper.step(t)
        switch t {
        case .lined, .linedNarrow, .linedWide:
            color = rule(dark)
            let first = infinite ? Double(Int32.min) : Double(LINED_TOP)
            for y in PageGeometry.lines(max(top, first), bottom, step, LINED_TOP, scale) { h(Double(y)) }
        case .grid, .gridMedium, .gridLarge:
            color = grid(dark)
            for y in PageGeometry.lines(top, bottom, step, 0, scale) { h(Double(y)) }
            for x in PageGeometry.lines(left, right, step, 0, scale) { v(Double(x)) }
        case .dots, .dotsSmall:
            let xs = PageGeometry.lines(left, right, step, 0, scale), ys = PageGeometry.lines(top, bottom, step, 0, scale)
            if xs.count * ys.count <= MAX_DOTS {
                var pts: [CGPoint] = []
                pts.reserveCapacity(xs.count * ys.count)
                for y in ys { for x in xs { pts.append(CGPoint(x: sx(Double(x)), y: sy(Double(y)))) } }
                dots(ctx, pts, scale, dark)
            }
            return
        case .isoDots:
            let rowH = Double(step) * 0.8660254 // equilateral: the rows are closer than the dots in a row
            let first = Int(ceil(top / rowH)), last = Int(floor(bottom / rowH))
            let xs = PageGeometry.lines(left - Double(step), right, step, 0, scale)
            if rowH * scale >= 4 && last >= first && (last - first + 1) * xs.count <= MAX_DOTS {
                var pts: [CGPoint] = []
                for r in first...last {
                    for x in xs {
                        let px = Double(x) + (r % 2 != 0 ? Double(step) / 2.0 : 0.0)
                        if px >= left && px <= right { pts.append(CGPoint(x: sx(px), y: sy(Double(r) * rowH))) }
                    }
                }
                dots(ctx, pts, scale, dark)
            }
            return
        case .cornell:
            if infinite { return }
            color = rule(dark)
            let headY = 2500.0, summaryY = Double(pageH) - 5000.0, cueX = Double(pageW) * 0.3
            h(headY); h(summaryY); v(cueX, headY, summaryY)
            for y in PageGeometry.lines(max(top, headY), min(bottom, summaryY), 800, 2500, scale) where Double(y) != headY { h(Double(y), cueX, right) }
        case .music:
            color = grid(dark)
            let gap = 180.0, pitch = 1700.0
            let x0 = infinite ? left : max(left, 1200.0), x1 = infinite ? right : min(right, Double(pageW) - 1200.0)
            let firstStave = Int(floor((top - 4 * gap) / pitch)), lastStave = Int(ceil(bottom / pitch))
            if gap * scale >= 2.5 && lastStave >= firstStave {
                for s in firstStave...lastStave {
                    let y0 = 2000.0 + Double(s) * pitch
                    if !infinite && (y0 < 1000.0 || y0 + 4 * gap > Double(pageH) - 1000.0) { continue }
                    for k in 0...4 { h(y0 + Double(k) * gap, x0, x1) }
                }
            }
        case .todo:
            color = rule(dark)
            let rows = PageGeometry.lines(max(top, infinite ? Double(Int32.min) : Double(LINED_TOP)), bottom, 900, LINED_TOP, scale)
            let box = 350.0
            for y in rows {
                h(Double(y), max(left, 1500.0), right)
                if 900 * scale >= 12 { // a box is only worth drawing when it is big enough to be one
                    let bx = 800.0, by = Double(y) - box - 120.0
                    path.addRect(CGRect(x: sx(bx), y: sy(by), width: sx(bx + box) - sx(bx), height: sy(by + box) - sy(by)))
                }
            }
        default:
            return
        }
        ctx.saveGState()
        ctx.setStrokeColor(cgColor(color))
        ctx.setLineWidth(px)
        ctx.setLineCap(.butt)
        ctx.addPath(path)
        ctx.strokePath()
        ctx.restoreGState()
    }

    /// Round dots, 0.35 mm across (never under two Android pixels).
    private static func dots(_ ctx: CGContext, _ pts: [CGPoint], _ scale: Double, _ dark: Bool) {
        let r = max(2 * InkCanvasView.PX, CGFloat(35 * scale)) / 2
        ctx.saveGState()
        ctx.setFillColor(cgColor(dot(dark)))
        for p in pts { ctx.addEllipse(in: CGRect(x: p.x - r, y: p.y - r, width: 2 * r, height: 2 * r)) }
        ctx.fillPath()
        ctx.restoreGState()
    }
}
