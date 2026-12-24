// Untested: written on Linux from InkCanvasView.kt's drawing code; not compiled or run until it is built on a Mac.
import UIKit
import StyliKit

/// A finished stroke made ready to draw, in page units: its smooth variable-width ribbon outline (for pen strokes),
/// and its smooth midpoint-quadratic centerline (for highlighters and zoomed-out hairlines), made when first needed.
final class Placed {
    let item: Item
    let ribbon: CGPath?  // filled smooth variable-width outline (nil for constant-width highlighters)
    let width: CGFloat
    private(set) lazy var center: CGPath = InkCanvasView.smoothCenterPath(InkCanvasView.smoothPoints(item.pts, minSpacing: max(Float(item.width) * 0.04, 0.5)))

    init(_ item: Item) {
        self.item = item
        width = CGFloat(item.width)
        ribbon = item.tool == .highlighter ? nil : InkCanvasView.smoothRibbonPath(item.pts, baseWidth: Float(item.width))
    }
}

extension InkCanvasView {
    // ---- Paints (Android Paint objects), in points ----
    static let dragColor: UInt32 = 0xFF67_50A4
    static let tooSmallColor: UInt32 = 0xFFC6_2828
    static let handleColor: UInt32 = 0xFF15_65C0
    static let geoHandleColor: UInt32 = 0xFFEF_6C00 // geometry handles are orange, frame handles blue
    static let guideColor: UInt32 = 0xFFE9_1E63
    static let cellColor: UInt32 = 0x3315_65C0
    static let sheetEdgeColor: UInt32 = 0xFFAA_AAAA

    func concat(_ ctx: CGContext, _ m: Affine) {
        ctx.concatenate(CGAffineTransform(a: CGFloat(m.a), b: CGFloat(m.b), c: CGFloat(m.c), d: CGFloat(m.d), tx: CGFloat(m.e), ty: CGFloat(m.f)))
    }

    /// The page matrix: page units to screen points for the active page (toScreen on Android).
    func toScreen() -> CGAffineTransform {
        let g = geometry
        return CGAffineTransform(a: CGFloat(g.scale), b: 0, c: 0, d: CGFloat(g.scale), tx: CGFloat(g.tx), ty: CGFloat(g.ty))
    }

    func sx(_ x: Double) -> CGFloat { CGFloat(geometry.toScreenX(x)) }
    func sy(_ y: Double) -> CGFloat { CGFloat(geometry.toScreenY(y)) }

    /// A dashed stroke in screen points: [dash] and [gap] are Android pixels.
    func setDash(_ ctx: CGContext, _ dash: CGFloat, _ gap: CGFloat) {
        if solidOutline { ctx.setLineDash(phase: 0, lengths: []) } else { ctx.setLineDash(phase: 0, lengths: [dash * Self.PX, gap * Self.PX]) }
    }

    // ---- The page layer (pageLayer.onDraw) ----

    /// [dirty] is the part of the screen to draw again.
    func drawPageLayer(_ ctx: CGContext, _ dirty: CGRect) {
        activate(work)
        let z = vp.percent(max(1, Int(work.page.width)))
        if z != shownZoom { shownZoom = z; tellZoom() }
        positionEditor()
        ctx.saveGState() // the surface follows a pull past the end a little
        ctx.translateBy(x: CGFloat(pullDrawX * Self.PULL_SHIFT), y: CGFloat(pullDrawY * Self.PULL_SHIFT))
        ctx.setFillColor(cgColor(vp.infinite ? paperFill(work) : (darkPage ? Paper.DARK_DESK : 0xFFD9_D9D9)))
        ctx.fill(bounds)
        let pages: [PageModel]
        if let l = layout { let v = vp.visible(); pages = l.visible(v[0], v[1], v[2], v[3]) } else { pages = [work] }
        // Pages seen small (the overview) are drawn from a small picture of each, not stroke by stroke, so panning stays smooth.
        // While the view is flying (into a page, out to the overview) pages up to a little wider use their picture too.
        let t0 = CACurrentMediaTime()
        var made = 0
        var waiting = false
        let flying = animator?.isRunning == true
        for p in pages {
            activate(p)
            let g = geometry
            let limit = min(bounds.width * 0.65, (flying && p !== flyTarget ? Self.FLY_PAGE_PX : Self.SMALL_PAGE_PX) * Self.PX)
            if !drop.sampling && !g.infinite && dragMap == nil && CGFloat(Double(g.pageW) * g.scale) < limit {
                let sheet = CGRect(x: sx(0), y: sy(0), width: sx(Double(g.pageW)) - sx(0), height: sy(Double(g.pageH)) - sy(0))
                let old = pageShots[ObjectIdentifier(p)].flatMap { $0.page === p ? $0 : nil }
                let fresh = old.map { $0.rev == p.revision && $0.dark == darkPage } ?? false
                // Pictures are made until the frame has spent CACHE_S on them (always at least one), so a first overview fills in over a few frames.
                var shot = fresh ? old : nil
                if shot == nil {
                    if made == 0 || CACurrentMediaTime() - t0 < Self.CACHE_S { made += 1; shot = renderShot(p) } else { shot = old } // an out-of-date picture beats none
                }
                if let shot {
                    shotTick += 1; pageShots[ObjectIdentifier(p)]?.used = shotTick
                    ctx.interpolationQuality = .medium
                    shot.image.draw(in: sheet)
                } else {
                    ctx.setFillColor(cgColor(paperFill(p))); ctx.fill(sheet)
                }
                ctx.setStrokeColor(cgColor(Self.sheetEdgeColor)); ctx.setLineWidth(Self.PX); ctx.stroke(sheet)
                if shot == nil || shot?.rev != p.revision || shot?.dark != darkPage { waiting = true }
                continue
            }
            drawPage(ctx, dirty)
        }
        if waiting { DispatchQueue.main.async { [weak self] in self?.invalidate() } } // some pages still wait for a fresh picture
        activate(work)
        drawPlusCells(ctx)
        drawChosen(ctx)
        drawCarried(ctx)
        drawLassoOverlay(ctx)
        drawGuides(ctx)
        drawLinePreview(ctx)
        drawDottedPreview(ctx)
        drawSnapPreview(ctx)
        drawTextDragPreview(ctx)
        drawShapeDragPreview(ctx)
        drawConnectorPreview(ctx)
        drawTableDragPreview(ctx)
        drawChartDragPreview(ctx)
        ctx.restoreGState() // the pull's shift
        drawPullHint(ctx)
        drawCarry(ctx)
        drawDropper(ctx)
        drawBendHint(ctx)
        drawRuler(ctx)
        drawLaser(ctx)
        if let f = onDrawn { DispatchQueue.main.async(execute: f) } // the selection bar follows the selection as the page moves
    }

    /// Draws the active page; what is wholly outside [dirty] (screen points) is left out.
    func drawPage(_ ctx: CGContext, _ dirty: CGRect? = nil) {
        let g = geometry
        let d = inkDark
        let key = ObjectIdentifier(model)
        if let was = toneSeen[key], was != d { clearCaches() } // the paper went dark or light: strokes and text were made for the other
        toneSeen[key] = d
        ctx.saveGState()
        if !g.infinite {
            let sheet = CGRect(x: sx(0), y: sy(0), width: sx(Double(g.pageW)) - sx(0), height: sy(Double(g.pageH)) - sy(0))
            ctx.setFillColor(cgColor(paperFill(model)))
            ctx.fill(sheet)
            drawPdf(ctx, sheet) // the PDF page behind the ink, on a PDF note (CanvasPdf.swift)
            ctx.setStrokeColor(cgColor(Self.sheetEdgeColor))
            ctx.setLineWidth(Self.PX)
            ctx.stroke(sheet)
            ctx.clip(to: sheet)
        }
        drawTemplate(ctx)
        var v = g.visible().map { Float($0) }
        if let d = dirty, d != bounds {
            v = [max(v[0], Float(g.toPageX(Double(d.minX)))), max(v[1], Float(g.toPageY(Double(d.minY)))), min(v[2], Float(g.toPageX(Double(d.maxX)))), min(v[3], Float(g.toPageY(Double(d.maxY))))]
        }
        ctx.saveGState()
        ctx.concatenate(toScreen())
        for h in model.highlights { drawTextHighlight(ctx, h.color, h.rects) } // above the PDF, below the ink
        let carried = dragMap != nil && drag == .move // a dragged selection is drawn last, over every page (see [drawCarried])
        for id in model.order where !(carried && selection.contains(id)) { drawObject(ctx, id, v[0], v[1], v[2], v[3]) } // bottom layer first
        ctx.restoreGState()
        ctx.restoreGState()
    }

    func drawTemplate(_ ctx: CGContext) {
        let g = geometry
        let v = g.visible()
        PaperDraw.draw(ctx, model.page.template, g.pageW, g.pageH, g.infinite, v[0], v[1], v[2], v[3], g.toScreenX(0.0), g.toScreenY(0.0), g.scale, inkDark, px: Self.PX)
    }

    /// Draws one thing of the active page (in page units: the context already has the page's matrix).
    func drawObject(_ ctx: CGContext, _ id: String, _ vl: Float, _ vt: Float, _ vr: Float, _ vb: Float) {
        if let item = model.itemOf(id) {
            if item.tool == .dotted { drawDotted(ctx, item, vl, vt, vr, vb); return }
            let moved = selection.contains(item.id) ? dragMap : nil
            let box = item.box, pad = Float(item.width) // the pen is wider than the path it follows
            if moved == nil && (box[2] + pad < vl || box[0] - pad > vr || box[3] + pad < vt || box[1] - pad > vb) { return }
            // A transform makes a new Item under the same ID, so an old path is not reused.
            let p: Placed
            if let c = placed[item.id], c.item === item { p = c } else { p = place(item); placed[item.id] = p }
            ctx.saveGState()
            if let m = moved { concat(ctx, m) }
            drawStroke(ctx, p)
            ctx.restoreGState()
            return
        }
        if let table = model.tableOf(id) { drawTable(ctx, linePreview.flatMap { $0.id == table.id ? $0 : nil } ?? table, vl, vt, vr, vb); return }
        if let fill = model.fillOf(id) { drawFill(ctx, fill); return }
        if let shape = model.shapeOf(id) { drawShape(ctx, shape); return }
        if let chart = model.chartOf(id) { drawChart(ctx, chartPreview.flatMap { $0.id == chart.id ? $0 : nil } ?? chart, vl, vt, vr, vb); return }
        if let pic = model.pictureOf(id) { drawPicture(ctx, pic, vl, vt, vr, vb); return }
        if let conn = model.connectorOf(id) { drawConnector(ctx, conn); return }
        guard let box = model.textOf(id) else { return }
        if box.id == editBox?.id { return } // the editor shows it
        ctx.saveGState()
        if selection.contains(box.id), let m = dragMap { concat(ctx, m) }
        TextRender.draw(ctx, box, layoutOf(box))
        ctx.restoreGState()
    }

    /// The selection being dragged with the lasso, drawn over all the pages and not cut off at its own sheet.
    func drawCarried(_ ctx: CGContext) {
        guard dragMap != nil, drag == .move, !selection.isEmpty else { return }
        let v = geometry.visible().map { Float($0) }
        ctx.saveGState()
        ctx.concatenate(toScreen())
        for id in model.order where selection.contains(id) { drawObject(ctx, id, v[0], v[1], v[2], v[3]) }
        ctx.restoreGState()
    }

    // ---- Strokes ----

    /// How wide the pen is at pressure [p] (0 to 1), using a gentle organic curve.
    static func pressureWidth(_ width: Float, _ p: Float) -> CGFloat {
        let clamped = min(max(p, 0), 1)
        return CGFloat(width) * CGFloat(0.45 + 0.55 * pow(Double(clamped), 0.85))
    }

    /// Filters micro-jitter points and lightly smooths interior positions & pressures so curves flow without kinks.
    static func smoothPoints(_ pts: [Pt], minSpacing: Float) -> [Pt] {
        guard pts.count > 2 else { return pts }
        let minSq = minSpacing * minSpacing
        var kept: [Pt] = [pts[0]]
        kept.reserveCapacity(pts.count)
        for i in 1..<(pts.count - 1) {
            let p = pts[i], last = kept[kept.count - 1]
            let dx = p.x - last.x, dy = p.y - last.y
            if dx * dx + dy * dy >= minSq { kept.append(p) }
        }
        kept.append(pts[pts.count - 1])
        guard kept.count > 2 else { return kept }
        var out = kept
        for i in 1..<(kept.count - 1) {
            let a = kept[i - 1], b = kept[i], c = kept[i + 1]
            out[i] = Pt(
                a.x * 0.15 + b.x * 0.70 + c.x * 0.15,
                a.y * 0.15 + b.y * 0.70 + c.y * 0.15,
                b.t,
                a.p * 0.25 + b.p * 0.50 + c.p * 0.25
            )
        }
        return out
    }

    /// Builds a C1-smooth midpoint quadratic Bézier centerline path (for highlighters, dotted strokes, and hairlines).
    static func smoothCenterPath(_ pts: [Pt]) -> CGPath {
        let path = CGMutablePath()
        guard let first = pts.first else { return path }
        let p0 = CGPoint(x: CGFloat(first.x), y: CGFloat(first.y))
        path.move(to: p0)
        if pts.count == 1 {
            path.addLine(to: p0)
            return path
        }
        if pts.count == 2 {
            path.addLine(to: CGPoint(x: CGFloat(pts[1].x), y: CGFloat(pts[1].y)))
            return path
        }
        let p1 = CGPoint(x: CGFloat(pts[1].x), y: CGFloat(pts[1].y))
        path.addLine(to: CGPoint(x: (p0.x + p1.x) * 0.5, y: (p0.y + p1.y) * 0.5))
        for i in 1..<(pts.count - 1) {
            let cur = CGPoint(x: CGFloat(pts[i].x), y: CGFloat(pts[i].y))
            let nxt = CGPoint(x: CGFloat(pts[i + 1].x), y: CGFloat(pts[i + 1].y))
            path.addQuadCurve(to: CGPoint(x: (cur.x + nxt.x) * 0.5, y: (cur.y + nxt.y) * 0.5), control: cur)
        }
        let last = pts[pts.count - 1]
        path.addLine(to: CGPoint(x: CGFloat(last.x), y: CGFloat(last.y)))
        return path
    }

    /// Builds a single closed, smoothly variable-width filled Bézier ribbon path (eliminates polygonal kinks and width steps).
    static func smoothRibbonPath(_ rawPts: [Pt], baseWidth: Float, minRadius: CGFloat = 0) -> CGPath {
        let path = CGMutablePath()
        guard !rawPts.isEmpty else { return path }
        let pts = smoothPoints(rawPts, minSpacing: max(baseWidth * 0.04, 0.5))

        // Sample along midpoint quadratic Bézier spans with adaptive subdivision so tight curves stay silky.
        struct Sample { let x, y, r: CGFloat }
        var samples: [Sample] = []
        samples.reserveCapacity(pts.count * 3)
        func radius(_ p: Float) -> CGFloat { max(minRadius, pressureWidth(baseWidth, p) * 0.5) }
        func appendSample(_ x: CGFloat, _ y: CGFloat, _ r: CGFloat) {
            if let last = samples.last {
                let dx = x - last.x, dy = y - last.y
                if dx * dx + dy * dy < 1e-4 { return }
            }
            samples.append(Sample(x: x, y: y, r: r))
        }

        if pts.count == 1 {
            let r = radius(pts[0].p)
            let x = CGFloat(pts[0].x), y = CGFloat(pts[0].y)
            path.addEllipse(in: CGRect(x: x - r, y: y - r, width: r * 2, height: r * 2))
            return path
        }

        let stepTarget = max(CGFloat(baseWidth) * 0.35, 3.0)
        appendSample(CGFloat(pts[0].x), CGFloat(pts[0].y), radius(pts[0].p))

        if pts.count == 2 {
            appendSample(CGFloat(pts[1].x), CGFloat(pts[1].y), radius(pts[1].p))
        } else {
            var ax = CGFloat(pts[0].x), ay = CGFloat(pts[0].y), ap = pts[0].p
            for i in 1..<(pts.count - 1) {
                let cx = CGFloat(pts[i].x), cy = CGFloat(pts[i].y), cp = pts[i].p
                let nx = CGFloat(pts[i + 1].x), ny = CGFloat(pts[i + 1].y), np = pts[i + 1].p
                let bx = (cx + nx) * 0.5, by = (cy + ny) * 0.5, bp = (cp + np) * 0.5
                let len = hypot(cx - ax, cy - ay) + hypot(bx - cx, by - cy)
                let steps = max(2, min(8, Int(ceil(len / stepTarget))))
                for s in 1...steps {
                    let t = CGFloat(s) / CGFloat(steps)
                    let u = 1 - t
                    let qx = u * u * ax + 2 * u * t * cx + t * t * bx
                    let qy = u * u * ay + 2 * u * t * cy + t * t * by
                    let qp = Float(u) * ap + Float(t) * bp
                    appendSample(qx, qy, radius(qp))
                }
                ax = bx; ay = by; ap = bp
            }
            let last = pts[pts.count - 1]
            appendSample(CGFloat(last.x), CGFloat(last.y), radius(last.p))
        }

        if samples.count < 2 {
            let s = samples[0]
            path.addEllipse(in: CGRect(x: s.x - s.r, y: s.y - s.r, width: s.r * 2, height: s.r * 2))
            return path
        }

        let n = samples.count
        var left = [CGPoint](repeating: .zero, count: n)
        var right = [CGPoint](repeating: .zero, count: n)
        var startAngleL: CGFloat = 0
        var endAngleL: CGFloat = 0

        for i in 0..<n {
            var tx: CGFloat = 0, ty: CGFloat = 0
            if i == 0 {
                tx = samples[1].x - samples[0].x
                ty = samples[1].y - samples[0].y
            } else if i == n - 1 {
                tx = samples[n - 1].x - samples[n - 2].x
                ty = samples[n - 1].y - samples[n - 2].y
            } else {
                let d1x = samples[i].x - samples[i - 1].x, d1y = samples[i].y - samples[i - 1].y
                let l1 = max(hypot(d1x, d1y), 1e-6)
                let d2x = samples[i + 1].x - samples[i].x, d2y = samples[i + 1].y - samples[i].y
                let l2 = max(hypot(d2x, d2y), 1e-6)
                tx = d1x / l1 + d2x / l2
                ty = d1y / l1 + d2y / l2
                if hypot(tx, ty) < 1e-4 { tx = d1x / l1; ty = d1y / l1 }
            }
            let tl = max(hypot(tx, ty), 1e-6)
            tx /= tl; ty /= tl
            let nx = -ty, ny = tx
            let s = samples[i]
            left[i] = CGPoint(x: s.x + nx * s.r, y: s.y + ny * s.r)
            right[i] = CGPoint(x: s.x - nx * s.r, y: s.y - ny * s.r)
            if i == 0 { startAngleL = atan2(ny, nx) }
            if i == n - 1 { endAngleL = atan2(ny, nx) }
        }

        path.move(to: left[0])
        for i in 1..<n { path.addLine(to: left[i]) }
        // Semicircular end cap around samples[n - 1], sweeping forward from left to right.
        let endS = samples[n - 1]
        for j in 1...6 {
            let a = endAngleL - .pi * CGFloat(j) / 6
            path.addLine(to: CGPoint(x: endS.x + cos(a) * endS.r, y: endS.y + sin(a) * endS.r))
        }
        for i in stride(from: n - 2, through: 0, by: -1) { path.addLine(to: right[i]) }
        // Semicircular start cap around samples[0], sweeping backward from right to left.
        let startS = samples[0]
        for j in 1...5 {
            let a = (startAngleL - .pi) - .pi * CGFloat(j) / 6
            path.addLine(to: CGPoint(x: startS.x + cos(a) * startS.r, y: startS.y + sin(a) * startS.r))
        }
        path.closeSubpath()
        return path
    }

    /// A finished stroke's paths (place + buildStroke on Android).
    func place(_ item: Item) -> Placed { Placed(item) }

    /// Draws a placed stroke in page units: smooth filled ribbon for pen strokes, smooth quadratic curve for highlighters.
    func drawStroke(_ ctx: CGContext, _ p: Placed) {
        let color = tone(p.item.color)
        let hairline = CGFloat(1 / geometry.scale)
        ctx.saveGState()
        if let ribbon = p.ribbon {
            let cg = cgColor(color)
            ctx.setFillColor(cg)
            ctx.addPath(ribbon)
            ctx.fillPath()
            if p.width * CGFloat(geometry.scale) < 1.5 {
                ctx.setLineCap(.round)
                ctx.setLineJoin(.round)
                ctx.setStrokeColor(cg)
                ctx.setLineWidth(hairline)
                ctx.addPath(p.center)
                ctx.strokePath()
            }
        } else {
            ctx.setLineCap(.round)
            ctx.setLineJoin(.round)
            ctx.setStrokeColor(cgColor(color))
            ctx.setLineWidth(max(p.width, hairline))
            ctx.addPath(p.center)
            ctx.strokePath()
        }
        ctx.restoreGState()
    }

    /// Draws a finished dotted stroke in page units (the context has the page matrix).
    func drawDotted(_ ctx: CGContext, _ item: Item, _ vl: Float, _ vt: Float, _ vr: Float, _ vb: Float) {
        let moved = selection.contains(item.id) ? dragMap : nil
        let cached: (Item, CGPath, CGRect)
        if let c = dottedPaths[item.id], c.0 === item { cached = c } else {
            let p = Self.smoothCenterPath(Self.smoothPoints(item.pts, minSpacing: max(Float(item.width) * 0.05, 0.5)))
            let pad = Dotted.dot(Float(item.width))
            let xs = item.pts.map { $0.x }, ys = item.pts.map { $0.y }
            let box = CGRect(x: CGFloat((xs.min() ?? 0) - pad), y: CGFloat((ys.min() ?? 0) - pad),
                             width: CGFloat((xs.max() ?? 0) - (xs.min() ?? 0) + 2 * pad), height: CGFloat((ys.max() ?? 0) - (ys.min() ?? 0) + 2 * pad))
            cached = (item, p, box)
            dottedPaths[item.id] = cached
        }
        let bx = cached.2
        if moved == nil && (Float(bx.maxX) < vl || Float(bx.minX) > vr || Float(bx.maxY) < vt || Float(bx.minY) > vb) { return }
        ctx.saveGState()
        if let m = moved { concat(ctx, m) }
        let w = Float(item.width)
        let dot = CGFloat(max(Dotted.dot(w), Float(1.5 * Double(Self.PX) / geometry.scale)))
        if item.pts.count == 1 {
            ctx.setFillColor(cgColor(tone(item.color)))
            let c = item.pts[0]
            ctx.fillEllipse(in: CGRect(x: CGFloat(c.x) - dot / 2, y: CGFloat(c.y) - dot / 2, width: dot, height: dot))
        } else {
            ctx.setStrokeColor(cgColor(tone(item.color)))
            ctx.setLineWidth(dot)
            ctx.setLineCap(.round)
            ctx.setLineDash(phase: 0, lengths: [0.01, CGFloat(Dotted.spacing(w))])
            ctx.addPath(cached.1)
            ctx.strokePath()
        }
        ctx.restoreGState()
    }

    func drawTextHighlight(_ ctx: CGContext, _ color: UInt32, _ rects: [HRect]) {
        ctx.setFillColor(cgColor(color))
        for r in rects { ctx.fill(CGRect(x: CGFloat(r.l), y: CGFloat(r.t), width: CGFloat(r.r - r.l), height: CGFloat(r.b - r.t))) }
    }

    // ---- Fills ----

    func drawFill(_ ctx: CGContext, _ f: Fill) {
        let path: CGPath
        if let c = fillPaths[f.id], c.0 === f { path = c.1 } else {
            let p = CGMutablePath()
            for ring in f.rings {
                for (k, pt) in ring.enumerated() { if k == 0 { p.move(to: CGPoint(x: CGFloat(pt.0), y: CGFloat(pt.1))) } else { p.addLine(to: CGPoint(x: CGFloat(pt.0), y: CGFloat(pt.1))) } }
                p.closeSubpath()
            }
            fillPaths[f.id] = (f, p)
            path = p
        }
        ctx.saveGState()
        if selection.contains(f.id), let m = dragMap { concat(ctx, m) }
        ctx.setFillColor(cgColor(f.color))
        ctx.addPath(path)
        ctx.fillPath(using: .evenOdd)
        ctx.restoreGState()
    }

    // ---- Shapes ----

    /// The outline of [s] in its own frame (the corner at 0, 0).
    func buildShapePath(_ s: StyliKit.Shape) -> CGPath {
        let rect = CGRect(x: 0, y: 0, width: CGFloat(s.width), height: CGFloat(s.height))
        switch s.kind {
        case .rect:
            let r = min(CGFloat(s.corner), rect.width / 2, rect.height / 2)
            return CGPath(roundedRect: rect, cornerWidth: max(r, 0), cornerHeight: max(r, 0), transform: nil)
        case .ellipse:
            return CGPath(ellipseIn: rect, transform: nil)
        case .polygon:
            let p = CGMutablePath()
            for (k, v) in s.vertices.enumerated() {
                let pt = CGPoint(x: CGFloat(v.0 * s.width), y: CGFloat(v.1 * s.height))
                if k == 0 { p.move(to: pt) } else { p.addLine(to: pt) }
            }
            p.closeSubpath()
            return p
        }
    }

    func shapeLayout(_ s: StyliKit.Shape) -> TextRender.Layout {
        if let c = shapeLayouts[s.id], c.0 === s { return c.1 }
        let l = TextRender.layout(s.text, width: max(1, s.width - 2 * Self.SHAPE_PAD), size: s.fontSize, color: TextRender.ink(s.textColor, inkDark), align: .center)
        shapeLayouts[s.id] = (s, l)
        return l
    }

    /// Draws a shape (in page units; the context already has the page matrix): fill, outline, then its text.
    func drawShape(_ ctx: CGContext, _ s0: StyliKit.Shape) {
        let s = shapePreview.flatMap { $0.id == s0.id ? $0 : nil } ?? s0
        ctx.saveGState()
        if selection.contains(s.id), let m = dragMap { concat(ctx, m) }
        ctx.translateBy(x: CGFloat(s.x), y: CGFloat(s.y))
        ctx.rotate(by: CGFloat(s.angle)) // clockwise on screen, about the corner
        let path = buildShapePath(s)
        if s.fill >> 24 != 0 { ctx.setFillColor(cgColor(s.fill)); ctx.addPath(path); ctx.fillPath() }
        let w = CGFloat(max(s.lineWidth, Float(1 / geometry.scale)))
        ctx.setStrokeColor(cgColor(TextRender.ink(s.color, inkDark)))
        ctx.setLineWidth(w)
        ctx.setLineJoin(.round)
        if s.dashed { ctx.setLineDash(phase: 0, lengths: [w * 4, w * 3]) }
        ctx.addPath(path)
        ctx.strokePath()
        ctx.setLineDash(phase: 0, lengths: [])
        if !s.text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && s.id != editShape?.id {
            let l = shapeLayout(s)
            ctx.translateBy(x: CGFloat(Self.SHAPE_PAD), y: (CGFloat(s.height) - l.height) / 2)
            l.draw()
        }
        ctx.restoreGState()
    }

    /// The shape being dragged out, in the drag colour.
    func drawShapeDragPreview(_ ctx: CGContext) {
        if !shaping { return }
        let b = draggedBox()
        let (l, t, w, h) = (b[0], b[1], b[2], b[3])
        if w < 1 || h < 1 { return }
        let g = geometry
        ctx.saveGState()
        ctx.translateBy(x: sx(Double(l)), y: sy(Double(t)))
        ctx.scaleBy(x: CGFloat(g.scale), y: CGFloat(g.scale))
        ctx.setStrokeColor(cgColor(Self.dragColor))
        ctx.setLineWidth(2 * Self.PX / CGFloat(g.scale))
        if !solidOutline { ctx.setLineDash(phase: 0, lengths: [10 * Self.PX / CGFloat(g.scale), 8 * Self.PX / CGFloat(g.scale)]) }
        ctx.addPath(buildShapePath(shapePreset.make("", 0, 0, w, h)))
        ctx.strokePath()
        ctx.restoreGState()
    }

    /// The box round a shape's corners on the page (a turned shape is boxed loosely).
    func shapeRect(_ s: StyliKit.Shape) -> Box { cornersBox(s.corners()) }

    func cornersBox(_ c: [(Float, Float)]) -> Box {
        Box(Double(c.map { $0.0 }.min() ?? 0), Double(c.map { $0.1 }.min() ?? 0), Double(c.map { $0.0 }.max() ?? 0), Double(c.map { $0.1 }.max() ?? 0))
    }

    // ---- Connectors (made in CanvasTools.swift) ----

    func drawConnector(_ ctx: CGContext, _ c0: Connector) {
        let c = connPreview.flatMap { $0.id == c0.id ? $0 : nil } ?? c0 // a handle drag shows as it goes
        let m = selection.contains(c.id) ? dragMap : nil
        func e(_ x: End) -> End { if let m = m, x.shape == nil { return End(nil, 0, m.x(x.x, x.y), m.y(x.x, x.y)) } else { return x } }
        let live = m != nil ? c.copy(from: e(c.from), to: e(c.to)) : c
        drawConnectorLine(ctx, live.path { self.shapeNow($0) }, live)
    }

    /// A shape as it is drawn now (moved with the selection, or being reshaped), so a connector follows it.
    func shapeNow(_ id: String) -> StyliKit.Shape? {
        guard let s = shapePreview.flatMap({ $0.id == id ? $0 : nil }) ?? model.shapeOf(id) else { return nil }
        if let m = dragMap, selection.contains(id) { return s.moved(m) }
        return s
    }

    func drawConnectorLine(_ ctx: CGContext, _ path: [(Float, Float)], _ c: Connector) {
        if path.count < 2 { return }
        let color = cgColor(TextRender.ink(c.color, inkDark))
        let w = CGFloat(max(c.lineWidth, Float(1 / geometry.scale)))
        let size = Arrow.size(c.lineWidth)
        func pt(_ p: (Float, Float)) -> CGPoint { CGPoint(x: CGFloat(p.0), y: CGFloat(p.1)) }
        let a = path[0], afterA = path[1], b = path[path.count - 1], beforeB = path[path.count - 2]
        // A solid head covers the end of the line, so the line stops at its base.
        func base(_ tip: (Float, Float), _ other: (Float, Float), _ head: Arrowhead) -> (Float, Float) {
            if head != .filled { return tip }
            let (l, r) = Arrow.wings(tip, other, size)
            return ((l.0 + r.0) / 2, (l.1 + r.1) / 2)
        }
        ctx.saveGState()
        ctx.setStrokeColor(color)
        ctx.setFillColor(color)
        ctx.setLineWidth(w)
        ctx.setLineCap(.round)
        ctx.setLineJoin(.round)
        if c.dashed { ctx.setLineDash(phase: 0, lengths: [w * 4, w * 3]) }
        ctx.move(to: pt(base(a, afterA, c.fromHead)))
        for k in 1..<(path.count - 1) { ctx.addLine(to: pt(path[k])) }
        ctx.addLine(to: pt(base(b, beforeB, c.toHead)))
        ctx.strokePath()
        ctx.setLineDash(phase: 0, lengths: [])
        for (tip, other, head) in [(a, afterA, c.fromHead), (b, beforeB, c.toHead)] {
            switch head {
            case .none: break
            case .open:
                let (l, r) = Arrow.wings(tip, other, size)
                ctx.move(to: pt(l)); ctx.addLine(to: pt(tip)); ctx.addLine(to: pt(r))
                ctx.strokePath()
            case .filled:
                let (l, r) = Arrow.wings(tip, other, size)
                ctx.move(to: pt(tip)); ctx.addLine(to: pt(l)); ctx.addLine(to: pt(r)); ctx.closePath()
                ctx.fillPath()
            case .dot:
                let rr = CGFloat(size * 0.3)
                ctx.fillEllipse(in: CGRect(x: CGFloat(tip.0) - rr, y: CGFloat(tip.1) - rr, width: 2 * rr, height: 2 * rr))
            }
        }
        ctx.restoreGState()
    }

    // ---- Tables ----

    /// Draws a table's grid in page units (the context already has the page matrix), a line never thinner than a pixel.
    func drawTable(_ ctx: CGContext, _ table: StyliKit.Table, _ vl: Float, _ vt: Float, _ vr: Float, _ vb: Float) {
        let moved = selection.contains(table.id) ? dragMap : nil
        if moved == nil && (table.x > vr || table.x + table.width < vl || table.y > vb || table.y + table.height < vt) { return }
        ctx.saveGState()
        if let m = moved { concat(ctx, m) }
        let whole = CGRect(x: CGFloat(table.x), y: CGFloat(table.y), width: CGFloat(table.width), height: CGFloat(table.height))
        if table.fill >> 24 != 0 { ctx.setFillColor(cgColor(table.fill)); ctx.fill(whole) }
        if !table.cellFills.isEmpty {
            for r in 0..<table.rows {
                for c in 0..<table.cols {
                    let col = table.cellFill(r, c)
                    if col >> 24 == 0 { continue }
                    ctx.setFillColor(cgColor(col))
                    ctx.fill(cellRect(table, r, c))
                }
            }
        }
        ctx.setStrokeColor(cgColor(TextRender.ink(table.color, inkDark)))
        ctx.setLineWidth(CGFloat(max(table.lineWidth, Float(1 / geometry.scale))))
        ctx.setLineJoin(.miter)
        ctx.stroke(whole)
        for c in 1..<max(table.cols, 1) { ctx.move(to: CGPoint(x: CGFloat(table.lineX(c)), y: whole.minY)); ctx.addLine(to: CGPoint(x: CGFloat(table.lineX(c)), y: whole.maxY)) }
        for r in 1..<max(table.rows, 1) { ctx.move(to: CGPoint(x: whole.minX, y: CGFloat(table.lineY(r)))); ctx.addLine(to: CGPoint(x: whole.maxX, y: CGFloat(table.lineY(r)))) }
        ctx.strokePath()
        if table.hasText || table.headerRow { drawTableText(ctx, table) }
        ctx.restoreGState()
    }

    func cellRect(_ t: StyliKit.Table, _ r: Int, _ c: Int) -> CGRect {
        CGRect(x: CGFloat(t.lineX(c)), y: CGFloat(t.lineY(r)), width: CGFloat(t.lineX(c + 1) - t.lineX(c)), height: CGFloat(t.lineY(r + 1) - t.lineY(r)))
    }

    /// The typed text of a table's cells, each wrapped to its cell, centred up and down and as large as fits; a header row is bold on a faint tint.
    func drawTableText(_ ctx: CGContext, _ table: StyliKit.Table) {
        let ink = TextRender.ink(table.textColor >> 24 == 0 ? table.color : table.textColor, inkDark)
        if table.headerRow {
            ctx.setFillColor(cgColor((ink & 0x00FF_FFFF) | 0x1F00_0000))
            ctx.fill(CGRect(x: CGFloat(table.x), y: CGFloat(table.y), width: CGFloat(table.width), height: CGFloat(table.lineY(1) - table.y)))
        }
        for r in 0..<table.rows {
            for c in 0..<table.cols {
                let text = table.cellTextAt(r, c)
                if text.isEmpty { continue }
                let cw = table.colWidths[c], ch = table.rowHeights[r]
                let pad = min(cw, ch) * 0.08
                let l = cellLayout(text, cw - 2 * pad, ch - 2 * pad, table.fontSize > 0 ? table.fontSize : min(ch * 0.5, 900), table.headerRow && r == 0, table.alignOf(c), ink)
                ctx.saveGState()
                ctx.clip(to: cellRect(table, r, c))
                ctx.translateBy(x: CGFloat(table.lineX(c) + pad), y: CGFloat(table.lineY(r) + pad) + max(CGFloat(ch - 2 * pad) - l.height, 0) / 2)
                l.draw()
                ctx.restoreGState()
            }
        }
    }

    /// The cell's text laid out in [w] by [h], at [size] or the largest smaller size (down to a tenth) that fits.
    func cellLayout(_ text: String, _ w: Float, _ h: Float, _ size: Float, _ bold: Bool, _ align: Int, _ color: UInt32) -> TextRender.Layout {
        let key = "\(w)|\(h)|\(size)|\(bold)|\(align)|\(color)|\(text)"
        if let l = cellLayouts[key] { return l }
        if cellLayouts.count > 600 { cellLayouts.removeAll() }
        let a: NSTextAlignment = align == 1 ? .center : (align == 2 ? .right : .left)
        var s = size
        var l: TextRender.Layout
        repeat {
            l = TextRender.layout(text, width: w, size: s, color: color, align: a, bold: bold)
            if l.height <= CGFloat(h) || s <= size * 0.1 { break }
            s *= 0.9
        } while true
        cellLayouts[key] = l
        return l
    }

    /// The grid being dragged out: dashed, with its cell lines, red if the cells would be too small.
    func drawTableDragPreview(_ ctx: CGContext) {
        if !tabling { return }
        let l = min(tableFromX, tableToX), r = max(tableFromX, tableToX), t = min(tableFromY, tableToY), b = max(tableFromY, tableToY)
        let ok = StyliKit.Table.fits(r - l, b - t, tableRows, tableCols)
        let sl = sx(Double(l)), sr = sx(Double(r)), st = sy(Double(t)), sb = sy(Double(b))
        ctx.saveGState()
        ctx.setStrokeColor(cgColor(ok ? Self.dragColor : Self.tooSmallColor))
        ctx.setLineWidth(2 * Self.PX)
        setDash(ctx, 10, 8)
        ctx.stroke(CGRect(x: sl, y: st, width: sr - sl, height: sb - st))
        for c in 1..<max(tableCols, 1) { let x = sl + (sr - sl) * CGFloat(c) / CGFloat(tableCols); ctx.move(to: CGPoint(x: x, y: st)); ctx.addLine(to: CGPoint(x: x, y: sb)) }
        for rw in 1..<max(tableRows, 1) { let y = st + (sb - st) * CGFloat(rw) / CGFloat(tableRows); ctx.move(to: CGPoint(x: sl, y: y)); ctx.addLine(to: CGPoint(x: sr, y: y)) }
        ctx.strokePath()
        ctx.restoreGState()
    }

    // ---- Charts ----

    /// Draws a chart (in page units; the context already has the page matrix): placed and turned here, painted by [ChartDraw].
    func drawChart(_ ctx: CGContext, _ c: Chart, _ vl: Float, _ vt: Float, _ vr: Float, _ vb: Float) {
        let corners = c.corners()
        if corners.map({ $0.0 }).max()! < vl || corners.map({ $0.0 }).min()! > vr || corners.map({ $0.1 }).max()! < vt || corners.map({ $0.1 }).min()! > vb { return }
        ctx.saveGState()
        if selection.contains(c.id), let m = dragMap { concat(ctx, m) }
        ctx.translateBy(x: CGFloat(c.x), y: CGFloat(c.y))
        ctx.rotate(by: CGFloat(c.angle))
        // Swift has no catch for a crash, so a chart that cannot be drawn is not guarded as on Android.
        ChartDraw.draw(ctx, c, Float(1.5 * Double(Self.PX) / geometry.scale), inkDark) // a hairline: about a pixel and a half on the screen
        ctx.restoreGState()
    }

    /// The box being dragged out for a chart, dashed (red while it is too small).
    func drawChartDragPreview(_ ctx: CGContext) {
        if !charting { return }
        let ok = abs(chartToX - chartFromX) >= Self.MIN_CHART_W && abs(chartToY - chartFromY) >= Self.MIN_CHART_H
        dragRect(ctx, min(chartFromX, chartToX), min(chartFromY, chartToY), max(chartFromX, chartToX), max(chartFromY, chartToY), ok ? Self.dragColor : Self.tooSmallColor)
    }

    /// A dashed box in page units, drawn on the screen.
    func dragRect(_ ctx: CGContext, _ l: Float, _ t: Float, _ r: Float, _ b: Float, _ color: UInt32) {
        ctx.saveGState()
        ctx.setStrokeColor(cgColor(color))
        ctx.setLineWidth(2 * Self.PX)
        setDash(ctx, 10, 8)
        ctx.stroke(CGRect(x: sx(Double(l)), y: sy(Double(t)), width: sx(Double(r)) - sx(Double(l)), height: sy(Double(b)) - sy(Double(t))))
        ctx.restoreGState()
    }

    // ---- Pictures ----

    func drawPicture(_ ctx: CGContext, _ pic: Picture, _ vl: Float, _ vt: Float, _ vr: Float, _ vb: Float) {
        let corners = pic.corners()
        if corners.map({ $0.0 }).max()! < vl || corners.map({ $0.0 }).min()! > vr || corners.map({ $0.1 }).max()! < vt || corners.map({ $0.1 }).min()! > vb { return }
        ctx.saveGState()
        if selection.contains(pic.id), let m = dragMap { concat(ctx, m) }
        ctx.translateBy(x: CGFloat(pic.x), y: CGFloat(pic.y))
        ctx.rotate(by: CGFloat(pic.angle))
        let dest = CGRect(x: 0, y: 0, width: CGFloat(pic.width), height: CGFloat(pic.height))
        if let img = pictureImage(pic.sha) {
            // Only the cropped part shows: the whole picture is drawn scaled so that part fills the box, clipped to the box.
            ctx.clip(to: dest)
            let full = CGRect(x: -CGFloat(pic.cropX / pic.cropW) * dest.width, y: -CGFloat(pic.cropY / pic.cropH) * dest.height,
                              width: dest.width / CGFloat(pic.cropW), height: dest.height / CGFloat(pic.cropH))
            ctx.interpolationQuality = .high
            img.draw(in: full) // UIImage.draw keeps it upright in UIKit's flipped context and honours its orientation
        } else {
            ctx.setFillColor(cgColor(0xFFE0_E0E0))
            ctx.fill(dest)
        }
        ctx.restoreGState()
    }

    // ---- Overlays ----

    func drawGuides(_ ctx: CGContext) {
        if guides.isEmpty { return }
        ctx.saveGState()
        ctx.setStrokeColor(cgColor(Self.guideColor))
        ctx.setLineWidth(2 * Self.PX)
        ctx.setLineDash(phase: 0, lengths: [10 * Self.PX, 8 * Self.PX])
        for l in guides {
            ctx.move(to: CGPoint(x: sx(Double(l.x1)), y: sy(Double(l.y1))))
            ctx.addLine(to: CGPoint(x: sx(Double(l.x2)), y: sy(Double(l.y2))))
        }
        ctx.strokePath()
        ctx.restoreGState()
    }

    func drawLinePreview(_ ctx: CGContext) {
        if !lining { return }
        let g = geometry
        ctx.saveGState()
        ctx.setStrokeColor(cgColor(tone(lineHl ? highlighterColor : penColor)))
        ctx.setLineWidth(max(1.5 * Self.PX, CGFloat(Double(lineHl ? highlighterWidth : penWidth) * g.scale)))
        if lineDotted && !lineHl {
            ctx.setLineWidth(max(1.5 * Self.PX, CGFloat(Double(Dotted.dot(Float(penWidth))) * g.scale)))
            ctx.setLineCap(.round)
            ctx.setLineDash(phase: 0, lengths: [0.01, CGFloat(Double(Dotted.spacing(Float(penWidth))) * g.scale)])
        }
        ctx.move(to: CGPoint(x: sx(Double(lineStartX)), y: sy(Double(lineStartY))))
        ctx.addLine(to: CGPoint(x: sx(Double(lineEnd.0)), y: sy(Double(lineEnd.1))))
        ctx.strokePath()
        ctx.restoreGState()
        if lineAngle { drawAngle(ctx, sx(Double(lineStartX)), sy(Double(lineStartY)), sx(Double(lineEnd.0)), sy(Double(lineEnd.1))) }
    }

    /// The angle between the line being drawn and the level, with its readout.
    func drawAngle(_ ctx: CGContext, _ sx: CGFloat, _ sy: CGFloat, _ ex: CGFloat, _ ey: CGFloat) {
        let len = hypot(ex - sx, ey - sy)
        if len < 16 { return }
        let deg = LineGeometry.angleDeg(Float(sx), Float(sy), Float(ex), Float(ey))
        let r = min(70, len * 0.6)
        ctx.saveGState()
        ctx.setStrokeColor(cgColor(Self.dragColor))
        ctx.setLineWidth(max(1.5 * Self.PX, 2))
        ctx.move(to: CGPoint(x: sx, y: sy))
        ctx.addLine(to: CGPoint(x: sx + max(r * 1.5, 60), y: sy))
        ctx.strokePath()
        ctx.setLineWidth(3)
        let arc = UIBezierPath(arcCenter: CGPoint(x: sx, y: sy), radius: r, startAngle: 0,
                               endAngle: -CGFloat(deg) * .pi / 180, clockwise: false)
        ctx.addPath(arc.cgPath)
        ctx.strokePath()
        let text = NSAttributedString(string: LineGeometry.angleLabel(deg),
                                      attributes: [.font: UIFont.systemFont(ofSize: 17), .foregroundColor: UIColor.white])
        let size = text.size()
        let w = size.width + 28
        let cx = min(max(ex + 24 + w / 2, w / 2 + 8), bounds.width - w / 2 - 8)
        let cy = max(ey - 36, 40)
        ctx.setFillColor(cgColor(0xE632_2B3A))
        ctx.addPath(UIBezierPath(roundedRect: CGRect(x: cx - w / 2, y: cy - 28, width: w, height: 50), cornerRadius: 25).cgPath)
        ctx.fillPath()
        UIGraphicsPushContext(ctx)
        text.draw(at: CGPoint(x: cx - size.width / 2, y: cy - size.height / 2))
        UIGraphicsPopContext()
        ctx.restoreGState()
    }

    /// The dots as the pen draws them, on the screen.
    func drawDottedPreview(_ ctx: CGContext) {
        if !dotting || drawn.isEmpty { return }
        let g = geometry
        let w = Float(penWidth)
        let dot = max(1.5 * Self.PX, CGFloat(Double(Dotted.dot(w)) * g.scale))
        ctx.saveGState()
        if drawn.count == 1 {
            ctx.setFillColor(cgColor(tone(penColor)))
            let x = sx(Double(drawn[0].x)), y = sy(Double(drawn[0].y))
            ctx.fillEllipse(in: CGRect(x: x - dot / 2, y: y - dot / 2, width: dot, height: dot))
        } else {
            ctx.setStrokeColor(cgColor(tone(penColor)))
            ctx.setLineWidth(dot)
            ctx.setLineCap(.round)
            ctx.setLineDash(phase: 0, lengths: [0.01, CGFloat(Double(Dotted.spacing(w)) * g.scale)])
            for (k, p) in drawn.enumerated() {
                let pt = CGPoint(x: sx(Double(p.x)), y: sy(Double(p.y)))
                if k == 0 { ctx.move(to: pt) } else { ctx.addLine(to: pt) }
            }
            ctx.strokePath()
        }
        ctx.restoreGState()
    }

    /// The clean line or shape a held pen snapped to, drawn until the pen lifts.
    func drawSnapPreview(_ ctx: CGContext) {
        guard let pts = snapped else { return }
        ctx.saveGState()
        ctx.setStrokeColor(cgColor(tone(liveColor)))
        ctx.setLineWidth(max(1.5 * Self.PX, CGFloat(Double(liveWidth) * geometry.scale)))
        ctx.setLineJoin(.round)
        ctx.setLineCap(.round)
        for (k, p) in pts.enumerated() {
            let pt = CGPoint(x: sx(Double(p.x)), y: sy(Double(p.y)))
            if k == 0 { ctx.move(to: pt) } else { ctx.addLine(to: pt) }
        }
        ctx.strokePath()
        ctx.restoreGState()
    }

    func drawTextDragPreview(_ ctx: CGContext) {
        if !textDragging { return }
        dragRect(ctx, min(textFromX, textToX), min(textFromY, textToY), max(textFromX, textToX), max(textFromY, textToY), Self.dragColor)
    }

    // ---- The live stroke (its own layer) ----

    /// The stroke the pen is drawing, with the predicted points ahead of it, rendered with the exact same smooth
    /// Bézier ribbon/centerline as finished strokes so there is zero pop when the pen lifts.
    func drawLiveStroke(_ ctx: CGContext) {
        guard stroking, !drawn.isEmpty else { return }
        let pts = drawn + predicted
        let color = tone(liveColor)
        let hl = liveTool == .highlighter
        let hairline = CGFloat(1 / geometry.scale)
        ctx.saveGState()
        ctx.concatenate(toScreen())
        if hl {
            ctx.setLineCap(.round)
            ctx.setLineJoin(.round)
            ctx.setStrokeColor(cgColor(color))
            ctx.setLineWidth(max(CGFloat(liveWidth), hairline))
            ctx.addPath(Self.smoothCenterPath(Self.smoothPoints(pts, minSpacing: max(Float(liveWidth) * 0.04, 0.5))))
            ctx.strokePath()
        } else {
            ctx.setFillColor(cgColor(color))
            ctx.addPath(Self.smoothRibbonPath(pts, baseWidth: Float(liveWidth), minRadius: hairline * 0.5))
            ctx.fillPath()
        }
        ctx.restoreGState()
    }
}

/// A small picture of a page, kept until the page changes or the app goes dark or light.
struct PageShot {
    weak var page: PageModel? // the page it shows: an ObjectIdentifier alone could be a new page at the same address
    let image: UIImage
    let rev: Int
    let dark: Bool
    let bytes: Int
    var used: Int
}

extension InkCanvasView {
    static let SMALL_PAGE_PX: CGFloat = 560 // a page narrower than this (Android pixels) on screen is drawn from its picture
    static let FLY_PAGE_PX: CGFloat = 640 // the same while flying (the picture is 600 wide, so the swap is not seen)
    static let CACHE_PX = 600 // the width of that picture's sheet, in pixels
    static let CACHE_PX_LONG = 360 // the same, for a notebook of over 60 pages
    static let PAGE_PIC_BYTES = 2_200_000 // about what one picture takes (an A4 page at CACHE_PX)
    static let PAGE_CACHE_MIN = 80 * 1024 * 1024
    static let PAGE_CACHE_MAX = 160 * 1024 * 1024
    static let CACHE_S = 0.006 // the most time a frame spends making pictures once it has made one

    /// Draws page [p] whole into a small picture and keeps it (renderCached on Android). Nil for an infinite canvas.
    func renderShot(_ p: PageModel) -> PageShot? {
        let ps = p.page
        guard !ps.infinite, ps.width > 0, ps.height > 0 else { return nil }
        let m = Int(PageGeometry.MARGIN)
        let px = notebook.pages.count > 60 ? Self.CACHE_PX_LONG : Self.CACHE_PX
        let ph = Int(Int64(px) * Int64(ps.height) / Int64(ps.width))
        let w = px + 2 * m, h = ph + 2 * m
        let tmp = PageGeometry(Int(ps.width), Int(ps.height), false, pxPerUnit)
        tmp.fit(w, h) // the page at the picture's size, the margin round it
        let keepActive = active, keepGeometry = geometry
        active = p
        geometry = PageView(tmp, 0.0, 0.0, Int(ps.width), Int(ps.height), false)
        defer { active = keepActive; geometry = keepGeometry }
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1 // one point is one pixel: the picture is only seen small
        let full = UIGraphicsImageRenderer(size: CGSize(width: w, height: h), format: format).image { drawPage($0.cgContext) }
        guard let cg = full.cgImage?.cropping(to: CGRect(x: m, y: m, width: px, height: ph)) else { return nil }
        let shot = PageShot(page: p, image: UIImage(cgImage: cg), rev: p.revision, dark: darkPage, bytes: px * ph * 4, used: shotTick)
        pageShots[ObjectIdentifier(p)] = shot
        // Room for a picture of every page (a long notebook would otherwise throw pictures out as fast as it made them), within limits.
        let cap = min(max(notebook.pages.count * Self.PAGE_PIC_BYTES, Self.PAGE_CACHE_MIN), Self.PAGE_CACHE_MAX)
        var total = pageShots.values.reduce(0) { $0 + $1.bytes }
        while total > cap, let oldest = pageShots.min(by: { $0.value.used < $1.value.used }), oldest.key != ObjectIdentifier(p) {
            total -= oldest.value.bytes
            pageShots[oldest.key] = nil
        }
        return shot
    }
}
