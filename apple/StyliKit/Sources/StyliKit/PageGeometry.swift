import Foundation

/// Page sizes in the format's unit, 0.01 mm.
public enum PageSizes {
    private static let A4_SHORT = 21000
    private static let A4_LONG = 29700
    private static let LETTER_SHORT = 21590
    private static let LETTER_LONG = 27940

    /// Kotlin reads the uint32 width and height as signed Ints.
    private static func w(_ p: PageSet) -> Int { Int(Int32(bitPattern: p.width)) }
    private static func h(_ p: PageSet) -> Int { Int(Int32(bitPattern: p.height)) }

    public static func of(_ letter: Bool, _ landscape: Bool) -> (Int, Int) {
        let (w, h) = letter ? (LETTER_SHORT, LETTER_LONG) : (A4_SHORT, A4_LONG)
        return landscape ? (h, w) : (w, h)
    }

    /// A page's orientation is not stored: it is whether the width is larger than the height (a square is portrait).
    public static func isLandscape(_ p: PageSet) -> Bool { w(p) > h(p) }

    /// Letter, A4, or null for any other size (a PDF's own, say).
    public static func isLetter(_ p: PageSet) -> Bool? {
        let s = min(w(p), h(p)), l = max(w(p), h(p))
        if s == LETTER_SHORT && l == LETTER_LONG { return true }
        if s == A4_SHORT && l == A4_LONG { return false }
        return nil
    }

    /// The same page turned to [landscape] or portrait: the sides swap, the paper stays the same.
    public static func withOrientation(_ p: PageSet, _ landscape: Bool) -> PageSet {
        if isLandscape(p) == landscape { return p }
        var b = p
        b.width = p.height; b.height = p.width
        return b
    }

    /// The papers to choose from, short side then long side in page units.
    public enum Paper: CaseIterable, Hashable {
        case a4, letter, legal, a5, a3, b5

        public var label: String {
            switch self { case .a4: return "A4"; case .letter: return "Letter"; case .legal: return "Legal"; case .a5: return "A5"; case .a3: return "A3"; case .b5: return "B5" }
        }

        public var short: Int {
            switch self { case .a4: return 21000; case .letter: return 21590; case .legal: return 21590; case .a5: return 14800; case .a3: return 29700; case .b5: return 17600 }
        }

        public var long: Int {
            switch self { case .a4: return 29700; case .letter: return 27940; case .legal: return 35560; case .a5: return 21000; case .a3: return 42000; case .b5: return 25000 }
        }
    }

    public static func of(_ paper: Paper, _ landscape: Bool) -> (Int, Int) { landscape ? (paper.long, paper.short) : (paper.short, paper.long) }

    /// The paper a page is on, or null for any other size (a PDF's own, say).
    public static func paperOf(_ p: PageSet) -> Paper? { Paper.allCases.first { $0.short == min(w(p), h(p)) && $0.long == max(w(p), h(p)) } }

    /// The same page on [paper], keeping its orientation.
    public static func withPaper(_ p: PageSet, _ paper: Paper) -> PageSet {
        let (w, h) = of(paper, isLandscape(p))
        var b = p
        b.width = UInt32(truncatingIfNeeded: w); b.height = UInt32(truncatingIfNeeded: h)
        return b
    }

    /// The same page on Letter or A4 paper, keeping its orientation.
    public static func withPaper(_ p: PageSet, _ letter: Bool) -> PageSet {
        let (w, h) = of(letter, isLandscape(p))
        var b = p
        b.width = UInt32(truncatingIfNeeded: w); b.height = UInt32(truncatingIfNeeded: h)
        return b
    }
}

/// Where the page is on the screen. Everything on the page is in units of 0.01 mm; the screen shows
/// `screen = page * scale + (tx, ty)`. No Android types, so it can be unit tested.
///
/// A fixed page keeps its sheet on the screen (it can be panned only as far as its edges); an infinite
/// canvas has no edges, only a limit so coordinates stay far inside the format's 32-bit range.
public final class PageGeometry {
    public let pageW: Int
    public let pageH: Int
    public let infinite: Bool
    /// Screen pixels per unit when the page is shown at its real size.
    private let oneToOne: Double
    /// For a surface of several pages: the width (or height) of the page at the start and at the end along each axis, so
    /// the first and last page can scroll to the middle of the screen. A single page is both.
    private let startW: Int
    private let endW: Int
    private let startH: Int
    private let endH: Int

    public init(_ pageW: Int, _ pageH: Int, _ infinite: Bool, _ oneToOne: Double, startW: Int? = nil, endW: Int? = nil, startH: Int? = nil, endH: Int? = nil) {
        self.pageW = pageW; self.pageH = pageH; self.infinite = infinite; self.oneToOne = oneToOne
        self.startW = startW ?? pageW; self.endW = endW ?? pageW; self.startH = startH ?? pageH; self.endH = endH ?? pageH
        self.scale = oneToOne
        self.fitWidth = pageW
    }

    public private(set) var scale: Double
    public private(set) var tx = 0.0
    public private(set) var ty = 0.0
    private var viewW = 0
    private var viewH = 0
    private var fitWidth: Int // the width of the page [fit] fitted, which says what "zoomed out" means

    private var minScale: Double { infinite ? oneToOne * 0.1 : min(wholePageScale(), widthScale()) * 0.35 }
    private var maxScale: Double { max(oneToOne * 8, minScale) }

    /// The zoom at which the whole surface is in view with its margin (the overview).
    public func overviewScale() -> Double { wholePageScale() }

    private func widthScale() -> Double { (Double(viewW) - 2 * PageGeometry.MARGIN) / Double(pageW) }
    private func wholePageScale() -> Double { min(widthScale(), (Double(viewH) - 2 * PageGeometry.MARGIN) / Double(pageH)) }

    private func widthScale(_ fitW: Int) -> Double { (Double(viewW) - 2 * PageGeometry.MARGIN) / Double(fitW) }

    /// Start position for a view of this size: a fixed page fits the width, a canvas starts at real size. When
    /// this is a whole notebook's surface, [fitW] is the width of the page to fit (not the surface's).
    public func fit(_ viewW: Int, _ viewH: Int, fitW: Int? = nil) {
        let fitW = fitW ?? pageW
        self.viewW = viewW
        self.viewH = viewH
        self.fitWidth = fitW
        if viewW <= 0 || viewH <= 0 { return }
        if infinite {
            scale = oneToOne
            tx = PageGeometry.MARGIN * 2
            ty = PageGeometry.MARGIN * 2
        } else {
            scale = widthScale(fitW)
            tx = PageGeometry.MARGIN
            ty = PageGeometry.MARGIN
        }
        clamp()
    }

    /// The scale that [fit] gives: 100% in the zoom indicator. A fixed page fits its width, a canvas shows real size.
    public func fitScale(_ fitW: Int? = nil) -> Double { infinite ? oneToOne : widthScale(fitW ?? pageW) }

    /// How far in the view is, as a percentage of [fitScale]: 100 is the page fitted to the width of the screen.
    public func percent(_ fitW: Int? = nil) -> Int {
        if viewW <= 0 || viewH <= 0 { return 100 }
        let ref = fitScale(fitW)
        return ref <= 0.0 ? 100 : Int(truncatingIfNeeded: (scale / ref * 100).roundToLong())
    }

    /// Takes the zoom and position of [other] (the same view of a surface that has since changed).
    public func restore(_ other: PageGeometry) {
        scale = other.scale
        tx = other.tx
        ty = other.ty
        clamp()
    }

    /// Scrolls so the point (x, y) of the surface is at the top left of the screen, as far as the edges allow.
    public func scrollTo(_ x: Double, _ y: Double) {
        tx = PageGeometry.MARGIN - x * scale
        ty = PageGeometry.MARGIN - y * scale
        clamp()
    }

    /// Sets the zoom and offset together, as far as the zoom limits and the edges allow (the zoom into a page animates through this).
    public func viewTo(_ scale: Double, _ tx: Double, _ ty: Double) {
        self.scale = scale
        self.tx = tx
        self.ty = ty
        clamp()
    }

    /// Puts the surface's offset at ([tx], [ty]), as far as the edges allow (keeping a place on the screen when pages come or go).
    public func offsetTo(_ tx: Double, _ ty: Double) {
        self.tx = tx
        self.ty = ty
        clamp()
    }

    /// Moves by [dx] pixels sideways and [dy] down, as far as the edges allow (the settling of a scroll).
    public func slideBy(_ dx: Double, _ dy: Double = 0.0) {
        tx += dx
        ty += dy
        clamp()
    }

    public func zoomBy(_ factor: Double, _ focusX: Double, _ focusY: Double) {
        let next = (scale * factor).coerceIn(minScale, maxScale)
        let f = next / scale
        tx = focusX - (focusX - tx) * f
        ty = focusY - (focusY - ty) * f
        scale = next
        clamp()
    }

    /// Pans, as far as the page's edges allow; returns the part of (dx, dy) that could not be applied.
    @discardableResult
    public func panBy(_ dx: Double, _ dy: Double) -> (Double, Double) {
        let x0 = tx
        let y0 = ty
        tx += dx
        ty += dy
        clamp()
        return (dx - (tx - x0), dy - (ty - y0))
    }

    private func clamp() {
        scale = scale.coerceIn(minScale, max(maxScale, minScale))
        if infinite {
            // The view's top left corner may not go further than this from the origin.
            tx = tx.coerceIn(-PageGeometry.LIMIT * scale, PageGeometry.LIMIT * scale)
            ty = ty.coerceIn(-PageGeometry.LIMIT * scale, PageGeometry.LIMIT * scale)
        } else {
            let free = freedom()
            tx = clampAxis(tx, Double(pageW) * scale, viewW, Double(startW) * scale, Double(endW) * scale, free)
            ty = clampAxis(ty, Double(pageH) * scale, viewH, Double(startH) * scale, Double(endH) * scale, free)
        }
    }

    /// How loose the edges are: 0 for a page about fitted to the screen (90% or more of the zoom indicator) up to 1 when
    /// zoomed out to 82% or less, changing smoothly between so nothing jumps while pinching.
    private func freedom() -> Double {
        let ref = widthScale(fitWidth)
        return ref <= 0.0 ? 0.0 : ((0.9 - scale / ref) / 0.08).coerceIn(0.0, 1.0)
    }

    /// Where the offset may be. Normally: a surface that fits the screen is centred; a bigger one scrolls until its first
    /// (or last) page is at the margin, or in the middle if it is smaller than the screen. Zoomed out ([free] towards 1)
    /// it may go on until only the first (or last) page is left, wholly on the screen at the far edge: one page always
    /// stays in view, and there is room to move the pages about.
    private func clampAxis(_ t: Double, _ size: Double, _ view: Int, _ startPx: Double, _ endPx: Double, _ free: Double) -> Double {
        let lo: Double
        let hi: Double
        let v = Double(view)
        if size + 2 * PageGeometry.MARGIN <= v { lo = (v - size) / 2; hi = lo } else {
            lo = v - size - max(PageGeometry.MARGIN, (v - endPx) / 2); hi = max(PageGeometry.MARGIN, (v - startPx) / 2)
        }
        let a = endPx - size
        let b = v - startPx
        return t.coerceIn(lo + (min(a, b) - lo) * free, hi + (max(a, b) - hi) * free)
    }

    public func toPageX(_ sx: Double) -> Double { (sx - tx) / scale }
    public func toPageY(_ sy: Double) -> Double { (sy - ty) / scale }
    public func toScreenX(_ px: Double) -> Double { px * scale + tx }
    public func toScreenY(_ py: Double) -> Double { py * scale + ty }

    /// What the view shows, in page units: left, top, right, bottom.
    public func visible() -> [Double] { [toPageX(0.0), toPageY(0.0), toPageX(Double(viewW)), toPageY(Double(viewH))] }

    /// The room round a fitted page: 24 points, narrower on a phone (set once at launch) so the page fills more of its width.
    nonisolated(unsafe) public static var MARGIN = 24.0
    public static let LIMIT = 100_000_000.0 // 1 km
    public static let MIN_GAP_PX = 6.0

    /// The template lines between [from] and [to] (page units): `offset + k * step`. Nothing when
    /// they would sit closer than a few pixels, which would only be a grey smear.
    public static func lines(_ from: Double, _ to: Double, _ step: Int, _ offset: Int, _ scale: Double) -> [Int] {
        if Double(step) * scale < MIN_GAP_PX || to < from { return [] }
        let first = toLong(((from - Double(offset)) / Double(step)).rounded(.up))
        let last = toLong(((to - Double(offset)) / Double(step)).rounded(.down))
        if first > last { return [] }
        return (first...last).map { Int(Int32(truncatingIfNeeded: offset &+ $0 &* step)) }
    }

    /// Kotlin's Double.toLong(): NaN is 0 and the rest is cut to the Long range.
    private static func toLong(_ d: Double) -> Int {
        if d.isNaN { return 0 }
        if d >= 9.223372036854775807e18 { return Int.max }
        if d <= -9.223372036854775808e18 { return Int.min }
        return Int(d)
    }
}
