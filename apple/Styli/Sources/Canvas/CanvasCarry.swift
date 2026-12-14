// Untested: written on Linux from InkCanvasView.kt (rearranging pages); not compiled until it is built on a Mac.
import UIKit
import StyliKit

/// The page lifted while a finger holds it, seen from afar, and where the finger is (InkCanvasView.kt's carry fields).
final class CarryState: NSObject {
    /// The page lifted, while one is.
    var page: PageModel?
    /// Where the finger is.
    var x: CGFloat = 0
    var y: CGFloat = 0
    /// Where the finger went down, the point the page was picked up from.
    var downX: CGFloat = 0
    var downY: CGFloat = 0
    /// The wait for the finger to stay put.
    var hold: Timer?
    /// How many fingers were on the glass when last seen: a finger coming down arms the hold.
    var fingerCount = 0
    /// The canvas this belongs to (the view sets it when it arms the hold).
    weak var view: InkCanvasView?

    /// The scroll that runs while a finger near an edge of the screen pushes the surface that way.
    private var push: CADisplayLink?
    private var pushTick: CFTimeInterval = 0

    func cancelHold() { hold?.invalidate(); hold = nil }

    func startPush() {
        stopPush()
        pushTick = CACurrentMediaTime()
        let link = CADisplayLink(target: self, selector: #selector(pushStep(_:)))
        link.add(to: .main, forMode: .common)
        push = link
    }

    func stopPush() { push?.invalidate(); push = nil }

    /// While a page is carried, a finger near the edge of the screen scrolls the view that way (not near the bin).
    @objc private func pushStep(_ link: CADisplayLink) {
        guard let v = view, page != nil else { stopPush(); return }
        let now = CACurrentMediaTime()
        let dt = min(max(now - pushTick, 0), 0.05)
        pushTick = now
        let d = InkCanvasView.PX
        let zone = 96 * d
        let top = 120 * d // the button row at the top is not a place to push against
        let bin = v.carryBin()
        func pushAmount(_ pos: CGFloat, _ size: CGFloat, _ from: CGFloat) -> Double {
            if pos < from + zone { return Double(min(max(1 - (pos - from) / zone, 0), 1)) }
            if pos > size - zone { return -Double(min(max(1 - (size - pos) / zone, 0), 1)) }
            return 0.0
        }
        let dx = pushAmount(x, v.bounds.width, 0)
        let nearBin = x > bin.minX - bin.width && x < bin.maxX + bin.width
        let dy = (y > v.bounds.height - zone && nearBin) ? 0.0 : pushAmount(y, v.bounds.height, top - zone)
        if dx != 0.0 || dy != 0.0 {
            _ = v.geometry.panBy(dx * 900 * Double(d) * dt, dy * 900 * Double(d) * dt)
            v.invalidate()
        }
    }
}

extension InkCanvasView {
    // ---- Rearranging pages: seen from afar, hold a finger on a page to lift it, drag it to an empty cell (it moves),
    // another page (the two swap) or the bin (it is deleted), and let go. Page changes have their own undo. ----

    static let CARRY_HOLD_MS: TimeInterval = 0.5 // a finger held this long on a page, seen from afar, lifts it
    static let CARRY_DASH = 0xFF1A_73E8 as UInt32
    static let CARRY_HOT = 0x331A_73E8 as UInt32
    static let CARRY_GHOST = 0xCCFF_FFFF as UInt32
    static let BIN_RED = 0xFFB3_261E as UInt32
    static let BIN_RED_DIM = 0x66B3_261E as UInt32
    static let BIN_RED_SOLID = 0xCCB3_261E as UInt32

    /// A finger went down: if the pages are seen from afar and it stays put for a moment, the page under it is lifted.
    func armCarry(_ p: CGPoint) {
        carrying.view = self
        carrying.downX = p.x; carrying.downY = p.y
        carrying.cancelHold()
        let t = Timer(timeInterval: Self.CARRY_HOLD_MS, repeats: false) { [weak self] _ in self?.startCarry() }
        carrying.hold = t
        RunLoop.main.add(t, forMode: .common)
    }

    func startCarry() {
        carrying.hold = nil
        guard let l = layout else { return }
        if !gestureActive || pinched || carrying.page != nil || choosing != nil || moveTotal >= Double(Self.TAP_PX) * 1.5 { return }
        if vp.infinite || vp.percent(max(1, Int(work.page.width))) >= Self.ZOOMED_OUT_PERCENT { return }
        guard let p = l.pageAt(vp.toPageX(Double(carrying.downX)), vp.toPageY(Double(carrying.downY))) else { return }
        finishText()
        stopGlide()
        gridCell = nil
        plusCell = nil
        velocity.removeAll()
        carrying.page = p
        carrying.x = lastX; carrying.y = lastY
        carrying.startPush()
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        invalidate()
    }

    /// Every touch while a page is lifted goes here: the page follows the finger, and letting go drops it.
    func carryTouch(_ phase: UITouch.Phase, _ p: CGPoint) -> Bool {
        guard let page = carrying.page else { return true }
        if phase == .moved || phase == .ended {
            carrying.x = p.x; carrying.y = p.y
            invalidate()
        }
        if phase == .ended { dropCarry(page) }
        if phase == .ended || phase == .cancelled {
            carrying.page = nil
            carrying.stopPush()
            carrying.cancelHold()
            gestureActive = false
            invalidate()
        }
        return true
    }

    /// The bin, at the bottom middle of the screen (the same on screen whatever the view).
    func carryBin() -> CGRect {
        let d = Self.PX
        let size = 88 * d
        let bottom = bounds.height - safeAreaInsets.bottom - 24 * d
        return CGRect(x: bounds.width / 2 - size / 2, y: bottom - size, width: size, height: size)
    }

    func dropCarry(_ p: PageModel) {
        guard let l = layout else { return }
        if carryBin().contains(CGPoint(x: carrying.x, y: carrying.y)) {
            pagesChanged { notebook.deletePage(p) } // a page change, so it can be taken back from the page menu
            return
        }
        let slot = l.slotAt(vp.toPageX(Double(carrying.x)), vp.toPageY(Double(carrying.y)))
        pagesChanged { notebook.movePage(p, slot.0, slot.1, look: emptyLook) }
    }

    /// The cells the page can be dropped on (dashed), the one under the finger (tinted, or edged where a page will swap
    /// with it), the pale sheet the lifted page leaves behind, the sheet at the finger, and the bin (pale when the page
    /// is the last one, which cannot be deleted).
    func drawCarry(_ ctx: CGContext) {
        guard let p = carrying.page, let l = layout else { return }
        let w = CGFloat(p.page.width), h = CGFloat(p.page.height)
        let bin = carryBin()
        let at = CGPoint(x: carrying.x, y: carrying.y)
        let overBin = bin.contains(at)
        let target = overBin ? nil : l.slotAt(vp.toPageX(Double(carrying.x)), vp.toPageY(Double(carrying.y)))
        ctx.saveGState()
        for (c, r) in l.slots(vp.visible()) {
            let b = cellOnScreen(l, c, r)
            let here = notebook.at(c, r)
            let hot = target.map { $0.0 == c && $0.1 == r } ?? false
            if here == nil || here === p {
                if hot { ctx.setFillColor(cgColor(Self.CARRY_HOT)); ctx.fill(b) }
                ctx.setStrokeColor(cgColor(Self.CARRY_DASH))
                ctx.setLineWidth(4 * Self.PX)
                ctx.setLineDash(phase: 0, lengths: [18 * Self.PX, 12 * Self.PX])
                ctx.stroke(b)
            } else if hot {
                ctx.setLineDash(phase: 0, lengths: [])
                ctx.setStrokeColor(cgColor(Self.CARRY_DASH))
                ctx.setLineWidth(8 * Self.PX) // a page there: the two swap
                ctx.stroke(b)
            }
            if here === p { // the lifted page leaves a pale sheet behind
                ctx.setFillColor(cgColor(Self.CARRY_GHOST))
                ctx.fill(b)
            }
        }
        let gw = w * CGFloat(vp.scale), gh = h * CGFloat(vp.scale)
        let sheet = CGRect(x: at.x - gw / 2, y: at.y - gh / 2, width: gw, height: gh)
        ctx.setLineDash(phase: 0, lengths: [])
        ctx.setFillColor(cgColor(Self.CARRY_GHOST))
        ctx.fill(sheet)
        ctx.setStrokeColor(cgColor(Self.sheetEdgeColor))
        ctx.setLineWidth(Self.PX)
        ctx.stroke(sheet)
        // The bin: the tablet's red rounded square with a can in it (pale on the last page, which cannot be deleted).
        let last = notebook.pages.count == 1
        ctx.setFillColor(cgColor(last ? Self.BIN_RED_DIM : overBin ? Self.BIN_RED : Self.BIN_RED_SOLID))
        ctx.addPath(UIBezierPath(roundedRect: bin, cornerRadius: 24 * Self.PX).cgPath)
        ctx.fillPath()
        let cx = bin.midX, cy = bin.midY
        ctx.setStrokeColor(UIColor.white.cgColor)
        ctx.setLineWidth(5 * Self.PX)
        ctx.setLineCap(.round)
        ctx.stroke(CGRect(x: cx - 16 * Self.PX, y: cy - 8 * Self.PX, width: 32 * Self.PX, height: 34 * Self.PX)) // the can
        ctx.move(to: CGPoint(x: cx - 24 * Self.PX, y: cy - 12 * Self.PX))
        ctx.addLine(to: CGPoint(x: cx + 24 * Self.PX, y: cy - 12 * Self.PX)) // the lid
        ctx.move(to: CGPoint(x: cx - 8 * Self.PX, y: cy - 20 * Self.PX))
        ctx.addLine(to: CGPoint(x: cx + 8 * Self.PX, y: cy - 20 * Self.PX))
        ctx.strokePath()
        ctx.restoreGState()
    }
}
