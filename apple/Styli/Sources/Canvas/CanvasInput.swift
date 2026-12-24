// Untested: written on Linux from InkCanvasView.kt's onTouchEvent and pen gestures; not compiled or run until it is built on a Mac.
import UIKit
import StyliKit

extension InkCanvasView {
    /// Where a pen gesture is: Android's ACTION_MOVE, ACTION_UP and ACTION_CANCEL.
    enum Phase { case move, up, cancel }

    func isPen(_ t: UITouch) -> Bool { t.type == .pencil }

    /// The pen's points batched into this event (the coalesced touches), oldest first: getHistoricalX on Android.
    func samples(_ t: UITouch, _ event: UIEvent?) -> [UITouch] { event?.coalescedTouches(for: t) ?? [t] }

    /// The pen's pressure from 0 to 1 (1 when the device cannot tell).
    func pressure(_ t: UITouch) -> Float { t.maximumPossibleForce > 0 ? Float(t.force / t.maximumPossibleForce) : 1 }

    func pageX(_ t: UITouch) -> Float { Float(geometry.toPageX(Double(t.preciseLocation(in: self).x))) }
    func pageY(_ t: UITouch) -> Float { Float(geometry.toPageY(Double(t.preciseLocation(in: self).y))) }

    /// Repaints only the screen region around the active stroke (plus its previous bounds) so 120Hz writing stays silky.
    func redrawLiveStroke(clearing: Bool = false) {
        if clearing {
            if !liveDirtyRect.isNull { liveLayer.setNeedsDisplay(liveDirtyRect) }
            else { liveLayer.setNeedsDisplay() }
            liveDirtyRect = .null
            return
        }
        let pts = drawn + predicted
        guard !pts.isEmpty else { redrawLiveStroke(clearing: true); return }
        let g = geometry
        var minX = CGFloat.greatestFiniteMagnitude, minY = CGFloat.greatestFiniteMagnitude
        var maxX = -CGFloat.greatestFiniteMagnitude, maxY = -CGFloat.greatestFiniteMagnitude
        for p in pts {
            let x = CGFloat(g.toScreenX(Double(p.x)))
            let y = CGFloat(g.toScreenY(Double(p.y)))
            if x < minX { minX = x }; if x > maxX { maxX = x }
            if y < minY { minY = y }; if y > maxY { maxY = y }
        }
        let pad = max(CGFloat(Double(liveWidth) * g.scale), 4) + 12
        let cur = CGRect(x: minX - pad, y: minY - pad, width: (maxX - minX) + pad * 2, height: (maxY - minY) + pad * 2).intersection(liveLayer.bounds)
        let dirty = liveDirtyRect.isNull ? cur : liveDirtyRect.union(cur)
        liveDirtyRect = cur
        if !dirty.isNull && !dirty.isEmpty { liveLayer.setNeedsDisplay(dirty) }
    }

    /// A point kept on a fixed page (on an infinite canvas it is left alone).
    func onPage(_ x: Float, _ y: Float) -> (Float, Float) {
        geometry.infinite ? (x, y) : (min(max(x, 0), Float(geometry.pageW)), min(max(y, 0), Float(geometry.pageH)))
    }

    var penBusy: Bool { stroking || snapped != nil || erasing || lassoing || lining || shaping || dotting || textTapping || tabling || charting || lasering || bucketing || connecting }

    /// UIKit's times (seconds since the device started) in milliseconds, as [PalmGuard] takes them (Android's eventTime).
    func ms(_ t: TimeInterval) -> Int { Int(t * 1000) }

    /// How wide a touch is, in points (Android's touch major is a diameter; UIKit gives a radius). 0 when it reports none.
    func touchSize(_ t: UITouch) -> Float { Float(t.majorRadius * 2) }

    /// The pen came into hover range, moved there, or left it (dispatchHoverEvent on Android).
    @objc func penHovered(_ g: UIHoverGestureRecognizer) {
        let now = ms(ProcessInfo.processInfo.systemUptime) // the clock UITouch.timestamp counts on
        switch g.state {
        case .began, .changed: palm.penHover(true, now)
        case .ended, .cancelled, .failed: palm.penHover(false, now)
        default: break
        }
    }

    /// Puts the view back where it was before a finger that turned out to be the palm moved it.
    func undoPalm() {
        if palmView !== vp { return } // the surface was laid out again since: nothing to go back to
        stopGlide()
        velocity.removeAll()
        vp.viewTo(palmScale, palmTx, palmTy)
        invalidate()
    }

    // ---- UIKit touches: the pen draws and fingers move the page (onTouchEvent) ----

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) {
        if eyedropperOn, let t = touches.first { eyedropperTouch(.began, t.location(in: self)); return } // the next touch picks a colour
        // Tells [palm] the pen touched (trackPen on Android); true if the finger gesture just before was the palm.
        var undoPalmSlide = false
        for t in touches where isPen(t) { if palm.penDown(ms(t.timestamp)) { undoPalmSlide = true } }
        stopGlide() // a touch catches the page
        for t in touches {
            if isPen(t) {
                if penTouch == nil && !penBusy {
                    if undoPalmSlide && gestureActive && !pinched { undoPalm() } // the finger just before was the palm
                    penDown(t, event)
                }
            } else if fingerDraws, let first = fingerPen, first === penTouch, t.timestamp - first.timestamp < InkCanvasView.FINGER_TWO {
                // A second finger soon after the first: the two move or zoom the page, so the first finger's line was no line.
                penGesture(.cancel, first, event)
                penTouch = nil; fingerPen = nil
                startFingers(first)
                fingers.append(t)
                fingersChanged()
            } else if fingerDraws && penTouch == nil && fingerPen == nil && fingers.isEmpty && !stroking && !palmHeld && !penBusy
                        && touches.count == 1 && (event?.allTouches?.filter { $0.phase != .ended && $0.phase != .cancelled }.count ?? 1) == 1
                        && !rulerGrab(t) {
                // Drawing with a finger (Settings, Penmanship): one finger draws as the pen does; a palm still does nothing.
                if palm.isPalm(touchSize(t), ms(t.timestamp)) { palmHeld = true; continue }
                fingerPen = t
                penDown(t, event)
            } else if rulerGrab(t) {
                // the finger holds the ruler instead of moving the page
            } else if penTouch == nil && !stroking && !palmHeld && (fingers.isEmpty || gestureActive) {
                if fingers.isEmpty && palm.isPalm(touchSize(t), ms(t.timestamp)) { palmHeld = true; continue } // a palm moves nothing
                if fingers.isEmpty { startFingers(t) } else { fingers.append(t) }
                gestureActive = true
                fingersChanged()
            }
        }
    }

    override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent?) {
        if eyedropperOn, let t = touches.first { eyedropperTouch(.moved, t.location(in: self)); return }
        if touches.contains(where: { t in rulerFingers.contains { $0 === t } }) { moveRuler() }
        if let p = penTouch, touches.contains(p) { penGesture(.move, p, event) }
        if touches.contains(where: { t in fingers.contains { $0 === t } }) { moving(.move, event) }
    }

    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) {
        if eyedropperOn, let t = touches.first { eyedropperTouch(.ended, t.location(in: self)); return }
        lifted(touches, event, cancelled: false)
    }
    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) {
        if eyedropperOn, let t = touches.first { eyedropperTouch(.cancelled, t.location(in: self)); return }
        lifted(touches, event, cancelled: true)
    }

    /// The first finger of a gesture that moves or zooms the page.
    private func startFingers(_ t: UITouch) {
        slid = 0; moveTotal = 0; pinched = false; palmLifted = false; velocity.removeAll()
        palm.fingerDown(ms(t.timestamp))
        palmView = vp; palmScale = vp.scale; palmTx = vp.tx; palmTy = vp.ty
        beginGrid() // the cell the scroll is locked to, if it is locked
        fingers = [t]
        gestureActive = true
    }

    private func lifted(_ touches: Set<UITouch>, _ event: UIEvent?, cancelled: Bool) {
        // Tells [palm] when the pen lifts, and when every finger is off (trackPen on Android).
        for t in touches where isPen(t) { palm.penUp(ms(t.timestamp)) }
        if event?.touches(for: self)?.allSatisfy({ $0.phase == .ended || $0.phase == .cancelled }) ?? true {
            palm.fingersUp(); palmHeld = false // nothing is left on the glass
        }
        if let p = penTouch, touches.contains(p) {
            penGesture(cancelled ? .cancel : .up, p, event)
            penTouch = nil
            fingerPen = nil
        }
        _ = releaseRuler(touches)
        let gone = fingers.filter { t in touches.contains { $0 === t } }
        if !gone.isEmpty {
            // iPadOS cancels a touch it takes for a palm (Android 13's FLAG_CANCELED); UIKit says no more than "cancelled".
            if cancelled { palmLifted = true }
            fingers.removeAll { t in gone.contains { $0 === t } }
            if fingers.isEmpty { moving(cancelled ? .cancel : .up, event, size: touchSize(gone[gone.count - 1])) } else { fingersChanged() }
        }
    }

    /// The pen went down: what it does depends on the tool.
    func penDown(_ t: UITouch, _ event: UIEvent?) {
        gestureActive = false // a pen landing after a palm takes over
        fingers.removeAll()
        penSeenAt = t.timestamp
        penTouch = t
        let at = t.location(in: self)
        if editor == nil { pickPage(at.x, at.y) } // else the pen finishes the text on its page first
        activate(work)
        let px = pageX(t), py = pageY(t)
        if tool == .eraserStroke || tool == .eraserPart || eraserEnd {
            erasing = true
            eraseAt(at)
            return
        }
        if tool == .text { textTapping = true; textDown(px, py); return }
        if tool == .connector {
            connecting = true
            connectFrom = (px, py); connectTo = connectFrom
            return
        }
        if tool == .bucket || clipPlacing.clip != nil { bucketing = true; bucketX = px; bucketY = py; return }
        if tool == .shape {
            shaping = true
            (shapeFromX, shapeFromY) = onPage(px, py); shapeToX = shapeFromX; shapeToY = shapeFromY
            return
        }
        if tool == .chart {
            charting = true
            (chartFromX, chartFromY) = onPage(px, py); chartToX = chartFromX; chartToY = chartFromY
            chartPage = work
            return
        }
        if tool == .table {
            tabling = true
            (tableFromX, tableFromY) = onPage(px, py); tableToX = tableFromX; tableToY = tableFromY
            return
        }
        if tool == .laser { lasering = true; laserTo(t, event); return }
        if startRuling(t) { return } // the pen is at the ruler's edge: it draws a line along it
        if tool == .dotted {
            dotting = true
            drawn.removeAll()
            drawStartMs = t.timestamp
            collect(t, event)
            invalidate()
            return
        }
        if tool == .line || tool == .lineHighlighter || tool == .lineDotted {
            lineHl = tool == .lineHighlighter
            lineDotted = tool == .lineDotted
            lining = true
            lineStartX = px; lineStartY = py
            lineStartMs = t.timestamp
            lineEnd = (px, py)
            return
        }
        if tool == .lasso { lassoing = true; startLasso(t); return }
        let hl = tool == .highlighter
        liveTool = hl ? .highlighter : .pen
        liveColor = hl ? highlighterColor : penColor
        liveWidth = hl ? highlighterWidth : penWidth
        stroking = true
        strokePage = work
        drawn.removeAll()
        predicted.removeAll()
        drawStartMs = t.timestamp
        hold.start(px, py)
        collect(t, event)
        restartHoldCheck()
        redrawLiveStroke()
    }

    /// The rest of a pen gesture, to whichever tool started it.
    func penGesture(_ phase: Phase, _ t: UITouch, _ event: UIEvent?) {
        if lasering { laser(phase, t, event) }
        else if bucketing { bucketGesture(phase) }
        else if connecting { connectGesture(phase, t) }
        else if textTapping { textGesture(phase, t) }
        else if tabling { tableGesture(phase, t) }
        else if charting { chartGesture(phase, t) }
        else if shaping { shapeGesture(phase, t) }
        else if dotting { dotGesture(phase, t, event) }
        else if erasing { erase(phase, t, event) }
        else if lassoing { lasso(phase, t, event) }
        else if lining { line(phase, t) }
        else if snapped != nil { snapping(phase, t, event) }
        else if stroking { drawing(phase, t, event) }
    }

    // ---- Pen and highlighter ----

    /// Adds the pen's points from the event (including the ones batched in it); true if the pen moved on.
    @discardableResult
    func collect(_ t: UITouch, _ event: UIEvent?) -> Bool {
        var moved = false
        for s in samples(t, event) {
            let x = pageX(s), y = pageY(s)
            drawn.append(Pt(x, y, Int((s.timestamp - drawStartMs) * 1000), isPen(s) ? pressure(s) : 1))
            if hold.move(x, y) { moved = true }
        }
        return moved
    }

    /// After a hold the live stroke is cancelled and the clean line or shape is drawn instead (holdCheck on Android).
    func restartHoldCheck() {
        holdCheck?.cancel()
        holdCheck = nil
        guard autoStraighten, liveTool == .pen else { return }
        let w = DispatchWorkItem { [weak self] in
            guard let self = self, self.stroking, self.autoStraighten, self.liveTool == .pen else { return }
            guard let clean = ShapeGeometry.snap(self.drawn, self.penmanship) else { return }
            self.stroking = false
            self.strokePage = nil
            self.snapped = clean
            self.redrawLiveStroke(clearing: true)
            self.invalidate()
        }
        holdCheck = w
        DispatchQueue.main.asyncAfter(deadline: .now() + .milliseconds(penmanship.holdMs), execute: w)
    }

    func drawing(_ phase: Phase, _ t: UITouch, _ event: UIEvent?) {
        switch phase {
        case .move:
            if collect(t, event) { restartHoldCheck() } // moved on: the hold starts again
            predicted = (event?.predictedTouches(for: t) ?? []).map { Pt(pageX($0), pageY($0), Int(($0.timestamp - drawStartMs) * 1000), pressure($0)) }
            redrawLiveStroke()
        case .up:
            holdCheck?.cancel()
            collect(t, event)
            // A scribble rubs out what it crosses instead of being added (Settings's Gestures).
            if scribbleErase && liveTool == .pen, let hits = scribbleHits() {
                _ = model.delete(hits)
                endLive()
                changed(true)
                return
            }
            // The stroke belongs to the page it started on, even if the pen has gone to another since.
            let on = strokePage ?? model
            let item = on.add(liveTool, liveColor, liveWidth, drawn)
            placed[item.id] = place(item)
            endLive()
            invalidate(item, on: on)
            onChanged?()
        case .cancel:
            holdCheck?.cancel()
            endLive()
        }
    }

    private func endLive() {
        stroking = false
        strokePage = nil
        drawn.removeAll()
        predicted.removeAll()
        redrawLiveStroke(clearing: true)
    }

    /// The strokes a tight back-and-forth scribble crosses, when [drawn] is one; nil if it is ordinary writing or it
    /// touches nothing (scribble to erase, in Settings's Gestures).
    private func scribbleHits() -> Set<String>? {
        let pts = drawn
        guard pts.count >= 8 else { return nil }
        var l = Double.greatestFiniteMagnitude, t = l
        var r = -Double.greatestFiniteMagnitude, b = r
        var length = 0.0
        for (i, p) in pts.enumerated() {
            let x = Double(p.x), y = Double(p.y)
            l = min(l, x); t = min(t, y); r = max(r, x); b = max(b, y)
            if i > 0 {
                let dx = x - Double(pts[i - 1].x), dy = y - Double(pts[i - 1].y)
                length += (dx * dx + dy * dy).squareRoot()
            }
        }
        // It has to mean it: big enough to cover something, and back and forth far more than a straight line would go.
        let diag = ((r - l) * (r - l) + (b - t) * (b - t)).squareRoot()
        guard r - l > 120, b - t > 120, length >= 2.5 * diag else { return nil }
        // The turns, read over several points at a time so a shaky hand is not one; a sharp turn is a reversal.
        let step = max(1, pts.count / 40)
        var reversals = 0
        var last: (Double, Double)?
        var i = step
        while i < pts.count {
            let dx = Double(pts[i].x) - Double(pts[i - step].x), dy = Double(pts[i].y) - Double(pts[i - step].y)
            let len = (dx * dx + dy * dy).squareRoot()
            if len > 0.5 {
                if let (px, py) = last {
                    let turn = (px * dx + py * dy) / (len * (px * px + py * py).squareRoot())
                    if turn < cos(115 * Double.pi / 180) { reversals += 1 }
                }
                last = (dx, dy)
            }
            i += step
        }
        guard reversals >= 4 else { return nil }
        // What it covers: the strokes with something inside its box go.
        var hit = Set<String>()
        for item in model.items {
            guard let box = boxOf(item.id) else { continue }
            if box.r > l && box.l < r && box.b > t && box.t < b { hit.insert(item.id) }
        }
        return hit.isEmpty ? nil : hit
    }

    func snapping(_ phase: Phase, _ t: UITouch, _ event: UIEvent?) {
        switch phase {
        case .move:
            if collect(t, event) {
                if let s = ShapeGeometry.snap(drawn, penmanship) { snapped = s } // moved on: the clean shape follows
                invalidate()
            }
        case .up, .cancel:
            let pts = snapped
            snapped = nil
            if let pts = pts, phase == .up { _ = model.add(liveTool, liveColor, liveWidth, pts) }
            drawn.removeAll()
            changed(true)
        }
    }

    // ---- Dotted pen: the pen draws a row of dots, stored as an ordinary stroke with the dotted tool when the pen lifts. ----

    func dotGesture(_ phase: Phase, _ t: UITouch, _ event: UIEvent?) {
        switch phase {
        case .move: collect(t, event); invalidate()
        case .up, .cancel:
            dotting = false
            if phase == .up && !drawn.isEmpty { _ = model.add(.dotted, penColor, penWidth, Dotted.thinned(drawn)) }
            drawn.removeAll()
            changed(true)
        }
    }

    // ---- Straight lines ----

    func line(_ phase: Phase, _ t: UITouch) {
        switch phase {
        case .move:
            let x = pageX(t), y = pageY(t)
            if let e = ruledEnd(t) { lineEnd = e } // along the ruler's edge, never snapped to level
            else { lineEnd = lineAngle ? (x, y) : LineGeometry.end(lineStartX, lineStartY, x, y) } // with the angle on show the line goes exactly where the pen is
            invalidate()
        case .up, .cancel:
            let pts = phase == .cancel ? nil : LineGeometry.points(lineStartX, lineStartY, lineEnd.0, lineEnd.1, Int((t.timestamp - lineStartMs) * 1000))
            lining = false
            ruling = false
            if let pts = pts {
                if lineHl { _ = model.add(.highlighter, highlighterColor, highlighterWidth, pts) }
                else { _ = model.add(lineDotted ? .dotted : .pen, penColor, penWidth, pts) }
            }
            changed(true)
        }
    }

    // ---- Erasers ----

    func erase(_ phase: Phase, _ t: UITouch, _ event: UIEvent?) {
        switch phase {
        case .move:
            for s in samples(t, event) { eraseAt(s.location(in: self)) }
        case .up, .cancel:
            model.endErase()
            erasing = false
            changed(true)
        }
    }

    func eraseAt(_ at: CGPoint) {
        let g = geometry
        let partial = tool == .eraserPart && !eraserEnd
        let m = model, before = m.items
        func others() -> Int { m.texts.count + m.shapes.count + m.connectors.count + m.tables.count + m.fills.count + m.highlights.count }
        let had = others()
        if m.erase(Float(g.toPageX(Double(at.x))), Float(g.toPageY(Double(at.y))), Float(Double(eraserPx) / g.scale), partial: partial, only: eraseOnly,
                   textHeight: { Float(self.layoutOf($0).height) }) {
            if others() != had { invalidate(); return }
            let kept = Set(m.items.map { ObjectIdentifier($0) })
            for item in before where !kept.contains(ObjectIdentifier(item)) { invalidate(item, on: m) }
        }
    }

    // ---- Shapes, tables and charts: drag out a box ----

    func shapeGesture(_ phase: Phase, _ t: UITouch) {
        switch phase {
        case .move:
            (shapeToX, shapeToY) = onPage(pageX(t), pageY(t))
            invalidate()
        case .up, .cancel:
            shaping = false
            let b = draggedBox()
            if phase == .up && b[2] >= Self.SHAPE_MIN && b[3] >= Self.SHAPE_MIN { // a tap or a sliver makes nothing
                _ = model.addShape { self.shapePreset.make($0, b[0], b[1], b[2], b[3], lineWidth: Float(self.penWidth), color: self.penColor) }
                changed(true)
            }
            invalidate()
        }
    }

    /// The box dragged out so far: left, top, width, height. A square or circle takes the longer side both ways, towards where the pen is.
    func draggedBox() -> [Float] {
        var w = abs(shapeToX - shapeFromX), h = abs(shapeToY - shapeFromY)
        if shapePreset.locked { let d = max(w, h); w = d; h = d }
        return [shapeToX >= shapeFromX ? shapeFromX : shapeFromX - w, shapeToY >= shapeFromY ? shapeFromY : shapeFromY - h, w, h]
    }

    func tableGesture(_ phase: Phase, _ t: UITouch) {
        switch phase {
        case .move:
            (tableToX, tableToY) = onPage(pageX(t), pageY(t))
            invalidate()
        case .up, .cancel:
            tabling = false
            if phase == .up {
                // Too small a drag for that many cells makes nothing; the preview was red.
                _ = model.addTable(min(tableFromX, tableToX), min(tableFromY, tableToY), abs(tableToX - tableFromX), abs(tableToY - tableFromY),
                                   tableRows, tableCols, lineWidth: Float(penWidth), color: penColor)
                changed(true)
            }
            invalidate()
        }
    }

    func chartGesture(_ phase: Phase, _ t: UITouch) {
        switch phase {
        case .move:
            (chartToX, chartToY) = onPage(pageX(t), pageY(t))
            invalidate()
        case .up, .cancel:
            charting = false
            let w = abs(chartToX - chartFromX), h = abs(chartToY - chartFromY)
            if phase == .up && w >= Self.MIN_CHART_W && h >= Self.MIN_CHART_H {
                onChartEdit?(Chart("", .bar, min(chartFromX, chartToX), min(chartFromY, chartToY), w, h,
                                   categories: ["A", "B", "C"], series: [ChartSeries("Series 1", Chart.colourFor(0), [3000, 5000, 2000])]), true)
            }
            invalidate()
        }
    }
}

// ---- Apple Pencil double-tap (PenButton.kt: the S Pen's button goes back to the previous tool by default) ----

extension InkCanvasView: UIPencilInteractionDelegate {
    func pencilInteractionDidTap(_ interaction: UIPencilInteraction) {
        if UIPencilInteraction.preferredTapAction == .ignore || onPencilTap?() == true { return }
        switch UIPencilInteraction.preferredTapAction {
        case .switchEraser:
            // The S Pen's eraser end erases whole strokes, so the Pencil's eraser does too.
            tool = (tool == .eraserStroke || tool == .eraserPart) ? previousTool : .eraserStroke
        default:
            tool = previousTool // switchPrevious, and what Android's button does by default
        }
        onToolChanged?(tool)
    }
}
