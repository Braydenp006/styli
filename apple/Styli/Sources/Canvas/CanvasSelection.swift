// Untested: written on Linux from InkCanvasView.kt's lasso; not compiled or run until it is built on a Mac.
import UIKit
import StyliKit

extension InkCanvasView {
    /// What is selected, for the bar that floats under it: where it is on the screen, and what kinds it holds.
    struct SelectionInfo: Equatable {
        let rect: CGRect
        let table: Bool, chart: Bool, picture: Bool, text: Bool, shape: Bool, connector: Bool
        let cell: Bool // a table cell is chosen (rows and columns can be deleted)
        let highlight: Bool // text highlights are selected (their colour can be changed)
        let onlyHighlights: Bool // and nothing else is
        /// One connector on its own: its route and heads, and whether it has bend points (nil and false otherwise).
        let route: Route?, fromHead: Arrowhead?, toHead: Arrowhead?, hasVia: Bool
        let cropped: Bool // the one picture selected shows only part of its file
    }

    /// Nil when nothing is selected or it is being dragged.
    func selectionInfo() -> SelectionInfo? {
        if tool != .lasso || selection.isEmpty || dragMap != nil || (drag != .loop && lassoing) { return nil }
        guard let q = selectionQuad() else { return nil }
        let xs = (0...3).map { sx(q.corner($0).0) }, ys = (0...3).map { sy(q.corner($0).1) }
        let one = selection.count == 1 ? selection.first : nil
        let alone = connectorAlone()
        return SelectionInfo(
            rect: CGRect(x: xs.min()!, y: ys.min()!, width: xs.max()! - xs.min()!, height: ys.max()! - ys.min()!),
            table: lineTable() != nil || one.flatMap { model.tableOf($0) } != nil,
            chart: one.flatMap { model.chartOf($0) } != nil,
            picture: one.flatMap { model.pictureOf($0) } != nil,
            text: model.texts.contains { selection.contains($0.id) }, shape: model.shapes.contains { selection.contains($0.id) },
            connector: model.connectors.contains { selection.contains($0.id) },
            cell: lineTable() != nil && cellSel != nil,
            highlight: model.highlights.contains { selection.contains($0.id) }, onlyHighlights: onlyHighlights(),
            route: alone?.route, fromHead: alone?.fromHead, toHead: alone?.toHead, hasVia: !(alone?.via.isEmpty ?? true),
            cropped: one.flatMap { model.pictureOf($0) }?.isCropped == true
        )
    }

    func deleteSelection() {
        if model.delete(selection) {
            selection.removeAll()
            changed(true)
        }
    }

    /// Moves the selected things in the layers (front, back, or one step).
    func arrange(_ how: Arrange) {
        if model.arrange(selection, how, box: { self.boxOf($0) }) { changed(true) }
    }

    /// The box round a stroke, text box or table on the page, for telling what overlaps.
    func boxOf(_ id: String) -> Box? {
        if let i = model.itemOf(id) {
            let h = Double(i.width) / 2
            return Box(Double(i.pts.map { $0.x }.min() ?? 0) - h, Double(i.pts.map { $0.y }.min() ?? 0) - h, Double(i.pts.map { $0.x }.max() ?? 0) + h, Double(i.pts.map { $0.y }.max() ?? 0) + h)
        }
        if let t = model.textOf(id) { return textRect(t) }
        if let t = model.tableOf(id) { return Box(Double(t.x), Double(t.y), Double(t.x + t.width), Double(t.y + t.height)) }
        if let s = model.shapeOf(id) { return shapeRect(s) }
        if let p = model.pictureOf(id) { return cornersBox(p.corners()) }
        if let c = model.chartOf(id) { return cornersBox(c.corners()) }
        if let f = model.fillOf(id) { return f.box() }
        if let c = model.connectorOf(id) { return cornersBox(c.path { self.model.shapeOf($0) }) }
        return nil
    }

    /// The box round a text box on the page (round its corners, so a turned one is boxed loosely).
    func textRect(_ b: TextBox) -> Box { cornersBox(b.corners(Float(layoutOf(b).height))) }

    /// The frame round the selection, with the move, resize or turn being dragged applied. Only things that
    /// share an angle get a turned frame (it hugs them); strokes, or a mix, get a level one.
    func selectionQuad() -> Quad? {
        let has = { (id: String) in self.selection.contains(id) }
        let strokes = model.items.filter { has($0.id) }
        let boxes = model.texts.filter { has($0.id) }
        let tables = model.tables.filter { has($0.id) }.map { t in linePreview.flatMap { $0.id == t.id ? $0 : nil } ?? t }
        let shapes = model.shapes.filter { has($0.id) }
        let fills = model.fills.filter { has($0.id) }
        let marks = model.highlights.filter { has($0.id) }.flatMap { h in h.rects.map { Box(Double($0.l), Double($0.t), Double($0.r), Double($0.b)) } }
        let conns = model.connectors.filter { has($0.id) }
        let pics = model.pictures.filter { has($0.id) }
        let charts = model.charts.filter { has($0.id) }.map { c in chartPreview.flatMap { $0.id == c.id ? $0 : nil } ?? c }
        let angles = boxes.map { $0.angle } + shapes.map { $0.angle } + pics.map { $0.angle } + charts.map { $0.angle }
        let base: Quad
        if strokes.isEmpty && tables.isEmpty && fills.isEmpty && conns.isEmpty && !angles.isEmpty && angles.allSatisfy({ LassoGeometry.sameTurn($0, angles[0]) }) {
            let corners = boxes.flatMap { $0.corners(Float(layoutOf($0).height)) } + shapes.flatMap { $0.corners() } + pics.flatMap { $0.corners() } + charts.flatMap { $0.corners() }
            base = LassoGeometry.orientedQuad(corners, angles[0])
        } else {
            var rects = boxes.map { textRect($0) } + shapes.map { shapeRect($0) }
            rects += pics.compactMap { boxOf($0.id) } + charts.compactMap { boxOf($0.id) } + fills.compactMap { $0.box() }
            rects += (onlyHighlights() ? marks : []) + conns.compactMap { boxOf($0.id) }
            rects += tables.map { Box(Double($0.x), Double($0.y), Double($0.x + $0.width), Double($0.y + $0.height)) }
            guard let b = LassoGeometry.bounds(strokes, rects) else { return nil }
            base = Quad.of(b)
        }
        return dragMap.map { base.map($0) } ?? base
    }

    /// Did the loop that was just drawn stay within a few points (a tap)?
    func loopIsTap() -> Bool {
        if loop.count < 2 { return false }
        var l = Float.greatestFiniteMagnitude, t = Float.greatestFiniteMagnitude, r = -Float.greatestFiniteMagnitude, b = -Float.greatestFiniteMagnitude
        for k in 0..<(loop.count / 2) { l = min(l, loop[2 * k]); r = max(r, loop[2 * k]); t = min(t, loop[2 * k + 1]); b = max(b, loop[2 * k + 1]) }
        return Double(max(r - l, b - t)) * geometry.scale < Double(Self.TAP_PX)
    }

    // ---- Tables in the selection ----

    /// Adds a row above or below the tapped cell (the top or the bottom of the table if none is tapped).
    func insertRow(_ below: Bool) {
        guard let t = lineTable() else { return }
        let r = cellSel?.0
        let at = r == nil ? (below ? t.rows : 0) : (below ? r! + 1 : r!)
        if model.insertLine(t.id, false, at, growBack: !below) { cellSel = (at, cellSel?.1 ?? 0); changed(true) }
    }

    /// Adds a column left or right of the tapped cell (the left or right of the table if none is tapped).
    func insertColumn(_ right: Bool) {
        guard let t = lineTable() else { return }
        let c = cellSel?.1
        let at = c == nil ? (right ? t.cols : 0) : (right ? c! + 1 : c!)
        if model.insertLine(t.id, true, at, growBack: !right) { cellSel = (cellSel?.0 ?? 0, at); changed(true) }
    }

    /// Deletes the tapped cell's row, with what is written in it.
    func deleteRow() {
        guard let t = lineTable(), let cell = cellSel else { return }
        let (r, c) = cell
        if model.deleteLine(t.id, false, r) { cellSel = (min(r, t.rows - 2), c); changed(true) }
    }

    /// Deletes the tapped cell's column, with what is written in it.
    func deleteColumn() {
        guard let t = lineTable(), let cell = cellSel else { return }
        let (r, c) = cell
        if model.deleteLine(t.id, true, c) { cellSel = (r, min(c, t.cols - 2)); changed(true) }
    }

    /// Colours or thickness for the selected tables (nil leaves one as it is): one undo step.
    func setTableStyle(_ color: UInt32?, _ fill: UInt32?, _ lineWidth: Float?) {
        let picked = model.tables.filter { selection.contains($0.id) }
        if picked.isEmpty { return }
        if model.setTables(picked.map { $0.copy(lineWidth: lineWidth ?? $0.lineWidth, color: color ?? $0.color, fill: fill ?? $0.fill) }) { changed(true) }
    }

    /// Colours, thickness or dashes for the selected shapes and connectors (nil leaves one as it is): one undo step.
    func setShapeStyle(_ color: UInt32?, _ fill: UInt32?, _ lineWidth: Float?, _ dashed: Bool?) {
        let picked = model.shapes.filter { selection.contains($0.id) }
        let lines = model.connectors.filter { selection.contains($0.id) }
        if picked.isEmpty && lines.isEmpty { return }
        let a = model.setShapes(picked.map { $0.copy(color: color ?? $0.color, lineWidth: lineWidth ?? $0.lineWidth, dashed: dashed ?? $0.dashed, fill: fill ?? $0.fill) })
        let b = model.setConnectors(lines.map { $0.copy(color: color ?? $0.color, lineWidth: lineWidth ?? $0.lineWidth, dashed: dashed ?? $0.dashed) })
        if a || b { changed(true) }
    }

    /// A turn needs no tables (a table has no angle).
    func canRotate() -> Bool { !model.tables.contains { selection.contains($0.id) } }

    /// The table that is selected on its own (as it would be now), whose lines can be dragged; nil otherwise.
    func lineTable() -> StyliKit.Table? {
        let has = { (id: String) in self.selection.contains(id) }
        if model.items.contains(where: { has($0.id) }) || model.texts.contains(where: { has($0.id) }) || model.shapes.contains(where: { has($0.id) }) ||
            model.fills.contains(where: { has($0.id) }) || model.pictures.contains(where: { has($0.id) }) || model.charts.contains(where: { has($0.id) }) ||
            model.connectors.contains(where: { has($0.id) }) { return nil }
        let tables = model.tables.filter { has($0.id) }
        guard tables.count == 1 else { return nil }
        let t = tables[0]
        return linePreview.flatMap { $0.id == t.id ? $0 : nil } ?? t
    }

    /// True if what the lasso holds is text highlights and nothing else.
    func onlyHighlights() -> Bool {
        !selection.isEmpty && model.highlights.contains { selection.contains($0.id) } && selection.allSatisfy { id in model.highlights.contains { $0.id == id } }
    }

    /// The colour of the selected text highlights (the first one's), or 0 if there are none.
    func selectedHighlightColor() -> UInt32 { model.highlights.first { selection.contains($0.id) }?.color ?? 0 }

    /// Gives the selected text highlights [color] (one undo step).
    func recolorSelectedHighlights(_ color: UInt32) { if model.recolorHighlights(selection, color) { changed(true) } }

    // ---- Shapes on their own: their geometry handles ----

    func shapeAlone() -> StyliKit.Shape? {
        guard selection.count == 1, let s = model.shapeOf(selection.first!) else { return nil }
        return shapePreview.flatMap { $0.id == s.id ? $0 : nil } ?? s
    }

    /// The handles that edit a shape's geometry: (drag, index, where on the page).
    func geometryHandles(_ s: StyliKit.Shape) -> [(Drag, Int, (Float, Float))] {
        switch s.kind {
        case .polygon: return s.vertices.enumerated().map { (Drag.shapeVertex, $0.offset, s.spot($0.element.0, $0.element.1)) }
        case .rect: return [(Drag.shapeCorner, 0, ShapeEdit.cornerHandle(s, Float(Double(Self.CORNER_INSET_PX) / geometry.scale)))]
        case .ellipse: return []
        }
    }

    func dist(_ p: (Double, Double), _ at: CGPoint) -> CGFloat { hypot(sx(p.0) - at.x, sy(p.1) - at.y) }
    func dist(_ p: (Float, Float), _ at: CGPoint) -> CGFloat { dist((Double(p.0), Double(p.1)), at) }

    // ---- The lasso gesture ----

    func startLasso(_ t: UITouch) {
        let g = geometry
        let at = t.location(in: self)
        let px = g.toPageX(Double(at.x)), py = g.toPageY(Double(at.y))
        lassoX = at.x; lassoY = at.y
        startLassoScroll()
        let box = onlyHighlights() ? nil : selectionQuad() // a highlight stays with its words: nothing to move, resize or turn
        dragMap = nil
        linePreview = nil
        connPreview = nil
        connBase = nil
        shapePreview = nil
        shapeBase = nil
        crop.preview = nil
        crop.base = nil
        chartPreview = nil
        chartBase = nil
        guides = []
        let conn = connectorAlone()
        if conn == nil { addingBend = false }
        if conn != nil && addingBend { drag = .add; dragStartX = px; dragStartY = py; return } // the tap says where
        if let conn = conn { // a connector on its own: handles on its ends and middle, or drag the line itself
            let e = conn.ends { self.model.shapeOf($0) }
            let path = conn.path { self.model.shapeOf($0) }
            // The ends, then each bend point; a connector with none has one handle in the middle to bend it.
            var handles: [(Drag, (Float, Float), Int)] = [(.connFrom, e.a, 0), (.connTo, e.b, 0)]
            if conn.via.isEmpty { handles.append((.connBend, Routes.middle(path), 0)) } else { handles += conn.via.enumerated().map { (.connVia, $0.element, $0.offset) } }
            if let hit = handles.map({ ($0.0, $0.2, dist($0.1, at)) }).filter({ $0.2 < Self.HANDLE_PX }).min(by: { $0.2 < $1.2 }) {
                drag = hit.0; connViaIndex = hit.1; connBase = conn; connPreview = conn
                if drag == .connVia { lastVia = connViaIndex }
                return
            }
            if CGFloat(LassoGeometry.distToPath(Float(px), Float(py), path)) * CGFloat(g.scale) < Self.HANDLE_PX { drag = .move; dragStartX = px; dragStartY = py; return }
        } else if let box = box {
            if let pic = cropTarget(), // crop handles come first: they sit on the frame's corners
               let hit = cropHandles(pic).enumerated().map({ ($0.offset, dist($0.element, at)) }).filter({ $0.1 < Self.HANDLE_PX }).min(by: { $0.1 < $1.1 }) {
                drag = .crop; crop.handle = hit.0; crop.base = pic; crop.preview = pic
                return
            }
            // A shape on its own has handles on its corners (a polygon) or its corner radius (a rectangle). One that is
            // nearer than every frame corner wins (a tie too), so a polygon's corner on the frame's corner can still be had.
            let frame = (0...3).map { dist(box.corner($0), at) }.min()!
            if let shape = shapeAlone() {
                let near = geometryHandles(shape).map { ($0.0, $0.1, dist($0.2, at)) }.filter { $0.2 < Self.HANDLE_PX }.min { $0.2 < $1.2 }
                if let n = near, n.2 <= frame { drag = n.0; geoIndex = n.1; shapeBase = shape; shapePreview = shape; return }
            }
            // A line's handle wins over a corner's only if it is nearer, so neither can hide the other.
            if let table = lineTable(),
               let hit = table.lineHandles().map({ ($0, dist(($0.x, $0.y), at)) }).filter({ $0.1 < Self.HANDLE_PX }).min(by: { $0.1 < $1.1 }), hit.1 < frame {
                drag = .line; lineBase = table; lineVertical = hit.0.vertical; lineIndex = hit.0.index
                dragStartX = px; dragStartY = py
                return
            }
            let r = box.handle(Double(Self.ROTATE_STEM_PX) / g.scale)
            if canRotate() && dist(r, at) < Self.HANDLE_PX {
                drag = .rotate; dragBox = box; dragStartX = px; dragStartY = py
                return
            }
            // Corners first (a fingertip-sized target), then anywhere inside the box.
            for c in 0...3 where dist(box.corner(c), at) < Self.HANDLE_PX {
                if selection.count == 1, let chart = model.chartOf(selection.first!) { // a chart alone stretches freely: wider, taller or both, its words the same size
                    let (hx, hy) = box.corner(c)
                    let (lx, ly) = chart.toLocal(Float(hx), Float(hy))
                    chartCorner = (lx < chart.width / 2 ? 0 : 1) + (ly < chart.height / 2 ? 0 : 2)
                    drag = .chartSize; chartBase = chart; chartPreview = chart
                    return
                }
                drag = .resize; dragCorner = c; dragBox = box
                return
            }
            if box.contains(px, py) { drag = .move; dragStartX = px; dragStartY = py; return }
        }
        selection.removeAll() // touching outside lets go of the selection and starts a new loop
        cellSel = nil
        drag = .loop
        loop.removeAll()
        loop.append(Float(px)); loop.append(Float(py))
        invalidate()
    }

    func lassoAt(_ at: CGPoint) {
        let g = geometry
        lassoX = at.x; lassoY = at.y // where the edge scroll keeps the drag going from
        let px = g.toPageX(Double(at.x)), py = g.toPageY(Double(at.y))
        switch drag {
        case .loop: loop.append(Float(px)); loop.append(Float(py))
        case .move: dragMap = Affine.translate(px - dragStartX, py - dragStartY)
        case .resize: if let b = dragBox { dragMap = LassoGeometry.scaleFromCorner(b, dragCorner, px, py) }
        case .line:
            if let b = lineBase, let moved = try? b.moveLine(lineVertical, lineIndex, Float(lineVertical ? px - dragStartX : py - dragStartY)) { linePreview = moved }
        case .shapeVertex:
            if let b = shapeBase {
                let e = ShapeEdit.moveVertex(b, geoIndex, Float(px), Float(py), Float(Double(Self.SNAP_PX) / g.scale))
                shapePreview = e.shape; guides = e.guides
            }
        case .shapeCorner:
            if let b = shapeBase {
                shapePreview = ShapeEdit.setCorner(b, Float(px), Float(py), Float(Double(Self.CORNER_INSET_PX) / g.scale), Float(Double(Self.SNAP_PX) / g.scale))
            }
        case .chartSize:
            if let b = chartBase { chartPreview = b.stretched(chartCorner, Float(px), Float(py), Self.MIN_CHART_W, Self.MIN_CHART_H) }
        case .add: break
        case .crop:
            if let b = crop.base { crop.preview = b.cropDragged(crop.handle, Float(px), Float(py)) }
        case .connFrom:
            if let c = connBase {
                let other = c.via.first ?? c.ends { self.model.shapeOf($0) }.b
                let from = snapFree(endAt((Float(px), Float(py))), c.route, other)
                connPreview = c.copy(from: from); guides = freeGuides(from, other)
            }
        case .connTo:
            if let c = connBase {
                let other = c.via.last ?? c.ends { self.model.shapeOf($0) }.a
                let to = snapFree(endAt((Float(px), Float(py))), c.route, other)
                connPreview = c.copy(to: to); guides = freeGuides(to, other)
            }
        case .connVia:
            if let c = connBase {
                var at: (Float, Float) = (Float(px), Float(py))
                if c.route == .elbow { // right angles line up with the points on either side
                    let e = c.ends { self.model.shapeOf($0) }
                    let chain = [e.a] + c.via + [e.b] // only the two points either side of this one count
                    let sn = Routes.snapPointWith(at, [chain[connViaIndex], chain[connViaIndex + 2]], Float(Double(Self.SNAP_PX) / g.scale))
                    at = sn.p
                    guides = [sn.xFrom, sn.yFrom].compactMap { $0 }.map { ShapeEdit.Guide(at.0, at.1, $0.0, $0.1) }
                }
                var via = c.via
                via[connViaIndex] = at
                connPreview = c.copy(via: via)
            }
        case .connBend:
            if let c = connBase {
                let e = c.ends { self.model.shapeOf($0) }
                let route: Route = c.route == .straight ? .curve : c.route // pulling a straight line bends it into a curve
                let bend = Routes.bendFor(route, e.a, e.da, e.b, e.db, (Float(px), Float(py)))
                let (snapped, at) = Routes.snappedBend(route, e.a, e.da, e.b, e.db, bend, Float(Double(Self.SNAP_PX) / g.scale))
                connPreview = c.copy(route: route, bend: snapped)
                // The line it lined up on, along the span between the ends.
                if let at = at {
                    let m = Routes.middle(Routes.path(route, e.a, e.da, e.b, e.db, snapped))
                    let vertical = abs(m.0 - at) < abs(m.1 - at)
                    guides = [vertical ? ShapeEdit.Guide(at, e.a.1, at, e.b.1) : ShapeEdit.Guide(e.a.0, at, e.b.0, at)]
                } else { guides = [] }
            }
        case .rotate:
            if let b = dragBox {
                let (cx, cy) = b.centre
                let turn = LassoGeometry.snap(LassoGeometry.turn(cx, cy, dragStartX, dragStartY, px, py))
                dragMap = Affine.rotateAbout(turn, cx, cy)
            }
        }
    }

    // ---- The screen's edge scrolls the page while the pen drags a selection (or a lasso loop) there ----

    /// Starts the edge scroll that keeps a drag going when the pen reaches the screen's edge (InkCanvasView.kt's lassoScroll).
    func startLassoScroll() {
        stopLassoScroll()
        lassoTick = CACurrentMediaTime()
        let link = CADisplayLink(target: self, selector: #selector(lassoStep(_:)))
        link.add(to: .main, forMode: .common)
        lassoLink = link
    }

    func stopLassoScroll() { lassoLink?.invalidate(); lassoLink = nil }

    /// Pushes the page by how near the pen is to an edge, then picks the drag up at the same spot, so the selection never
    /// falls behind the scroll while the pen stands still.
    @objc private func lassoStep(_ link: CADisplayLink) {
        guard lassoing else { stopLassoScroll(); return }
        let now = CACurrentMediaTime()
        let dt = min(max(now - lassoTick, 0), 0.05)
        lassoTick = now
        let zone = 72 * Self.PX // this close to an edge the page starts to move
        func push(_ pos: CGFloat, _ size: CGFloat) -> Double {
            if pos < zone { return Double(min(max(1 - pos / zone, 0), 1)) }
            if pos > size - zone { return -Double(min(max(1 - (size - pos) / zone, 0), 1)) }
            return 0
        }
        let dx = push(lassoX, bounds.width), dy = push(lassoY, bounds.height)
        guard dx != 0 || dy != 0 else { return }
        _ = geometry.panBy(dx * 900 * Double(Self.PX) * dt, dy * 900 * Double(Self.PX) * dt)
        lassoAt(CGPoint(x: lassoX, y: lassoY))
        invalidate()
    }

    func lasso(_ phase: Phase, _ t: UITouch, _ event: UIEvent?) {
        switch phase {
        case .move:
            for s in samples(t, event) { lassoAt(s.location(in: self)) }
            invalidate()
        case .up, .cancel:
            let cancelled = phase == .cancel
            stopLassoScroll()
            switch drag {
            case .loop:
                if !cancelled && loopIsTap() {
                    // A tap on a table's line picks the table alone (a loop round it takes the ink in it too).
                    let tol = Float(Double(Self.TAP_PX) * 2 / geometry.scale)
                    let x = loop[0], y = loop[1]
                    if let table = model.tables.last(where: { $0.nearLine(x, y, tol) }) { selection.insert(table.id) }
                    else if let id = model.order.reversed().first(where: { id in // a tap in a shape or a fill picks it, the topmost
                        model.shapeOf(id)?.contains(x, y) == true || model.pictureOf(id)?.contains(x, y) == true || model.chartOf(id)?.contains(x, y) == true ||
                            model.fillOf(id)?.contains(x, y) == true ||
                            model.connectorOf(id).map { LassoGeometry.distToPath(x, y, $0.path { self.model.shapeOf($0) }) <= tol } == true
                    }) ?? model.highlights.last(where: { h in h.rects.contains { x >= $0.l && x <= $0.r && y >= $0.t && y <= $0.b } })?.id {
                        selection.insert(id)
                    }
                } else if !cancelled {
                    let poly = loop
                    selection.formUnion(LassoGeometry.selected(model.items, poly))
                    selection.formUnion(LassoGeometry.selectedBoxes(model.texts.map { ($0, Float(layoutOf($0).height)) }, poly))
                    selection.formUnion(LassoGeometry.selectedTables(model.tables, poly))
                    selection.formUnion(LassoGeometry.selectedShapes(model.shapes, poly))
                    selection.formUnion(LassoGeometry.selectedPictures(model.pictures, poly))
                    selection.formUnion(LassoGeometry.selectedCharts(model.charts, poly))
                    selection.formUnion(LassoGeometry.selectedFills(model.fills, poly))
                    selection.formUnion(LassoGeometry.selectedHighlights(model.highlights, poly))
                    selection.formUnion(LassoGeometry.selectedLines(model.connectors.map { c in (c.id, c.path { self.model.shapeOf($0) }) }, poly))
                }
            case .line:
                if !cancelled, let p = linePreview, p !== lineBase { _ = model.setTable(p) }
            case .shapeVertex, .shapeCorner:
                if !cancelled, let p = shapePreview, p !== shapeBase { _ = model.setShape(p) }
            case .chartSize:
                if !cancelled, let p = chartPreview, p != chartBase { _ = model.setChart(p) }
                chartPreview = nil; chartBase = nil
            case .crop:
                if !cancelled, let p = crop.preview, p != crop.base { _ = model.setPicture(p) }
                crop.preview = nil; crop.base = nil
            case .add:
                if !cancelled { addBendAt(Float(dragStartX), Float(dragStartY)) } else { addingBend = false }
            case .connFrom, .connTo, .connBend, .connVia:
                if !cancelled, let c = connPreview, c !== connBase {
                    let (a, b) = c.resolve { self.model.shapeOf($0) } // the ends remember where they landed
                    _ = model.setConnector(c.copy(from: c.from.at(a), to: c.to.at(b)))
                }
            case .move, .resize, .rotate:
                let moved = cancelled ? nil : dragMap
                // A touch that hardly moved is a tap: on a lone table it picks the cell; it never nudges anything.
                let tap = drag == .move && (moved == nil || hypot(moved!.e, moved!.f) * geometry.scale < Double(Self.TAP_PX))
                if tap {
                    if !cancelled, let cell = lineTable()?.cellAt(Float(dragStartX), Float(dragStartY)) { cellSel = cell }
                } else if let m = moved {
                    if drag != .move || !moveToOtherPage(m) { _ = model.transform(selection, m) }
                }
            }
            loop.removeAll()
            dragMap = nil
            linePreview = nil
            lineBase = nil
            connPreview = nil
            connBase = nil
            shapePreview = nil
            shapeBase = nil
            guides = []
            lassoing = false
            changed(true)
        }
    }

    /// Carries a selection dragged mostly over another page onto that page. The copy is made first and the selection
    /// taken off its own page only after it worked, so a failed copy cannot lose it.
    private func moveToOtherPage(_ m: Affine) -> Bool {
        guard let l = layout else { return false }
        let src = model
        let boxes = src.order.filter { selection.contains($0) }.compactMap { self.boxOf($0) }
        if boxes.isEmpty { return false }
        let left = boxes.map { $0.l }.min()!
        let top = boxes.map { $0.t }.min()!
        let (ox, oy) = l.origin(src)
        let cx = ox + (left + boxes.map { $0.r }.max()!) / 2 + m.e
        let cy = oy + (top + boxes.map { $0.b }.max()!) / 2 + m.f
        guard let dst = l.pageAt(cx, cy), dst !== src else { return false }
        guard let clip = Clip.of("", src, selection, { self.boxOf($0) }) else { return false }
        let (dx, dy) = l.origin(dst)
        let ids = dst.paste(clip, Float(ox + left + m.e - dx), Float(oy + top + m.f - dy))
        if ids.isEmpty { return false }
        _ = src.delete(selection)
        becomeWork(dst)
        selection.formUnion(ids)
        return true
    }

    // ---- The lasso's drawing: the loop, the frame and its handles ----

    func drawLassoOverlay(_ ctx: CGContext) {
        ctx.saveGState()
        defer { ctx.restoreGState() }
        ctx.setStrokeColor(cgColor(Self.handleColor))
        ctx.setFillColor(cgColor(Self.handleColor))
        ctx.setLineWidth(2 * Self.PX)
        if loop.count >= 4 {
            for k in 0..<(loop.count / 2) {
                let p = CGPoint(x: sx(Double(loop[2 * k])), y: sy(Double(loop[2 * k + 1])))
                if k == 0 { ctx.move(to: p) } else { ctx.addLine(to: p) }
            }
            setDash(ctx, 14, 10)
            ctx.strokePath()
        }
        if let c = connectorAlone() {
            let e = c.ends { self.shapeNow($0) }
            let path = c.path { self.shapeNow($0) }
            func fpt(_ p: (Float, Float)) -> CGPoint { CGPoint(x: sx(Double(p.0)), y: sy(Double(p.1))) }
            let r = 12 * Self.PX
            for p in [e.a, e.b] { ctx.fillEllipse(in: CGRect(x: fpt(p).x - r, y: fpt(p).y - r, width: 2 * r, height: 2 * r)) } // ends: drag to move or re-attach
            // Bend points (or, with none, the middle) are squares: drag to bend.
            let s = 10 * Self.PX
            for m in c.via.isEmpty ? [Routes.middle(path)] : c.via { ctx.fill(CGRect(x: fpt(m).x - s, y: fpt(m).y - s, width: 2 * s, height: 2 * s)) }
            return
        }
        if cropTarget() != nil { drawCropOverlay(ctx); return }
        guard let q = selectionQuad() else { return }
        func spt(_ c: (Double, Double)) -> CGPoint { CGPoint(x: sx(c.0), y: sy(c.1)) }
        for (k, c) in [0, 1, 3, 2].enumerated() { if k == 0 { ctx.move(to: spt(q.corner(c))) } else { ctx.addLine(to: spt(q.corner(c))) } }
        ctx.closePath()
        setDash(ctx, 14, 10)
        ctx.strokePath()
        ctx.setLineDash(phase: 0, lengths: [])
        if drag == .rotate && dragMap != nil { return } // only the turned outline while turning
        if onlyHighlights() { return } // a highlight stays with its words: no handles to move, resize or turn it
        func dot(_ p: CGPoint, _ r: CGFloat) { ctx.fillEllipse(in: CGRect(x: p.x - r, y: p.y - r, width: 2 * r, height: 2 * r)) }
        if canRotate() { // a table has no angle, so no turning while one is selected
            let r = spt(q.handle(Double(Self.ROTATE_STEM_PX) / geometry.scale)), top = spt(q.topMiddle)
            ctx.move(to: top); ctx.addLine(to: r)
            setDash(ctx, 14, 10)
            ctx.strokePath()
            ctx.setLineDash(phase: 0, lengths: [])
            dot(r, 12 * Self.PX)
        }
        for c in 0...3 { dot(spt(q.corner(c)), 9 * Self.PX) }
        // A shape on its own: diamonds on a polygon's corners, a ring for a rectangle's corner radius.
        if dragMap == nil, let s = shapeAlone() {
            ctx.setFillColor(cgColor(Self.geoHandleColor))
            for (d, _, p) in geometryHandles(s) {
                let c = CGPoint(x: sx(Double(p.0)), y: sy(Double(p.1)))
                if d == .shapeCorner { dot(c, 11 * Self.PX) } else {
                    let h = 8 * Self.PX * 1.414
                    ctx.move(to: CGPoint(x: c.x, y: c.y - h)); ctx.addLine(to: CGPoint(x: c.x + h, y: c.y))
                    ctx.addLine(to: CGPoint(x: c.x, y: c.y + h)); ctx.addLine(to: CGPoint(x: c.x - h, y: c.y)); ctx.closePath()
                    ctx.fillPath()
                }
            }
            ctx.setFillColor(cgColor(Self.handleColor))
        }
        // While the whole table is being moved or resized, what is drawn for it follows the drag, like the frame does.
        func tpt(_ x: Float, _ y: Float) -> CGPoint {
            CGPoint(x: sx(Double(dragMap?.x(x, y) ?? x)), y: sy(Double(dragMap?.y(x, y) ?? y)))
        }
        guard let tbl = lineTable() else { return }
        // The cell that was tapped (for the row and column buttons).
        if let cell = cellSel, cell.0 < tbl.rows, cell.1 < tbl.cols {
            let (r, c) = cell
            let a = tpt(tbl.lineX(c), tbl.lineY(r)), b = tpt(tbl.lineX(c + 1), tbl.lineY(r + 1))
            ctx.setFillColor(cgColor(Self.cellColor))
            ctx.fill(CGRect(x: a.x, y: a.y, width: b.x - a.x, height: b.y - a.y))
            ctx.setFillColor(cgColor(Self.handleColor))
        }
        // A table on its own also has a square handle on each of its lines.
        let s9 = 9 * Self.PX
        for h in tbl.lineHandles(lineBase ?? tbl) {
            let p = tpt(h.x, h.y)
            ctx.fill(CGRect(x: p.x - s9, y: p.y - s9, width: 2 * s9, height: 2 * s9))
        }
    }
}
