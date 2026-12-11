import XCTest
@testable import StyliKit
#if canImport(Glibc)
import Glibc
#elseif canImport(Darwin)
import Darwin
#endif

/// The system's zlib, opened at run time: Foundation on Linux has no Deflater/Inflater, and the package links no zlib.
private enum Zlib {
    typealias Compress2 = @convention(c) (UnsafeMutablePointer<UInt8>, UnsafeMutablePointer<UInt>, UnsafePointer<UInt8>, UInt, Int32) -> Int32
    typealias Uncompress = @convention(c) (UnsafeMutablePointer<UInt8>, UnsafeMutablePointer<UInt>, UnsafePointer<UInt8>, UInt) -> Int32
    static let lib: UnsafeMutableRawPointer? = dlopen("libz.so.1", RTLD_NOW) ?? dlopen("libz.dylib", RTLD_NOW)
    /// Deflater's default level, zlib-wrapped like DeflaterOutputStream(o, Deflater()).
    static func deflate(_ raw: Data) -> Data {
        let f = unsafeBitCast(dlsym(lib, "compress2"), to: Compress2.self)
        var out = [UInt8](repeating: 0, count: raw.count + raw.count / 100 + 64); var len = UInt(out.count)
        let src = [UInt8](raw)
        precondition(f(&out, &len, src, UInt(src.count), -1) == 0)
        return Data(out.prefix(Int(len)))
    }
    /// InflaterInputStream(...).readBytes()
    static func inflate(_ z: Data) -> Data {
        let f = unsafeBitCast(dlsym(lib, "uncompress"), to: Uncompress.self)
        var out = [UInt8](repeating: 0, count: 1 << 20); var len = UInt(out.count)
        let src = [UInt8](z)
        precondition(f(&out, &len, src, UInt(src.count)) == 0)
        return Data(out.prefix(Int(len)))
    }
}

/// Kotlin's Regex.find / findAll with the matched text, groups and the range's end.
private func matches(_ pattern: String, _ text: String) -> [(groups: [String], end: Int)] {
    let re = try! NSRegularExpression(pattern: pattern); let ns = text as NSString
    return re.matches(in: text, range: NSRange(location: 0, length: ns.length)).map { m in
        ((0..<m.numberOfRanges).map { ns.substring(with: m.range(at: $0)) }, m.range.location + m.range.length)
    }
}

// The export writes a PDF a page at a time. These check the file is well formed: the cross-reference table points at the
// objects, the pages come in order with their own sizes, and each picture inflates back to exactly the pixels given.
final class PdfWriterTest: XCTestCase {
    private func rgb(_ w: Int, _ h: Int, _ seed: Int) -> Data { Data((0..<(w * h * 3)).map { UInt8(truncatingIfNeeded: ($0 * 31 + seed) % 251) }) }
    private func flate(_ raw: Data) -> Data { Zlib.deflate(raw) }

    private func make(_ pages: (Int, Int, Data)...) throws -> Data {
        let out = OutputStream.toMemory(); out.open(); let w = try PdfWriter(out)
        for (i, (wp, hp, raw)) in pages.enumerated() { try w.addPage(wp, hp, 4 + i, 3, flate(raw)) }
        try w.finish(); return out.property(forKey: .dataWrittenToMemoryStreamKey) as! Data
    }
    /// String(pdf, Charsets.ISO_8859_1): one character per byte, so offsets in the text are offsets in the file.
    private func latin1(_ d: Data) -> String { String(d.map { Character(Unicode.Scalar($0)) }) }

    func testTheCrossReferenceTablePointsAtEveryObject() throws {
        let pdf = try make((595, 842, rgb(4, 3, 1)), (842, 595, rgb(5, 3, 2)), (612, 792, rgb(6, 3, 3)))
        let text = latin1(pdf); let u = Array(text.unicodeScalars)
        func sub(_ a: Int, _ b: Int) -> String { String(String.UnicodeScalarView(u[a..<b])) }
        XCTAssertTrue(text.hasPrefix("%PDF-1.4")); XCTAssertTrue(text.trimmingCharacters(in: .whitespacesAndNewlines).hasSuffix("%%EOF"))
        let start = Int(matches("startxref\n(\\d+)\n", text)[0].groups[1])!
        XCTAssertEqual("xref", sub(start, start + 4))
        let lines = sub(start, u.count).components(separatedBy: "\n")
        let count = Int(lines[1].hasPrefix("0 ") ? String(lines[1].dropFirst(2)) : lines[1])!
        XCTAssertEqual(3 + 3 * 3, count)
        for id in 1..<count {
            let off = Int(lines[2 + id].prefix(10))!
            XCTAssertTrue(sub(off, u.count).hasPrefix("\(id) 0 obj\n"), "object \(id)")
        }
    }

    func testPagesComeInOrderWithTheirOwnSizes() throws {
        let text = latin1(try make((595, 842, rgb(4, 3, 1)), (842, 595, rgb(5, 3, 2))))
        XCTAssertEqual(["595 842", "842 595"], matches("/MediaBox \\[0 0 (\\d+ \\d+)\\]", text).map { $0.groups[1] })
        XCTAssertTrue(text.contains("/Count 2 /Kids [3 0 R 6 0 R]"))
        XCTAssertTrue(text.contains("/Root 1 0 R"))
    }

    func testEachPictureInflatesBackToTheExactPixels() throws {
        let a = rgb(4, 3, 1); let b = rgb(5, 3, 2)
        let pdf = try make((100, 100, a), (100, 100, b))
        let text = latin1(pdf)
        // the image streams are the ones whose dictionary says /FlateDecode
        let images = matches("/Filter /FlateDecode /Length (\\d+) >>\nstream\n", text)
        XCTAssertEqual(2, images.count)
        let bytes = [UInt8](pdf)
        let raws = images.map { m -> Data in
            let from = m.end; let len = Int(m.groups[1])!
            return Zlib.inflate(Data(bytes[from..<(from + len)]))
        }
        XCTAssertEqual(a, raws[0]); XCTAssertEqual(b, raws[1])
    }

    func testAPdfWithNoPagesIsRefused() throws {
        let out = OutputStream.toMemory(); out.open()
        XCTAssertThrowsError(try PdfWriter(out).finish()) { e in
            guard case ModelError.illegalArgument = e else { return XCTFail("\(e)") } // IllegalArgumentException
        }
    }
}

final class PdfExportTest: XCTestCase {
    private let sizes = [(21000, 29700), (29700, 21000), (21590, 27940)]

    func testPointsAreSeventyTwoToTheInch() {
        XCTAssertEqual(595, PdfExport.points(21000)); XCTAssertEqual(842, PdfExport.points(29700)); XCTAssertEqual(612, PdfExport.points(21590)); XCTAssertEqual(1, PdfExport.points(0))
    }

    func testPagesKeepTheirOwnSizeAndOrientationInReadingOrder() throws {
        let l = Library { 1 }; let n = try l.newPdf(l.root, "Mixed", sizes)
        let nb = n.notebook!
        let blank = nb.insertAfter(nb.pages[0])! // a blank page between the first and second
        let order = PdfExport.order(nb)
        XCTAssertEqual([1, 0, 2, 3], order.map { Int($0.page.pdfPage) })
        XCTAssertEqual([[595, 842], [595, 842], [842, 595], [612, 792]], order.map { let s = PdfExport.sizeOf($0, 10, 10); return [s.0, s.1] })
        XCTAssertTrue(order[1] === blank)
    }

    func testACanvasTakesTheShapeOfItsPicture() {
        let nb = Notebook(PageModel(NewFileLook(infinite: true).pageSet()))
        let a = PdfExport.sizeOf(nb.pages[0], 1000, 1000), b = PdfExport.sizeOf(nb.pages[0], 2000, 1000)
        XCTAssertEqual([595, 595], [a.0, a.1]); XCTAssertEqual([595, 297], [b.0, b.1])
    }
}
