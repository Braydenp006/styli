import Foundation

/// A way to step from one page to the next on the notebook's grid. DOWN is the page below, RIGHT the page to the right.
public enum Dir: CaseIterable, Hashable {
    case up, down, left, right

    public var dCol: Int {
        switch self { case .up, .down: return 0; case .left: return -1; case .right: return 1 }
    }

    public var dRow: Int {
        switch self { case .up: return -1; case .down: return 1; case .left, .right: return 0 }
    }
}

/// The pages of one notebook, each in a cell of a grid (column and row, kept in the page's own `PageSet`).
/// Pure Kotlin, in memory only for now. [current] is the page being shown.
public final class Notebook {
    /// A page's cell: Kotlin's Pair<Int, Int>.
    private typealias Cell = (Int, Int)
    /// Kotlin's maps keyed by page (LinkedHashMap, by identity): pairs in insertion order.
    private typealias Cells = [(PageModel, Cell)]

    private var all: [PageModel]
    private var made: [PageModel] = [] // pages added by [add], which [removeMade] may take back (Kotlin's HashSet: only membership counts)
    private var madeOrder: [PageModel] = [] // in the order they were added
    private var from: [ObjectIdentifier: PageModel] = [:] // the page each one was added from
    private var shifted: [ObjectIdentifier: Cells] = [:] // for a page made by [insertAfter]: the pages it pushed down, and where they were

    /// The bytes of every picture on any page of this notebook, by hash (pictures move between pages by their hash).
    public let pictureFiles: PictureStore

    public private(set) var current: PageModel

    public var pages: [PageModel] { all }

    public init(_ first: PageModel = PageModel(), pictureFiles: PictureStore = PictureStore()) {
        self.pictureFiles = pictureFiles
        all = [first]
        current = first
    }

    private func has(_ p: PageModel) -> Bool { all.contains { $0 === p } }

    private static func removeFirst(_ list: inout [PageModel], _ p: PageModel) {
        if let i = list.firstIndex(where: { $0 === p }) { list.remove(at: i) }
    }

    /// Adds a page that was loaded from disk, keeping its own place in the grid. If a page is there already (two devices each
    /// added one while offline) it shows in the first free cell below, so neither is hidden; nothing is written for that.
    func adopt(_ p: PageModel) {
        var row = Int(p.page.row)
        while at(Int(p.page.col), row) != nil { row += 1 }
        if row != Int(p.page.row) { p.showAt(Int(p.page.col), row) }
        all.append(p)
    }

    public func at(_ col: Int, _ row: Int) -> PageModel? { all.first { Int($0.page.col) == col && Int($0.page.row) == row } }

    /// A page next to the cell ([col], [row]) on any side: the one a page added there takes its look from. Null if none.
    public func neighbourOfCell(_ col: Int, _ row: Int) -> PageModel? {
        for d in Dir.allCases { if let p = at(col + d.dCol, row + d.dRow) { return p } }
        return nil
    }

    public func neighbour(_ p: PageModel, _ d: Dir) -> PageModel? { at(Int(p.page.col) + d.dCol, Int(p.page.row) + d.dRow) }

    /// The pages in a straight line with [p] on the grid with no empty cell between, in order: its row, left to right,
    /// or (if not [horizontal]) its column, top to bottom. [p] is in it. This is how far a locked scroll may travel.
    public func run(_ p: PageModel, _ horizontal: Bool) -> [PageModel] {
        let back: Dir = horizontal ? .left : .up
        let forward: Dir = horizontal ? .right : .down
        var before: [PageModel] = []
        var q = p
        while let n = neighbour(q, back) { q = n; before.append(q) }
        var out = Array(before.reversed())
        out.append(p)
        q = p
        while let n = neighbour(q, forward) { q = n; out.append(q) }
        return out
    }

    /// The last page of the run from [p] in direction [d]: the one a page can be added beside on that side.
    public func end(_ p: PageModel, _ d: Dir) -> PageModel {
        var q = p
        while let n = neighbour(q, d) { q = n }
        return q
    }

    public func go(_ p: PageModel) throws {
        guard has(p) else { throw ModelError.illegalArgument("not a page of this notebook") }
        current = p
    }

    /// Adds a page next to [p] in direction [d] and makes it current. It starts with [p]'s size, template and
    /// fixed-or-infinite setting. Null (and nothing added) if that cell already holds a page.
    @discardableResult
    public func add(_ p: PageModel, _ d: Dir) throws -> PageModel? {
        guard has(p) else { throw ModelError.illegalArgument("not a page of this notebook") }
        return addAt(p, Int(p.page.col) + d.dCol, Int(p.page.row) + d.dRow)
    }

    /// Like [add], but into any empty cell ([col], [row]), with [p]'s template and fixed-or-infinite setting and the size of [look] (or [p]'s). Null if the cell is taken.
    @discardableResult
    public func addAt(_ p: PageModel, _ col: Int, _ row: Int, look: PageSet? = nil) -> PageModel? {
        precondition(has(p), "not a page of this notebook")
        if at(col, row) != nil { return nil }
        var b = p.page
        b.col = Int32(truncatingIfNeeded: col); b.row = Int32(truncatingIfNeeded: row); b.pdfPage = 0 // a new page is blank, whatever page it was added beside
        if let look = look, look.width > 0 && look.height > 0 { b.width = look.width; b.height = look.height }
        let page = PageModel(b)
        all.append(page)
        made.append(page)
        madeOrder.append(page)
        from[ObjectIdentifier(page)] = p
        pageUndo.removeAll(); pageRedo.removeAll() // a new page starts the page history afresh, so no step can land on its cell
        current = page
        return page
    }

    /// Adds a blank page right after [p] in its column, pushing the pages below it down one row, and makes it current. It starts with
    /// [p]'s size, template and fixed-or-infinite setting (never a PDF page). Null if [p] is an infinite canvas (nothing to push).
    /// Like [add], it starts the page history afresh; [removeMade] takes it back and moves the pages up again.
    @discardableResult
    public func insertAfter(_ p: PageModel) -> PageModel? {
        precondition(has(p), "not a page of this notebook")
        if p.page.infinite { return nil }
        let col = Int(p.page.col); let row = Int(p.page.row)
        // Kotlin's sortedByDescending is stable; the index breaks ties the same way.
        let below = all.enumerated().filter { Int($0.element.page.col) == col && Int($0.element.page.row) > row }
            .sorted { $0.element.page.row != $1.element.page.row ? $0.element.page.row > $1.element.page.row : $0.offset < $1.offset }.map { $0.element }
        let was: Cells = below.map { ($0, cellOf($0)) }
        below.forEach { $0.placeAt(col, Int($0.page.row) + 1) }
        guard let page = addAt(p, col, row + 1) else {
            was.forEach { (q, c) in q.placeAt(c.0, c.1) }
            return nil
        }
        shifted[ObjectIdentifier(page)] = was
        return page
    }

    /// Adds one page for each of [sizes] (width and height in page units), each drawing its own page of PDF number [source] behind its ink,
    /// in [p]'s column below the run it is in (past any page already in the way), and makes the first current. One page-change undo step,
    /// which starts the page history afresh like [addAt]. Returns the new pages (none if [sizes] is empty).
    @discardableResult
    public func appendPdf(_ p: PageModel, _ sizes: [(Int, Int)], _ source: Int) -> [PageModel] {
        precondition(has(p), "not a page of this notebook")
        if sizes.isEmpty { return [] }
        let col = Int(p.page.col)
        var row = Int(end(p, .down).page.row) + 1
        var added: [PageModel] = []
        for (i, s) in sizes.enumerated() {
            while at(col, row) != nil { row += 1 }
            var set = PageSet()
            set.width = UInt32(truncatingIfNeeded: s.0); set.height = UInt32(truncatingIfNeeded: s.1); set.template = .blank
            set.col = Int32(truncatingIfNeeded: col); set.row = Int32(truncatingIfNeeded: row)
            set.pdfPage = UInt32(truncatingIfNeeded: i + 1); set.pdfSource = UInt32(truncatingIfNeeded: source)
            let page = PageModel(set)
            all.append(page); added.append(page); row += 1
        }
        pageUndo.removeAll(); pageRedo.removeAll()
        pageUndo.append(Change([], added.map { ($0, cellOf($0)) }, added: added))
        current = added.first!
        return added
    }

    /// Takes back the page added last if nothing has been done on it (no strokes, text, or any undo step). If it was
    /// the current page, goes back to the page it was added from. Anything else is refused: a page with content is
    /// never removed here.
    @discardableResult
    public func removeMade() -> Bool {
        guard let p = madeOrder.last else { return false }
        if p.canUndo || !p.items.isEmpty || !p.texts.isEmpty { return false }
        Notebook.removeFirst(&all, p)
        Notebook.removeFirst(&made, p)
        madeOrder.removeLast()
        if let pushed = shifted.removeValue(forKey: ObjectIdentifier(p)) {
            // Kotlin's sortedBy is stable; the index breaks ties the same way.
            let byRow = pushed.enumerated().sorted { $0.element.1.1 != $1.element.1.1 ? $0.element.1.1 < $1.element.1.1 : $0.offset < $1.offset }.map { $0.element }
            for (q, cell) in byRow where has(q) && cellOf(q) == (cell.0, cell.1 + 1) { q.placeAt(cell.0, cell.1) } // the pages it pushed down come back up
        }
        let back = from.removeValue(forKey: ObjectIdentifier(p)).flatMap { has($0) ? $0 : nil }
        if current === p { current = back ?? all.first! }
        pageUndo.removeAll(); pageRedo.removeAll() // they may name this page
        return true
    }

    // Page changes (moves, swaps, deletes) have their own undo, apart from each page's drawing undo.
    private final class Change {
        let before: Cells
        let after: Cells
        let deleted: PageModel?
        let added: [PageModel]
        init(_ before: Cells, _ after: Cells, deleted: PageModel? = nil, added: [PageModel] = []) {
            self.before = before; self.after = after; self.deleted = deleted; self.added = added
        }
    }
    private var pageUndo: [Change] = []
    private var pageRedo: [Change] = []

    /// Pages deleted and not (yet) put back, newest last. In memory only.
    public var trash: [PageModel] { pageUndo.compactMap { $0.deleted }.filter { !has($0) } }

    public var canUndoPage: Bool { !pageUndo.isEmpty }
    public var canRedoPage: Bool { !pageRedo.isEmpty }

    private func cellOf(_ p: PageModel) -> Cell { (Int(p.page.col), Int(p.page.row)) }

    private static func cell(_ cells: Cells, _ p: PageModel) -> Cell { cells.first { $0.0 === p }!.1 }

    /// Moves [p] to the cell ([col], [row]); if a page is there the two swap. False (nothing changes) if [p] is
    /// already there. One page-change undo step. Into an empty cell, the page takes the size of [look] (the paper and
    /// orientation the empty cells are shown in) if it differs; that is a drawing undo step of the page, like turning it by hand.
    @discardableResult
    public func movePage(_ p: PageModel, _ col: Int, _ row: Int, look: PageSet? = nil) -> Bool {
        precondition(has(p), "not a page of this notebook")
        let to: Cell = (col, row)
        if cellOf(p) == to { return false }
        let other = at(col, row)
        if other == nil, let look = look, look.width != p.page.width || look.height != p.page.height {
            var b = p.page
            b.width = look.width; b.height = look.height
            p.setPage(b)
        }
        var before: Cells = [(p, cellOf(p))]
        if let o = other { before.append((o, to)) }
        var after: Cells = [(p, to)]
        if let o = other { after.append((o, cellOf(p))) }
        pageUndo.append(Change(before, after)); pageRedo.removeAll()
        place(after)
        return true
    }

    /// Takes [p] out of the notebook, into the trash (see [trash]); a later [undoPage] puts it back. The last page
    /// is refused (false). If [p] was the current page, the nearest remaining one becomes current.
    @discardableResult
    public func deletePage(_ p: PageModel) -> Bool {
        precondition(has(p), "not a page of this notebook")
        if all.count == 1 { return false }
        pageUndo.append(Change([(p, cellOf(p))], [], deleted: p)); pageRedo.removeAll()
        takeOut(p)
        return true
    }

    /// Takes back the last page change (not drawing: that is [PageModel.undo]). False if there is none.
    @discardableResult
    public func undoPage() -> Bool {
        guard let c = pageUndo.popLast() else { return false }
        pageRedo.append(c)
        if !c.added.isEmpty { c.added.forEach { takeOut($0) } }
        else if let d = c.deleted { bringBack(d, Notebook.cell(c.before, d)) }
        else { place(c.before) }
        return true
    }

    @discardableResult
    public func redoPage() -> Bool {
        guard let c = pageRedo.popLast() else { return false }
        pageUndo.append(c)
        if !c.added.isEmpty { c.added.forEach { bringBack($0, Notebook.cell(c.after, $0)) } }
        else if let d = c.deleted { takeOut(d) }
        else { place(c.after) }
        return true
    }

    private func place(_ cells: Cells) { cells.forEach { (p, c) in p.placeAt(c.0, c.1) } }

    private func takeOut(_ p: PageModel) {
        let c = cellOf(p)
        Notebook.removeFirst(&all, p); Notebook.removeFirst(&made, p); Notebook.removeFirst(&madeOrder, p); from.removeValue(forKey: ObjectIdentifier(p))
        if current === p {
            // Kotlin's minBy: the first of the nearest.
            var best = all[0]
            var bestD = Int.max
            for q in all {
                let d = abs(Int(q.page.col) - c.0) + abs(Int(q.page.row) - c.1)
                if d < bestD { bestD = d; best = q }
            }
            current = best
        }
    }

    /// Puts [p] back at [cell], or at the nearest empty cell if something has taken it since.
    private func bringBack(_ p: PageModel, _ cell: Cell) {
        var r = 0
        while true {
            var free: Cell? = nil
            for dc in -r...r { for dr in -r...r {
                let c: Cell = (cell.0 + dc, cell.1 + dr)
                if abs(c.0 - cell.0) + abs(c.1 - cell.1) != r || at(c.0, c.1) != nil { continue }
                // Kotlin's minWithOrNull by row then column: the first of the least.
                if free == nil || c.1 < free!.1 || (c.1 == free!.1 && c.0 < free!.0) { free = c }
            } }
            if let f = free { p.placeAt(f.0, f.1); all.append(p); return }
            r += 1
        }
    }

    /// Row by row from the top, left to right in a row: the order the pages are read in.
    public func readingOrder() -> [PageModel] {
        // Kotlin's sortedWith is stable; the index breaks ties the same way.
        all.enumerated().sorted { a, b in
            let pa = a.element.page, pb = b.element.page
            if pa.row != pb.row { return pa.row < pb.row }
            if pa.col != pb.col { return pa.col < pb.col }
            return a.offset < b.offset
        }.map { $0.element }
    }

    /// Every text highlight of the notebook for a list: pages in reading order, and on a page from top to bottom. [HighlightRow.number] is the
    /// PDF's own page number (`pdf_page`), or, for a page with no PDF behind it, its place in reading order counting from 1.
    public func highlightList() -> [HighlightRow] {
        readingOrder().enumerated().flatMap { (i, pg) -> [HighlightRow] in
            let top: (TextHighlight) -> Float = { h in h.rects.map { $0.t }.min() ?? 0 }
            let sorted = pg.highlights.enumerated().sorted { a, b in
                let ta = top(a.element), tb = top(b.element)
                return ta != tb ? ta < tb : a.offset < b.offset
            }.map { $0.element }
            return sorted.map { HighlightRow(signedPdfPage(pg.page.pdfPage) > 0 ? signedPdfPage(pg.page.pdfPage) : i + 1, $0.color, $0.text, pg) }
        }
    }

    /// Kotlin reads the uint32 pdf_page as a signed Int.
    private func signedPdfPage(_ v: UInt32) -> Int { Int(Int32(bitPattern: v)) }
}

/// One line of the list of a note's highlights: [page] is where to go when it is tapped.
public struct HighlightRow: Equatable {
    public var number: Int
    public var color: UInt32
    public var text: String
    public var page: PageModel
    public init(_ number: Int, _ color: UInt32, _ text: String, _ page: PageModel) { self.number = number; self.color = color; self.text = text; self.page = page }
}
