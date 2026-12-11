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

// Reads the file the Go core wrote (proto/testdata/sample.stylog): same bytes, same meaning.
final class InkFormatTest: XCTestCase {
    /// Record.parseDelimitedFrom, over and over until the end: a varint length, then the message.
    private func records(_ data: Data) throws -> [Record] {
        let b = [UInt8](data)
        var out: [Record] = []
        var pos = 0
        while pos < b.count {
            var len = 0, shift = 0
            while true {
                let byte = b[pos]; pos += 1
                len |= Int(byte & 0x7F) << shift
                if byte & 0x80 == 0 { break }
                shift += 7
            }
            out.append(try Record(serializedBytes: Array(b[pos..<(pos + len)])))
            pos += len
        }
        return out
    }

    func testReadsTheGoSample() throws {
        let records = try records(try testdata("sample.stylog"))
        XCTAssertEqual(4, records.count)
        XCTAssertEqual(1, records[0].header.version)

        let page = records[1].event
        guard case .pageSet = page.kind else { return XCTFail("not a PageSet: \(String(describing: page.kind))") }
        XCTAssertEqual(21000, page.pageSet.width)

        let stroke = records[2].event.strokeAdded
        XCTAssertEqual(100, stroke.x0)
        XCTAssertEqual([5, -3], stroke.dx)
        XCTAssertEqual([10, 20, 30], [UInt8](stroke.pressure).map { Int(Int8(bitPattern: $0)) })
        XCTAssertEqual("tab", records[2].event.device)

        let erased = records[3].event
        guard case .strokeErased = erased.kind else { return XCTFail("not a StrokeErased: \(String(describing: erased.kind))") }
        XCTAssertEqual(records[2].event.id, erased.id)
        XCTAssertTrue(erased.seq == 3)
    }
}
