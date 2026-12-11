import XCTest
@testable import StyliKit

// The paper styles and sizes to choose from: every style has its own name, and every paper is found again from its size.
final class PaperTest: XCTestCase {
    private func set(_ w: Int, _ h: Int) -> PageSet { var p = PageSet(); p.width = UInt32(w); p.height = UInt32(h); return p }

    func testEveryStyleHasItsOwnNameAndNumber() {
        XCTAssertEqual(Paper.STYLES.count, Set(Paper.STYLES.map(Paper.label)).count)
        XCTAssertEqual(Paper.STYLES.count, Set(Paper.STYLES.map { $0.rawValue }).count)
        XCTAssertTrue(Paper.STYLES.contains(.lined) && Paper.STYLES.contains(.grid)) // what older notes use can still be chosen
    }

    func testTheNewNoteGridIsLooserThanTheOldOne() {
        XCTAssertEqual(500, Paper.step(.grid)); XCTAssertEqual(800, Paper.step(.lined)) // as they always were
        XCTAssertTrue(Paper.step(Paper.NEW_NOTE) > Paper.step(.grid))
    }

    func testEveryPaperIsFoundFromItsSizeInEitherOrientation() {
        for p in PageSizes.Paper.allCases { for land in [false, true] {
            let (w, h) = PageSizes.of(p, land)
            let s = set(w, h)
            XCTAssertEqual(p, PageSizes.paperOf(s)); XCTAssertEqual(land, PageSizes.isLandscape(s))
            XCTAssertEqual(p, PageSizes.paperOf(PageSizes.withPaper(s, p)))
        } }
        XCTAssertEqual(nil, PageSizes.paperOf(set(12345, 54321)))
    }

    func testAnotherPaperKeepsTheWayUp() {
        let land = set(29700, 21000)
        let it = PageSizes.withPaper(land, PageSizes.Paper.legal)
        XCTAssertEqual([35560, 21590], [Int(it.width), Int(it.height)])
    }

    func testAllPagesTakeTheNewLookButAPdfPageKeepsItsSize() {
        let a = PageModel(); let b = PageModel()
        var bp = b.page; bp.width = 10000; bp.height = 15000; bp.pdfPage = 2; bp.row = 1; _ = b.setPage(bp)
        let nb = Notebook(a); nb.adopt(b)
        for p in nb.pages {
            let keep: PageSet? = p.page.pdfPage > 0 ? p.page : nil
            var ps = set(14800, 21000); ps.template = .dots
            var bld = ps; bld.col = p.page.col; bld.row = p.page.row; bld.pdfPage = p.page.pdfPage
            if let keep { bld.width = keep.width; bld.height = keep.height }
            _ = p.setPage(bld)
        }
        XCTAssertEqual(14800, a.page.width); XCTAssertEqual(.dots, b.page.template)
        XCTAssertEqual(10000, b.page.width)
    }

    func testPaperColourDefaultsFollowTheThemeAndACustomOneWins() {
        XCTAssertEqual(0xFFFFFFFF, Paper.fill(0, false)); XCTAssertEqual(Paper.DARK_PAGE, Paper.fill(0, true))
        XCTAssertEqual(0xFFFFF3B0, Paper.fill(0xFFFFF3B0, true)) // a chosen colour is used in both themes
        XCTAssertTrue(Paper.isDark(Paper.DARK_PAGE)); XCTAssertTrue(!Paper.isDark(0xFFFFF3B0)); XCTAssertTrue(!Paper.isDark(0xFFFFFFFF))
        XCTAssertTrue(Paper.isDark(0xFF1B2A49)) // a dark blue page also turns black ink white
    }

    func testThePaperColourIsKeptInTheLog() throws {
        let p = CoverPage.blank()
        var ps = p.page; ps.color = 0xFF1B2A49; _ = p.setPage(ps)
        let back = try CoverPage.decode(CoverPage.encode(p, InkLogWriter("a")))
        XCTAssertEqual(0xFF1B2A49, back.page.color)
        XCTAssertEqual(0, try CoverPage.decode(CoverPage.encode(CoverPage.blank(), InkLogWriter("a"))).page.color) // older pages read as the default
    }
}
