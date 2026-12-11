// Ported from BoardColorsTest.kt.

import XCTest
@testable import StyliKit

/// The board's wax tablet colours in StyliTheme.swift must match design/tokens.json, the single source for them.
/// The file is found from the package (two folders below the repository, as DepthTest finds it), or at $STYLI_TOKENS.
final class BoardColorsTest: XCTestCase {
    private func tokens() throws -> String {
        let pkg = URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
        let path = ProcessInfo.processInfo.environment["STYLI_TOKENS"] ?? pkg.appendingPathComponent("../../design/tokens.json").standardizedFileURL.path
        return try String(contentsOfFile: path, encoding: .utf8)
    }

    /// A token's colour for light or dark as ARGB; tokens.json writes #RRGGBB or #RRGGBBAA.
    private func argb(_ text: String, _ name: String, _ mode: String) throws -> UInt32 {
        let lines = text.split(whereSeparator: \.isNewline).filter { $0.contains("\"name\": \"\(name)\"") }
        XCTAssertEqual(1, lines.count, name)
        let m = try XCTUnwrap(String(lines[0]).firstMatch(of: try Regex("\"\(mode)\": \"#([0-9A-Fa-f]{6,8})\"")))
        let hex = String(m.output[1].substring!)
        let alpha = hex.count == 8 ? String(hex.dropFirst(6)) : "FF"
        return UInt32(alpha + hex.prefix(6), radix: 16)!
    }

    func testTheBoardColoursAreTheTokens() throws {
        let text = try tokens()
        for (mode, c) in [("light", StyLight), ("dark", StyDark)] {
            let pairs: [(String, UInt32)] = [
                ("board-wax", c.boardWax), ("board-frame", c.boardFrame), ("board-groove", c.boardGroove),
                ("board-groove-light", c.boardGrooveLight), ("board-link", c.boardLink),
            ]
            for (name, colour) in pairs { XCTAssertEqual(try argb(text, name, mode), colour, "\(name), \(mode)") }
        }
    }
}
