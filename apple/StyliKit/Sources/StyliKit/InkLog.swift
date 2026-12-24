import Foundation
import SwiftProtobuf

/// Kotlin's IllegalArgumentException and IOException where callers or tests catch them: Swift has no unchecked
/// exceptions, so the functions that Kotlin lets throw them are marked `throws` and throw these.
public enum ModelError: Error, Equatable {
    case illegalArgument(String)
    case io(String)
}

/// Where a picture's file sits, relative to the page's log (see [Vault]).
let PICTURES = "pictures/"

/// Kotlin's SHA_HEX regex, `[0-9a-f]{64}`, written out.
private func isShaHex<S: Collection>(_ s: S) -> Bool where S.Element == UInt8 {
    s.count == 64 && s.allSatisfy { (0x30...0x39).contains($0) || (0x61...0x66).contains($0) }
}

/// The name a picture's file has in the pictures folder: `<sha256>.<ext>`, as [InkCanvasView.insertPicture] makes it.
/// A log from another device could name anything (such as ../../Download/x.apk), so any other name is replaced by one
/// made from the picture's hash, which can only point inside the pictures folder.
func safePictureName(_ file: String, _ sha: String) -> String {
    let name = Array((file.hasPrefix(PICTURES) ? String(file.dropFirst(PICTURES.count)) : file).utf8)
    // Kotlin's PICTURE_NAME regex, `[0-9a-f]{64}\.[a-z0-9]{1,5}`, written out.
    let ext = name.dropFirst(65)
    if name.count >= 66 && name.count <= 70 && isShaHex(name.prefix(64)) && name[64] == 0x2E &&
        ext.allSatisfy({ (0x30...0x39).contains($0) || (0x61...0x7A).contains($0) }) { return String(decoding: name, as: UTF8.self) }
    return (isShaHex(Array(sha.utf8)) ? sha : String(repeating: "0", count: 64)) + ".img"
}

/// The format version this code writes and the newest it reads (see `proto/ink.proto`).
private let FORMAT_VERSION: UInt32 = 1

private func idBytes(_ id: String) -> Data {
    let hex = Array(id.utf8)
    precondition(hex.count % 2 == 0 && hex.allSatisfy { (0x30...0x39).contains($0) || (0x61...0x66).contains($0) }, "an ID must be hex (16 random bytes), not \"\(id)\"")
    func nibble(_ c: UInt8) -> UInt8 { c <= 0x39 ? c - 0x30 : c - 0x61 + 10 }
    return Data((0..<(hex.count / 2)).map { nibble(hex[$0 * 2]) << 4 | nibble(hex[$0 * 2 + 1]) })
}


/// The place of [v] among its enum's cases: Kotlin's `ordinal`.
private func ordinal<T: CaseIterable & Equatable>(_ v: T) -> Int { Array(T.allCases).firstIndex(of: v)! }

/// Kotlin's `entries.getOrElse(i) { fallback }`.
private func entry<T: CaseIterable>(_ i: Int, _ fallback: T) -> T {
    let all = Array(T.allCases)
    return i >= 0 && i < all.count ? all[i] : fallback
}

/// Kotlin reads a uint32 field as a signed Int; this does the same.
private func signed(_ v: UInt32) -> Int { Int(Int32(bitPattern: v)) }

/// Kotlin writes a signed Int into a uint32 field as its bits; this does the same.
private func bits(_ v: Int) -> UInt32 { UInt32(truncatingIfNeeded: v) }

/// Writes a page's events as the ink log: records, each a varint length then a Record message. [device] and a counter go on every event.
public final class InkLogWriter {
    private let device: String
    private var seq: Int
    private let clock: () -> Int

    public init(_ device: String, seq: Int = 0, clock: @escaping () -> Int = { Int(Date().timeIntervalSince1970 * 1000) }) {
        self.device = device; self.seq = seq; self.clock = clock
    }

    /// The next number this writer will use. Keep it with the device's files so numbers never repeat.
    public var nextSeq: Int { seq }

    /// The first record of a new log.
    public func header() -> Data {
        var h = Header()
        h.version = FORMAT_VERSION
        var r = Record()
        r.header = h
        return delimited(r)
    }

    /// [events], as records to append to a log.
    public func encode(_ events: [Ev]) -> Data {
        var out = Data()
        for e in events {
            var r = Record()
            r.event = event(e)
            out.append(delimited(r))
        }
        return out
    }

    private func delimited(_ r: Record) -> Data {
        // Serializing a message built here cannot fail (every string is valid UTF-8).
        let body: Data = try! r.serializedData()
        var out = Data()
        var n = UInt64(body.count)
        while n >= 0x80 { out.append(UInt8(n & 0x7F) | 0x80); n >>= 7 }
        out.append(UInt8(n))
        out.append(body)
        return out
    }

    private func event(_ e: Ev) -> Event {
        var b = Event()
        b.device = device
        b.seq = UInt64(bitPattern: Int64(seq)); seq += 1
        b.atMs = Int64(clock())
        switch e {
        case .added(let item): b.id = idBytes(item.id); b.strokeAdded = stroke(item)
        case .erased(let id): b.id = idBytes(id); b.strokeErased = StrokeErased()
        case .textSet(let box): b.id = idBytes(box.id); b.textBoxSet = text(box)
        case .textRemoved(let id): b.id = idBytes(id); b.textBoxRemoved = TextBoxRemoved()
        case .pageChanged(let page): b.pageSet = page
        case .zMoved(let id, let above):
            b.id = idBytes(id)
            var z = ZMoved()
            if let a = above { z.above = idBytes(a) }
            b.zMoved = z
        case .transformed(let ids, let map):
            var t = Transformed()
            t.ids = ids.map(idBytes)
            t.a = map.a; t.b = map.b; t.c = map.c; t.d = map.d; t.e = map.e; t.f = map.f
            b.transformed = t
        case .tableSet(let t): b.id = idBytes(t.id); b.tableSet = table(t)
        case .tableRemoved(let id): b.id = idBytes(id); b.tableRemoved = TableRemoved()
        case .shapeSet(let s): b.id = idBytes(s.id); b.shapeSet = shape(s)
        case .shapeRemoved(let id): b.id = idBytes(id); b.shapeRemoved = ShapeRemoved()
        case .connectorSet(let c): b.id = idBytes(c.id); b.connectorSet = connector(c)
        case .connectorRemoved(let id): b.id = idBytes(id); b.connectorRemoved = ConnectorRemoved()
        case .fillSet(let f): b.id = idBytes(f.id); b.fillSet = fill(f)
        case .fillRemoved(let id): b.id = idBytes(id); b.fillRemoved = FillRemoved()
        case .highlightSet(let h): b.id = idBytes(h.id); b.textHighlightSet = highlight(h)
        case .highlightRemoved(let id): b.id = idBytes(id); b.textHighlightRemoved = TextHighlightRemoved()
        case .pictureSet(let p): b.id = idBytes(p.id); b.imageSet = picture(p)
        case .pictureRemoved(let id): b.id = idBytes(id); b.imageRemoved = ImageRemoved()
        case .chartSet(let c): b.id = idBytes(c.id); b.chartSet = chart(c)
        case .chartRemoved(let id): b.id = idBytes(id); b.chartRemoved = ChartRemoved()
        }
        return b
    }

    private func stroke(_ item: Item) -> StrokeAdded {
        var b = StrokeAdded()
        b.tool = item.tool
        b.color = item.color
        b.width = bits(item.width)
        // Two samples that round to the same page unit at the same millisecond would be written as a repeated point, which the ink
        // library refuses to draw (it crashed a page on reload): keep the first only.
        var pts: [Pt] = []
        for p in item.pts {
            if let q = pts.last, p.x.roundToInt() == q.x.roundToInt() && p.y.roundToInt() == q.y.roundToInt() && p.t == q.t { continue }
            pts.append(p)
        }
        let xs = pts.map { $0.x.roundToInt() }; let ys = pts.map { $0.y.roundToInt() }
        b.x0 = Int32(xs[0]); b.y0 = Int32(ys[0])
        for i in 1..<max(1, xs.count) {
            // Kotlin's Int subtraction wraps; &- does the same.
            b.dx.append(Int32(xs[i]) &- Int32(xs[i - 1])); b.dy.append(Int32(ys[i]) &- Int32(ys[i - 1]))
            b.dt.append(UInt32(truncatingIfNeeded: Int32(truncatingIfNeeded: (pts[i].t - pts[i - 1].t).coerceAtLeast(0))))
        }
        b.pressure = Data(pts.map { UInt8(truncatingIfNeeded: ($0.p.coerceIn(0, 1) * 255).roundToInt()) })
        return b
    }

    private func table(_ t: Table) -> TableSet {
        var b = TableSet()
        b.x = Int32(t.x.roundToInt()); b.y = Int32(t.y.roundToInt())
        b.colWidths = t.colWidths.map { bits($0.roundToInt()) }; b.rowHeights = t.rowHeights.map { bits($0.roundToInt()) }
        b.lineWidth = bits(t.lineWidth.roundToInt()); b.color = t.color; b.fill = t.fill; b.cellFills = t.cellFills; b.cellText = t.cellText
        b.fontSize = bits(t.fontSize.roundToInt()); b.textColor = t.textColor; b.headerRow = t.headerRow; b.colAlign = t.colAlign.map(bits)
        return b
    }

    private func shape(_ s: Shape) -> ShapeSet {
        var b = ShapeSet()
        b.kind = PbShapeKind(rawValue: ordinal(s.kind))!
        b.x = Int32(s.x.roundToInt()); b.y = Int32(s.y.roundToInt()); b.width = bits(s.width.roundToInt()); b.height = bits(s.height.roundToInt())
        b.angle = Int32(deg100(s.angle)); b.color = s.color; b.lineWidth = bits(s.lineWidth.roundToInt())
        b.lineStyle = s.dashed ? .lineDashed : .lineSolid
        b.fill = s.fill; b.corner = bits(s.corner.roundToInt())
        b.vertices = s.vertices.flatMap { [bits(frac($0.0)), bits(frac($0.1))] }
        b.text = s.text; b.textColor = s.textColor; b.fontSize = bits(s.fontSize.roundToInt())
        return b
    }

    private func end(_ e: End) -> ConnectorEnd {
        var b = ConnectorEnd()
        if let s = e.shape { b.shape = idBytes(s) }
        b.anchor = bits(e.anchor); b.x = Int32(e.x.roundToInt()); b.y = Int32(e.y.roundToInt()); b.fx = bits(frac(e.fx)); b.fy = bits(frac(e.fy))
        return b
    }

    private func connector(_ c: Connector) -> ConnectorSet {
        var b = ConnectorSet()
        b.from = end(c.from); b.to = end(c.to)
        b.fromHead = PbArrowhead(rawValue: ordinal(c.fromHead))!; b.toHead = PbArrowhead(rawValue: ordinal(c.toHead))!
        b.color = c.color; b.lineWidth = bits(c.lineWidth.roundToInt())
        b.lineStyle = c.dashed ? .lineDashed : .lineSolid
        b.route = ConnectorRoute(rawValue: ordinal(c.route))!; b.bend = Int32(c.bend.roundToInt())
        b.via = c.via.flatMap { [Int32($0.0.roundToInt()), Int32($0.1.roundToInt())] }
        return b
    }

    private func highlight(_ h: TextHighlight) -> TextHighlightSet {
        var b = TextHighlightSet()
        b.color = h.color; b.text = h.text
        b.rects = h.rects.flatMap { [Int32($0.l.roundToInt()), Int32($0.t.roundToInt()), Int32($0.r.roundToInt()), Int32($0.b.roundToInt())] }
        return b
    }

    private func fill(_ f: Fill) -> FillSet {
        var b = FillSet()
        b.color = f.color
        b.rings = f.rings.map { ring in
            let xs = ring.map { Int32($0.0.roundToInt()) }; let ys = ring.map { Int32($0.1.roundToInt()) }
            var r = Ring()
            if !xs.isEmpty { r.x0 = xs[0]; r.y0 = ys[0] }
            if xs.count > 1 { for i in 1..<xs.count { r.dx.append(xs[i] &- xs[i - 1]); r.dy.append(ys[i] &- ys[i - 1]) } }
            return r
        }
        return b
    }

    private func picture(_ p: Picture) -> ImageSet {
        var b = ImageSet()
        b.x = Int32(p.x.roundToInt()); b.y = Int32(p.y.roundToInt()); b.width = bits(p.width.roundToInt()); b.height = bits(p.height.roundToInt())
        b.angle = Int32(deg100(p.angle))
        b.cropX = bits(frac(p.cropX)); b.cropY = bits(frac(p.cropY)); b.cropW = bits(frac(p.cropW)); b.cropH = bits(frac(p.cropH))
        b.file = PICTURES + p.file; b.sha256 = idBytes(p.sha); b.srcWidth = bits(p.srcWidth); b.srcHeight = bits(p.srcHeight)
        return b
    }

    private func series(_ s: ChartSeries) -> PbChartSeries {
        var b = PbChartSeries()
        b.name = s.name; b.color = s.color; b.values = s.values.map { Int64($0) }; b.missing = s.missing.sorted().map(bits)
        b.kind = PbChartKind(rawValue: ordinal(s.kind))!
        b.secondary = s.secondary; b.trendline = s.trendline
        b.xs = s.xs.map { Int64($0) }; b.sizes = s.sizes.map { Int64($0) }; b.errors = s.errors.map { Int64($0) }; b.expr = s.expr
        return b
    }

    private func chart(_ c: Chart) -> ChartSet {
        var b = ChartSet()
        b.kind = PbChartKind(rawValue: ordinal(c.kind))!
        b.x = Int32(c.x.roundToInt()); b.y = Int32(c.y.roundToInt()); b.width = bits(c.width.roundToInt()); b.height = bits(c.height.roundToInt())
        b.angle = Int32(deg100(c.angle)); b.title = c.title; b.categories = c.categories; b.series = c.series.map(series)
        b.xLabel = c.xLabel; b.yLabel = c.yLabel; b.hideLegend = c.hideLegend; b.hideGrid = c.hideGrid; b.stacked = c.stacked
        b.textColor = c.textColor; b.fontSize = bits(c.fontSize.roundToInt())
        if let s = c.source {
            b.sourceTable = idBytes(s.table); b.srcRow = bits(s.row); b.srcCol = bits(s.col); b.srcRows = bits(s.rows); b.srcCols = bits(s.cols)
            b.seriesInRows = s.seriesInRows
        }
        b.horizontal = c.horizontal; b.percent = c.percent; b.curve = ChartCurve(rawValue: ordinal(c.curve))!; b.hideMarkers = c.hideMarkers
        b.hole = bits(c.hole)
        b.filled = c.filled; b.threeD = c.threeD; b.totals = c.totals.sorted().map(bits); b.showValues = c.showValues
        b.gaugeMin = Int64(c.gaugeMin); b.gaugeMax = Int64(c.gaugeMax); b.pyramid = c.pyramid; b.dateAxis = c.dateAxis; b.groups = c.groups
        b.bins = bits(c.bins); b.binWidth = Int64(c.binWidth); b.hideOutliers = c.hideOutliers; b.showMean = c.showMean; b.marker = Int64(c.marker)
        b.heatLow = c.heatLow; b.heatHigh = c.heatHigh; b.xMin = Int64(c.xMin); b.xMax = Int64(c.xMax); b.yMin = Int64(c.yMin); b.yMax = Int64(c.yMax)
        b.legendPos = PbLegendPos(rawValue: ordinal(c.legendPos))!; b.map = c.map
        return b
    }

    private func deg100(_ radians: Float) -> Int { (Double(radians) * 18000.0 / Double.pi).roundToInt() }
    private func frac(_ f: Float) -> Int { (f * 10000).roundToInt().coerceAtLeast(0) }

    private func text(_ t: TextBox) -> TextBoxSet {
        var b = TextBoxSet()
        b.x = Int32(t.x.roundToInt()); b.y = Int32(t.y.roundToInt()); b.width = bits(t.width.roundToInt()); b.fontSize = bits(t.fontSize.roundToInt())
        b.text = t.text; b.color = t.color; b.highlight = t.highlight
        b.angle = Int32(deg100(t.angle)) // radians to 0.01 degrees
        return b
    }
}

/// Reads an ink log back into a page. A cut-off last record is ignored; a newer format version is refused.
public enum InkLogReader {
    /// What was read: the page, and the highest event number seen for [device] (so a writer carries on after it).
    public final class Result {
        public let page: PageModel
        public let lastSeq: [String: Int]
        public init(_ page: PageModel, _ lastSeq: [String: Int]) { self.page = page; self.lastSeq = lastSeq }
    }

    /// How much of the log [f] is whole records: less than its length if a crash cut the last one. It reads only the lengths.
    /// Kotlin takes a RandomAccessFile; a FileHandle is Swift's nearest.
    public static func wholeLength(_ f: FileHandle) throws -> Int {
        let size = Int(try f.seekToEnd()); var at = 0
        while at < size {
            try f.seek(toOffset: UInt64(at))
            let head = [UInt8](try f.read(upToCount: 5) ?? Data())
            var len: Int32 = 0; var n = 0; var ended = false
            while n < head.count && !ended { let b = Int32(head[n]); len = len | ((b & 0x7F) << (7 * Int32(n))); n += 1; ended = b & 0x80 == 0 }
            if (!ended && head.count == 5) || len < 0 { throw ModelError.io("a record in the log is damaged") }
            if !ended || at + n + Int(len) > size { break }
            at += n + Int(len)
        }
        if at == 0 { throw ModelError.io("the log has no header") } // not ours to cut down to nothing
        return at
    }

    public static func read(_ data: Data) throws -> Result {
        let bytes = [UInt8](data)
        var at = 0
        var page = PageModel.A4_LINED
        // Kotlin's LinkedHashMaps keep insertion order: each map here is a dictionary plus its keys in order.
        var items = OrderedMap<Item>(), texts = OrderedMap<TextBox>(), tables = OrderedMap<Table>(), shapes = OrderedMap<Shape>()
        var connectors = OrderedMap<Connector>(), fills = OrderedMap<Fill>(), pictures = OrderedMap<Picture>(), charts = OrderedMap<Chart>()
        var highlights = OrderedMap<TextHighlight>() // not layers: nothing to place
        var order: [String] = []
        // A new object takes its place by the format's plain rules: tables and fills at the bottom, everything else on top.
        // What was removed leaves [order] in one go, when something needs its place: one search a removal is slow on a page much erased.
        var gone = Set<String>()
        func sweep() { if !gone.isEmpty { order.removeAll { gone.contains($0) }; gone.removeAll() } }
        func place(_ id: String, _ known: Bool, _ bottom: Bool) {
            if known { return }
            if gone.contains(id) { sweep() }
            if bottom { order.insert(id, at: 0) } else { order.append(id) }
        }
        func dropOrder(_ id: String) { gone.insert(id) }
        var last: [String: Int] = [:]
        var first = true
        while true {
            // Read the length by hand: a record cut short by a crash must be dropped whole. The protobuf reader would
            // take the half that is there as a (wrong) shorter message, so check the bytes are all present first.
            var len: Int32 = 0; var shift: Int32 = 0; var pos = at
            while true {
                if pos >= bytes.count { break }
                let b = Int32(bytes[pos]); pos += 1
                len = len | ((b & 0x7F) << shift); shift += 7
                if b & 0x80 == 0 { shift = -1; break }
                if shift > 28 { break }
            }
            if shift != -1 || pos + Int(len) > bytes.count { break } // the length itself, or the record, is cut short (a crash while writing)
            // A length past Int's top bit makes Kotlin's copyOfRange throw IllegalArgumentException.
            if len < 0 { throw ModelError.illegalArgument("a record in the log is damaged") }
            let rec: Record
            do { rec = try Record(serializedBytes: Array(bytes[pos..<(pos + Int(len))])) } catch { throw ModelError.illegalArgument("a record in the log is damaged") }
            at = pos + Int(len)
            if first {
                first = false
                guard case .header(let h)? = rec.body else { throw ModelError.illegalArgument("not an ink log: it does not start with a header") }
                guard h.version <= FORMAT_VERSION else { throw ModelError.illegalArgument("this log is a newer format (\(h.version))") }
                continue
            }
            guard case .event(let e)? = rec.body else { continue }
            if !e.device.isEmpty { last[e.device] = max(last[e.device] ?? -1, Int(Int64(bitPattern: e.seq))) }
            let id = hexString(e.id)
            switch e.kind {
            case .strokeAdded(let s)?:
                var x = s.x0; var y = s.y0; var t = 0
                let pressure = [UInt8](s.pressure)
                func p(_ i: Int) -> Float { i < pressure.count ? Float(pressure[i]) / 255 : 1 }
                let dx = s.dx, dy = s.dy, dt = s.dt
                // Kotlin throws IndexOutOfBoundsException when dy is shorter than dx; Swift would stop the app, so this throws.
                guard dy.count >= dx.count else { throw ModelError.illegalArgument("a stroke has fewer dy than dx") }
                var pts: [Pt] = []
                pts.reserveCapacity(dx.count + 1)
                pts.append(Pt(Float(x), Float(y), 0, p(0)))
                for i in dx.indices {
                    x = x &+ dx[i]; y = y &+ dy[i]; if i < dt.count { t += signed(dt[i]) }
                    pts.append(Pt(Float(x), Float(y), t, p(i + 1)))
                }
                place(id, items[id] != nil, false)
                let tool: Tool
                if case .UNRECOGNIZED = s.tool { tool = .pen } else { tool = s.tool }
                items[id] = Item(id, tool, s.color, signed(s.width), pts)
            case .strokeErased?: items.remove(id); dropOrder(id)
            case .textBoxSet(let t)?:
                place(id, texts[id] != nil, false)
                texts[id] = TextBox(id, Float(t.x), Float(t.y), Float(signed(t.width)), Float(signed(t.fontSize)), t.text,
                                    color: t.color, highlight: t.highlight, angle: Float(Double(t.angle) * Double.pi / 18000.0))
            case .textBoxRemoved?: texts.remove(id); dropOrder(id)
            case .tableSet(let t)?: place(id, tables[id] != nil, true); tables[id] = table(id, t)
            case .tableRemoved?: tables.remove(id); dropOrder(id)
            case .shapeSet(let s)?: place(id, shapes[id] != nil, false); shapes[id] = shape(id, s)
            case .shapeRemoved?: shapes.remove(id); dropOrder(id)
            case .connectorSet(let c)?: place(id, connectors[id] != nil, false); connectors[id] = connector(id, c)
            case .connectorRemoved?: connectors.remove(id); dropOrder(id)
            case .fillSet(let f)?: place(id, fills[id] != nil, true); fills[id] = try fill(id, f)
            case .fillRemoved?: fills.remove(id); dropOrder(id)
            case .textHighlightSet(let h)?:
                let rects = stride(from: 0, to: h.rects.count, by: 4).filter { $0 + 4 <= h.rects.count }
                    .map { HRect(Float(h.rects[$0]), Float(h.rects[$0 + 1]), Float(h.rects[$0 + 2]), Float(h.rects[$0 + 3])) }
                highlights[id] = TextHighlight(id, h.color, rects, h.text)
            case .textHighlightRemoved?: highlights.remove(id)
            case .imageSet(let p)?: place(id, pictures[id] != nil, false); pictures[id] = picture(id, p)
            case .imageRemoved?: pictures.remove(id); dropOrder(id)
            case .chartSet(let c)?: place(id, charts[id] != nil, false); charts[id] = chart(id, c)
            case .chartRemoved?: charts.remove(id); dropOrder(id)
            case .pageSet(let p)?: page = p
            case .zMoved(let z)?:
                dropOrder(id); sweep()
                let above = z.above
                let to = above.isEmpty ? 0 : (order.firstIndex(of: hexString(above)) ?? -1) + 1
                order.insert(id, at: to)
            // A move or resize: whole text boxes, tables and the rest are written again with it, so only strokes change here.
            case .transformed(let m)?:
                let map = Affine(m.a, m.b, m.c, m.d, m.e, m.f)
                for target in m.ids { let k = hexString(target); if let it2 = items[k] { items[k] = Item(k, it2.tool, it2.color, it2.width, it2.pts.map(map.apply)) } }
            case nil: break // a kind this reader does not know is skipped, as the format says
            }
        }
        if first { throw ModelError.illegalArgument("not an ink log: it has no header") } // nothing at all, or only a damaged start
        sweep()
        let model = PageModel(page)
        model.load(page, items.values, texts.values, order, tables: tables.values, shapes: shapes.values, connectors: connectors.values,
                   fills: fills.values, pictures: pictures.values, charts: charts.values, highlights: highlights.values)
        return Result(model, last)
    }

    private static func angle(_ a: Int32) -> Float { Float(Double(a) * Double.pi / 18000.0) }
    private static func frac(_ v: UInt32) -> Float { Float(signed(v)) / 10000 }

    private static func table(_ id: String, _ t: TableSet) -> Table {
        Table(id, Float(t.x), Float(t.y), t.colWidths.map { Float(signed($0)) }, t.rowHeights.map { Float(signed($0)) }, Float(signed(t.lineWidth)),
              color: t.color, fill: t.fill, cellFills: t.cellFills, cellText: t.cellText, fontSize: Float(signed(t.fontSize)), textColor: t.textColor,
              headerRow: t.headerRow, colAlign: t.colAlign.map(signed))
    }

    private static func shape(_ id: String, _ s: ShapeSet) -> Shape {
        let v = s.vertices
        let verts: [(Float, Float)] = stride(from: 0, to: v.count, by: 2).filter { $0 + 2 <= v.count }.map { (frac(v[$0]), frac(v[$0 + 1])) }
        return Shape(id, entry(s.kind.rawValue, ShapeKind.rect), Float(s.x), Float(s.y), Float(signed(s.width)), Float(signed(s.height)), angle: angle(s.angle),
                     color: s.color, lineWidth: Float(signed(s.lineWidth)), dashed: s.lineStyle == .lineDashed, fill: s.fill, corner: Float(signed(s.corner)),
                     vertices: verts, text: s.text, textColor: s.textColor, fontSize: Float(signed(s.fontSize)))
    }

    private static func end(_ e: ConnectorEnd) -> End {
        End(e.shape.isEmpty ? nil : hexString(e.shape), signed(e.anchor), Float(e.x), Float(e.y), frac(e.fx), frac(e.fy))
    }

    private static func connector(_ id: String, _ c: ConnectorSet) -> Connector {
        let v = c.via
        return Connector(id, end(c.from), end(c.to), fromHead: entry(c.fromHead.rawValue, Arrowhead.none), toHead: entry(c.toHead.rawValue, Arrowhead.none),
                         color: c.color, lineWidth: Float(signed(c.lineWidth)), dashed: c.lineStyle == .lineDashed, route: entry(c.route.rawValue, Route.straight),
                         bend: Float(c.bend), via: stride(from: 0, to: v.count, by: 2).filter { $0 + 2 <= v.count }.map { (Float(v[$0]), Float(v[$0 + 1])) })
    }

    private static func fill(_ id: String, _ f: FillSet) throws -> Fill {
        Fill(id, f.color, try f.rings.map { r in
            var x = r.x0; var y = r.y0
            var out: [(Float, Float)] = [(Float(x), Float(y))]
            for i in 0..<r.dx.count {
                // Kotlin throws IndexOutOfBoundsException when dy is shorter than dx; Swift would stop the app, so this throws.
                guard i < r.dy.count else { throw ModelError.illegalArgument("a ring has fewer dy than dx") }
                x = x &+ r.dx[i]; y = y &+ r.dy[i]; out.append((Float(x), Float(y)))
            }
            return out
        })
    }

    private static func picture(_ id: String, _ p: ImageSet) -> Picture {
        Picture(id, Float(p.x), Float(p.y), Float(signed(p.width)), Float(signed(p.height)), safePictureName(p.file, hexString(p.sha256)), hexString(p.sha256), signed(p.srcWidth), signed(p.srcHeight),
                angle: angle(p.angle), cropX: frac(p.cropX), cropY: frac(p.cropY),
                cropW: p.cropW == 0 ? 1 : frac(p.cropW), cropH: p.cropH == 0 ? 1 : frac(p.cropH)) // a zero size means the whole file
    }

    private static func chart(_ id: String, _ c: ChartSet) -> Chart {
        Chart(
            id, entry(c.kind.rawValue, ChartKind.bar), Float(c.x), Float(c.y), Float(signed(c.width)), Float(signed(c.height)), title: c.title,
            categories: c.categories,
            series: c.series.map { s in
                ChartSeries(s.name, s.color, s.values.map { Int($0) }, missing: Set(s.missing.map(signed)), kind: entry(s.kind.rawValue, ChartKind.bar),
                            secondary: s.secondary, trendline: s.trendline, xs: s.xs.map { Int($0) }, sizes: s.sizes.map { Int($0) },
                            errors: s.errors.map { Int($0) }, expr: s.expr)
            },
            xLabel: c.xLabel, yLabel: c.yLabel, angle: angle(c.angle), hideLegend: c.hideLegend, hideGrid: c.hideGrid, stacked: c.stacked,
            textColor: c.textColor, fontSize: Float(signed(c.fontSize)),
            source: c.sourceTable.isEmpty ? nil : ChartSource(hexString(c.sourceTable), signed(c.srcRow), signed(c.srcCol), signed(c.srcRows), signed(c.srcCols), c.seriesInRows),
            horizontal: c.horizontal, percent: c.percent, curve: entry(c.curve.rawValue, Curve.straight), hideMarkers: c.hideMarkers, hole: signed(c.hole),
            filled: c.filled, threeD: c.threeD, totals: Set(c.totals.map(signed)), showValues: c.showValues,
            gaugeMin: Int(c.gaugeMin), gaugeMax: Int(c.gaugeMax), pyramid: c.pyramid, dateAxis: c.dateAxis, groups: c.groups, bins: signed(c.bins),
            binWidth: Int(c.binWidth), hideOutliers: c.hideOutliers, showMean: c.showMean, marker: Int(c.marker),
            heatLow: c.heatLow, heatHigh: c.heatHigh, xMin: Int(c.xMin), xMax: Int(c.xMax), yMin: Int(c.yMin), yMax: Int(c.yMax),
            legendPos: entry(c.legendPos.rawValue, LegendPos.bottom), map: c.map
        )
    }
}

/// A dictionary that remembers the order its keys were first put in, as Kotlin's LinkedHashMap does (a key put again keeps its place).
private struct OrderedMap<V> {
    private var map: [String: (at: Int, v: V)] = [:]
    private var next = 0

    subscript(key: String) -> V? {
        get { map[key]?.v }
        set {
            guard let v = newValue else { return remove(key) }
            map[key] = (map[key]?.at ?? next, v); next += 1
        }
    }

    mutating func remove(_ key: String) { map[key] = nil }

    var values: [V] { map.values.sorted { $0.at < $1.at }.map { $0.v } }
}
