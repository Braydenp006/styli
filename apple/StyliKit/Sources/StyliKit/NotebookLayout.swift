import Foundation

/// Where each page of a notebook sits on one scrolling surface ("the world", in page units). Pages are in their
/// grid cells with a small [gap] between: a column is as wide as its widest page and a row as tall as its tallest,
/// and a page sits at the top left of its cell. Columns and rows that hold no page still take room, as wide or
/// tall as the biggest page, so a page put far from the others stays far. Pure Kotlin.
public final class NotebookLayout {
    private let pages: [PageModel]
    private let gap: Int
    private let cols: [Int] // columns and rows that hold a page
    private let rows: [Int]
    private let emptyW: Int
    private let emptyH: Int
    private let allCols: [Int]
    private let allRows: [Int]
    private let colW: [Int: Int]
    private let rowH: [Int: Int]
    private let colX: [Int: Int]
    private let rowY: [Int: Int]

    public let worldW: Int
    public let worldH: Int

    /// The width of the first and last column and the height of the first and last row: how far the ends of the surface can scroll.
    public let firstColW: Int
    public let lastColW: Int
    public let firstRowH: Int
    public let lastRowH: Int

    /// Each column's left edge and width, for settling a horizontal scroll onto one (only columns that hold a page).
    public let columns: [(Double, Double)]

    // Kotlin reads the page's uint32 width and height, and its col and row, as Ints.
    private static func col(_ p: PageModel) -> Int { Int(p.page.col) }
    private static func row(_ p: PageModel) -> Int { Int(p.page.row) }
    private static func w(_ p: PageModel) -> Int { Int(Int32(bitPattern: p.page.width)) }
    private static func h(_ p: PageModel) -> Int { Int(Int32(bitPattern: p.page.height)) }

    public init(_ pages: [PageModel], gap: Int = NotebookLayout.GAP, refW: Int = 0, refH: Int = 0) {
        self.pages = pages
        self.gap = gap
        cols = Array(Set(pages.map(NotebookLayout.col))).sorted()
        rows = Array(Set(pages.map(NotebookLayout.row))).sorted()
        // Every column and row from the first to the last takes room, empty ones too (as wide or tall as the biggest
        // page), so a page put far away stays far away.
        // With a reference size ([refW] by [refH], what an empty cell shows) they are that size, and no column or row is
        // smaller, so an empty cell never overhangs its neighbours; without one, the biggest page's size.
        let emptyW = refW > 0 ? refW : pages.map(NotebookLayout.w).max()!
        let emptyH = refH > 0 ? refH : pages.map(NotebookLayout.h).max()!
        self.emptyW = emptyW; self.emptyH = emptyH
        let allCols = Array(cols.first!...cols.last!)
        let allRows = Array(rows.first!...rows.last!)
        self.allCols = allCols; self.allRows = allRows
        var colW: [Int: Int] = [:]
        for c in allCols {
            let v = max(pages.filter { NotebookLayout.col($0) == c }.map(NotebookLayout.w).max() ?? 0, refW > 0 ? refW : 0)
            colW[c] = v > 0 ? v : emptyW
        }
        var rowH: [Int: Int] = [:]
        for r in allRows {
            let v = max(pages.filter { NotebookLayout.row($0) == r }.map(NotebookLayout.h).max() ?? 0, refH > 0 ? refH : 0)
            rowH[r] = v > 0 ? v : emptyH
        }
        self.colW = colW; self.rowH = rowH
        var colX: [Int: Int] = [:]
        var x = 0
        for c in allCols { colX[c] = x; x += colW[c]! + gap }
        var rowY: [Int: Int] = [:]
        var y = 0
        for r in allRows { rowY[r] = y; y += rowH[r]! + gap }
        self.colX = colX; self.rowY = rowY
        worldW = max(1, allCols.reduce(0) { $0 + colW[$1]! } + gap * (allCols.count - 1))
        worldH = max(1, allRows.reduce(0) { $0 + rowH[$1]! } + gap * (allRows.count - 1))
        firstColW = colW[cols.first!]!
        lastColW = colW[cols.last!]!
        firstRowH = rowH[rows.first!]!
        lastRowH = rowH[rows.last!]!
        columns = cols.map { (Double(colX[$0]!), Double(colW[$0]!)) }
    }

    /// The top left corner of [p]'s sheet on the surface.
    public func origin(_ p: PageModel) -> (Double, Double) { (Double(colX[NotebookLayout.col(p)]!), Double(rowY[NotebookLayout.row(p)]!)) }

    private func distance(_ p: PageModel, _ x: Double, _ y: Double) -> Double {
        let (ox, oy) = origin(p)
        let dx = max(max(ox - x, x - (ox + Double(NotebookLayout.w(p)))), 0.0)
        let dy = max(max(oy - y, y - (oy + Double(NotebookLayout.h(p)))), 0.0)
        return hypot(dx, dy)
    }

    /// The first of [list] with the least [key] (Kotlin's minBy).
    private static func minBy<T>(_ list: [T], _ key: (T) -> Double) -> T? {
        guard var best = list.first else { return nil }
        var bk = key(best)
        for x in list.dropFirst() { let k = key(x); if k < bk { best = x; bk = k } }
        return best
    }

    /// The page whose sheet holds the point, or null in a gap or an empty cell.
    public func pageAt(_ x: Double, _ y: Double) -> PageModel? { pages.first { distance($0, x, y) == 0.0 } }

    /// The page whose sheet is closest to the point (the one holding it, if any).
    /// The one of [candidates] nearest the surface point ([x], [y]); null if there are none.
    public func nearestOf(_ candidates: [PageModel], _ x: Double, _ y: Double) -> PageModel? { NotebookLayout.minBy(candidates) { distance($0, x, y) } }

    public func nearest(_ x: Double, _ y: Double) -> PageModel { NotebookLayout.minBy(pages) { distance($0, x, y) }! }

    /// The pages whose sheets touch the box (left, top, right, bottom), for drawing only what is on screen.
    public func visible(_ l: Double, _ t: Double, _ r: Double, _ b: Double) -> [PageModel] {
        pages.filter {
            let (ox, oy) = origin($0)
            return ox < r && ox + Double(NotebookLayout.w($0)) > l && oy < b && oy + Double(NotebookLayout.h($0)) > t
        }
    }

    private func columnNear(_ x: Double) -> Int {
        NotebookLayout.minBy(cols) { c in
            let l = Double(colX[c]!)
            return max(max(l - x, x - (l + Double(colW[c]!))), 0.0)
        }!
    }

    private func rowNear(_ y: Double) -> Int {
        NotebookLayout.minBy(rows) { r in
            let t = Double(rowY[r]!)
            return max(max(t - y, y - (t + Double(rowH[r]!))), 0.0)
        }!
    }

    /// The first of [list] with the greatest [key] (Kotlin's maxBy).
    private static func maxBy(_ list: [PageModel], _ key: (PageModel) -> Int) -> PageModel {
        var best = list[0]
        for x in list.dropFirst() where key(x) > key(best) { best = x }
        return best
    }

    /// The lowest page in the column at (or nearest) [x]: the one a page can be added below.
    public func bottomOfColumnAt(_ x: Double) -> PageModel { let c = columnNear(x); return NotebookLayout.maxBy(pages.filter { NotebookLayout.col($0) == c }, NotebookLayout.row) }

    /// The right-most page in the row at (or nearest) [y]: the one a page can be added to the right of.
    public func rightOfRowAt(_ y: Double) -> PageModel { let r = rowNear(y); return NotebookLayout.maxBy(pages.filter { NotebookLayout.row($0) == r }, NotebookLayout.col) }

    /// Where a page can be dropped or added when rearranging: every cell from the first column and row to the last,
    /// and the cells outside them, as many rings as the view [view] (left, top, right, bottom on the surface) shows,
    /// and at least one ring. Each is (col, row).
    public func slots(_ view: [Double]? = nil) -> [(Int, Int)] {
        func reach(_ first: Int, _ last: Int, _ start: Double, _ end: Double, _ step: Double, _ lo: Double, _ hi: Double) -> (Int, Int) {
            var a = first - 1; var b = last + 1
            if view != nil {
                while first - a < NotebookLayout.MAX_RINGS && start - Double(first - a) * step > lo { a -= 1 }
                while b - last < NotebookLayout.MAX_RINGS && end + Double(b - last) * step < hi { b += 1 }
            }
            return (a, b)
        }
        let (c0, c1) = reach(allCols.first!, allCols.last!, 0.0, Double(worldW), Double(emptyW) + Double(gap), view?[0] ?? 0.0, view?[2] ?? 0.0)
        let (r0, r1) = reach(allRows.first!, allRows.last!, 0.0, Double(worldH), Double(emptyH) + Double(gap), view?[1] ?? 0.0, view?[3] ?? 0.0)
        return (c0...c1).flatMap { c in (r0...r1).map { r in (c, r) } }
    }

    /// The sheet-sized rectangle (x, y, width, height, in surface units) of a cell from [slots]: the size of the page
    /// in it, or [refW] by [refH] if it is empty (so empty cells show the paper and orientation a page there would
    /// get), at the top left of its cell. Outside the grid, cells sit where a page added there would.
    public func slotRect(_ col: Int, _ row: Int, _ refW: Int, _ refH: Int) -> [Double] {
        let here = pages.first { NotebookLayout.col($0) == col && NotebookLayout.row($0) == row }
        let w = here.map(NotebookLayout.w) ?? refW
        let h = here.map(NotebookLayout.h) ?? refH
        let x: Double = colX[col].map(Double.init) ?? (col < allCols.first! ? -Double(allCols.first! - col) * Double(emptyW + gap)
            : Double(worldW + gap) + Double(col - allCols.last! - 1) * Double(emptyW + gap))
        let y: Double = rowY[row].map(Double.init) ?? (row < allRows.first! ? -Double(allRows.first! - row) * Double(emptyH + gap)
            : Double(worldH + gap) + Double(row - allRows.last! - 1) * Double(emptyH + gap))
        return [x, y, Double(w), Double(h)]
    }

    /// The column (or row) at [v] along one axis: one inside the grid by its span (grown by half a gap), or one outside by steps of [step].
    private func axisCell(_ v: Double, _ ids: [Int], _ start: (Int) -> Double, _ size: (Int) -> Double, _ step: Double) -> Int {
        let m = Double(gap) / 2.0
        if let hit = ids.first(where: { v >= start($0) - m && v <= start($0) + size($0) + m }) { return hit }
        let first = ids.first!; let last = ids.last!
        let lo = start(first) - m
        if v < lo { return first - Int(((lo - v) / step).rounded(.up)) }
        let hi = start(last) + size(last) + m
        return last + Int(((v - hi) / step).rounded(.up))
    }

    /// The cell at the surface point ([x], [y]), anywhere, however far outside the grid.
    public func slotAt(_ x: Double, _ y: Double) -> (Int, Int) {
        (axisCell(x, allCols, { Double(self.colX[$0]!) }, { Double(self.colW[$0]!) }, Double(emptyW) + Double(gap)),
         axisCell(y, allRows, { Double(self.rowY[$0]!) }, { Double(self.rowH[$0]!) }, Double(emptyH) + Double(gap)))
    }

    /// The space between pages: 8 mm.
    public static let GAP = 800

    /// The most rings of empty cells shown past an edge.
    public static let MAX_RINGS = 40
}

/// One page seen through the surface's [PageGeometry]: the same conversions the single-page code always used
/// (page units to and from the screen), with the page's place on the surface folded in. [PageGeometry] keeps the
/// scrolling and zooming for the whole surface.
public final class PageView {
    private let surface: PageGeometry
    private let ox: Double
    private let oy: Double
    public let pageW: Int
    public let pageH: Int
    public let infinite: Bool

    public init(_ surface: PageGeometry, _ ox: Double, _ oy: Double, _ pageW: Int, _ pageH: Int, _ infinite: Bool) {
        self.surface = surface; self.ox = ox; self.oy = oy; self.pageW = pageW; self.pageH = pageH; self.infinite = infinite
    }

    public var scale: Double { surface.scale }
    public var tx: Double { surface.tx + ox * surface.scale }
    public var ty: Double { surface.ty + oy * surface.scale }

    public func toPageX(_ sx: Double) -> Double { surface.toPageX(sx) - ox }
    public func toPageY(_ sy: Double) -> Double { surface.toPageY(sy) - oy }
    public func toScreenX(_ px: Double) -> Double { surface.toScreenX(px + ox) }
    public func toScreenY(_ py: Double) -> Double { surface.toScreenY(py + oy) }

    /// What the screen shows of this page, in its own units: left, top, right, bottom.
    public func visible() -> [Double] { let v = surface.visible(); return [v[0] - ox, v[1] - oy, v[2] - ox, v[3] - oy] }

    @discardableResult
    public func panBy(_ dx: Double, _ dy: Double) -> (Double, Double) { surface.panBy(dx, dy) }
    public func zoomBy(_ factor: Double, _ focusX: Double, _ focusY: Double) { surface.zoomBy(factor, focusX, focusY) }
}

/// Settling a horizontal scroll onto a column, a little.
public enum PageSnap {
    /// The pull of a column reaches this share of the screen's width.
    public static let RANGE = 0.18

    /// Up and down the pull reaches this share of the screen's height (a page is tall, so a little more).
    public static let RANGE_Y = 0.22

    /// A glide that would stop within this share of the screen of a page is bent to stop on it.
    public static let LAND = 0.35

    /// The horizontal offset to settle at, or null to stay. A column narrower than the screen settles centred;
    /// a wider one settles with its left or right edge at the [margin]. Only a column within [range] pixels
    /// counts, so a scroll that ends between columns far from both is left where it is.
    public static func target(_ tx: Double, _ scale: Double, _ viewW: Int, _ columns: [(Double, Double)], _ margin: Double, _ range: Double) -> Double? {
        var best: Double? = nil
        for (left, w) in columns {
            let wPx = w * scale
            let l = left * scale
            let options = wPx + 2 * margin <= Double(viewW) ? [(Double(viewW) - wPx) / 2 - l] : [margin - l, Double(viewW) - margin - wPx - l]
            for o in options where best == nil || abs(o - tx) < abs(best! - tx) { best = o }
        }
        guard let b = best else { return nil }
        let d = abs(b - tx)
        return d < 0.5 || d > range ? nil : b
    }

    /// The offsets a locked scroll along these [spans] (each a start and a size on the surface, along one axis) may
    /// reach: from the first one at the top (or centred, if it fits) to the last one at the bottom (or centred).
    /// Between them a span longer than the screen scrolls freely. Works for either axis ([viewSize] is its length).
    public static func range(_ viewSize: Int, _ scale: Double, _ spans: [(Double, Double)], _ margin: Double) -> (Double, Double) {
        if spans.isEmpty { return (0.0, 0.0) }
        // Kotlin's sortedBy is stable; the index breaks ties the same way.
        let sorted = spans.enumerated().sorted { $0.element.0 != $1.element.0 ? $0.element.0 < $1.element.0 : $0.offset < $1.offset }.map { $0.element }
        func fits(_ size: Double) -> Bool { size * scale + 2 * margin <= Double(viewSize) }
        let (firstStart, firstSize) = sorted.first!
        let (lastStart, lastSize) = sorted.last!
        let v = Double(viewSize)
        let a = fits(firstSize) ? (v - firstSize * scale) / 2 - firstStart * scale : margin - firstStart * scale
        let b = fits(lastSize) ? (v - lastSize * scale) / 2 - lastStart * scale : v - margin - lastSize * scale - lastStart * scale
        return (min(a, b), max(a, b))
    }
}
