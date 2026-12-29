// Untested: written on Linux from InkCanvasView.kt's laser, ruler, paint bucket and connector code; not compiled or run until it is built on a Mac.
import UIKit
import StyliKit

extension InkCanvasView {
    static let CONNECT_SNAP: Float = 500 // a connector end this close (5 mm) to the middle of a side lands on it
    static let CONNECT_REACH: Float = 600 // a pen this close (6 mm) to a shape aims a connector at it

    /// One millimetre on the screen, in points.
    var mmPt: Float { Float(Self.POINTS_PER_INCH / 25.4) }

    // ---- Laser pointer: a red dot that follows the pen and fades. Nothing is stored. ----

    func laserTo(_ t: UITouch, _ event: UIEvent?) {
        for s in samples(t, event) {
            let p = s.location(in: self)
            laserTrail.add(Float(p.x), Float(p.y), ms(s.timestamp))
        }
        invalidate()
    }

    func laser(_ phase: Phase, _ t: UITouch, _ event: UIEvent?) {
        switch phase {
        case .move: laserTo(t, event)
        case .up, .cancel:
            lasering = false
            laserTrail.lift()
            invalidate()
        }
    }

    func drawLaser(_ ctx: CGContext) {
        let now = ms(ProcessInfo.processInfo.systemUptime) // the clock UITouch.timestamp counts on
        laserTrail.prune(now)
        if laserTrail.isEmpty { return }
        ctx.saveGState()
        ctx.setLineCap(.round)
        var prev: LaserDot?
        for d in laserTrail.alive(now) {
            let c = UIColor(red: 1, green: 0, blue: 0, alpha: CGFloat(d.alpha)).cgColor
            let w = CGFloat(8 * d.alpha + 2) * Self.PX
            ctx.setStrokeColor(c)
            ctx.setFillColor(c)
            ctx.setLineWidth(w)
            if d.joined, let p = prev {
                ctx.move(to: CGPoint(x: CGFloat(p.x), y: CGFloat(p.y)))
                ctx.addLine(to: CGPoint(x: CGFloat(d.x), y: CGFloat(d.y)))
                ctx.strokePath()
            } else {
                ctx.fillEllipse(in: CGRect(x: CGFloat(d.x) - w / 2, y: CGFloat(d.y) - w / 2, width: w, height: w))
            }
            prev = d
        }
        ctx.restoreGState()
        // Keeps fading until it is gone (postInvalidateOnAnimation on Android).
        DispatchQueue.main.asyncAfter(deadline: .now() + .milliseconds(16)) { [weak self] in self?.invalidate() }
    }

    // ---- Ruler: lies on the screen (in points); a pen stroke that starts at its edge runs straight along it. Not saved or synced. ----

    /// How close (on screen) the pen must land to a ruler edge to be drawn along it: 8 mm.
    var rulerReach: Float { mmPt * 8 }

    func toggleRuler() {
        if ruler != nil { ruler = nil } else {
            let perCm = mmPt * 10
            ruler = Ruler(Float(bounds.width / 2), Float(bounds.height / 3), 0, min(20 * perCm, Float(bounds.width) * 0.9), 1.5 * perCm)
        }
        rulerFingers.removeAll()
        rulerLast.removeAll()
        invalidate()
    }

    /// A finger landing on the ruler takes hold of it (instead of scrolling the page). True if it did.
    func rulerGrab(_ t: UITouch) -> Bool {
        if rulerFingers.contains(where: { $0 === t }) { return true } // asked twice about one touch
        guard let r = ruler, !isPen(t), !gestureActive, rulerFingers.count < 2 else { return false }
        let p = t.location(in: self)
        if !r.contains(Float(p.x), Float(p.y)) { return false }
        if palm.tooBig(touchSize(t)) { return false } // a palm does not take the ruler (a finger may, even while writing)
        rulerFingers.append(t)
        rulerLast[ObjectIdentifier(t)] = p
        return true
    }

    /// Moves and turns the ruler with the fingers holding it.
    func moveRuler() {
        guard let r = ruler, !rulerFingers.isEmpty else { return }
        let now = rulerFingers.map { $0.location(in: self) }
        let old = rulerFingers.map { rulerLast[ObjectIdentifier($0)] ?? $0.location(in: self) }
        if now.count == 2 {
            r.follow(Float(old[0].x), Float(old[0].y), Float(old[1].x), Float(old[1].y), Float(now[0].x), Float(now[0].y), Float(now[1].x), Float(now[1].y))
        } else {
            r.move(Float(now[0].x - old[0].x), Float(now[0].y - old[0].y))
        }
        for (k, t) in rulerFingers.enumerated() { rulerLast[ObjectIdentifier(t)] = now[k] }
        invalidate()
    }

    /// Lets go of the ruler with the fingers in [gone]; true if any of them held it.
    func releaseRuler(_ gone: Set<UITouch>) -> Bool {
        let held = rulerFingers.filter { t in gone.contains { $0 === t } }
        if held.isEmpty { return false }
        rulerFingers.removeAll { t in held.contains { $0 === t } }
        for t in held { rulerLast[ObjectIdentifier(t)] = nil }
        return true
    }

    /// A pen at the ruler's edge with the pen, highlighter or dotted pen starts a line along it. True if it did.
    func startRuling(_ t: UITouch) -> Bool {
        guard let rl = ruler, tool == .pen || tool == .highlighter || tool == .dotted else { return false }
        let p = t.location(in: self)
        let side = rl.edgeNear(Float(p.x), Float(p.y), rulerReach)
        if side == 0 { return false }
        let (sx, sy) = rl.onEdge(Float(p.x), Float(p.y), side)
        ruling = true
        rulerSide = side
        lineHl = tool == .highlighter
        lineDotted = tool == .dotted
        lining = true
        lineStartX = Float(geometry.toPageX(Double(sx)))
        lineStartY = Float(geometry.toPageY(Double(sy)))
        lineStartMs = t.timestamp
        lineEnd = (lineStartX, lineStartY)
        return true
    }

    /// Where a ruled line's end is for the pen at [t]: along the edge, never snapped to level.
    func ruledEnd(_ t: UITouch) -> (Float, Float)? {
        guard ruling, let rl = ruler else { return nil }
        let p = t.location(in: self)
        let (ex, ey) = rl.onEdge(Float(p.x), Float(p.y), rulerSide)
        return (Float(geometry.toPageX(Double(ex))), Float(geometry.toPageY(Double(ey))))
    }

    func drawRuler(_ ctx: CGContext) {
        guard let r = ruler else { return }
        let c = r.corners()
        ctx.saveGState()
        ctx.move(to: CGPoint(x: CGFloat(c[0].0), y: CGFloat(c[0].1)))
        for p in c.dropFirst() { ctx.addLine(to: CGPoint(x: CGFloat(p.0), y: CGFloat(p.1))) }
        ctx.closePath()
        let body = ctx.path
        ctx.setFillColor(cgColor(0x66B0_BEC5))
        ctx.fillPath()
        if let body = body { ctx.addPath(body) }
        ctx.setStrokeColor(cgColor(0xFF54_6E7A))
        ctx.setLineWidth(2 * Self.PX)
        ctx.strokePath()
        if rulerUnits != .inches { drawTicks(ctx, r, false, -1) }
        if rulerUnits != .metric { drawTicks(ctx, r, true, rulerUnits == .both ? 1 : -1) }
        ctx.restoreGState()
    }

    private func drawTicks(_ ctx: CGContext, _ r: Ruler, _ imperial: Bool, _ side: Int) {
        let inward = (-Float(sin(Double(r.angle))), Float(cos(Double(r.angle)))) // across the ruler, from the top edge to the bottom one
        let sign = Float(-side) // from the edge a tick starts on, inwards
        let font = UIFont.systemFont(ofSize: 24 * Self.PX)
        let attrs: [NSAttributedString.Key: Any] = [.font: font, .foregroundColor: UIColor(cgColor: cgColor(0xFF37_474F))]
        for m in RulerScale.marks(imperial, r.length, geometry.scale) { // the ticks measure the page, so they follow the zoom
            let len = r.thickness * [0.3, 0.22, 0.17, 0.13, 0.1][imperial ? m.rank : [0, 1, 4][m.rank]]
            let (x, y) = r.edgePoint(m.along, side)
            ctx.move(to: CGPoint(x: CGFloat(x), y: CGFloat(y)))
            ctx.addLine(to: CGPoint(x: CGFloat(x + inward.0 * len * sign), y: CGFloat(y + inward.1 * len * sign)))
            ctx.strokePath()
            guard let label = m.label else { continue }
            ctx.saveGState()
            ctx.translateBy(x: CGFloat(x), y: CGFloat(y))
            ctx.rotate(by: CGFloat(r.angle))
            // Android draws from the text's baseline; UIKit from its top.
            let top = sign > 0 ? CGFloat(len) + 4 * Self.PX : -CGFloat(len) - 4 * Self.PX - font.lineHeight
            (label as NSString).draw(at: CGPoint(x: 4 * Self.PX, y: top), withAttributes: attrs)
            ctx.restoreGState()
        }
    }

    // ---- Paint bucket: tap to colour the innermost thing there: a text box (its highlight), a shape, a table cell, a
    // fill made before, or the area closed in by pen strokes. ----

    func bucketGesture(_ phase: Phase) {
        switch phase {
        case .move: break
        case .up, .cancel:
            bucketing = false
            if phase == .up { if clipPlacing.clip != nil { placeAt(bucketX, bucketY) } else { bucketTap(bucketX, bucketY) } } // a waiting clip uses the tap
        }
    }

    func bucketTap(_ px: Float, _ py: Float) {
        let color = bucketColor
        let empty = color >> 24 == 0
        // One thing a tap could colour: how big it is round the tap (the smallest wins), and doing it.
        var options: [(Double, () -> Bool)] = []
        if let t = model.texts.last(where: { $0.contains(px, py, Float(layoutOf($0).height)) }) {
            let h = Double(layoutOf(t).height)
            options.append((Double(t.width) * h, { self.model.setText(t.copy(highlight: color)) }))
        }
        for s in model.shapes where s.contains(px, py) { options.append((shapeArea(s), { self.model.setShape(s.copy(fill: color)) })) }
        if let t = model.tables.last(where: { $0.contains(px, py) }), case let (r, c)? = t.cellAt(px, py) {
            options.append((Double(t.colWidths[c]) * Double(t.rowHeights[r]), { self.model.setTable(t.withCellFill(r, c, color)) }))
        }
        // A fill poured before is recoloured rather than covered; counted a little smaller so it wins over the area it fills.
        for f in model.fills where f.contains(px, py) {
            let area = abs(f.rings.reduce(0.0) { $0 + RegionFill.areaOf($1) })
            options.append((area * 0.8, { empty ? self.model.delete([f.id]) : self.model.setFills([f.copy(color: color)]) }))
        }
        if !empty {
            let pens = model.items.filter { $0.tool == .pen }
            let bounds: Box
            if !geometry.infinite {
                bounds = Box(0, 0, Double(geometry.pageW), Double(geometry.pageH))
            } else {
                let xs = pens.flatMap { $0.pts.map { Double($0.x) } }, ys = pens.flatMap { $0.pts.map { Double($0.y) } }
                bounds = Box(min(Double(px), xs.min() ?? Double(px)) - 1000, min(Double(py), ys.min() ?? Double(py)) - 1000,
                             max(Double(px), xs.max() ?? Double(px)) + 1000, max(Double(py), ys.max() ?? Double(py)) + 1000)
            }
            let paths = pens.map { i in RegionFill.Path(i.pts.map { ($0.x, $0.y) }, Float(i.width)) }
            if let region = RegionFill.find(paths, px, py, bounds, bucketGap) {
                options.append((region.area, { self.model.addFill(color, region.rings) != nil }))
            }
        }
        guard let best = options.min(by: { $0.0 < $1.0 }) else { return }
        if best.1() { changed(true) }
    }

    func shapeArea(_ s: StyliKit.Shape) -> Double {
        switch s.kind {
        case .rect: return Double(s.width) * Double(s.height)
        case .ellipse: return Double.pi / 4 * Double(s.width) * Double(s.height)
        case .polygon: return abs(RegionFill.areaOf(s.vertices.map { ($0.0 * s.width, $0.1 * s.height) }))
        }
    }

    // ---- Connectors: drag from one thing to another with the Connector tool. An end on a shape sticks to it (to the
    // middle of a side when close, else the nearest spot of the outline, or it aims at the other end) and follows it. ----

    /// A free end of a right-angle connector lines up with [other] (the point next to it) when within about 5 mm on screen.
    func snapFree(_ e: End, _ route: Route, _ other: (Float, Float)) -> End {
        if e.shape != nil || route != .elbow { return e }
        let s = Routes.snapPoint((e.x, e.y), [other], Float(Double(Self.SNAP_PX) / geometry.scale))
        return End(nil, 0, s.0, s.1)
    }

    /// Guide lines from a free end to [other] for the ways it lines up with it.
    func freeGuides(_ e: End, _ other: (Float, Float)) -> [ShapeEdit.Guide] {
        if e.shape != nil || (e.x == other.0 && e.y == other.1) { return [] }
        var out: [ShapeEdit.Guide] = []
        if e.x == other.0 { out.append(ShapeEdit.Guide(e.x, e.y, other.0, other.1)) }
        if e.y == other.1 { out.append(ShapeEdit.Guide(e.x, e.y, other.0, other.1)) }
        return out
    }

    /// The end for a pen at the page point: on a shape, or just by one, it sticks to the nearest spot of the outline,
    /// snapping to the middle of a side when that is within 5 mm; on nothing it is free.
    func endAt(_ p: (Float, Float)) -> End {
        guard let shape = model.order.reversed().lazy.compactMap({ self.model.shapeOf($0) }).first(where: { $0.near(p.0, p.1, Self.CONNECT_REACH) }) else {
            return End(nil, 0, p.0, p.1)
        }
        if connectAuto { return End(shape.id, 0, p.0, p.1) }
        var (fx, fy) = shape.nearestOutline(p.0, p.1)
        let (ox, oy) = shape.spot(fx, fy)
        func dist(_ q: (Float, Float)) -> Double { hypot(Double(q.0 - ox), Double(q.1 - oy)) }
        if let best = shape.snapSpots().min(by: { dist(shape.spot($0.0, $0.1)) < dist(shape.spot($1.0, $1.1)) }), dist(shape.spot(best.0, best.1)) <= Double(Self.CONNECT_SNAP) {
            fx = best.0; fy = best.1
        }
        let at = shape.spot(fx, fy)
        return End(shape.id, End.SPOT, at.0, at.1, fx, fy)
    }

    func connectGesture(_ phase: Phase, _ t: UITouch) {
        switch phase {
        case .move:
            connectTo = (pageX(t), pageY(t))
            invalidate()
        case .up, .cancel:
            let c = phase == .cancel ? nil : previewConnector("")
            connecting = false
            guides = []
            if let c = c {
                let (a, b) = c.resolve { self.model.shapeOf($0) }
                // Too short to be a line: a tap makes nothing.
                if hypot(Double(b.0 - a.0), Double(b.1 - a.1)) >= Double(Self.SHAPE_MIN) {
                    let from = c.from.at(a), to = c.to.at(b)
                    _ = model.addConnector { id in
                        Connector(id, from, to, fromHead: c.fromHead, toHead: c.toHead, color: c.color, lineWidth: c.lineWidth, dashed: c.dashed, route: c.route, bend: c.bend)
                    }
                    changed(true)
                }
            }
            invalidate()
        }
    }

    /// The connector the drag so far would make (its ends not yet fixed up to where they land).
    func previewConnector(_ id: String) -> Connector {
        let from = endAt(connectFrom)
        // Drawing a right-angle connector, a free end lines up with the start.
        let to = snapFree(endAt(connectTo), connectorRoute, connectFrom)
        if connecting { guides = freeGuides(to, connectFrom) }
        return Connector(id, from, to, fromHead: connectorFromHead, toHead: connectorToHead, color: penColor, lineWidth: Float(penWidth), dashed: false, route: connectorRoute)
    }

    func drawConnectorPreview(_ ctx: CGContext) {
        if !connecting { return }
        let g = geometry
        let c = previewConnector("")
        let e = c.ends { self.model.shapeOf($0) }
        ctx.saveGState()
        ctx.concatenate(toScreen())
        drawConnectorLine(ctx, c.path { self.model.shapeOf($0) }, c)
        // Ends that will stick to a shape get a ring.
        ctx.setStrokeColor(cgColor(Self.dragColor))
        ctx.setLineWidth(2 * Self.PX / CGFloat(g.scale))
        for (end, p) in [(c.from, e.a), (c.to, e.b)] where end.shape != nil {
            let rr = 8 * Self.PX / CGFloat(g.scale)
            ctx.strokeEllipse(in: CGRect(x: CGFloat(p.0) - rr, y: CGFloat(p.1) - rr, width: 2 * rr, height: 2 * rr))
        }
        ctx.restoreGState()
    }

    // ---- A connector selected on its own: its route, heads and bend points ----

    /// The connector that is selected on its own (as it would be now): it gets handles on its ends and middle instead of a frame.
    func connectorAlone() -> Connector? {
        guard selection.count == 1, let c = model.connectorOf(selection.first!) else { return nil }
        return connPreview.flatMap { $0.id == c.id ? $0 : nil } ?? c
    }

    /// Asks for a bend point: tap the line of the selected connector where it should go. A tap well away from it cancels.
    func addBendPoint() {
        addingBend = connectorAlone() != nil
        invalidate()
    }

    func addBendAt(_ x: Float, _ y: Float) {
        let c = connectorAlone()
        addingBend = false
        invalidate()
        guard let c = c else { return }
        if CGFloat(LassoGeometry.distToPath(x, y, c.path { self.model.shapeOf($0) })) * CGFloat(geometry.scale) > Self.BEND_REACH_PX { return }
        let (n, k) = c.withPointAt({ self.model.shapeOf($0) }, (x, y))
        if model.setConnector(n) { lastVia = k; changed(true) }
    }

    /// Takes away the bend point last touched or added.
    func removeBendPoint() {
        guard let c = connectorAlone(), !c.via.isEmpty else { return }
        let i = min(max(lastVia, 0), c.via.count - 1)
        if model.setConnector(c.withoutPoint(i)) { lastVia = max(0, i - 1); changed(true) }
    }

    /// The route for the selected connectors (a changed route starts with no bend).
    func routeSelected(_ route: Route) {
        let picked = model.connectors.filter { selection.contains($0.id) }
        if picked.isEmpty { return }
        if model.setConnectors(picked.map { $0.copy(route: route, bend: 0) }) { changed(true) }
    }

    /// Heads for the selected connectors (nil leaves one as it is): one undo step.
    func setConnectorHeads(_ from: Arrowhead?, _ to: Arrowhead?) {
        let picked = model.connectors.filter { selection.contains($0.id) }
        if picked.isEmpty { return }
        if model.setConnectors(picked.map { $0.copy(fromHead: from ?? $0.fromHead, toHead: to ?? $0.toHead) }) { changed(true) }
    }

    func drawBendHint(_ ctx: CGContext) {
        if !addingBend { return }
        let text = "Tap the line where the bend point goes" as NSString
        let attrs: [NSAttributedString.Key: Any] = [.font: UIFont.systemFont(ofSize: 15), .foregroundColor: UIColor.white]
        let size = text.size(withAttributes: attrs)
        let w = size.width + 36, h: CGFloat = 52 * Self.PX
        let cy = safeAreaInsets.top + 200 * Self.PX
        let pill = CGRect(x: bounds.midX - w / 2, y: cy - h / 2, width: w, height: h)
        ctx.saveGState()
        ctx.setFillColor(UIColor(white: 0.13, alpha: 0.85).cgColor)
        ctx.addPath(UIBezierPath(roundedRect: pill, cornerRadius: h / 2).cgPath)
        ctx.fillPath()
        text.draw(at: CGPoint(x: pill.midX - size.width / 2, y: pill.midY - size.height / 2), withAttributes: attrs)
        ctx.restoreGState()
    }
}
