import XCTest
@testable import StyliKit

/// A file under proto/testdata: found by walking up from this source file (as in the repository), or else in the
/// folder the environment variable STYLI_TESTDATA names. Kotlin reads them as test resources.
fileprivate func testdata(_ name: String) throws -> Data {
    var dir = URL(fileURLWithPath: #filePath).deletingLastPathComponent()
    while dir.path != "/" && !dir.path.isEmpty {
        let f = dir.appendingPathComponent("proto/testdata").appendingPathComponent(name)
        if FileManager.default.fileExists(atPath: f.path) { return try Data(contentsOf: f) }
        dir = dir.deletingLastPathComponent()
    }
    if let env = ProcessInfo.processInfo.environment["STYLI_TESTDATA"] {
        return try Data(contentsOf: URL(fileURLWithPath: env).appendingPathComponent(name))
    }
    throw ModelError.io("no proto/testdata/\(name); set STYLI_TESTDATA")
}

// Writes a page's log with InkLogWriter and reads it back with InkLogReader: the page must come back the same.
final class InkLogTest: XCTestCase {
    private func pts(_ xy: Int...) -> [Pt] {
        stride(from: 0, to: xy.count, by: 2).enumerated().map { (i, k) in
            Pt(Float(xy[k]), Float(xy[k + 1]), i * 10, 0.5 + Float(i) * 0.1)
        }
    }

    private func save(_ page: PageModel, _ device: String = "george") -> Data {
        let w = InkLogWriter(device, clock: { 1000 })
        return w.header() + w.encode(page.log)
    }

    private func isIllegalArgument(_ e: Error) -> Bool {
        if case ModelError.illegalArgument = e { return true }
        return false
    }

    private func xy(_ pts: [Pt]) -> [[Float]] { pts.map { [$0.x, $0.y] } }
    private func flat(_ l: [(Float, Float)]) -> [[Float]] { l.map { [$0.0, $0.1] } }

    private func assertSame(_ a: PageModel, _ b: PageModel, file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertEqual(a.page, b.page, file: file, line: line)
        XCTAssertEqual(a.order, b.order, file: file, line: line)
        XCTAssertEqual(a.items.map { $0.id }, b.items.map { $0.id }, file: file, line: line)
        for (x, y) in zip(a.items, b.items) {
            XCTAssertEqual(x.tool, y.tool, file: file, line: line); XCTAssertEqual(x.color, y.color, file: file, line: line); XCTAssertEqual(x.width, y.width, file: file, line: line)
            XCTAssertEqual(xy(x.pts), xy(y.pts), file: file, line: line)
            XCTAssertEqual(x.pts.map { $0.t }, y.pts.map { $0.t }, file: file, line: line)
            // pressure is stored in 256 steps
            for (p, q) in zip(x.pts, y.pts) { XCTAssertEqual(Double(p.p), Double(q.p), accuracy: 1.0 / 255, file: file, line: line) }
        }
        XCTAssertEqual(a.texts.count, b.texts.count, file: file, line: line)
        for (x, y) in zip(a.texts, b.texts) {
            XCTAssertEqual(x.id, y.id, file: file, line: line); XCTAssertEqual(x.text, y.text, file: file, line: line)
            XCTAssertEqual(x.x, y.x, file: file, line: line); XCTAssertEqual(x.y, y.y, file: file, line: line)
            XCTAssertEqual(x.width, y.width, file: file, line: line); XCTAssertEqual(x.fontSize, y.fontSize, file: file, line: line)
            XCTAssertEqual(x.color, y.color, file: file, line: line); XCTAssertEqual(x.highlight, y.highlight, file: file, line: line)
            XCTAssertEqual(Double(x.angle), Double(y.angle), accuracy: 0.0002, file: file, line: line) // stored in 0.01 degrees
        }
    }

    func testStrokesTextAndLayersComeBackTheSame() throws {
        let m = PageModel()
        let s1 = m.add(.pen, 0xFF112233, 40, pts(100, 200, 150, 260, 140, 300))
        let s2 = m.add(.highlighter, 0x99FFEB3B, 300, pts(10, 10, 5000, 12))
        let t = m.addText(300, 400, 5000, 1800, "héllo\nworld", color: 0xFF990000, highlight: 0x55FFFF00)
        m.setText(t.copy(x: 320, angle: 0.5))
        m.add(.dotted, 0xFF000000, 40, pts(0, 0, 10, 10))
        m.transform([s1.id], Affine(a: 2.0, d: 2.0, e: 10.0, f: -5.0))
        m.arrange([s1.id], .front)
        m.delete([s2.id])
        var p = m.page
        p.width = 29700; p.height = 21000
        m.setPage(p)
        let back = try InkLogReader.read(save(m)).page
        assertSame(m, back)
    }

    func testTwoSamplesThatRoundToTheSameUnitAtTheSameMillisecondAreSavedOnce() throws {
        // The ink library refuses a repeated point, and page 2 of a real note crashed on reload because the log held one.
        let m = PageModel()
        m.add(.pen, 0xFF000000, 40, [Pt(100, 200, 0, 1), Pt(150.2, 260.1, 10, 1), Pt(150.4, 259.8, 10, 1), Pt(200, 300, 10, 1), Pt(200, 300, 20, 1)])
        let items = try InkLogReader.read(save(m)).page.items
        XCTAssertEqual(1, items.count)
        let s = items[0]
        XCTAssertEqual([[100, 200], [150, 260], [200, 300], [200, 300]], xy(s.pts))
        XCTAssertEqual([0, 10, 10, 20], s.pts.map { $0.t }) // the same spot at a later time is a different point
    }

    func testAnUndoIsSavedAsOppositeEventsAndStillReadsRight() throws {
        let m = PageModel()
        m.add(.pen, 0xFF000000, 40, pts(1, 1, 2, 2))
        let b = m.add(.pen, 0xFF000000, 40, pts(5, 5, 6, 6))
        m.add(.pen, 0xFF000000, 40, pts(9, 9, 8, 8))
        m.delete([b.id]); m.undo() // the stroke comes back under its old ID, in its old place
        m.undo()
        m.redo()
        assertSame(m, try InkLogReader.read(save(m)).page)
    }

    func testACutOffLastRecordIsIgnored() throws {
        let m = PageModel()
        m.add(.pen, 0xFF000000, 40, pts(1, 1, 2, 2))
        let first = save(m)
        m.add(.pen, 0xFF000000, 40, pts(7, 7, 9, 9))
        let both = save(m)
        for cut in (first.count + 1)..<both.count {
            let got = try InkLogReader.read(both.prefix(cut)).page // every way a crash could stop the write
            XCTAssertEqual(1, got.items.count)
        }
        XCTAssertEqual(2, try InkLogReader.read(both).page.items.count)
    }

    func testTheLastNumberPerDeviceIsReported() throws {
        let m = PageModel()
        m.add(.pen, 0xFF000000, 40, pts(1, 1, 2, 2))
        m.add(.pen, 0xFF000000, 40, pts(3, 3, 4, 4))
        let w = InkLogWriter("george", seq: 5)
        let got = try InkLogReader.read(w.header() + w.encode(m.log))
        XCTAssertEqual(["george": 6], got.lastSeq)
        XCTAssertEqual(7, w.nextSeq)
    }

    func testANewerVersionIsRefusedAndAMissingHeaderToo() throws {
        var r = Record()
        var h = Header()
        h.version = 99
        r.header = h
        let body: Data = try r.serializedData()
        let newer = Data([UInt8(body.count)]) + body // writeDelimitedTo: a one-byte length here
        XCTAssertThrowsError(try InkLogReader.read(newer)) { XCTAssertTrue(self.isIllegalArgument($0)) }
        XCTAssertThrowsError(try InkLogReader.read(InkLogWriter("g").encode([]) + Data([2, 18, 0]))) { XCTAssertTrue(self.isIllegalArgument($0)) }
    }

    private func everyKind() -> PageModel {
        let m = PageModel()
        let t = m.addTable(100, 200, 6000, 3000, 3, 4)!
        m.setTable(t.withCellFill(0, 1, 0xFFFFCC00).copy(color: 0xFF112233, fill: 0x22000000, fontSize: 300, textColor: 0xFF333333, headerRow: true, colAlign: [0, 1, 2, 0])
            .withData([["Month", "Sales"], ["Jan", "12.5"]], true, [0, 2]))
        let sh = m.addShape { Shape($0, .polygon, 500, 600, 2000, 1000, angle: 0.5, color: 0xFF008800, lineWidth: 60, dashed: true, fill: 0x3300FF00, corner: 0,
            vertices: [(0.5, 0), (1, 1), (0, 1)], text: "Tri ✓", textColor: 0xFF010203, fontSize: 350) }
        let sh2 = m.addShape { Shape($0, .rect, 4000, 600, 1000, 1000, corner: 120) }
        m.addConnector { Connector($0, End(sh.id, End.SPOT, 10, 20, 0.25, 0.75), End(sh2.id, 2, 4000, 1100), fromHead: .open, toHead: .dot, color: 0xFF990000, lineWidth: 50, dashed: true, route: .elbow, bend: 77, via: [(2500, 100), (3000, 900)]) }
        m.addFill(0x80FF0000, [[(0, 0), (100, 0), (100, 100), (0, 100)], [(25, 25), (75, 25), (50, 75)]])
        m.addPicture { Picture($0, 100, 100, 800, 600, String(repeating: "ab", count: 32) + ".jpg", String(repeating: "ab", count: 32), 1600, 1200, angle: 0.25, cropX: 0.1, cropY: 0.2, cropW: 0.5, cropH: 0.6) }
        let series = [
            ChartSeries("A", 0xFF112233, [1000, -2500, 3000], missing: [1], kind: .line, secondary: true, trendline: true, xs: [1, 2, 3], sizes: [5, 6, 7], errors: [100, 0, 0], expr: "sin(x)"),
            ChartSeries("B", 0xFF445566, [4, 5, 6]),
        ]
        m.addChart { Chart($0, .combo, 1000, 2000, 6000, 4000, title: "Sales", categories: ["Jan", "Feb", "Mar"], series: series, xLabel: "x", yLabel: "y", angle: 0.25,
            hideLegend: true, hideGrid: true, stacked: true, textColor: 0xFF0000FF, fontSize: 300, source: ChartSource(t.id, 1, 2, 3, 4, true), horizontal: true, percent: true,
            curve: .smooth, hideMarkers: true, hole: 40, filled: true, threeD: true, totals: [1, 2], showValues: true, gaugeMin: -5000, gaugeMax: 9000, pyramid: true, dateAxis: true,
            groups: ["g1", "g2", "g1"], bins: 7, binWidth: 2500, hideOutliers: true, showMean: true, marker: 8000,
            heatLow: 0xFF111111, heatHigh: 0xFF222222, xMin: -10000, xMax: 10000, yMin: -1, yMax: 1, legendPos: .right, map: "canada") }
        return m
    }

    func testEveryKindOfObjectComesBackTheSame() throws {
        let m = everyKind()
        let back = try InkLogReader.read(save(m)).page
        XCTAssertEqual(m.order, back.order)
        XCTAssertEqual(1, m.tables.count); XCTAssertEqual(1, back.tables.count)
        let (a, b) = (m.tables[0], back.tables[0])
        XCTAssertEqual(a.id, b.id); XCTAssertEqual(a.x, b.x); XCTAssertEqual(a.y, b.y); XCTAssertEqual(a.colWidths, b.colWidths)
        XCTAssertEqual(a.rowHeights, b.rowHeights); XCTAssertEqual(a.lineWidth, b.lineWidth); XCTAssertEqual(a.color, b.color)
        XCTAssertEqual(a.fill, b.fill); XCTAssertEqual(a.cellFills, b.cellFills); XCTAssertEqual(a.cellText, b.cellText)
        XCTAssertEqual(a.fontSize, b.fontSize); XCTAssertEqual(a.textColor, b.textColor); XCTAssertEqual(a.headerRow, b.headerRow)
        XCTAssertEqual(a.colAlign, b.colAlign)
        for (x, y) in zip(m.shapes, back.shapes) {
            XCTAssertEqual(x.id, y.id); XCTAssertEqual(x.kind, y.kind); XCTAssertEqual(x.x, y.x); XCTAssertEqual(x.y, y.y)
            XCTAssertEqual(x.width, y.width); XCTAssertEqual(x.height, y.height); XCTAssertEqual(x.color, y.color)
            XCTAssertEqual(x.lineWidth, y.lineWidth); XCTAssertEqual(x.dashed, y.dashed); XCTAssertEqual(x.fill, y.fill)
            XCTAssertEqual(x.corner, y.corner); XCTAssertEqual(flat(x.vertices), flat(y.vertices)); XCTAssertEqual(x.text, y.text)
            XCTAssertEqual(x.textColor, y.textColor); XCTAssertEqual(x.fontSize, y.fontSize)
            XCTAssertEqual(Double(x.angle), Double(y.angle), accuracy: 0.0002)
        }
        XCTAssertEqual(2, back.shapes.count)
        XCTAssertEqual(1, m.connectors.count); XCTAssertEqual(1, back.connectors.count)
        let (c, d) = (m.connectors[0], back.connectors[0])
        XCTAssertEqual(c.id, d.id); XCTAssertEqual(c.fromHead, d.fromHead); XCTAssertEqual(c.toHead, d.toHead); XCTAssertEqual(c.color, d.color)
        XCTAssertEqual(c.lineWidth, d.lineWidth); XCTAssertEqual(c.dashed, d.dashed); XCTAssertEqual(c.route, d.route); XCTAssertEqual(c.bend, d.bend)
        XCTAssertEqual(flat(c.via), flat(d.via))
        for (e, f) in [(c.from, d.from), (c.to, d.to)] {
            XCTAssertEqual(e.shape, f.shape); XCTAssertEqual(e.anchor, f.anchor); XCTAssertEqual(e.x, f.x); XCTAssertEqual(e.y, f.y)
            XCTAssertEqual(e.fx, f.fx); XCTAssertEqual(e.fy, f.fy)
        }
        XCTAssertEqual(1, back.fills.count)
        XCTAssertEqual(m.fills[0].rings.map(flat), back.fills[0].rings.map(flat)); XCTAssertEqual(m.fills[0].color, back.fills[0].color)
        XCTAssertEqual(1, back.pictures.count)
        let (p, q) = (m.pictures[0], back.pictures[0])
        XCTAssertEqual(p.copy(angle: 0), q.copy(angle: 0)); XCTAssertEqual(Double(p.angle), Double(q.angle), accuracy: 0.0002)
        XCTAssertEqual(1, back.charts.count)
        var g = m.charts[0], h = back.charts[0]
        XCTAssertEqual(Double(g.angle), Double(h.angle), accuracy: 0.0002)
        g.angle = 0; h.angle = 0
        XCTAssertEqual(g, h)
    }

    func testRemovalsAndNewLayersReplayRight() throws {
        let m = everyKind()
        m.delete([m.shapes[0].id, m.charts[0].id]) // a shape, and a chart that follows a table
        m.arrange([m.tables[0].id], .front)
        m.undo(); m.undo()
        let back = try InkLogReader.read(save(m)).page
        XCTAssertEqual(m.order, back.order)
        // The order inside each list means nothing (the layers are `order`), and an undo may put a thing back elsewhere in its list.
        XCTAssertEqual(Set(m.shapes.map { $0.id }), Set(back.shapes.map { $0.id })); XCTAssertEqual(Set(m.charts.map { $0.id }), Set(back.charts.map { $0.id }))
        XCTAssertEqual(Set(m.tables.map { $0.id }), Set(back.tables.map { $0.id })); XCTAssertEqual(Set(m.fills.map { $0.id }), Set(back.fills.map { $0.id }))
        XCTAssertEqual(Set(m.connectors.map { $0.id }), Set(back.connectors.map { $0.id }))
    }

    func testAnEmptyOrCorruptLogIsAnErrorNotAnEmptyPage() {
        for bytes in [Data(), Data([1, 2, 3, 4])] {
            XCTAssertThrowsError(try InkLogReader.read(bytes)) { XCTAssertTrue(self.isIllegalArgument($0)) }
        }
    }

    func testReadsTheFileTheGoCoreWrote() throws {
        let bytes = try testdata("sample.stylog")
        let got = try InkLogReader.read(bytes)
        XCTAssertEqual(21000, got.page.page.width)
        XCTAssertTrue(got.page.items.isEmpty) // the sample draws a stroke then erases it
    }

    // A log with every kind of event, and what it shows as the Go core plays it back (core/internal/ink, TestSharedReplay).
    // The sync merge checks its result with that replay, so the app must read it the same way.
    func testPlaysALogBackAsTheGoCoreDoes() throws {
        let page = try InkLogReader.read(try testdata("replay.stylog")).page
        let shown = page.order.map { id -> String in
            if let it = page.itemOf(id) { return "\(id) \(Int(it.pts[0].x)) \(Int(it.pts[0].y))" }
            return id
        }
        let text = String(decoding: try testdata("replay.txt"), as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
        // Kotlin's lines() splits on \n, \r\n and \r.
        let lines = text.replacingOccurrences(of: "\r\n", with: "\n").replacingOccurrences(of: "\r", with: "\n").components(separatedBy: "\n")
        XCTAssertEqual(lines, shown + ["row \(page.page.row)"])
    }

    // Not from a Kotlin test: the audit fix's picture names, which Kotlin checks only through the round trip above.
    func testAPictureNameFromAnotherDeviceCanOnlyPointInsideThePicturesFolder() {
        let sha = String(repeating: "ab", count: 32)
        XCTAssertEqual(sha + ".jpg", safePictureName("pictures/" + sha + ".jpg", sha))
        XCTAssertEqual(sha + ".jpeg", safePictureName(sha + ".jpeg", sha))
        XCTAssertEqual(sha + ".img", safePictureName("../../Download/x.apk", sha))
        XCTAssertEqual(sha + ".img", safePictureName(sha + ".toolong", sha))
        XCTAssertEqual(sha + ".img", safePictureName(sha.uppercased() + ".jpg", sha))
        XCTAssertEqual(String(repeating: "0", count: 64) + ".img", safePictureName("x.jpg", "../x"))
    }
}

/// The page writes only what changed and the reader takes removed things out in one go, so any run of edits must still read back the same.
final class InkLogReplayTest: XCTestCase {
    func testAnyEditsReadBackAsThePageWas() throws {
        var seed = UInt64(7)
        func pick(_ n: Int) -> Int { seed = seed &* 6364136223846793005 &+ 1442695040888963407; return Int((seed >> 33) % UInt64(n)) }
        for _ in 0..<40 {
            let page = PageModel(), w = InkLogWriter("dev")
            var log = w.header()
            for _ in 0..<60 {
                let x = Float(pick(200) * 100), y = Float(pick(290) * 100)
                switch pick(12) {
                case 0...4: page.add(.pen, 0xFF000000, 40, [Pt(x, y, 0, 1), Pt(x + 300, y + 300, 8, 1)])
                case 5: page.addText(x, y, 3000, 400, "t")
                case 6: page.addTable(x, y, 4000, 4000, 2, 2)
                case 7: page.addShape { Shape($0, .rect, x, y, 900, 900) }
                case 8: page.erase(x, y, 1500, partial: pick(2) == 0); page.endErase()
                case 9: if !page.order.isEmpty { page.arrange([page.order[pick(page.order.count)]], [Arrange.front, .back, .forward, .backward][pick(4)]) }
                case 10: for _ in 0...pick(6) { page.undo() }
                default: for _ in 0...pick(6) { page.redo() }
                }
                if pick(4) == 0 { log.append(w.encode(page.log)); page.log.removeAll() }
            }
            log.append(w.encode(page.log))
            let back = try InkLogReader.read(log).page
            XCTAssertEqual(back.order, page.order)
            XCTAssertEqual(Set(back.items.map { $0.id }), Set(page.items.map { $0.id }))
            XCTAssertEqual(Set(back.order), Set(page.items.map { $0.id } + page.texts.map { $0.id } + page.tables.map { $0.id } + page.shapes.map { $0.id }))
        }
    }
}
