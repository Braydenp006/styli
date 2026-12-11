import XCTest
@testable import StyliKit

// A PDF is an ink note with the PDF beside it: one page for each PDF page, each naming the page drawn behind its ink.
// (Drawing the PDF needs Android's renderer and is tried on the tablet; this is the model, the files and the saving.)
final class VaultPdfTest: XCTestCase {
    private var dir: URL!
    private var now = 1_000
    private func vault() -> Vault { Vault(dir, clock: { self.now += 1; return self.now - 1 }) }
    private let sizes = [(21000, 29700), (29700, 21000), (21590, 27940)] // portrait A4, landscape A4, letter
    private let pdfBytes = Data((0..<5000).map { UInt8(truncatingIfNeeded: $0 * 7) }) // not a real PDF: storing never reads it

    override func setUp() { dir = makeTempDir("pdf") }
    override func tearDown() { _ = dir.deleteRecursively() }

    private func pts() -> [Pt] { [Pt(5, 5, 0, 0.5), Pt(9, 9, 10, 0.5)] }
    private func sizesOf(_ pages: [PageModel]) -> [[Int]] { pages.map { [Int($0.page.width), Int($0.page.height)] } }

    /// Java's InputStream whose read() throws.
    private final class FailingStream: InputStream {
        init() { super.init(data: Data()) }
        override func open() {}
        override func close() {}
        override var streamStatus: Stream.Status { .open }
        override var hasBytesAvailable: Bool { true }
        override var streamError: Error? { ModelError.io("the card was pulled out") }
        override func read(_ buffer: UnsafeMutablePointer<UInt8>, maxLength len: Int) -> Int { -1 }
    }

    func testAPdfNoteHasOnePageForEachPdfPageInAColumnWithTheirOwnSizes() throws {
        let l = Library { self.now += 1; return self.now - 1 }
        let n = try l.newPdf(l.root, "Slides", sizes)
        XCTAssertEqual(FileKind.pdf, n.kind); XCTAssertTrue(n.hasPages)
        let pages = n.notebook!.pages
        XCTAssertEqual([1, 2, 3], pages.map { Int($0.page.pdfPage) })
        XCTAssertEqual(sizes.map { [$0.0, $0.1] }, sizesOf(pages))
        XCTAssertEqual([0, 1, 2], pages.map { Int($0.page.row) }); XCTAssertTrue(pages.allSatisfy { $0.page.col == 0 })
    }

    func testAPageAddedBesideAPdfPageIsBlank() throws {
        let l = Library { self.now += 1; return self.now - 1 }
        let nb = try l.newPdf(l.root, "Slides", sizes).notebook!
        let added = try nb.add(nb.pages.last!, .down)!
        XCTAssertEqual(0, added.page.pdfPage)
    }

    func testPointsBecomeHundredthsOfAMillimetre() {
        XCTAssertEqual(20990, PdfPages.unitsOf(595)) // A4 is 595.28 points wide, which a PDF reader reports as 595
        XCTAssertEqual(1, PdfPages.unitsOf(0))
        XCTAssertEqual(256, PdfPages.bucketFor(100)); XCTAssertEqual(1024, PdfPages.bucketFor(600)); XCTAssertEqual(2048, PdfPages.bucketFor(99999))
    }

    func testTheNoteTheFileAndTheInkSurviveSavingAndReloading() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFolder("Course")
        let n = try l.newPdf(f, "Lecture 1", sizes)
        try v.storePdf(n, InputStream(data: pdfBytes))
        _ = n.notebook!.pages[1].add(.pen, BLACK, 40, pts())
        XCTAssertTrue(v.save(l).isEmpty)
        XCTAssertEqual(pdfBytes, file(dir, "Course/Lecture 1.ink/source.pdf").bytes) // unchanged, byte for byte

        let v2 = vault(); let again = v2.load(pages: false)
        let back = try again.root.folders.single.files.single
        XCTAssertEqual(FileKind.pdf, back.kind); XCTAssertTrue(back.hasPages)
        XCTAssertEqual(file(dir, "Course/Lecture 1.ink/source.pdf"), back.pdfFile())
        v2.attachPages(back, back.disk!, try v2.readPages(back.disk!))
        let pages = back.notebook!.pages
        XCTAssertEqual([1, 2, 3], pages.map { Int($0.page.pdfPage) })
        XCTAssertEqual(sizes.map { [$0.0, $0.1] }, sizesOf(pages))
        XCTAssertEqual(1, pages[1].items.count)
        XCTAssertNil(v2.autosave(again, nil)) // loading is not a change to write
    }

    func testAnInkNoteStaysInk() throws {
        let v = vault(); let l = v.load()
        try l.newFile(l.root, "Plain"); XCTAssertTrue(v.save(l).isEmpty)
        let back = try vault().load(pages: false).root.files.single
        XCTAssertEqual(FileKind.ink, back.kind); XCTAssertFalse(back.pdfFile()!.exists)
    }

    func testACopyThatFailsLeavesNothingBehind() throws {
        let v = vault(); let l = v.load()
        let n = try l.newPdf(l.root, "Broken", sizes)
        let folder = n.disk!
        XCTAssertTrue(folder.isDir)
        XCTAssertThrowsError(try v.storePdf(n, FailingStream())) { XCTAssertTrue(isIo($0)) }
        XCTAssertFalse(file(folder, "source.pdf").exists); XCTAssertFalse(file(folder, ".source.pdf.tmp").exists)
        v.discardNew(l, n)
        XCTAssertTrue(l.root.files.isEmpty); XCTAssertFalse(folder.exists)
    }

    func testAPdfNoteGoesToTheTrashAndComesBackWithItsPdf() throws {
        let v = vault(); let l = v.load()
        let n = try l.newPdf(l.root, "Slides", sizes); try v.storePdf(n, InputStream(data: pdfBytes)); XCTAssertTrue(v.save(l).isEmpty)
        try l.delete(l.root, n)
        XCTAssertTrue(file(n.disk!, "source.pdf").exists) // in .trash, still whole
        try l.restore(try l.trash.single)
        XCTAssertEqual(pdfBytes, file(dir, "Slides.ink/source.pdf").bytes)
        XCTAssertEqual(FileKind.pdf, try vault().load(pages: false).root.files.single.kind)
    }
}
