import XCTest
@testable import StyliKit

// A note's own cover: kept beside its pages, read back after a restart, taken off without being deleted, and the saved designs.
final class CoverTest: XCTestCase {
    private var dir: URL!
    private var now = 1_000
    private func vault() -> Vault { Vault(dir, clock: { self.now += 1; return self.now - 1 }) }
    override func setUp() { dir = makeTempDir("covers") }
    override func tearDown() { _ = dir.deleteRecursively() }

    private func drawn() -> PageModel {
        let it = CoverPage.blank()
        _ = it.add(.pen, 0xFF2F4FA8, 40, [Pt(100, 100, 0, 0.5), Pt(900, 700, 10, 0.5)])
        _ = it.addText(200, 200, 4000, 400, "Maths")
        return it
    }

    func testACoverIsThreeByFourPortraitAndRoundTrips() throws {
        let p = drawn()
        XCTAssertEqual([CoverPage.WIDTH, CoverPage.HEIGHT], [Int(p.page.width), Int(p.page.height)])
        let back = try CoverPage.decode(CoverPage.encode(p, InkLogWriter("a")))
        XCTAssertEqual(1, back.items.count); XCTAssertEqual("Maths", try back.texts.single.text)
    }

    func testACopyIsASeparatePage() {
        let p = drawn(); let c = CoverPage.copy(p)
        XCTAssertFalse(p === c); _ = c.add(.pen, BLACK, 40, [Pt(1, 1, 0, 0.5), Pt(5, 5, 5, 0.5)])
        XCTAssertEqual(1, p.items.count); XCTAssertEqual(2, c.items.count)
    }

    func testTheCoverSurvivesARestartAndComesBackWithThePages() throws {
        let v = vault(); let l = v.load(); let f = try l.newFile(l.root, "Week 1")
        XCTAssertTrue(v.save(l).isEmpty)
        try v.writeCover(f, drawn())
        XCTAssertTrue(f.disk!.child("cover.stylog").isFileOnDisk)
        let quick = try vault().load(pages: false).root.files.single
        XCTAssertNil(quick.cover) // pages are read in the background, the cover with them
        XCTAssertEqual("Maths", try vault().readPages(quick.disk!).cover!.texts.single.text)
        XCTAssertEqual("Maths", try vault().load().root.files.single.cover!.texts.single.text)
    }

    func testAnUnreadableCoverIsLeftAloneAndTheFirstPageShows() throws {
        let v = vault(); let l = v.load(); let f = try l.newFile(l.root, "Week 1"); _ = v.save(l)
        f.disk!.child("cover.stylog").writeBytes(Data([1, 2, 3]))
        XCTAssertNil(try vault().readPages(f.disk!).cover)
        XCTAssertEqual(3, f.disk!.child("cover.stylog").length)
    }

    func testTakingTheCoverOffKeepsTheFile() throws {
        let v = vault(); let l = v.load(); let f = try l.newFile(l.root, "Week 1"); _ = v.save(l)
        try v.writeCover(f, drawn()); try v.removeCover(f)
        XCTAssertNil(f.cover); XCTAssertFalse(f.disk!.child("cover.stylog").exists)
        XCTAssertTrue(f.disk!.child(".deleted").listNames()!.contains { $0.hasPrefix("cover-") })
    }

    func testSavedDesignsKeepTheirNamesAndOrderAndDeletedOnesGoAway() throws {
        let v = vault(); let shelf = CoverShelf()
        _ = shelf.add("Maths", drawn()); _ = shelf.add("", drawn()); _ = shelf.add("Art", CoverPage.blank())
        try v.saveCovers(shelf)
        let back = vault().loadCovers()
        XCTAssertEqual(["Maths", "Cover 2", "Art"], back.templates.map { $0.name })
        XCTAssertEqual("Maths", try back.templates[0].page.texts.single.text)
        back.remove(back.templates[1]); try vault().saveCovers(back)
        XCTAssertEqual(["Maths", "Art"], vault().loadCovers().templates.map { $0.name })
    }
}
