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
    }

    /// [size] is how wide the last finger to lift was (see [touchSize]).
    func moving(_ phase: Phase, _ event: UIEvent?, size: Float = 0) {
        if !gestureActive || viewLocked { if phase != .move { gestureActive = false }; return }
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
                _ = pan(dx, dy)
                slid += abs(dx) + (gridCell != nil ? abs(dy) : 0.0)
            }
            velocity.append((now, c.x, c.y))
            velocity.removeAll { now - $0.0 > 0.1 } // the last tenth of a second says how fast it was going
            lastX = c.x; lastY = c.y; lastSpan = span
            invalidate()
        case .up:
            var glides = false
            if !pinched && !palmLifted, let a = velocity.first, let b = velocity.last, b.0 - a.0 > 0.005 {
                glides = startGlide(Double(b.1 - a.1) / (b.0 - a.0), Double(b.2 - a.2) / (b.0 - a.0))
            }
            velocity.removeAll()
            if !glides && !pinched && !palmLifted && slid > Double(Self.SLIDE_MIN_PX) { settle() } // otherwise it settles when the glide ends
            let tapped = !pinched && !palmLifted && moveTotal < Double(Self.TAP_PX) * 1.5
            let farAway = layout != nil && !vp.infinite && vp.percent(max(1, Int(work.page.width))) < Self.ZOOMED_OUT_PERCENT
            // Seen from afar: a tap on a page zooms into it (or ticks it while pages are chosen); one on an empty cell shows its plus, and one on that plus adds a page.
            if tapped && farAway { tapFromAfar(lastX, lastY) }
            // A clean finger tap on a picture (not seen from afar, not a palm, not just after the pen) selects it.
            if tapped && !farAway && now - penSeenAt > Self.PEN_QUIET_MS && !palm.tooBig(size) { tapPicture(lastX, lastY) }
            gestureActive = false
        case .cancel:
            // The whole gesture was a palm: put the view back. UIKit gives no palm flag, so any cancel of every finger counts;
            // a system gesture that takes the touch puts the view back too, which loses nothing.
            if !pinched { undoPalm() }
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
    func flyTo(_ p: PageModel) {
        guard let l = layout else { return }
        stopGlide()
        flyTarget = p
        let w = Double(bounds.width), h = Double(bounds.height)
        let s1 = vp.fitScale(max(1, Int(p.page.width)))
        let (ox, oy) = l.origin(p)
        let pw = Double(p.page.width), ph = Double(p.page.height)
        func place(_ size: Double, _ view: Double, _ origin: Double) -> Double {
            size * s1 + 2 * PageGeometry.MARGIN <= view ? (view - size * s1) / 2 - origin * s1 : PageGeometry.MARGIN - origin * s1
        }
        let tx1 = place(pw, w, ox), ty1 = place(ph, h, oy)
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
        flyTo(p)
    }
}
