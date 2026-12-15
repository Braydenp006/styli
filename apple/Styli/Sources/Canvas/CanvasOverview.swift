// Untested: written on Linux from InkCanvasView.kt's overview taps and page choosing; not compiled or run until it is built on a Mac.
import SwiftUI
import UIKit
import StyliKit

extension InkCanvasView {
    static let PLUS_MIN_PX: CGFloat = 14 * PX // an empty cell narrower than this is not drawn
    static let PLUS_DASH_PX: CGFloat = 70 * PX // dashed outlines only on cells wider than this

    /// The smallest the plus button gets: about a fingertip (24 points each way from the middle).
    var plusMinRadius: CGFloat { 24 }

    /// A finger tap at the screen point while the pages are seen from afar (see [OverviewTaps]).
    func tapFromAfar(_ x: CGFloat, _ y: CGFloat) {
        guard let l = layout else { return }
        let wx = vp.toPageX(Double(x)), wy = vp.toPageY(Double(y))
        let hit = l.pageAt(wx, wy)
        let slot = l.slotAt(wx, wy)
        let empty: (Int, Int)? = notebook.at(slot.0, slot.1) == nil ? slot : nil
        if choosing != nil { if let hit { toggleChosen(hit) } } // choosing pages for a PDF: a tap ticks or unticks a page, and adds nothing
        else if let hit { plusCell = nil; zoomIntoPage(hit) }
        else if let empty { tapEmptyCell(empty, x, y) }
        else if plusCell != nil { plusCell = nil; invalidate() }
    }

    func cellOnScreen(_ l: NotebookLayout, _ c: Int, _ r: Int) -> CGRect {
        let q = l.slotRect(c, r, Int(emptyLook.width), Int(emptyLook.height))
        let x0 = vp.toScreenX(q[0]), y0 = vp.toScreenY(q[1]), x1 = vp.toScreenX(q[0] + q[2]), y1 = vp.toScreenY(q[1] + q[3])
        return CGRect(x: x0, y: y0, width: x1 - x0, height: y1 - y0)
    }

    /// A finger tap at the screen point on the empty cell [cell]: the first shows a plus there, a tap on that plus adds a page.
    func tapEmptyCell(_ cell: (Int, Int), _ x: CGFloat, _ y: CGFloat) {
        guard let l = layout else { return }
        let b = cellOnScreen(l, cell.0, cell.1)
        switch OverviewTaps.emptyCell(plusCell, cell, Double(b.minX), Double(b.minY), Double(b.maxX), Double(b.maxY), Double(x), Double(y), minRadius: Double(plusMinRadius)) {
        case .addPage: pagesChanged { notebook.addAt(work, cell.0, cell.1, look: emptyLook) != nil } // the cell is shown in the chosen size
        case .showPlus: plusCell = cell; invalidate()
        }
    }

    /// Changes the pages (adds one) and keeps the page that was in the middle of the screen where it was.
    func pagesChanged(_ change: () -> Bool) {
        finishText()
        let old = layout
        let cells = notebook.pages.map { (ObjectIdentifier($0), Int($0.page.col), Int($0.page.row)) }
        let tx = vp.tx, ty = vp.ty
        let mx = vp.toPageX(Double(bounds.width) / 2), my = vp.toPageY(Double(bounds.height) / 2)
        if !change() { return }
        plusCell = nil
        if let c = choosing {
            let kept = c.filter { p in notebook.pages.contains { $0 === p } }
            if kept.count != c.count { choosing = kept; onChosenChanged?() }
        }
        // Looked up in the old layout, which is the one that still matches the cells recorded above.
        let same = notebook.pages.filter { p in cells.contains { $0.0 == ObjectIdentifier(p) && $0.1 == Int(p.page.col) && $0.2 == Int(p.page.row) } }
        let keep = old?.nearestOf(same, mx, my)
        let before = keep.flatMap { old?.origin($0) }
        if !notebook.pages.contains(where: { $0 === work }) { selection.removeAll(); cellSel = nil; loop.removeAll(); dragMap = nil; work = notebook.current }
        else { try? notebook.go(work) }
        rebuildLayout(false)
        if let keep, let before, notebook.pages.contains(where: { $0 === keep }), let after = layout?.origin(keep) {
            vp.offsetTo(tx - (after.0 - before.0) * vp.scale, ty - (after.1 - before.1) * vp.scale)
        }
        onPageChanged?()
        onChanged?()
        invalidate()
    }

    /// Seen from afar, every empty cell (and the ring round the grid) shows as an outline; the cell whose plus is showing has it.
    func drawPlusCells(_ ctx: CGContext) {
        guard let l = layout, choosing == nil, !vp.infinite, vp.percent(max(1, Int(work.page.width))) < Self.ZOOMED_OUT_PERCENT else { return }
        // Far out there can be hundreds of cells: they go in one path, and ones too small to tap are left out.
        let boxes = CGMutablePath()
        var biggest: CGFloat = 0
        for (c, r) in l.slots(vp.visible()) {
            let b = cellOnScreen(l, c, r)
            if b.width < Self.PLUS_MIN_PX { break } // every cell is this size or smaller: nothing to tap, nothing to draw
            if b.maxX < 0 || b.maxY < 0 || b.minX > bounds.width || b.minY > bounds.height || notebook.at(c, r) != nil { continue }
            biggest = max(biggest, b.width)
            boxes.addRect(b)
        }
        ctx.saveGState()
        ctx.setStrokeColor(cgColor(0xFFB0_B0B0))
        if biggest >= Self.PLUS_DASH_PX { ctx.setLineWidth(3 * Self.PX); ctx.setLineDash(phase: 0, lengths: [18 * Self.PX, 12 * Self.PX]) } // dashes only where they can be seen
        else { ctx.setLineWidth(2 * Self.PX) }
        ctx.addPath(boxes)
        ctx.strokePath()
        ctx.restoreGState()
        guard let pc = plusCell, notebook.at(pc.0, pc.1) == nil else { return }
        let b = cellOnScreen(l, pc.0, pc.1)
        let radius = CGFloat(OverviewTaps.plusRadius(Double(b.minX), Double(b.minY), Double(b.maxX), Double(b.maxY), minRadius: Double(plusMinRadius)))
        ctx.saveGState()
        ctx.setFillColor(cgColor(0x331A_73E8))
        ctx.fillEllipse(in: CGRect(x: b.midX - radius, y: b.midY - radius, width: 2 * radius, height: 2 * radius))
        let arm = radius * 0.5
        ctx.setStrokeColor(cgColor(0xFF8A_8A8A)); ctx.setLineWidth(6 * Self.PX); ctx.setLineCap(.round)
        ctx.move(to: CGPoint(x: b.midX - arm, y: b.midY)); ctx.addLine(to: CGPoint(x: b.midX + arm, y: b.midY))
        ctx.move(to: CGPoint(x: b.midX, y: b.midY - arm)); ctx.addLine(to: CGPoint(x: b.midX, y: b.midY + arm))
        ctx.strokePath()
        ctx.restoreGState()
    }

    // ---- Choosing pages for a PDF of some of them: the pages are seen from afar, and a tap on one ticks or unticks it. ----

    /// Whether pages can be chosen here: there must be more than one, all separate pages (an infinite canvas is not laid out in pages).
    func canChoosePages() -> Bool { layout != nil && notebook.pages.count > 1 }

    /// Whether pages are being chosen.
    var choosingPages: Bool { choosing != nil }

    /// Starts choosing pages: zooms out to show them all, none ticked. False if pages cannot be chosen in this note.
    @discardableResult func startChoosingPages() -> Bool {
        if !canChoosePages() { return false }
        finishText()
        plusCell = nil
        choosing = []
        if bounds.width > 0 && bounds.height > 0 { overview() } else { chooseWhenSized = true }
        onChosenChanged?()
        invalidate()
        return true
    }

    /// Stops choosing pages; the ticks go.
    func stopChoosingPages() {
        choosing = nil; chooseWhenSized = false
        onChosenChanged?()
        invalidate()
    }

    /// The pages ticked, in reading order (the order they are exported in).
    func chosenPages() -> [PageModel] { choosing.map { OverviewTaps.inOrder(readingOrder(), $0) } ?? [] }

    func toggleChosen(_ p: PageModel) {
        guard var c = choosing else { return }
        if let i = c.firstIndex(where: { $0 === p }) { c.remove(at: i) } else { c.append(p) }
        choosing = c
        onChosenChanged?()
        invalidate()
    }

    /// While choosing, every page has a hexagon in its top right corner (the selection mark, as on library cards): ticked
    /// pages are tinted and outlined in honey, with a honey hexagon and a tick. Pages are paper, so the colours are the light ones.
    func drawChosen(_ ctx: CGContext) {
        guard let c = choosing, let l = layout else { return }
        ctx.saveGState()
        ctx.setLineDash(phase: 0, lengths: [])
        for p in notebook.pages {
            let (ox, oy) = l.origin(p)
            let x0 = vp.toScreenX(ox), y0 = vp.toScreenY(oy), x1 = vp.toScreenX(ox + Double(p.page.width)), y1 = vp.toScreenY(oy + Double(p.page.height))
            let rect = CGRect(x: x0, y: y0, width: x1 - x0, height: y1 - y0)
            if rect.maxX < 0 || rect.maxY < 0 || rect.minX > bounds.width || rect.minY > bounds.height { continue }
            let on = c.contains { $0 === p }
            if on {
                ctx.setFillColor(cgColor(0x33F2_A20F)); ctx.fill(rect)                                       // honey-tint
                ctx.setStrokeColor(cgColor(0xFF97_5500)); ctx.setLineWidth(8 * Self.PX); ctx.stroke(rect)   // honey-text
            }
            let r = min(14, rect.width / 6)
            let cx = rect.maxX - r - 6, cy = rect.minY + r + 6
            let hex = hexagonPath(in: CGRect(x: cx - r * 0.866, y: cy - r, width: r * 1.732, height: 2 * r)).cgPath
            ctx.setLineJoin(.round)
            ctx.addPath(hex); ctx.setFillColor(cgColor(on ? 0xFFF2_A20F : 0xEEFF_FDF8)); ctx.fillPath()      // honey, or surface
            ctx.addPath(hex); ctx.setStrokeColor(cgColor(on ? 0xFF97_5500 : 0xFF85_7760)); ctx.setLineWidth(3 * Self.PX); ctx.strokePath()
            if on {
                ctx.addPath(hexTickPath(CGPoint(x: cx, y: cy), r).cgPath)
                ctx.setStrokeColor(cgColor(0xFF1E_1B17)); ctx.setLineWidth(5 * Self.PX); ctx.setLineCap(.round); ctx.strokePath() // on-honey
            }
        }
        ctx.restoreGState()
    }
}
