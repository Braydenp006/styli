import XCTest
@testable import StyliKit

/// The shadows in Depth.swift must match design/tokens.json, the single source for them.
/// The file is found from the package (apple/StyliKit, two folders below the repository), or at $STYLI_TOKENS.
final class DepthTest: XCTestCase {
    private func tokens() throws -> String {
        let pkg = URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
        let path = ProcessInfo.processInfo.environment["STYLI_TOKENS"] ?? pkg.appendingPathComponent("../../design/tokens.json").standardizedFileURL.path
        return try String(contentsOfFile: path, encoding: .utf8)
    }

    /// A token's CSS shadow for light or dark, as written in tokens.json.
    private func css(_ text: String, _ name: String, _ mode: String) throws -> String {
        let lines = text.split(omittingEmptySubsequences: false) { $0 == "\n" || $0 == "\r\n" || $0 == "\r" }.map(String.init).filter { $0.contains("\"name\": \"\(name)\"") }
        XCTAssertEqual(1, lines.count)
        let m = try XCTUnwrap(lines[0].firstMatch(of: try Regex("\"\(mode)\": \"([^\"]+)\"")))
        return String(m.output[1].substring!)
    }

    /// CSS (0 dy blur #RRGGBBAA, ...) as Depth.swift writes it: layers, and an inset line kept apart.
    private func parse(_ cssValue: String) throws -> DepthSpec {
        var top: UInt32? = nil
        var layers: [ShadowLayer] = []
        for part in cssValue.components(separatedBy: ", ") {
            let m = try XCTUnwrap(part.firstMatch(of: try Regex("(inset )?0 (\\d+)px (\\d+)?p?x? ?#([0-9A-Fa-f]{8})")))
            let inset = m.output[1].substring.map(String.init) ?? ""
            let dy = String(m.output[2].substring!), blur = m.output[3].substring.map(String.init) ?? "", hex = String(m.output[4].substring!)
            let argb = UInt32(String(hex.dropFirst(6)) + String(hex.prefix(6)), radix: 16)!
            if !inset.isEmpty { top = argb } else { layers.append(ShadowLayer(Float(dy)!, Float(blur) ?? .nan, argb)) }
        }
        return DepthSpec(layers, top)
    }

    func testTheShadowsAreTheTokens() throws {
        let text = try tokens()
        for (depth, name) in [(Depth.raised, "shadow-raised"), (.card, "shadow-card"), (.focal, "shadow-focal")] {
            XCTAssertEqual(try parse(try css(text, name, "light")), StyDepth.spec(depth, dark: false), "\(name), light")
            XCTAssertEqual(try parse(try css(text, name, "dark")), StyDepth.spec(depth, dark: true), "\(name), dark")
        }
    }

    func testACssBlurBecomesTheSameGaussianOnAndroid() {
        // CSS: sigma = blur / 2. Skia: sigma = 0.57735 r + 0.5. A blur of 8 is sigma 4, so r is about 6.06.
        XCTAssertEqual(6.06, StyDepth.blurRadius(8), accuracy: 0.01)
        XCTAssertEqual(0.1, StyDepth.blurRadius(0), accuracy: 0) // never zero, which Android refuses
    }
}
