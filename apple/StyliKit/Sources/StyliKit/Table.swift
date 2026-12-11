import Foundation

/// A ruled grid on a page. Never changes once made. The columns run left to right from the top-left corner
/// ([x], [y]) and the rows top to bottom, so the table is as wide as its column widths add up. Units are page
/// units. [color] (the lines) and [fill] (behind the whole table) are 0xAARRGGBB as on a light page; a zero alpha
/// means the page's ordinary ink colour for the lines and no fill. A table has no angle (the format has none).
/// A class: Kotlin compares tables by identity, and so does this port.
public final class Table: Equatable {
    public let id: String
    public let x: Float
    public let y: Float
    public let colWidths: [Float]
    public let rowHeights: [Float]
    public let lineWidth: Float
    public let color: UInt32
    public let fill: UInt32
    public let cellFills: [UInt32]
    public let cellText: [String]
    public let fontSize: Float
    public let textColor: UInt32
    public let headerRow: Bool
    public let colAlign: [Int]

    public init(
        _ id: String, _ x: Float, _ y: Float, _ colWidths: [Float], _ rowHeights: [Float], _ lineWidth: Float,
        color: UInt32 = 0, fill: UInt32 = 0, cellFills: [UInt32] = [], cellText: [String] = [], fontSize: Float = 0,
        textColor: UInt32 = 0, headerRow: Bool = false, colAlign: [Int] = []
    ) {
        self.id = id; self.x = x; self.y = y; self.colWidths = colWidths; self.rowHeights = rowHeights; self.lineWidth = lineWidth
        self.color = color; self.fill = fill; self.cellFills = cellFills; self.cellText = cellText; self.fontSize = fontSize
        self.textColor = textColor; self.headerRow = headerRow; self.colAlign = colAlign
    }

    /// Kotlin's default equals: the same object.
    public static func == (a: Table, b: Table) -> Bool { a === b }

    public var cols: Int { colWidths.count }
    public var rows: Int { rowHeights.count }
    /// Kotlin's List<Float>.sum() adds in order from 0; reduce does the same.
    public var width: Float { colWidths.reduce(0, +) }
    public var height: Float { rowHeights.reduce(0, +) }

    public func copy(
        x: Float? = nil, y: Float? = nil, colWidths: [Float]? = nil, rowHeights: [Float]? = nil,
        lineWidth: Float? = nil, color: UInt32? = nil, fill: UInt32? = nil, cellFills: [UInt32]? = nil,
        cellText: [String]? = nil, fontSize: Float? = nil, textColor: UInt32? = nil,
        headerRow: Bool? = nil, colAlign: [Int]? = nil
    ) -> Table {
        Table(id, x ?? self.x, y ?? self.y, colWidths ?? self.colWidths, rowHeights ?? self.rowHeights, lineWidth ?? self.lineWidth,
              color: color ?? self.color, fill: fill ?? self.fill, cellFills: cellFills ?? self.cellFills, cellText: cellText ?? self.cellText,
              fontSize: fontSize ?? self.fontSize, textColor: textColor ?? self.textColor, headerRow: headerRow ?? self.headerRow,
              colAlign: colAlign ?? self.colAlign)
    }

    /// The same table under another ID (a pasted copy).
    public func withId(_ newId: String) -> Table {
        Table(newId, x, y, colWidths, rowHeights, lineWidth, color: color, fill: fill, cellFills: cellFills, cellText: cellText,
              fontSize: fontSize, textColor: textColor, headerRow: headerRow, colAlign: colAlign)
    }

    /// The typed text of the cell at ([row], [col]), empty for none.
    public func cellTextAt(_ row: Int, _ col: Int) -> String {
        let i = row * cols + col
        return i >= 0 && i < cellText.count ? cellText[i] : ""
    }

    /// Where the text of column [col] sits: 0 left, 1 middle, 2 right.
    public func alignOf(_ col: Int) -> Int { col >= 0 && col < colAlign.count ? colAlign[col] : 0 }

    /// Is there any typed text at all?
    public var hasText: Bool { cellText.contains { !$0.isEmpty } }

    /// The cells' text as rows of strings, every row [cols] long.
    public func textGrid() -> [[String]] { (0..<rows).map { r in (0..<cols).map { c in cellTextAt(r, c) } } }

    /// The table with at least [minRows] rows and [minCols] columns: a new row or column is as big as the last one.
    public func grown(_ minRows: Int, _ minCols: Int) -> Table {
        var t = self
        // The place is always the end, so inserted cannot fail here.
        while t.cols < minCols && t.cols < Table.MAX_LINES { t = try! t.inserted(true, t.cols, t.colWidths.last!) }
        while t.rows < minRows && t.rows < Table.MAX_LINES { t = try! t.inserted(false, t.rows, t.rowHeights.last!) }
        return t
    }

    /// The table with its typed text replaced by [grid] (rows of strings; it grows to hold them, up to [MAX_LINES] each way,
    /// and cells the grid does not reach are empty), the header row on or off, and the column alignments. Ink is untouched.
    public func withData(_ grid: [[String]], _ header: Bool, _ align: [Int]) -> Table {
        let t = grown(grid.count, grid.map { $0.count }.max() ?? 0)
        let texts: [String] = (0..<(t.rows * t.cols)).map { i in
            let r = i / t.cols, c = i % t.cols
            return r < grid.count && c < grid[r].count ? grid[r][c] : ""
        }
        let aligns: [Int] = (0..<t.cols).map { $0 < align.count ? align[$0] : 0 }
        return t.copy(cellText: texts.allSatisfy { $0.isEmpty } ? [] : texts, headerRow: header, colAlign: aligns.allSatisfy { $0 == 0 } ? [] : aligns)
    }

    /// The colour of the cell at ([row], [col]), row by row; a zero alpha (or no list at all) means none.
    public func cellFill(_ row: Int, _ col: Int) -> UInt32 {
        let i = row * cols + col
        return i >= 0 && i < cellFills.count ? cellFills[i] : 0
    }

    /// The table with that cell's colour set (zero for none).
    public func withCellFill(_ row: Int, _ col: Int, _ color: UInt32) -> Table {
        precondition(row >= 0 && row < rows && col >= 0 && col < cols, "no such cell")
        var all = (0..<(rows * cols)).map { cellFill($0 / cols, $0 % cols) }
        all[row * cols + col] = color
        return copy(cellFills: all.allSatisfy { $0 == 0 } ? [] : all)
    }

    /// Where vertical line [i] (0 is the left edge, [cols] the right edge) is on the page.
    public func lineX(_ i: Int) -> Float { x + colWidths.prefix(max(0, i)).reduce(0, +) }

    /// Where horizontal line [i] (0 is the top edge, [rows] the bottom edge) is on the page.
    public func lineY(_ i: Int) -> Float { y + rowHeights.prefix(max(0, i)).reduce(0, +) }

    /// A handle for dragging one line: [vertical] picks the kind, [index] the line, (x, y) is where it sits.
    public struct LineHandle: Equatable, Hashable {
        public var vertical: Bool
        public var index: Int
        public var x: Float
        public var y: Float
        public init(_ vertical: Bool, _ index: Int, _ x: Float, _ y: Float) { self.vertical = vertical; self.index = index; self.x = x; self.y = y }
    }

    /// One handle per line. A vertical line's is in the middle of the top row and a horizontal line's in the middle
    /// of the first column, which keeps every handle clear of every other and of the table's lines' crossings (a
    /// handle in the middle of the table would meet another there for an even number of rows and columns).
    ///
    /// While a line is being dragged, pass the table as it was when the drag began as [anchor]: the handles then
    /// keep their other coordinate from it, so only the line being moved (and the lines it pushes) slide, and no
    /// handle drifts along its line as the first row or column changes size.
    public func lineHandles(_ anchor: Table? = nil) -> [LineHandle] {
        let anchor = anchor ?? self
        let topRow = anchor.y + anchor.rowHeights[0] / 2
        let firstCol = anchor.x + anchor.colWidths[0] / 2
        return (0...cols).map { LineHandle(true, $0, lineX($0), topRow) } + (0...rows).map { LineHandle(false, $0, firstCol, lineY($0)) }
    }

    /// Is the page point within [tol] of one of the table's lines (the outline included)?
    public func nearLine(_ px: Float, _ py: Float, _ tol: Float) -> Bool {
        if px < x - tol || px > x + width + tol || py < y - tol || py > y + height + tol { return false }
        return (0...cols).contains { abs(px - lineX($0)) <= tol } || (0...rows).contains { abs(py - lineY($0)) <= tol }
    }

    /// The (row, column) of the cell holding the page point, or null outside the table. A line belongs to the cell after it.
    public func cellAt(_ px: Float, _ py: Float) -> (Int, Int)? {
        if !contains(px, py) { return nil }
        let col = (0..<cols).last { px >= lineX($0) } ?? 0
        let row = (0..<rows).last { py >= lineY($0) } ?? 0
        return (row, col)
    }

    /// Is the page point inside the table (the outline included)?
    public func contains(_ px: Float, _ py: Float) -> Bool { px >= x && px <= x + width && py >= y && py <= y + height }

    /// Moves one line by [d] (page units, to the right or down) and returns the new table; [vertical] picks vertical
    /// lines (numbered 0..[cols] from the left) or horizontal ones (0..[rows] from the top). An inner line makes
    /// the two cells beside it trade size; an outer edge stretches or shrinks the first or last cell, the table's
    /// other edge staying where it is. No cell is allowed under [MIN_CELL], so the move stops short of that; the
    /// same table comes back when the line cannot move that way at all.
    public func moveLine(_ vertical: Bool, _ index: Int, _ d: Float) throws -> Table {
        var sizes = vertical ? colWidths : rowHeights
        guard index >= 0 && index <= sizes.count else { throw ModelError.illegalArgument("no such line") }
        let last = sizes.count
        var delta = d
        var shift: Float = 0 // how far the table's own corner moves (only the left or top edge moves it)
        if index == 0 {
            delta = delta.coerceAtMost(sizes[0] - Table.MIN_CELL); sizes[0] -= delta; shift = delta
        } else if index == last {
            delta = delta.coerceAtLeast(Table.MIN_CELL - sizes[last - 1]); sizes[last - 1] += delta
        } else {
            delta = delta.coerceIn(Table.MIN_CELL - sizes[index - 1], sizes[index] - Table.MIN_CELL)
            sizes[index - 1] += delta
            sizes[index] -= delta
        }
        if delta == 0 { return self }
        return vertical ? copy(x: x + shift, colWidths: sizes) : copy(y: y + shift, rowHeights: sizes)
    }

    /// The table with a new row (or column, if [vertical]) of [size] as number [at] (0 to [rows] or [cols]; the last puts it after).
    public func inserted(_ vertical: Bool, _ at: Int, _ size: Float) throws -> Table {
        var sizes = vertical ? colWidths : rowHeights
        guard at >= 0 && at <= sizes.count else { throw ModelError.illegalArgument("no such place") }
        sizes.insert(size, at: at)
        // The new cells have no colour; the others keep theirs.
        let cells: [UInt32]
        if cellFills.isEmpty { cells = cellFills }
        else if vertical { cells = (0..<rows).flatMap { r in (0..<(cols + 1)).map { c in c == at ? 0 : cellFill(r, c > at ? c - 1 : c) } } }
        else { cells = (0..<(rows + 1)).flatMap { r in (0..<cols).map { c in r == at ? 0 : cellFill(r > at ? r - 1 : r, c) } } }
        let texts: [String]
        if cellText.isEmpty { texts = cellText }
        else if vertical { texts = (0..<rows).flatMap { r in (0..<(cols + 1)).map { c in c == at ? "" : cellTextAt(r, c > at ? c - 1 : c) } } }
        else { texts = (0..<(rows + 1)).flatMap { r in (0..<cols).map { c in r == at ? "" : cellTextAt(r > at ? r - 1 : r, c) } } }
        let aligns = vertical && !colAlign.isEmpty ? (0..<(cols + 1)).map { c in c == at ? 0 : alignOf(c > at ? c - 1 : c) } : colAlign
        return vertical ? copy(colWidths: sizes, cellFills: cells, cellText: texts, colAlign: aligns) : copy(rowHeights: sizes, cellFills: cells, cellText: texts)
    }

    /// The table without row (or column, if [vertical]) number [index]. The last one cannot go.
    public func deleted(_ vertical: Bool, _ index: Int) throws -> Table {
        var sizes = vertical ? colWidths : rowHeights
        guard sizes.count > 1 && index >= 0 && index < sizes.count else { throw ModelError.illegalArgument("no such row or column, or the last one") }
        sizes.remove(at: index)
        let cells: [UInt32]
        if cellFills.isEmpty { cells = cellFills }
        else if vertical { cells = (0..<rows).flatMap { r in (0..<(cols - 1)).map { c in cellFill(r, c >= index ? c + 1 : c) } } }
        else { cells = (0..<(rows - 1)).flatMap { r in (0..<cols).map { c in cellFill(r >= index ? r + 1 : r, c) } } }
        let texts: [String]
        if cellText.isEmpty { texts = cellText }
        else if vertical { texts = (0..<rows).flatMap { r in (0..<(cols - 1)).map { c in cellTextAt(r, c >= index ? c + 1 : c) } } }
        else { texts = (0..<(rows - 1)).flatMap { r in (0..<cols).map { c in cellTextAt(r >= index ? r + 1 : r, c) } } }
        let aligns = vertical && !colAlign.isEmpty ? (0..<(cols - 1)).map { c in alignOf(c >= index ? c + 1 : c) } : colAlign
        return vertical ? copy(colWidths: sizes, cellFills: cells, cellText: texts, colAlign: aligns) : copy(rowHeights: sizes, cellFills: cells, cellText: texts)
    }

    /// Can a [rows] by [cols] table fill a [width] by [height] rectangle with every cell at least [MIN_CELL]?
    public static func fits(_ width: Float, _ height: Float, _ rows: Int, _ cols: Int) -> Bool {
        (1...MAX_LINES).contains(rows) && (1...MAX_LINES).contains(cols) && width / Float(cols) >= MIN_CELL && height / Float(rows) >= MIN_CELL
    }

    /// The smallest a cell may be: 5 mm.
    public static let MIN_CELL: Float = 500

    /// The most rows or columns.
    public static let MAX_LINES = 100
}
