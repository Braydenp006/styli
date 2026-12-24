import Foundation

/// A finished stroke. [id] is 32 hex characters (16 random bytes, as the log wants). Never changes once made.
/// A class: Kotlin compares strokes by identity, and so does this port.
/// A stroke found in a PDF, before it is a page's (see PageModel.liftInk).
public struct LiftedStroke {
    public let tool: Tool
    public let color: UInt32
    public let width: Int
    public let pts: [Pt]
    public init(_ tool: Tool, _ color: UInt32, _ width: Int, _ pts: [Pt]) { self.tool = tool; self.color = color; self.width = width; self.pts = pts }

    /// The core's LiftPdf answer (Mobile.liftPdf): for each PDF page, its size in page units and the strokes found on it.
    public static func pages(_ json: String) -> [(size: (Int, Int), strokes: [LiftedStroke])] {
        guard let o = try? JSONSerialization.jsonObject(with: Data(json.utf8)) as? [String: Any], let pages = o["pages"] as? [[String: Any]] else { return [] }
        return pages.map { p in
            let strokes = (p["strokes"] as? [[String: Any]] ?? []).map { s -> LiftedStroke in
                let xs = s["x"] as? [Int] ?? [], ys = s["y"] as? [Int] ?? []
                let color = UInt32(bitPattern: Int32(truncatingIfNeeded: s["color"] as? Int ?? 0))
                let pts = zip(xs, ys).map { Pt(Float($0), Float($1), 0, 1) }
                return LiftedStroke(s["tool"] as? String == "highlighter" ? .highlighter : .pen, color, s["width"] as? Int ?? 1, pts)
            }
            return ((p["w"] as? Int ?? 0, p["h"] as? Int ?? 0), strokes)
        }
    }
}

public final class Item: Equatable {
    public let id: String
    public let tool: Tool
    public let color: UInt32
    public let width: Int
    public let pts: [Pt]

    public init(_ id: String, _ tool: Tool, _ color: UInt32, _ width: Int, _ pts: [Pt]) {
        self.id = id; self.tool = tool; self.color = color; self.width = width; self.pts = pts
    }

    /// Kotlin's default equals: the same object.
    public static func == (a: Item, b: Item) -> Bool { a === b }

    /// The box round the points (left, top, right, bottom; page units), worked out once: the eraser skips strokes it cannot reach.
    public private(set) lazy var box: [Float] = {
        var l = Float.greatestFiniteMagnitude; var t = Float.greatestFiniteMagnitude
        var r = -Float.greatestFiniteMagnitude; var b = -Float.greatestFiniteMagnitude
        for p in pts { if p.x < l { l = p.x }; if p.x > r { r = p.x }; if p.y < t { t = p.y }; if p.y > b { b = p.y } }
        return [l, t, r, b]
    }()
}

/// A typed text box. Never changes once made. Units are page units; the height is not stored, it comes from
/// laying the text out. [color] and [highlight] are 0xAARRGGBB as on a light page; a zero alpha means the page's
/// ordinary ink colour and no highlight (the format's rule).
/// A class: Kotlin compares text boxes by identity, and so does this port.
public final class TextBox: Equatable {
    public let id: String
    public let x: Float
    public let y: Float
    public let width: Float
    public let fontSize: Float
    public let text: String
    public let color: UInt32
    public let highlight: UInt32
    public let angle: Float

    public init(_ id: String, _ x: Float, _ y: Float, _ width: Float, _ fontSize: Float, _ text: String, color: UInt32 = 0, highlight: UInt32 = 0, angle: Float = 0) {
        self.id = id; self.x = x; self.y = y; self.width = width; self.fontSize = fontSize; self.text = text
        self.color = color; self.highlight = highlight; self.angle = angle
    }

    /// Kotlin's default equals: the same object.
    public static func == (a: TextBox, b: TextBox) -> Bool { a === b }

    public func copy(
        x: Float? = nil, y: Float? = nil, width: Float? = nil, fontSize: Float? = nil,
        text: String? = nil, color: UInt32? = nil, highlight: UInt32? = nil, angle: Float? = nil
    ) -> TextBox {
        TextBox(id, x ?? self.x, y ?? self.y, width ?? self.width, fontSize ?? self.fontSize, text ?? self.text,
                color: color ?? self.color, highlight: highlight ?? self.highlight, angle: angle ?? self.angle)
    }

    /// The page point of the point (lx, ly) in the box's own frame: origin at (x, y), turned by [angle] about it.
    public func toPage(_ lx: Float, _ ly: Float) -> (Float, Float) {
        let c = cos(angle); let s = sin(angle)
        return (x + lx * c - ly * s, y + lx * s + ly * c)
    }

    /// The other way: where a page point is in the box's own frame.
    public func toLocal(_ px: Float, _ py: Float) -> (Float, Float) {
        let c = cos(angle); let s = sin(angle)
        let dx = px - x; let dy = py - y
        return (dx * c + dy * s, -dx * s + dy * c)
    }

    /// Is the page point inside the box, given the text's laid-out [height]?
    public func contains(_ px: Float, _ py: Float, _ height: Float) -> Bool {
        let (lx, ly) = toLocal(px, py)
        return lx >= 0 && lx <= width && ly >= 0 && ly <= height
    }

    /// The four corners on the page, clockwise from the top left.
    public func corners(_ height: Float) -> [(Float, Float)] { [toPage(0, 0), toPage(width, 0), toPage(width, height), toPage(0, height)] }
}

/// How [PageModel.arrange] moves things in the layers.
public enum Arrange: CaseIterable, Hashable { case front, back, forward, backward }

/// What happens to the log: the same kinds the ink format has. A text box is always written whole.
public enum Ev: Equatable {
    case added(Item)
    case erased(String)
    case textSet(TextBox)
    case textRemoved(String)
    /// A table was added or changed (moved, resized, a line moved): the whole new state.
    case tableSet(Table)
    case tableRemoved(String)
    /// A shape, connector or fill was added or changed: the whole new state.
    case shapeSet(Shape)
    case shapeRemoved(String)
    case connectorSet(Connector)
    case connectorRemoved(String)
    case fillSet(Fill)
    case fillRemoved(String)
    /// Words of a PDF page were highlighted (or such a highlight changed): the whole new state.
    case highlightSet(TextHighlight)
    case highlightRemoved(String)
    /// A picture was added or changed (moved, resized, turned, cropped): the whole new state.
    case pictureSet(Picture)
    case pictureRemoved(String)
    /// A chart was added or changed (moved, resized, new data or look): the whole new state.
    case chartSet(Chart)
    case chartRemoved(String)
    /// The page's size, template or fixed-or-infinite changed; the whole new state.
    case pageChanged(PageSet)
    /// Object [id] now sits just above [above] in the layers, or at the very bottom if [above] is null.
    case zMoved(id: String, above: String?)
    /// The strokes [ids] were moved or resized by [map].
    case transformed(ids: [String], map: Affine)
}

/// A list kept whole, so it can be compared by identity: Kotlin's PageModel tells whether a list was replaced with
/// `===`, and Swift arrays have no identity, so each list sits in one of these.
private final class Shelf<T> {
    let list: [T]
    init(_ list: [T]) { self.list = list }
}

/// The strokes on one page, with undo and redo. No Android in here, so it is tested on the JVM.
///
/// Text boxes and tables live beside the strokes and move through the same steps.
///
/// Every change (a stroke drawn, or one eraser drag) is one step: the list of strokes before and after.
/// [log] gets the events that step is in the ink log, so a future log writer only has to drain it. An undo is
/// written as the opposite events, never as a deletion, because the log only grows. Erased strokes come back
/// under their old ID.
public final class PageModel: Equatable {
    /// Kotlin's default equals: the same object.
    public static func == (a: PageModel, b: PageModel) -> Bool { a === b }

    /// The page's size and look. Changing it is one undo step; the strokes and text boxes are not touched.
    public private(set) var page: PageSet

    private var itemsShelf = Shelf<Item>([])
    private var textsShelf = Shelf<TextBox>([])
    private var tablesShelf = Shelf<Table>([])
    private var shapesShelf = Shelf<Shape>([])
    private var connectorsShelf = Shelf<Connector>([])
    private var fillsShelf = Shelf<Fill>([])
    private var picturesShelf = Shelf<Picture>([])
    private var chartsShelf = Shelf<Chart>([])
    private var highlightsShelf = Shelf<TextHighlight>([])
    private var orderShelf = Shelf<String>([])

    public var items: [Item] { itemsShelf.list }
    public var texts: [TextBox] { textsShelf.list }
    public var tables: [Table] { tablesShelf.list }
    public var shapes: [Shape] { shapesShelf.list }
    public var connectors: [Connector] { connectorsShelf.list }
    public var fills: [Fill] { fillsShelf.list }
    public var pictures: [Picture] { picturesShelf.list }
    public var charts: [Chart] { chartsShelf.list }
    /// Words of the PDF page taken in with the highlighter. Drawn above the PDF and below the ink; not one of the layers, so not in [order].
    public var highlights: [TextHighlight] { highlightsShelf.list }

    /// Every object's ID (strokes, text boxes, tables, shapes, connectors, fills), bottom layer first: the drawing
    /// order. A new stroke, text box, shape or connector goes on top and a new table or fill at the bottom;
    /// [arrange] changes it.
    public var order: [String] { orderShelf.list }

    public init(_ page: PageSet = PageModel.A4_LINED) { self.page = page }

    private let itemIndex = Index<Item> { $0.id }
    private let textIndex = Index<TextBox> { $0.id }
    private let tableIndex = Index<Table> { $0.id }
    public func itemOf(_ id: String) -> Item? { itemIndex.of(itemsShelf)[id] }
    public func textOf(_ id: String) -> TextBox? { textIndex.of(textsShelf)[id] }
    public func tableOf(_ id: String) -> Table? { tableIndex.of(tablesShelf)[id] }
    private let shapeIndex = Index<Shape> { $0.id }
    private let connectorIndex = Index<Connector> { $0.id }
    private let fillIndex = Index<Fill> { $0.id }
    private let pictureIndex = Index<Picture> { $0.id }
    public func pictureOf(_ id: String) -> Picture? { pictureIndex.of(picturesShelf)[id] }
    private let chartIndex = Index<Chart> { $0.id }
    public func chartOf(_ id: String) -> Chart? { chartIndex.of(chartsShelf)[id] }
    public func shapeOf(_ id: String) -> Shape? { shapeIndex.of(shapesShelf)[id] }
    public func connectorOf(_ id: String) -> Connector? { connectorIndex.of(connectorsShelf)[id] }
    public func fillOf(_ id: String) -> Fill? { fillIndex.of(fillsShelf)[id] }

    /// ID to object, rebuilt only when the list it is for was replaced.
    private final class Index<T> {
        let id: (T) -> String
        private var src: Shelf<T>? = nil
        private var map: [String: T] = [:]
        init(_ id: @escaping (T) -> String) { self.id = id }
        func of(_ list: Shelf<T>) -> [String: T] {
            if src !== list { map = Dictionary(list.list.map { (id($0), $0) }, uniquingKeysWith: { _, b in b }); src = list }
            return map
        }
    }

    /// Events not yet written anywhere.
    public var log: [Ev] = []

    /// Goes up whenever the page changes (and stays when saving empties [log]), so a picture of it can tell when it is out of date.
    public private(set) var revision = 0

    /// Sets the page to what a saved log replays to (see [InkLogReader]). Nothing is logged and there is no undo: the
    /// page opens as it was left, with an empty undo history.
    public func load(
        _ page: PageSet, _ items: [Item], _ texts: [TextBox], _ order: [String], tables: [Table] = [],
        shapes: [Shape] = [], connectors: [Connector] = [], fills: [Fill] = [],
        pictures: [Picture] = [], charts: [Chart] = [], highlights: [TextHighlight] = []
    ) {
        highlightsShelf = Shelf(highlights)
        self.page = page; itemsShelf = Shelf(items); textsShelf = Shelf(texts); orderShelf = Shelf(order); tablesShelf = Shelf(tables)
        shapesShelf = Shelf(shapes); connectorsShelf = Shelf(connectors); fillsShelf = Shelf(fills); picturesShelf = Shelf(pictures); chartsShelf = Shelf(charts)
        undoStack.removeAll(); redoStack.removeAll(); log.removeAll(); revision += 1
    }

    private final class Tf {
        let ids: [String]
        let map: Affine
        init(_ ids: [String], _ map: Affine) { self.ids = ids; self.map = map }
    }

    /// Everything an undo step puts back: the lists are replaced, never changed, so they can be kept as they were.
    private struct Snap {
        var items: Shelf<Item>; var texts: Shelf<TextBox>; var tables: Shelf<Table>
        var shapes: Shelf<Shape>; var connectors: Shelf<Connector>; var fills: Shelf<Fill>
        var order: Shelf<String>; var page: PageSet; var pictures: Shelf<Picture>; var charts: Shelf<Chart>; var highlights: Shelf<TextHighlight>
    }

    private final class Step {
        let before: Snap
        let after: Snap
        let tf: Tf?
        init(_ before: Snap, _ after: Snap, _ tf: Tf? = nil) { self.before = before; self.after = after; self.tf = tf }
    }

    private func now() -> Snap {
        Snap(items: itemsShelf, texts: textsShelf, tables: tablesShelf, shapes: shapesShelf, connectors: connectorsShelf, fills: fillsShelf,
             order: orderShelf, page: page, pictures: picturesShelf, charts: chartsShelf, highlights: highlightsShelf)
    }

    /// now() with some lists replaced: Kotlin's `now().copy(items = ...)`.
    private func nowWith(
        items: [Item]? = nil, texts: [TextBox]? = nil, tables: [Table]? = nil, shapes: [Shape]? = nil, connectors: [Connector]? = nil,
        fills: [Fill]? = nil, order: [String]? = nil, page: PageSet? = nil, pictures: [Picture]? = nil, charts: [Chart]? = nil, highlights: [TextHighlight]? = nil
    ) -> Snap {
        var s = now()
        if let v = items { s.items = Shelf(v) }
        if let v = texts { s.texts = Shelf(v) }
        if let v = tables { s.tables = Shelf(v) }
        if let v = shapes { s.shapes = Shelf(v) }
        if let v = connectors { s.connectors = Shelf(v) }
        if let v = fills { s.fills = Shelf(v) }
        if let v = order { s.order = Shelf(v) }
        if let v = page { s.page = v }
        if let v = pictures { s.pictures = Shelf(v) }
        if let v = charts { s.charts = Shelf(v) }
        if let v = highlights { s.highlights = Shelf(v) }
        return s
    }

    private var undoStack: [Step] = []
    private var redoStack: [Step] = []
    private var openSnap: Snap? = nil // everything as it was when the eraser drag began; set while one is going on

    public var canUndo: Bool { !undoStack.isEmpty }
    public var canRedo: Bool { !redoStack.isEmpty }

    @discardableResult
    public func add(_ tool: Tool, _ color: UInt32, _ width: Int, _ pts: [Pt]) -> Item {
        endErase()
        let item = Item(PageModel.newId(), tool, color, width, pts)
        commit(nowWith(items: items + [item]))
        return item
    }

    /// Sets the page's size, template or fixed-or-infinite. One undo step; false if nothing changes or the size is
    /// not a real one (a side of zero). Ink and text boxes stay where they are, even if they now fall off the
    /// sheet: nothing is lost, and the old size brings them back.
    @discardableResult
    public func setPage(_ p: PageSet) -> Bool {
        endErase()
        if p.width == 0 || p.height == 0 || p == page { return false }
        commit(nowWith(page: p))
        return true
    }

    /// A PDF's handwriting made editable (PageModel.kt's liftInk; E3): the page is drawn on `p` from now on (its PDF without the
    /// handwriting) and the handwriting comes in as `strokes`, on top. One undo step, so undo gives the page back its PDF with the
    /// handwriting printed on it, and no strokes. False if there is nothing to add.
    @discardableResult
    public func liftInk(_ p: PageSet, _ strokes: [LiftedStroke]) -> Bool {
        endErase()
        if strokes.isEmpty || p.width == 0 || p.height == 0 { return false }
        commit(nowWith(items: items + strokes.map { Item(PageModel.newId(), $0.tool, $0.color, $0.width, $0.pts) }, page: p))
        return true
    }

    /// Puts the page in another grid cell. Not a drawing undo step: [Notebook] keeps the undo for page moves.
    public func placeAt(_ col: Int, _ row: Int) {
        if Int(page.col) == col && Int(page.row) == row { return }
        page.col = Int32(truncatingIfNeeded: col); page.row = Int32(truncatingIfNeeded: row)
        log.append(.pageChanged(page)); revision += 1
    }

    /// Like [placeAt], but not an event: where a page is shown when another already has its cell (see [Notebook.adopt]).
    func showAt(_ col: Int, _ row: Int) { page.col = Int32(truncatingIfNeeded: col); page.row = Int32(truncatingIfNeeded: row) }

    /// A new text box. One undo step.
    @discardableResult
    public func addText(_ x: Float, _ y: Float, _ width: Float, _ fontSize: Float, _ text: String, color: UInt32 = 0, highlight: UInt32 = 0) -> TextBox {
        endErase()
        let box = TextBox(PageModel.newId(), x, y, width, fontSize, text, color: color, highlight: highlight)
        commit(nowWith(texts: texts + [box]))
        return box
    }

    /// Replaces the box with the same ID as [box] (new text, colour, highlight, place or size). One undo step.
    @discardableResult
    public func setText(_ box: TextBox) -> Bool {
        endErase()
        if !texts.contains(where: { $0.id == box.id }) { return false }
        commit(nowWith(texts: texts.map { $0.id == box.id ? box : $0 }))
        return true
    }

    private static func byId<T>(_ list: [T], _ id: (T) -> String) -> [String: T] {
        Dictionary(list.map { (id($0), $0) }, uniquingKeysWith: { _, b in b })
    }

    /// Replaces every box with the same ID as one in [boxes], all in one undo step (for recolouring a selection).
    @discardableResult
    public func setTexts(_ boxes: [TextBox]) -> Bool {
        endErase()
        let by = PageModel.byId(boxes) { $0.id }
        if !texts.contains(where: { by[$0.id] != nil }) { return false }
        commit(nowWith(texts: texts.map { by[$0.id] ?? $0 }))
        return true
    }

    /// A new table of [rows] by [cols] equal cells filling the rectangle from (x, y), [width] wide and [height]
    /// tall. One undo step. Null (and nothing added) if rows or columns are not 1 to [Table.MAX_LINES] or a cell
    /// would be under [Table.MIN_CELL].
    @discardableResult
    public func addTable(_ x: Float, _ y: Float, _ width: Float, _ height: Float, _ rows: Int, _ cols: Int, lineWidth: Float = 40, color: UInt32 = 0) -> Table? {
        endErase()
        if !Table.fits(width, height, rows, cols) { return nil }
        let table = Table(PageModel.newId(), x, y, Array(repeating: width / Float(cols), count: cols), Array(repeating: height / Float(rows), count: rows), lineWidth, color: color)
        commit(nowWith(tables: tables + [table]))
        return table
    }

    /// Replaces the table with the same ID as [table] (a line moved, a new colour or line width). One undo step.
    @discardableResult
    public func setTable(_ table: Table) -> Bool {
        endErase()
        if !tables.contains(where: { $0.id == table.id }) { return false }
        commit(nowWith(tables: tables.map { $0.id == table.id ? table : $0 }))
        return true
    }

    /// Replaces every table with the same ID as one in [list], all in one undo step (for colouring a selection).
    @discardableResult
    public func setTables(_ list: [Table]) -> Bool {
        endErase()
        let by = PageModel.byId(list) { $0.id }
        if !tables.contains(where: { by[$0.id] != nil }) { return false }
        commit(nowWith(tables: tables.map { by[$0.id] ?? $0 }))
        return true
    }

    /// Adds a row (or a column, if [vertical]) to table [tableId] as number [at] (0 to the count; the count puts it
    /// last). It is as big as the row or column it goes next to, so the table grows. The strokes and text boxes
    /// inside the table that are at or beyond the new line move along by its size so they stay in their cells (a
    /// stroke is judged by the middle of its box, a text box by the middle of its top edge). One undo step. False if
    /// there is no such table or place, or the table already has [Table.MAX_LINES] of them.
    @discardableResult
    public func insertLine(_ tableId: String, _ vertical: Bool, _ at: Int, growBack: Bool = false) -> Bool {
        endErase()
        guard let t = tables.first(where: { $0.id == tableId }) else { return false }
        let sizes = vertical ? t.colWidths : t.rowHeights
        if sizes.count >= Table.MAX_LINES || at < 0 || at > sizes.count { return false }
        let size = sizes[min(at, sizes.count - 1)]
        let edge = vertical ? t.lineX(at) : t.lineY(at)
        // "Above" and "left": the table grows up or left, so the rows and columns from the new line on stay where they are
        // and the ones before it move back (when the sheet has room for that; otherwise it grows the usual way).
        // The place was checked above, so inserted cannot fail.
        if growBack && (page.infinite || (vertical ? t.x : t.y) - size >= 0) {
            let before = Set(contentIn(t).filter { (vertical ? $0.1.0 : $0.1.1) < edge }.map { $0.0 })
            let ins = try! t.inserted(vertical, at, size)
            let grown = vertical ? ins.copy(x: ins.x - size) : ins.copy(y: ins.y - size)
            return editTable(t, grown, before, vertical ? -size : 0, vertical ? 0 : -size, [])
        }
        let shift = Set(contentIn(t).filter { (vertical ? $0.1.0 : $0.1.1) >= edge }.map { $0.0 })
        return editTable(t, try! t.inserted(vertical, at, size), shift, vertical ? size : 0, vertical ? 0 : size, [])
    }

    /// Deletes row (or column, if [vertical]) number [index] of table [tableId], and with it the strokes and text
    /// boxes inside it; what is inside the table beyond it moves back by its size. One undo step, so all of it
    /// comes back with an undo. False if there is no such row or column, or it is the table's last.
    @discardableResult
    public func deleteLine(_ tableId: String, _ vertical: Bool, _ index: Int) -> Bool {
        endErase()
        guard let t = tables.first(where: { $0.id == tableId }) else { return false }
        let sizes = vertical ? t.colWidths : t.rowHeights
        if sizes.count <= 1 || index < 0 || index >= sizes.count { return false }
        let from = vertical ? t.lineX(index) : t.lineY(index)
        let to = vertical ? t.lineX(index + 1) : t.lineY(index + 1)
        let here = contentIn(t).map { ($0.0, vertical ? $0.1.0 : $0.1.1) }
        let gone = Set(here.filter { $0.1 >= from && $0.1 < to }.map { $0.0 })
        let shift = Set(here.filter { $0.1 >= to }.map { $0.0 })
        let size = sizes[index]
        // The index was checked above, so deleted cannot fail.
        return editTable(t, try! t.deleted(vertical, index), shift, vertical ? -size : 0, vertical ? 0 : -size, gone)
    }

    /// The strokes and text boxes inside [t] with the point each is judged by: (ID, (x, y)).
    private func contentIn(_ t: Table) -> [(String, (Float, Float))] {
        let strokes: [(String, (Float, Float))] = items.map { it in
            let xs = it.pts.map { $0.x }, ys = it.pts.map { $0.y }
            return (it.id, ((xs.min()! + xs.max()!) / 2, (ys.min()! + ys.max()!) / 2))
        }
        let boxes: [(String, (Float, Float))] = texts.map { ($0.id, ($0.x + $0.width / 2, $0.y)) }
        return (strokes + boxes).filter { t.contains($0.1.0, $0.1.1) }
    }

    /// One step that swaps the table, moves [shift] by (dx, dy) and deletes [gone].
    private func editTable(_ old: Table, _ new: Table, _ shift: Set<String>, _ dx: Float, _ dy: Float, _ gone: Set<String>) -> Bool {
        let map = Affine.translate(Double(dx), Double(dy))
        let itemsAfter = items.filter { !gone.contains($0.id) }.map { shift.contains($0.id) ? Item($0.id, $0.tool, $0.color, $0.width, $0.pts.map(map.apply)) : $0 }
        let textsAfter = texts.filter { !gone.contains($0.id) }.map { shift.contains($0.id) ? $0.copy(x: $0.x + dx, y: $0.y + dy) : $0 }
        let tablesAfter = tables.map { $0.id == old.id ? new : $0 }
        commit(nowWith(items: itemsAfter, texts: textsAfter, tables: tablesAfter), Tf(items.filter { shift.contains($0.id) }.map { $0.id }, map))
        return true
    }

    /// Moves the eraser to (x, y). Strokes: with [partial] the touched part of each is cut away, otherwise every touched
    /// stroke goes whole (the pen's own width counts: the disc is [r] plus half the stroke's width). Everything else
    /// goes whole in either case, when the disc touches it: a text box (its box; [textHeight] says how tall), a shape
    /// (its outline, or inside it if it is filled), a connector (its line), a table (its lines, or a coloured cell) and
    /// a fill (anywhere in the paint). [only] limits which kinds count. A connector left on a shape that went is kept,
    /// its end free where it was. Call it for each point of a drag, then [endErase]. Returns true if anything changed.
    @discardableResult
    public func erase(
        _ x: Float, _ y: Float, _ r: Float, partial: Bool, only: Set<EraseOnly> = [],
        textHeight: (TextBox) -> Float = { $0.fontSize * 1.3 }
    ) -> Bool {
        let before = now()
        var out: [Item] = []
        out.reserveCapacity(items.count)
        var replaced: [String: [String]] = [:] // a stroke's ID to the IDs that take its layer (none if it went)
        for it in items {
            if !only.matches(it) { out.append(it); continue }
            let reach = r + Float(it.width) / 2
            if !EraseGeometry.near(it.box, x, y, reach) { out.append(it); continue } // out of reach: no need to look at its points
            if !partial {
                if !EraseGeometry.hits(it.pts, x, y, reach) { out.append(it) } else { replaced[it.id] = [] }
                continue
            }
            if let pieces = EraseGeometry.cut(it.pts, x, y, reach) {
                let made = pieces.map { p in Item(PageModel.newId(), it.tool, it.color, it.width, p) }
                out.append(contentsOf: made)
                replaced[it.id] = made.map { $0.id }
            } else { out.append(it) }
        }
        let strokesChanged = !(out.count == items.count && out.indices.allSatisfy { out[$0] === items[$0] })

        let goneTexts: Set<String> = only.texts ? Set(texts.filter { distTo($0, x, y, textHeight($0)) <= r }.map { $0.id }) : []
        let goneShapes: Set<String> = only.shapes ? Set(shapes.filter { touchesShape($0, x, y, r) }.map { $0.id }) : []
        let goneConnectors: Set<String> = only.connectors ? Set(connectors.filter { c in
            LassoGeometry.distToPath(x, y, c.path(shapeOf)) <= r + c.lineWidth / 2
        }.map { $0.id }) : []
        let goneTables: Set<String> = only.tables ? Set(tables.filter { touchesTable($0, x, y, r) }.map { $0.id }) : []
        let offsets: [(Float, Float)] = [(0, 0), (r, 0), (-r, 0), (0, r), (0, -r)]
        let goneFills: Set<String> = only.fills ? Set(fills.filter { f in offsets.contains { f.contains(x + $0.0, y + $0.1) } }.map { $0.id }) : []
        let gone = goneTexts.union(goneShapes).union(goneConnectors).union(goneTables).union(goneFills)
        let goneHighlights: Set<String> = only.highlights ? Set(highlights.filter { h in h.rects.contains { x >= $0.l - r && x <= $0.r + r && y >= $0.t - r && y <= $0.b + r } }.map { $0.id }) : []
        if !strokesChanged && gone.isEmpty && goneHighlights.isEmpty { return false }

        if openSnap == nil { openSnap = before }
        if strokesChanged { itemsShelf = Shelf(out) }
        if !goneTexts.isEmpty { textsShelf = Shelf(texts.filter { !goneTexts.contains($0.id) }) }
        if !goneTables.isEmpty { tablesShelf = Shelf(tables.filter { !goneTables.contains($0.id) }) }
        if !goneFills.isEmpty { fillsShelf = Shelf(fills.filter { !goneFills.contains($0.id) }) }
        if !goneHighlights.isEmpty { highlightsShelf = Shelf(highlights.filter { !goneHighlights.contains($0.id) }) }
        if !goneShapes.isEmpty || !goneConnectors.isEmpty {
            let kept = withEndsFreed(connectors.filter { !goneConnectors.contains($0.id) }, goneShapes) // while the shapes can still be found
            connectorsShelf = Shelf(kept)
            shapesShelf = Shelf(shapes.filter { !goneShapes.contains($0.id) })
        }
        orderShelf = Shelf(order.filter { !gone.contains($0) }.flatMap { replaced[$0] ?? [$0] }) // a piece keeps the layer of the stroke it came from
        return true
    }

    /// The same, limited to one kind.
    @discardableResult
    public func erase(_ x: Float, _ y: Float, _ r: Float, partial: Bool, only: EraseOnly, textHeight: (TextBox) -> Float = { $0.fontSize * 1.3 }) -> Bool {
        erase(x, y, r, partial: partial, only: [only], textHeight: textHeight)
    }

    /// Distance from the page point to the box of a text box [height] tall (0 inside it).
    private func distTo(_ t: TextBox, _ px: Float, _ py: Float, _ height: Float) -> Float {
        let (lx, ly) = t.toLocal(px, py)
        return hypot(max(0, -lx, lx - t.width), max(0, -ly, ly - height))
    }

    /// Does the eraser disc touch the shape's outline, or (if it has a fill) the inside?
    private func touchesShape(_ s: Shape, _ x: Float, _ y: Float, _ r: Float) -> Bool {
        if s.fill >> 24 != 0 && s.contains(x, y) { return true }
        let (fx, fy) = s.nearestOutline(x, y)
        let (ox, oy) = s.spot(fx, fy)
        return hypot(ox - x, oy - y) <= r + s.lineWidth / 2
    }

    /// Does the disc touch a line of the table, or a part of it that has colour?
    private func touchesTable(_ t: Table, _ x: Float, _ y: Float, _ r: Float) -> Bool {
        if t.nearLine(x, y, r + t.lineWidth / 2) { return true }
        if !t.contains(x, y) { return false }
        if t.fill >> 24 != 0 { return true }
        if case let (row, col)? = t.cellAt(x, y) { return t.cellFill(row, col) >> 24 != 0 }
        return false
    }

    /// [list] with the ends that are on a shape in [goneShapes] made free, where they were.
    private func withEndsFreed(_ list: [Connector], _ goneShapes: Set<String>) -> [Connector] {
        if goneShapes.isEmpty { return list }
        func isGone(_ s: String?) -> Bool { s.map { goneShapes.contains($0) } ?? false }
        return list.map { c in
            if !isGone(c.from.shape) && !isGone(c.to.shape) { return c }
            let (a, b) = c.resolve(shapeOf)
            return c.copy(from: isGone(c.from.shape) ? End(nil, 0, a.0, a.1) : c.from, to: isGone(c.to.shape) ? End(nil, 0, b.0, b.1) : c.to)
        }
    }

    /// Moves, resizes or turns the strokes, text boxes and tables [ids] by [map]. They keep their IDs. One undo
    /// step. A text box's corner moves with the map, its width and font size grow by the map's scale and its angle
    /// by the map's turn, so [map] must be a move, a uniform scale and a turn (as the lasso makes), with no shear.
    /// A table's corner moves and its cells grow by the scale, but it has no angle: a map with a turn in it is not
    /// for tables (the caller leaves tables out of a turn). Pen and line widths are not scaled.
    @discardableResult
    public func transform(_ ids: Set<String>, _ map: Affine) -> Bool {
        endErase()
        func has(_ id: String) -> Bool { ids.contains(id) }
        if map.isIdentity || (!items.contains { has($0.id) } && !texts.contains { has($0.id) } && !tables.contains { has($0.id) } &&
            !shapes.contains { has($0.id) } && !connectors.contains { has($0.id) } && !fills.contains { has($0.id) } &&
            !pictures.contains { has($0.id) } && !charts.contains { has($0.id) }) { return false }
        let after = items.map { has($0.id) ? Item($0.id, $0.tool, $0.color, $0.width, $0.pts.map(map.apply)) : $0 }
        let scale = Float(abs(map.a * map.d - map.b * map.c).squareRoot())
        let turn = Float(atan2(map.b, map.a))
        let textsAfter = texts.map {
            has($0.id) ? $0.copy(x: map.x($0.x, $0.y), y: map.y($0.x, $0.y), width: $0.width * scale, fontSize: $0.fontSize * scale, angle: $0.angle + turn) : $0
        }
        let tablesAfter = tables.map {
            has($0.id) ? $0.copy(x: map.x($0.x, $0.y), y: map.y($0.x, $0.y), colWidths: $0.colWidths.map { w in w * scale }, rowHeights: $0.rowHeights.map { h in h * scale }) : $0
        }
        let shapesAfter = shapes.map { has($0.id) ? $0.moved(map) : $0 }
        // A connector's free ends move with it; an end on a shape follows the shape.
        func end(_ e: End) -> End { e.shape == nil ? End(nil, 0, map.x(e.x, e.y), map.y(e.x, e.y)) : e }
        let connectorsAfter = connectors.map { c in
            has(c.id) ? c.copy(from: end(c.from), to: end(c.to), bend: c.bend * scale, via: c.via.map { (map.x($0.0, $0.1), map.y($0.0, $0.1)) }) : c
        }
        let fillsAfter = fills.map { has($0.id) ? $0.map(map) : $0 }
        let picturesAfter = pictures.map { has($0.id) ? $0.moved(map) : $0 }
        let chartsAfter = charts.map { has($0.id) ? $0.moved(map) : $0 }
        commit(
            nowWith(items: after, texts: textsAfter, tables: tablesAfter, shapes: shapesAfter, connectors: connectorsAfter, fills: fillsAfter, pictures: picturesAfter, charts: chartsAfter),
            Tf(items.filter { has($0.id) }.map { $0.id }, map)
        )
        return true
    }

    /// Puts a copy of [clip] on the page with its top-left corner at (x, y). Everything gets a new ID; the layers keep
    /// the clip's order, all above what is already there. One undo step. Returns the new IDs (none if the clip is empty).
    @discardableResult
    public func paste(_ clip: Clip, _ x: Float, _ y: Float) -> Set<String> {
        endErase()
        if clip.isEmpty { return [] }
        var ids: [String: String] = [:]
        let c = clip.moved(x, y) { old in
            if let n = ids[old] { return n }
            let n = PageModel.newId(); ids[old] = n; return n
        }
        commit(nowWith(
            items: items + c.items, texts: texts + c.texts, tables: tables + c.tables,
            shapes: shapes + c.shapes, connectors: connectors + c.connectors, fills: fills + c.fills, order: order + c.order,
            pictures: pictures + c.pictures, charts: charts + c.charts
        ))
        return Set(ids.values)
    }

    /// Deletes the strokes, text boxes, tables, shapes, connectors, fills and text highlights [ids] (whole). A connector left
    /// attached to a deleted shape stays, its end now free where it was. One undo step.
    @discardableResult
    public func delete(_ ids: Set<String>) -> Bool {
        endErase()
        func has(_ id: String) -> Bool { ids.contains(id) }
        if !items.contains(where: { has($0.id) }) && !texts.contains(where: { has($0.id) }) && !tables.contains(where: { has($0.id) }) && !highlights.contains(where: { has($0.id) }) &&
            !shapes.contains(where: { has($0.id) }) && !connectors.contains(where: { has($0.id) }) && !fills.contains(where: { has($0.id) }) &&
            !pictures.contains(where: { has($0.id) }) && !charts.contains(where: { has($0.id) }) { return false }
        let kept = withEndsFreed(connectors.filter { !has($0.id) }, Set(shapes.filter { has($0.id) }.map { $0.id }))
        commit(nowWith(
            items: items.filter { !has($0.id) }, texts: texts.filter { !has($0.id) }, tables: tables.filter { !has($0.id) },
            shapes: shapes.filter { !has($0.id) }, connectors: kept, fills: fills.filter { !has($0.id) },
            pictures: pictures.filter { !has($0.id) }, charts: charts.filter { !has($0.id) }, highlights: highlights.filter { !has($0.id) }
        ))
        return true
    }

    /// Gives the text highlights [ids] the colour [color], in one undo step. False if none of them changes.
    @discardableResult
    public func recolorHighlights(_ ids: Set<String>, _ color: UInt32) -> Bool {
        endErase()
        if !highlights.contains(where: { ids.contains($0.id) && $0.color != color }) { return false }
        commit(nowWith(highlights: highlights.map { ids.contains($0.id) ? $0.copy(color: color) : $0 }))
        return true
    }

    /// A new shape, made by [make] from its new ID. One undo step.
    @discardableResult
    public func addShape(_ make: (String) -> Shape) -> Shape {
        endErase()
        let shape = make(PageModel.newId())
        commit(nowWith(shapes: shapes + [shape]))
        return shape
    }

    /// Replaces every shape with the same ID as one in [list], all in one undo step (an edit, a restyle). False if none matches.
    @discardableResult
    public func setShapes(_ list: [Shape]) -> Bool {
        endErase()
        let by = PageModel.byId(list) { $0.id }
        if !shapes.contains(where: { by[$0.id] != nil }) { return false }
        commit(nowWith(shapes: shapes.map { by[$0.id] ?? $0 }))
        return true
    }

    @discardableResult
    public func setShape(_ shape: Shape) -> Bool { setShapes([shape]) }

    /// A new picture, made by [make] from its new ID. It goes on top of the layers. One undo step.
    @discardableResult
    public func addPicture(_ make: (String) -> Picture) -> Picture {
        endErase()
        let pic = make(PageModel.newId())
        commit(nowWith(pictures: pictures + [pic]))
        return pic
    }

    /// Replaces every picture with the same ID as one in [list], all in one undo step (a crop, a nudge). False if none matches.
    @discardableResult
    public func setPictures(_ list: [Picture]) -> Bool {
        endErase()
        let by = PageModel.byId(list) { $0.id }
        if !pictures.contains(where: { by[$0.id] != nil }) { return false }
        commit(nowWith(pictures: pictures.map { by[$0.id] ?? $0 }))
        return true
    }

    @discardableResult
    public func setPicture(_ pic: Picture) -> Bool { setPictures([pic]) }

    /// A new chart, made by [make] from its new ID. It goes on top of the layers. One undo step.
    @discardableResult
    public func addChart(_ make: (String) -> Chart) -> Chart {
        endErase()
        let chart = make(PageModel.newId())
        commit(nowWith(charts: charts + [chart]))
        return chart
    }

    /// Replaces every chart with the same ID as one in [list], all in one undo step (new data, a restyle). False if none matches.
    @discardableResult
    public func setCharts(_ list: [Chart]) -> Bool {
        endErase()
        let by = PageModel.byId(list) { $0.id }
        if !charts.contains(where: { by[$0.id] != nil }) { return false }
        commit(nowWith(charts: charts.map { by[$0.id] ?? $0 }))
        return true
    }

    @discardableResult
    public func setChart(_ chart: Chart) -> Bool { setCharts([chart]) }

    /// A new connector, made by [make] from its new ID. One undo step.
    @discardableResult
    public func addConnector(_ make: (String) -> Connector) -> Connector {
        endErase()
        let c = make(PageModel.newId())
        commit(nowWith(connectors: connectors + [c]))
        return c
    }

    /// Replaces every connector with the same ID as one in [list], all in one undo step. False if none matches.
    @discardableResult
    public func setConnectors(_ list: [Connector]) -> Bool {
        endErase()
        let by = PageModel.byId(list) { $0.id }
        if !connectors.contains(where: { by[$0.id] != nil }) { return false }
        commit(nowWith(connectors: connectors.map { by[$0.id] ?? $0 }))
        return true
    }

    @discardableResult
    public func setConnector(_ c: Connector) -> Bool { setConnectors([c]) }

    /// Words of the PDF page highlighted: one box for each line ([rects], page units, already merged). Null (nothing added) if there are none. One undo step.
    @discardableResult
    public func addHighlight(_ color: UInt32, _ rects: [HRect], _ text: String) -> TextHighlight? {
        endErase()
        if rects.isEmpty { return nil }
        let h = TextHighlight(PageModel.newId(), color, rects, text)
        commit(nowWith(highlights: highlights + [h]))
        return h
    }

    /// A new fill of [color] in [rings] (see [Fill]); it goes at the bottom. Null (nothing added) if there are no rings. One undo step.
    @discardableResult
    public func addFill(_ color: UInt32, _ rings: [[(Float, Float)]]) -> Fill? {
        endErase()
        if rings.isEmpty || rings.contains(where: { $0.count < 3 }) { return nil }
        let fill = Fill(PageModel.newId(), color, rings)
        commit(nowWith(fills: fills + [fill]))
        return fill
    }

    /// Replaces every fill with the same ID as one in [list] (a new colour), all in one undo step. False if none matches.
    @discardableResult
    public func setFills(_ list: [Fill]) -> Bool {
        endErase()
        let by = PageModel.byId(list) { $0.id }
        if !fills.contains(where: { by[$0.id] != nil }) { return false }
        commit(nowWith(fills: fills.map { by[$0.id] ?? $0 }))
        return true
    }

    /// Closes the eraser drag: it becomes one undo step.
    public func endErase() {
        guard let before = openSnap else { return }
        openSnap = nil
        let after = now()
        // commit() sets the new state and writes the log from the difference, so put the old one back first.
        itemsShelf = before.items; textsShelf = before.texts; tablesShelf = before.tables
        shapesShelf = before.shapes; connectorsShelf = before.connectors; fillsShelf = before.fills; orderShelf = before.order
        picturesShelf = before.pictures; chartsShelf = before.charts; highlightsShelf = before.highlights
        commit(after)
    }

    @discardableResult
    public func undo() -> Bool {
        endErase()
        guard let s = undoStack.popLast() else { return false }
        redoStack.append(s)
        move(now(), s.before, s.tf.map { Tf($0.ids, $0.map.inverse()) })
        return true
    }

    @discardableResult
    public func redo() -> Bool {
        endErase()
        guard let s = redoStack.popLast() else { return false }
        undoStack.append(s)
        move(now(), s.after, s.tf)
        return true
    }

    /// Charts that follow a table (see [ChartSource]) take their numbers from its typed cells again whenever the table changed in this
    /// step, so the table and its charts move together in one undo step. A chart whose table is gone keeps its numbers and lets go.
    private func relinked(_ before: Snap, _ after: Snap) -> Snap {
        if !after.charts.list.contains(where: { $0.source != nil }) { return after }
        var changed = false
        let charts: [Chart] = after.charts.list.map { c in
            guard let src = c.source else { return c }
            guard let table = after.tables.list.first(where: { $0.id == src.table }) else {
                changed = true
                var d = c; d.source = nil; return d
            }
            if before.tables.list.first(where: { $0.id == src.table }) === table { return c }
            let f = TableChart.fill(c, table, src)
            if f != c { changed = true }
            return f
        }
        if !changed { return after }
        var s = after
        s.charts = Shelf(charts)
        return s
    }

    /// Makes [after] the state, as one new undo step (nothing happens if it is the same state).
    private func commit(_ after: Snap, _ tf: Tf? = nil) {
        let before = now()
        var withOrder = after
        if after.order === before.order { withOrder.order = settle(before.order, after) }
        let settled = relinked(before, withOrder)
        if before.items === settled.items && before.texts === settled.texts && before.tables === settled.tables &&
            before.shapes === settled.shapes && before.connectors === settled.connectors && before.fills === settled.fills &&
            before.pictures === settled.pictures && before.charts === settled.charts && before.highlights === settled.highlights &&
            before.order === settled.order && before.page == settled.page { return }
        undoStack.append(Step(before, settled, tf))
        redoStack.removeAll()
        move(before, settled, tf)
    }

    /// The layers after a change that did not name them: what is gone leaves, a new stroke, text box, shape or connector goes on top, a new table or fill at the bottom.
    private func settle(_ old: Shelf<String>, _ to: Snap) -> Shelf<String> {
        // The usual change, one new stroke, is written out: on a full page the sets below take several milliseconds as the pen lifts.
        if let new = topStroke(to) { return Shelf(old.list + [new.id]) }
        var have = Set<String>()
        to.items.list.forEach { have.insert($0.id) }; to.texts.list.forEach { have.insert($0.id) }; to.tables.list.forEach { have.insert($0.id) }
        to.shapes.list.forEach { have.insert($0.id) }; to.connectors.list.forEach { have.insert($0.id) }; to.fills.list.forEach { have.insert($0.id) }
        to.pictures.list.forEach { have.insert($0.id) }; to.charts.list.forEach { have.insert($0.id) }
        let known = Set(old.list)
        let kept = old.list.filter { have.contains($0) }
        // One list at a time: the same order as the Kotlin's sum, and quick for the type-checker.
        var top: [String] = to.items.list.filter { !known.contains($0.id) }.map { $0.id }
        top += to.texts.list.filter { !known.contains($0.id) }.map { $0.id }
        top += to.shapes.list.filter { !known.contains($0.id) }.map { $0.id }
        top += to.connectors.list.filter { !known.contains($0.id) }.map { $0.id }
        top += to.pictures.list.filter { !known.contains($0.id) }.map { $0.id }
        top += to.charts.list.filter { !known.contains($0.id) }.map { $0.id }
        let bottom = to.fills.list.filter { !known.contains($0.id) }.map { $0.id } + to.tables.list.filter { !known.contains($0.id) }.map { $0.id }
        return kept.count == old.list.count && top.isEmpty && bottom.isEmpty ? old : Shelf(bottom + kept + top)
    }

    /// The stroke [to] has that the page does not, when that is all that changed (and it is the last one), else nil.
    private func topStroke(_ to: Snap) -> Item? {
        let was = itemsShelf.list, list = to.items.list
        guard list.count == was.count + 1, to.texts === textsShelf, to.tables === tablesShelf, to.shapes === shapesShelf, to.connectors === connectorsShelf,
              to.fills === fillsShelf, to.pictures === picturesShelf, to.charts === chartsShelf,
              orderShelf.list.count == was.count + texts.count + tables.count + shapes.count + connectors.count + fills.count + pictures.count + charts.count,
              zip(was, list).allSatisfy({ $0 === $1 }) else { return nil }
        return list.last
    }

    /// Moves [ids] in the layers: to the front or back, or one step forward or backward past the next object that
    /// overlaps it ([box] gives an object's box, null if unknown, which counts as overlapping). They keep their
    /// order among themselves. One undo step; false if nothing moves.
    @discardableResult
    public func arrange(_ ids: Set<String>, _ how: Arrange, box: (String) -> Box? = { _ in nil }) -> Bool {
        endErase()
        let mine = order.filter { ids.contains($0) }
        if mine.isEmpty { return false }
        let rest = order.filter { !ids.contains($0) }
        let next: [String]
        switch how {
        case .front: next = rest + mine
        case .back: next = mine + rest
        default:
            var out = order
            let forward = how == .forward
            func touches(_ a: String, _ b: String) -> Bool {
                guard let p = box(a) else { return true }
                guard let q = box(b) else { return true }
                return p.l <= q.r && q.l <= p.r && p.t <= q.b && q.t <= p.b
            }
            // The one nearest the end it moves towards goes first, so they never pass each other.
            for id in (forward ? Array(mine.reversed()) : mine) {
                let at = out.firstIndex(of: id)!
                let range: [Int] = forward ? Array((at + 1)..<max(at + 1, out.count)) : Array(stride(from: at - 1, through: 0, by: -1))
                guard let hit = range.first(where: { !ids.contains(out[$0]) && touches(id, out[$0]) }) else { continue }
                out.remove(at: at)
                out.insert(id, at: hit) // forward: just after the one it passed (the list shrank by one); backward: just before it
            }
            next = out
        }
        if next == order { return false }
        commit(nowWith(order: next))
        return true
    }

    /// Kotlin's `associateBy` then `was[id] !== it`: the object was replaced. Pictures, charts and text highlights are
    /// structs here (data classes in Kotlin), so for them an equal value counts as the same.
    private static func changedRef<T: AnyObject>(_ was: [String: T], _ it: T, _ id: String) -> Bool { was[id] !== it }
    private static func changedValue<T: Equatable>(_ was: [String: T], _ it: T, _ id: String) -> Bool { was[id] != it }

    /// Goes from [from] to [to] and writes what that means to the log.
    private func move(_ from: Snap, _ to: Snap, _ tf: Tf? = nil) {
        // Only the strokes past the ones both lists start with can differ.
        let same = zip(from.items.list, to.items.list).prefix { $0 === $1 }.count
        let old = from.items.list[same...], new = to.items.list[same...]
        let nowIds = Set(new.map { $0.id })
        let was = Set(old.map { $0.id })
        old.filter { !nowIds.contains($0.id) }.forEach { log.append(.erased($0.id)) }
        new.filter { !was.contains($0.id) }.forEach { log.append(.added($0)) }
        if let tf = tf, !tf.ids.isEmpty { log.append(.transformed(ids: tf.ids, map: tf.map)) }
        let textNow = Set(to.texts.list.map { $0.id })
        let textWas = PageModel.byId(from.texts.list) { $0.id }
        from.texts.list.filter { !textNow.contains($0.id) }.forEach { log.append(.textRemoved($0.id)) }
        to.texts.list.filter { PageModel.changedRef(textWas, $0, $0.id) }.forEach { log.append(.textSet($0)) }
        let tableNow = Set(to.tables.list.map { $0.id })
        let tableWas = PageModel.byId(from.tables.list) { $0.id }
        from.tables.list.filter { !tableNow.contains($0.id) }.forEach { log.append(.tableRemoved($0.id)) }
        to.tables.list.filter { PageModel.changedRef(tableWas, $0, $0.id) }.forEach { log.append(.tableSet($0)) }
        let shapeNow = Set(to.shapes.list.map { $0.id })
        let shapeWas = PageModel.byId(from.shapes.list) { $0.id }
        from.shapes.list.filter { !shapeNow.contains($0.id) }.forEach { log.append(.shapeRemoved($0.id)) }
        to.shapes.list.filter { PageModel.changedRef(shapeWas, $0, $0.id) }.forEach { log.append(.shapeSet($0)) }
        let connNow = Set(to.connectors.list.map { $0.id })
        let connWas = PageModel.byId(from.connectors.list) { $0.id }
        from.connectors.list.filter { !connNow.contains($0.id) }.forEach { log.append(.connectorRemoved($0.id)) }
        to.connectors.list.filter { PageModel.changedRef(connWas, $0, $0.id) }.forEach { log.append(.connectorSet($0)) }
        let fillNow = Set(to.fills.list.map { $0.id })
        let fillWas = PageModel.byId(from.fills.list) { $0.id }
        from.fills.list.filter { !fillNow.contains($0.id) }.forEach { log.append(.fillRemoved($0.id)) }
        to.fills.list.filter { PageModel.changedRef(fillWas, $0, $0.id) }.forEach { log.append(.fillSet($0)) }
        // A drawing undo never moves the page: it keeps the cell the page is in now (page moves have their own undo).
        var toPage = to.page
        toPage.col = from.page.col; toPage.row = from.page.row
        let picNow = Set(to.pictures.list.map { $0.id })
        let picWas = PageModel.byId(from.pictures.list) { $0.id }
        from.pictures.list.filter { !picNow.contains($0.id) }.forEach { log.append(.pictureRemoved($0.id)) }
        to.pictures.list.filter { PageModel.changedValue(picWas, $0, $0.id) }.forEach { log.append(.pictureSet($0)) }
        let chartNow = Set(to.charts.list.map { $0.id })
        let chartWas = PageModel.byId(from.charts.list) { $0.id }
        from.charts.list.filter { !chartNow.contains($0.id) }.forEach { log.append(.chartRemoved($0.id)) }
        to.charts.list.filter { PageModel.changedValue(chartWas, $0, $0.id) }.forEach { log.append(.chartSet($0)) }
        let highNow = Set(to.highlights.list.map { $0.id })
        let highWas = PageModel.byId(from.highlights.list) { $0.id }
        from.highlights.list.filter { !highNow.contains($0.id) }.forEach { log.append(.highlightRemoved($0.id)) }
        to.highlights.list.filter { PageModel.changedValue(highWas, $0, $0.id) }.forEach { log.append(.highlightSet($0)) }
        if toPage != from.page { log.append(.pageChanged(toPage)) }
        logLayers(from, to)
        itemsShelf = to.items
        textsShelf = to.texts
        tablesShelf = to.tables
        shapesShelf = to.shapes
        connectorsShelf = to.connectors
        fillsShelf = to.fills
        picturesShelf = to.pictures
        chartsShelf = to.charts
        highlightsShelf = to.highlights
        page = toPage
        orderShelf = to.order
        revision += 1
    }

    /// Writes [Ev.ZMoved] for every object whose place the format's plain rules would not give (see ink.proto).
    private func logLayers(_ from: Snap, _ to: Snap) {
        let same = zip(from.order.list, to.order.list).prefix { $0 == $1 }.count
        if same == to.order.list.count { return } // nothing moved: at most, the top ones went
        if same == from.order.list.count && same + 1 == to.order.list.count && to.items.list.last?.id == to.order.list[same] { return } // one stroke on top
        let have = Set(to.order.list)
        let was = Set(from.order.list)
        var plain = from.order.list.filter { have.contains($0) }
        to.items.list.filter { !was.contains($0.id) }.forEach { plain.append($0.id) }
        to.texts.list.filter { !was.contains($0.id) }.forEach { plain.append($0.id) }
        to.tables.list.filter { !was.contains($0.id) }.forEach { plain.insert($0.id, at: 0) }
        to.shapes.list.filter { !was.contains($0.id) }.forEach { plain.append($0.id) }
        to.connectors.list.filter { !was.contains($0.id) }.forEach { plain.append($0.id) }
        to.pictures.list.filter { !was.contains($0.id) }.forEach { plain.append($0.id) }
        to.charts.list.filter { !was.contains($0.id) }.forEach { plain.append($0.id) }
        to.fills.list.filter { !was.contains($0.id) }.forEach { plain.insert($0.id, at: 0) }
        let order = to.order.list
        if plain.count != order.count { return }
        for i in order.indices {
            if plain[i] == order[i] { continue }
            if let k = plain.firstIndex(of: order[i]) { plain.remove(at: k) }
            plain.insert(order[i], at: i)
            log.append(.zMoved(id: order[i], above: i == 0 ? nil : order[i - 1]))
        }
    }

    /// A new page: A4 portrait, lined, fixed.
    public static let A4_LINED: PageSet = {
        var p = PageSet()
        p.width = 21000; p.height = 29700; p.template = .lined
        return p
    }()

    static func newId() -> String {
        var g = SystemRandomNumberGenerator()
        return hexString((0..<16).map { _ in UInt8.random(in: 0...255, using: &g) })
    }
}
