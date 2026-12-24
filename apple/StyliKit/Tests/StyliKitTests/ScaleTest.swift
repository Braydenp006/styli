import XCTest
@testable import StyliKit

/// Times the everyday work on a big made-up Tabularium: STYLI_SCALE=300 swift test -c release -Xswiftc -enable-testing
/// --filter ScaleTest (the number is how many handwritten notes; there is a typed one for each). It only prints; run it
/// before and after a change meant to make something faster.
final class ScaleTest: XCTestCase {
    private func took(_ name: String, _ times: Int = 1, _ f: () throws -> Void) rethrows {
        let start = DispatchTime.now().uptimeNanoseconds
        for _ in 0..<times { try f() }
        let ms = Double(DispatchTime.now().uptimeNanoseconds - start) / 1e6 / Double(times)
        print(name.padding(toLength: 44, withPad: " ", startingAt: 0) + String(format: "%10.3f ms", ms))
    }

    func testScale() throws {
        guard let n = ProcessInfo.processInfo.environment["STYLI_SCALE"].flatMap(Int.init) else { throw XCTSkip("set STYLI_SCALE to a number of notes") }
        let dir = makeTempDir("scale")
        defer { _ = dir.deleteRecursively() }
        var g = SystemRandomNumberGenerator()
        func stroke() -> [Pt] {
            var x = Float.random(in: 1000...19000, using: &g), y = Float.random(in: 1000...28000, using: &g)
            return (0..<40).map { i in x += Float.random(in: -10...30, using: &g); y += Float.random(in: -30...30, using: &g); return Pt(x, y, i * 8, 0.6) }
        }
        do {
            let v = Vault(dir), l = v.load()
            for i in 0..<n {
                let f = try l.folderAtPath("Area \(i % 12)")
                let page = try l.newFile(f, "Ink \(i)").notebook!.current
                for _ in 0..<150 { page.add(.pen, 0xFF000000, 40, stroke()) }
                f.disk!.child("Typed \(i).md").writeText("# Typed \(i)\n\nsome text")
            }
            XCTAssertTrue(v.save(l).isEmpty)
        }
        let v = Vault(dir)
        v.settleMs = -1
        var l: Library!
        took("open the folder") { l = v.load(pages: false) }
        let notes = l.root.allFiles().map { $0.1 }.filter { $0.hasPages }
        try took("read every note's pages") { for f in notes { v.attachPages(f, f.disk!, try v.readPages(f.disk!)) } }
        took("autosave, nothing changed", 20) { v.autosave(l, nil) }
        let open = notes[0]
        took("autosave, one more stroke", 20) { open.notebook!.current.add(.pen, 0xFF000000, 40, stroke()); v.autosave(l, open) }
        took("which note is next to read", 20) { _ = l.recent(Int.max) }
        took("look at the folder", 3) { _ = v.look() }
        let seen = v.look(); v.mark()
        took("follow the folder, nothing changed", 3) { _ = v.rescan(l, seen, nil) }
        took("search by name", 10) { _ = l.search("ink 7") }

        // One heavy page: 5,000 strokes, half of them erased since.
        let page = PageModel()
        for _ in 0..<5000 { page.add(.pen, 0xFF000000, 40, stroke()) }
        let w = InkLogWriter("scale")
        var log = w.header()
        took("write a heavy page's log") { log.append(w.encode(page.log)) }
        log.append(w.encode(page.items.prefix(2500).map { Ev.erased($0.id) }))
        try took("read a heavy page's log", 3) { XCTAssertEqual(try InkLogReader.read(log).page.items.count, 2500) }
        took("one eraser point that misses", 50) { page.erase(-5000, -5000, 100, partial: true) }
        var y: Float = 1000
        took("one eraser point on the ink", 50) { page.erase(9000, y, 200, partial: true); y += 100 }
        page.endErase()
        took("one more stroke", 20) { page.add(.pen, 0xFF000000, 40, stroke()) }
        took("undo and redo", 20) { page.undo(); page.redo() }
    }
}
