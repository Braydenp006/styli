// Untested: written on Linux from InkCanvasView.kt's finger scrolling and zooming; not compiled or run until it is built on a Mac.
import UIKit
import StyliKit

/// A fraction from 0 to 1 over [duration] seconds, each display frame (Android's ValueAnimator).
final class CanvasAnimator: NSObject {
    private var link: CADisplayLink?
    private var start: CFTimeInterval = 0
    private let duration: CFTimeInterval
    private let update: (Double) -> Void
    private let end: (() -> Void)?

    init(duration: CFTimeInterval, update: @escaping (Double) -> Void, end: (() -> Void)? = nil) {
        self.duration = duration; self.update = update; self.end = end
        super.init()
    }

    var isRunning: Bool { link != nil }

    func run() {
        // Reduce Motion: jump to the end at once, as Android's ValueAnimator does when animations are removed.
        if StyA11y.calm { update(1); end?(); return }
        start = CACurrentMediaTime()
        let l = CADisplayLink(target: self, selector: #selector(tick(_:)))
        l.add(to: .main, forMode: .common)
        link = l
    }

    @objc private func tick(_ l: CADisplayLink) {
        let f = min(1, (CACurrentMediaTime() - start) / duration)
        update(f)
        if f >= 1 { link?.invalidate(); link = nil; end?() }
    }

    /// Stops where it is; the end is not run (as Android's cancel runs no update).
    func cancel() { link?.invalidate(); link = nil }

    /// AccelerateDecelerateInterpolator.
    static func ease(_ f: Double) -> Double { cos((f + 1) * Double.pi) / 2 + 0.5 }

    /// OvershootInterpolator with [tension].
    static func overshoot(_ f0: Double, _ tension: Double) -> Double { let f = f0 - 1; return f * f * ((tension + 1) * f + tension) + 1 }
}

extension InkCanvasView {
    // ---- Two fingers pan and zoom; one finger pans (moving on Android) ----

    /// The middle of the fingers on the glass and how far apart they are on average.
    func fingerCentre() -> (CGPoint, CGFloat) {
        if fingers.isEmpty { return (CGPoint(x: lastX, y: lastY), 0) }
        let pts = fingers.map { $0.location(in: self) }
        let cx = pts.map { $0.x }.reduce(0, +) / CGFloat(pts.count), cy = pts.map { $0.y }.reduce(0, +) / CGFloat(pts.count)
        let span = pts.count < 2 ? 0 : pts.map { hypot($0.x - cx, $0.y - cy) }.reduce(0, +) / CGFloat(pts.count)
        return (CGPoint(x: cx, y: cy), span)
    }

    /// A finger came or went: the middle moves, and the page must not jump with it.
    func fingersChanged() {
        let (c, span) = fingerCentre()
        lastX = c.x; lastY = c.y; lastSpan = span
        // A finger came down: seen from afar, one that stays put a moment lifts the page under it.
        if fingers.count > carrying.fingerCount, let t = fingers.last { armCarry(t.location(in: self)) }
        carrying.fingerCount = fingers.count
    }

    /// [size] is how wide the last finger to lift was (see [touchSize]).
    func moving(_ phase: Phase, _ event: UIEvent?, size: Float = 0) {
        if !gestureActive || viewLocked { if phase != .move { gestureActive = false }; return }
        // A page is lifted: every touch moves it, and letting go drops it (no pan, tap or palm undo meanwhile).
        if carrying.page != nil {
            let gone = event?.touches(for: self)?.first { $0.phase == .ended || $0.phase == .cancelled }
            let at = gone?.location(in: self) ?? fingerCentre().0
            _ = carryTouch(phase == .up ? .ended : phase == .cancel ? .cancelled : .moved, at)
            return
        }
        let now = event?.timestamp ?? ProcessInfo.processInfo.systemUptime
        switch phase {
        case .move:
            let (c, span) = fingerCentre()
            if fingers.count > 1 {
                pinched = true
                gridCell = nil
                if lastSpan > 0 && span > 0 { geometry.zoomBy(Double(span / lastSpan), Double(c.x), Double(c.y)) }
            }
            var dx = Double(c.x - lastX), dy = Double(c.y - lastY)
            moveTotal += hypot(dx, dy)
            // A finger that moves is not holding a page still: it is scrolling.
            if carrying.hold != nil && moveTotal >= Double(Self.TAP_PX) * 1.5 { carrying.cancelHold() }
            // On a locked grid the first few pixels only say which way the finger means to go, and the whole move then goes that way.
            var held = false
            if gridCell != nil && gridAxis == nil {
                gridDx += dx; gridDy += dy
                if max(abs(gridDx), abs(gridDy)) < Self.AXIS_SLOP_PX {
                    held = true
                } else {
                    gridAxis = abs(gridDy) >= abs(gridDx) ? .v : .h
                    dx = gridDx; dy = gridDy
                }
            }
            if !held {
                let (leftX, leftY) = pan(dx, dy)
                slid += abs(dx) + (gridCell != nil ? abs(dy) : 0.0)
                // One finger on a locked grid that runs past the end of the row or column pulls towards the page to add.
                if gridCell != nil && fingers.count == 1 {
                    pullX = PageTurn.pull(pullX, dx, leftX)
                    pullY = PageTurn.pull(pullY, dy, leftY)
                    let (drawX, drawY) = PageTurn.dominant(pullX, pullY)
                    pullDrawX = drawX
                    pullDrawY = drawY
                    let reached = PageTurn.direction(pullX, pullY).map { PageTurn.decide($0.1 / pxPerUnit) == .add } ?? false
                    if !reached {
                        pullReachedAt = 0
                    } else if pullReachedAt == 0 {
                        pullReachedAt = CACurrentMediaTime()
                        // Redraw when the pull is armed: the hint's words change from holding to releasing.
                        DispatchQueue.main.asyncAfter(deadline: .now() + Self.PULL_HOLD + 0.02) { [weak self] in self?.invalidate() }
                    }
                }
            }
            velocity.append((now, c.x, c.y))
            velocity.removeAll { now - $0.0 > 0.1 } // the last tenth of a second says how fast it was going
            lastX = c.x; lastY = c.y; lastSpan = span
            invalidate()
        case .up:
            carrying.cancelHold()
            let pulled = endPull()
            var glides = false
            if !pulled && !pinched && !palmLifted, let a = velocity.first, let b = velocity.last, b.0 - a.0 > 0.005 {
                glides = startGlide(Double(b.1 - a.1) / (b.0 - a.0), Double(b.2 - a.2) / (b.0 - a.0))
            }
            velocity.removeAll()
            if !glides && !pulled && !pinched && !palmLifted && slid > Double(Self.SLIDE_MIN_PX) { settle() } // otherwise it settles when the glide ends
            let tapped = !pinched && !palmLifted && moveTotal < Double(Self.TAP_PX) * 2.5
            let farAway = layout != nil && !vp.infinite && vp.percent(max(1, Int(work.page.width))) < Self.ZOOMED_OUT_PERCENT
            // Seen from afar: a tap on a page zooms into it (or ticks it while pages are chosen); one on an empty cell shows its plus, and one on that plus adds a page.
            if tapped && farAway { tapFromAfar(lastX, lastY) }
            // Two deliberate finger taps fire the programmable double-tap gesture right away (never blocked by PEN_QUIET_MS,
            // since undoing right after lifting Apple Pencil is the most common case).
            if tapped && !farAway && !palm.tooBig(size) {
                let dist = hypot(lastX - lastTapX, lastY - lastTapY)
                if onDoubleTap != nil && now - lastTapAt <= 0.38 && dist <= 48 {
                    lastTapAt = 0
                    onDoubleTap?(Float(geometry.toPageX(Double(lastX))), Float(geometry.toPageY(Double(lastY))))
                } else {
                    lastTapAt = now; lastTapX = lastX; lastTapY = lastY
                    if now - penSeenAt > Self.PEN_QUIET_MS { tapPicture(lastX, lastY) }
                }
            }
            gestureActive = false
        case .cancel:
            carrying.cancelHold()
            // The whole gesture was a palm: put the view back. UIKit gives no palm flag, so any cancel of every finger counts;
            // a system gesture that takes the touch puts the view back too, which loses nothing.
            if !pinched { undoPalm() }
            pullX = 0.0; pullY = 0.0; pullDrawX = 0.0; pullDrawY = 0.0; pullReachedAt = 0
            velocity.removeAll()
            gestureActive = false
            invalidate()
        }
    }

    // ---- Locked scrolling on a grid: one cell at a time, along a row or a column ----

    /// Whether the scroll is locked to the grid's rows and columns: zoomed in enough to work on one page, not infinite.
    func gridOn() -> Bool {
        layout != nil && scrollMode == .grid && !vp.infinite &&
            (Self.GRID_MIN_PERCENT...Self.GRID_MAX_PERCENT).contains(vp.percent(max(1, Int(work.page.width))))
    }

    /// A finger came down: the cell under the middle of the screen is the one the scroll is locked to.
    func beginGrid() {
        gridCell = gridOn() ? centrePage() : nil
        gridAxis = nil
        gridDx = 0.0
        gridDy = 0.0
        pullAnim?.cancel()
        pullDrawX = 0.0
        pullDrawY = 0.0
        pullReachedAt = 0
    }

    /// How far the view may go along [cell]'s row (so its pages show one after another) or column.
    func gridRange(_ cell: PageModel, _ horizontal: Bool) -> (Double, Double) {
        guard let l = layout else { return (0.0, 0.0) }
        let spans = notebook.run(cell, horizontal).map { p -> (Double, Double) in
            let o = l.origin(p)
            return horizontal ? (o.0, Double(p.page.width)) : (o.1, Double(p.page.height))
        }
        return PageSnap.range(horizontal ? Int(bounds.width) : Int(bounds.height), vp.scale, spans, PageGeometry.MARGIN)
    }

    /// Moves [t] by [d] but stays within [lo] and [hi]; a move that pushes past an end is only allowed back from it.
    func softClamp(_ t: Double, _ d: Double, _ lo: Double, _ hi: Double) -> Double {
        if t < lo { return d > 0 ? min(t + d, hi) : t }
        if t > hi { return d < 0 ? max(t + d, lo) : t }
        return min(max(t + d, lo), hi)
    }

    /// Moves the surface; what is left over is what it could not move (an edge, or the end of the cell's row or column).
    func pan(_ dx: Double, _ dy: Double) -> (Double, Double) {
        guard let cell = gridCell else { return geometry.panBy(dx, dy) }
        guard let axis = gridAxis else { return (0.0, 0.0) } // the finger has not said which way yet
        let ax = axis == .h ? dx : 0.0, ay = axis == .v ? dy : 0.0
        let (x0, x1) = gridRange(cell, true), (y0, y1) = gridRange(cell, false)
        let nx = softClamp(vp.tx, ax, x0, x1), ny = softClamp(vp.ty, ay, y0, y1)
        let fromX = vp.tx, fromY = vp.ty
        vp.slideBy(nx - fromX, ny - fromY)
        return (ax - (vp.tx - fromX), ay - (vp.ty - fromY))
    }

    // ---- Pulling past the end of a row or column adds a page (InkCanvasView.kt's endPull) ----

    /// Has the pull gone far enough, and been held there long enough, to add a page on letting go?
    func pullArmed() -> Bool { pullReachedAt != 0 && CACurrentMediaTime() - pullReachedAt >= Self.PULL_HOLD }

    /// Lets go of a pull: adds a page if it was long enough, beside the last page of the row or column being scrolled, on
    /// the side that was pulled. True if it was a real pull (as long as it needs to be), which ends the scroll there.
    func endPull() -> Bool {
        let pull = PageTurn.direction(pullX, pullY)
        let (shiftX, shiftY) = PageTurn.dominant(pullX, pullY)
        pullX = 0.0; pullY = 0.0
        var added = false
        let armed = pullArmed()
        pullReachedAt = 0
        if let (dir, px) = pull, let cell = gridCell, layout != nil, armed, PageTurn.decide(px / pxPerUnit) == .add {
            finishText()
            let before = layout?.origin(cell)
            let tx = vp.tx, ty = vp.ty
            let current = notebook.current
            if (try? notebook.add(notebook.end(cell, dir), dir)) != nil {
                // The view stays on the page it was on, as the pull left it, then slides to show the edge of the new one.
                try? notebook.go(current)
                rebuildLayout(false)
                keepView(cell, before, tx, ty, shiftX * Self.PULL_SHIFT, shiftY * Self.PULL_SHIFT)
                peek(cell, before, tx, ty, dir)
                added = true
                onChanged?()
            }
        }
        // The shift the pull showed goes away smoothly (when a page was added it moved into the scroll itself).
        pullAnim?.cancel()
        if added || (pullDrawX == 0.0 && pullDrawY == 0.0) { pullDrawX = 0.0; pullDrawY = 0.0 } else {
            let fx = pullDrawX, fy = pullDrawY
            let a = CanvasAnimator(duration: 0.22, update: { [weak self] f in
                let k = 1 - CanvasAnimator.ease(f)
                self?.pullDrawX = fx * k; self?.pullDrawY = fy * k
                self?.invalidate()
            })
            pullAnim = a
            a.run()
        }
        invalidate()
        return pull.map { $0.1 / pxPerUnit >= PageTurn.PULL } ?? false
    }

    /// Puts the view back where it was over [keep] after the pages moved: [before] was its corner then, at offset (tx, ty).
    func keepView(_ keep: PageModel, _ before: (Double, Double)?, _ tx: Double, _ ty: Double, _ extraX: Double, _ extraY: Double) {
        guard let before, let after = layout?.origin(keep) else { return }
        vp.offsetTo(tx - (after.0 - before.0) * vp.scale + extraX, ty - (after.1 - before.1) * vp.scale + extraY)
    }

    /// Slides the view a little towards the page just added in direction [dir], so its edge shows.
    func peek(_ cell: PageModel, _ before: (Double, Double)?, _ tx: Double, _ ty: Double, _ dir: Dir) {
        guard let before, let after = layout?.origin(cell) else { return }
        let s = vp.scale
        let baseX = tx - (after.0 - before.0) * s, baseY = ty - (after.1 - before.1) * s
        let gap = Double(NotebookLayout.GAP) * s
        let toX = baseX - Double(dir.dCol) * (gap + Self.PEEK * Double(bounds.width))
        let toY = baseY - Double(dir.dRow) * (gap + Self.PEEK * Double(bounds.height))
        let fromX = vp.tx, fromY = vp.ty
        animator?.cancel()
        let a = CanvasAnimator(duration: 0.32, update: { [weak self] f in
            guard let self else { return }
            let e = CanvasAnimator.ease(f)
            self.vp.offsetTo(fromX + (toX - fromX) * e, fromY + (toY - fromY) * e)
            self.invalidate()
        })
        animator = a
        a.run()
    }

    /// Once the pull is long enough to count, the selection mark's hexagon appears and fills with honey while it is
    /// held; at full it shows a plus, the page letting go will add.
    func drawPullHint(_ ctx: CGContext) {
        guard let (dir, px) = PageTurn.direction(pullX, pullY), gridCell != nil, layout != nil, PageTurn.decide(px / pxPerUnit) == .add else { return }
        let progress = pullReachedAt == 0 ? 0 : min(max((CACurrentMediaTime() - pullReachedAt) / InkCanvasView.PULL_HOLD, 0), 1)
        let r: CGFloat = 28
        let cx: CGFloat = dir == .left ? r + 24 : dir == .right ? bounds.width - r - 24 : bounds.midX
        let cy: CGFloat = dir == .up ? safeAreaInsets.top + 88 + r : dir == .down ? bounds.height - safeAreaInsets.bottom - 96 - r : bounds.midY
        let hex = CGMutablePath()
        for i in 0..<6 {
            let a = (-90.0 + 60.0 * Double(i)) * .pi / 180
            let p = CGPoint(x: cx + r * CGFloat(cos(a)), y: cy + r * CGFloat(sin(a)))
            if i == 0 { hex.move(to: p) } else { hex.addLine(to: p) }
        }
        hex.closeSubpath()
        let honey = UIColor(red: 0xE6 / 255.0, green: 0xA2 / 255.0, blue: 0x1E / 255.0, alpha: 1)
        let onHoney = UIColor(red: 0x1F / 255.0, green: 0x16 / 255.0, blue: 0, alpha: 1)
        ctx.setFillColor(UIColor.systemBackground.withAlphaComponent(0.85).cgColor)
        ctx.addPath(hex)
        ctx.fillPath()
        let p = CGFloat(progress)
        if p > 0 {
            ctx.saveGState()
            ctx.addPath(hex)
            ctx.clip()
            ctx.setFillColor(honey.cgColor)
            ctx.fill(CGRect(x: cx - r, y: cy + r - 2 * r * p, width: 2 * r, height: 2 * r * p))
            ctx.restoreGState()
        }
        ctx.addPath(hex)
        ctx.setStrokeColor(honey.cgColor)
        ctx.setLineWidth(2.5)
        ctx.setLineJoin(.round)
        ctx.strokePath()
        if p >= 1 {
            ctx.setStrokeColor(onHoney.cgColor)
            ctx.setLineWidth(2.8)
            ctx.setLineCap(.round)
            let arm = r * 0.36
            ctx.beginPath()
            ctx.move(to: CGPoint(x: cx - arm, y: cy)); ctx.addLine(to: CGPoint(x: cx + arm, y: cy))
            ctx.move(to: CGPoint(x: cx, y: cy - arm)); ctx.addLine(to: CGPoint(x: cx, y: cy + arm))
            ctx.strokePath()
        } else {
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.016) { [weak self] in self?.setNeedsDisplay() } // the honey climbs to full
        }
    }

    /// A finger tap at the screen point: if it lands on a picture or chart (the topmost), it is selected with the lasso.
    func tapPicture(_ sx: CGFloat, _ sy: CGFloat) {
        let wx = vp.toPageX(Double(sx)), wy = vp.toPageY(Double(sy))
        let l = layout
        guard let page = l == nil ? work : l!.pageAt(wx, wy) else { return }
        let (ox, oy) = l?.origin(page) ?? (0.0, 0.0)
        let px = Float(wx - ox), py = Float(wy - oy)
        guard let id = page.order.reversed().first(where: { page.pictureOf($0)?.contains(px, py) == true || page.chartOf($0)?.contains(px, py) == true }) else { return }
        if page !== work { becomeWork(page) }
        selectOnly(id)
    }

    // ---- The glide after a finger lets go ----

    /// Lets the scroll carry on after the finger lets go, at the speed it had. False if it was too slow.
    func startGlide(_ vx: Double, _ vy: Double) -> Bool {
        glideLanded = false
        var vx = vx, vy = vy
        // On a locked grid the glide keeps to its axis, and is aimed at the next page along it.
        if let cell = gridCell {
            let l = layout
            let tau = Fling.TAU * scrollIntensity
            switch gridAxis {
            case .h:
                vy = 0.0
                if let l = l {
                    let spans = notebook.run(centrePage() ?? cell, true).map { p -> (Double, Double) in
                        (l.origin(p).0, Double(p.page.width))
                    }
                    let w = Double(bounds.width)
                    let to = PageSnap.target(vp.tx + vx * tau, vp.scale, Int(bounds.width), spans, PageGeometry.MARGIN, PageSnap.LAND * w)
                    let landed = Fling.landing(vp.tx, vx, tau, to)
                    glideLanded = landed != vx
                    vx = landed
                }
            case .v:
                vx = 0.0
                if let l = l {
                    let spans = notebook.run(centrePage() ?? cell, false).map { p -> (Double, Double) in
                        (l.origin(p).1, Double(p.page.height))
                    }
                    let h = Double(bounds.height)
                    let to = PageSnap.target(vp.ty + vy * tau, vp.scale, Int(bounds.height), spans, PageGeometry.MARGIN, PageSnap.LAND * h)
                    let landed = Fling.landing(vp.ty, vy, tau, to)
                    glideLanded = landed != vy
                    vy = landed
                }
            case nil:
                return false
            }
        }
        guard let f = Fling.start(vx, vy, scrollIntensity) else { return false }
        glide = f
        glideAt = CACurrentMediaTime()
        let link = CADisplayLink(target: self, selector: #selector(glideStep(_:)))
        link.add(to: .main, forMode: .common)
        glideLink = link
        return true
    }

    @objc func glideStep(_ link: CADisplayLink) {
        guard let f = glide else { link.invalidate(); glideLink = nil; return }
        let now = CACurrentMediaTime()
        let dt = min(max(now - glideAt, 0), 0.1)
        glideAt = now
        let (dx, dy) = f.step(dt)
        let (leftX, leftY) = pan(dx, dy)
        if abs(leftX) > abs(dx) * 0.5 + 0.01 { f.stopX() } // the page met an edge (or has no room that way)
        if abs(leftY) > abs(dy) * 0.5 + 0.01 { f.stopY() }
        invalidate()
        if f.done {
            glide = nil
            link.invalidate()
            glideLink = nil
            if slid > Double(Self.SLIDE_MIN_PX) && !pinched && !glideLanded { settle() }
        }
    }

    /// Stops any glide or settle in progress (a touch catches the page; a new layout makes them stale).
    func stopGlide() {
        glide = nil
        glideLink?.invalidate()
        glideLink = nil
        animator?.cancel()
    }

    /// After a scroll, a page slides the last bit sideways into place if one is close (see [PageSnap]);
    /// on a locked grid it slides up and down onto one too.
    func settle() {
        guard let l = layout else { return }
        if vp.percent(max(1, Int(work.page.width))) < Self.GRID_MIN_PERCENT { return } // zoomed out to see several pages: the scroll is free
        let surface = vp
        let cell = gridOn() ? centrePage() : nil
        let w = Double(bounds.width), h = Double(bounds.height)
        let columns = cell == nil ? l.columns : notebook.run(cell!, true).map { p -> (Double, Double) in (l.origin(p).0, Double(p.page.width)) }
        let toX = PageSnap.target(surface.tx, surface.scale, Int(bounds.width), columns, PageGeometry.MARGIN, PageSnap.RANGE * w)
        let toY = cell == nil ? nil : PageSnap.target(surface.ty, surface.scale, Int(bounds.height),
            notebook.run(cell!, false).map { p -> (Double, Double) in (l.origin(p).1, Double(p.page.height)) },
            PageGeometry.MARGIN, PageSnap.RANGE_Y * h)
        if toX == nil && toY == nil { return }
        let fromX = surface.tx, fromY = surface.ty
        animator?.cancel()
        let a = CanvasAnimator(duration: 0.28, update: { [weak self] f in
            let e = CanvasAnimator.ease(f)
            surface.slideBy(toX == nil ? 0.0 : fromX + (toX! - fromX) * e - surface.tx,
                            toY == nil ? 0.0 : fromY + (toY! - fromY) * e - surface.ty)
            self?.invalidate()
        })
        animator = a
        a.run()
    }

    // ---- Flying to a page, to the overview, and fitting ----

    func zoomIntoPage(_ p: PageModel) {
        if p !== work { becomeWork(p) }
        flyTo(p)
    }

    /// Moves the view to show [p] fitted to the width of the screen, in one smooth "fly" (the zoom changes by the same
    /// factor each moment, so it feels even, while the page glides to its place and lands with a small overshoot).
    /// Flies to [p]; [edgeToEdge] fills the screen's width with the page, its top against the toolbar, with no margin round it (Fit to screen).
    func flyTo(_ p: PageModel, edgeToEdge: Bool = false) {
        guard let l = layout else { return }
        stopGlide()
        flyTarget = p
        let w = Double(bounds.width), h = Double(bounds.height)
        let (ox, oy) = l.origin(p)
        let pw = Double(p.page.width), ph = Double(p.page.height)
        let s1 = edgeToEdge ? w / max(1, pw) : vp.fitScale(max(1, Int(p.page.width)))
        func place(_ size: Double, _ view: Double, _ origin: Double) -> Double {
            size * s1 + 2 * PageGeometry.MARGIN <= view ? (view - size * s1) / 2 - origin * s1 : PageGeometry.MARGIN - origin * s1
        }
        let tx1 = edgeToEdge ? -ox * s1 : place(pw, w, ox), ty1 = edgeToEdge ? -oy * s1 : place(ph, h, oy)
        // The page's own middle travels from where it is on the screen to the middle of where it will be.
        let cx = ox + pw / 2, cy = oy + ph / 2
        let s0 = vp.scale
        let px0 = vp.tx + cx * s0, py0 = vp.ty + cy * s0
        let px1 = tx1 + cx * s1, py1 = ty1 + cy * s1
        let surface = vp
        let a = CanvasAnimator(duration: 0.52, update: { [weak self] f in
            let e = CanvasAnimator.overshoot(CanvasAnimator.ease(f), 0.9)
            let s = s0 * pow(s1 / s0, e)
            surface.viewTo(s, px0 + (px1 - px0) * e - cx * s, py0 + (py1 - py0) * e - cy * s)
            self?.invalidate()
        }, end: { [weak self] in surface.viewTo(s1, tx1, ty1); self?.invalidate() })
        animator = a
        a.run()
    }

    /// Zooms out, centred, until every page is in view: one smooth move, with no page becoming the working page.
    func overview() {
        guard let l = layout else { return }
        stopGlide()
        flyTarget = nil
        let w = Double(bounds.width), h = Double(bounds.height)
        let s1 = vp.overviewScale()
        let cx = Double(l.worldW) / 2, cy = Double(l.worldH) / 2
        let s0 = vp.scale
        // The point in the middle of the screen travels to the middle of the whole surface, in step with the zoom.
        let c0x = (w / 2 - vp.tx) / s0, c0y = (h / 2 - vp.ty) / s0
        let surface = vp
        let a = CanvasAnimator(duration: 0.38, update: { [weak self] f in
            let e = CanvasAnimator.ease(f)
            let s = s0 * pow(s1 / s0, e)
            let u = s1 == s0 ? e : (1 / s - 1 / s0) / (1 / s1 - 1 / s0)
            surface.viewTo(s, w / 2 - (c0x + (cx - c0x) * u) * s, h / 2 - (c0y + (cy - c0y) * u) * s)
            self?.invalidate()
        }, end: { [weak self] in surface.viewTo(s1, (w - Double(l.worldW) * s1) / 2, (h - Double(l.worldH) * s1) / 2); self?.invalidate() })
        animator = a
        a.run()
    }

    /// Fits the page in the middle of the screen to its width and centres it (a canvas goes back to real size).
    func fitToScreen() {
        stopGlide()
        if vp.infinite { vp.zoomBy(vp.fitScale() / vp.scale, Double(bounds.width) / 2, Double(bounds.height) / 2); invalidate(); return }
        guard let p = centrePage() else { return }
        if p !== work { becomeWork(p) }
        flyTo(p, edgeToEdge: true)
    }
}
