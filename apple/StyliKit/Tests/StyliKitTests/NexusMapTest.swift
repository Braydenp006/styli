import XCTest
@testable import StyliKit

final class NexusMapTest: XCTestCase {
    // Three sample notes in a row; 0 is linked to 1 (strong) and 2 (weak).
    private let m = NexusMap(
        ["a", "b", "c"], ["A", "B", "C"], [".", "Ideas", "Ideas"], [false, false, false],
        [-100.0, 0.0, 100.0], [0.0, 0.0, 50.0], [0, 0, -1],
        [0, 2], [1, 0], [0.9, 0.3], ["same idea", "loosely"],
        ["Sample topic"], [0.0]
    )

    func testRelatedNotesStrongestFirstFromEitherEnd() {
        XCTAssertTrue(m.near(0).elementsEqual([(1, "same idea"), (2, "loosely")], by: ==))
        XCTAssertTrue(m.near(2).elementsEqual([(0, "loosely")], by: ==))
    }

    func testFitCentresTheMapAndKeepsTheZoomInBounds() {
        let v = NexusMap.fit(m, 400.0, 300.0, 24.0)
        XCTAssertEqual(0.85 * min(352.0 / 200, 252.0 / 50), v.scale, accuracy: 1e-9)
        XCTAssertEqual(0.0, v.x, accuracy: 1e-9) // x runs -100..100: already centred
        XCTAssertEqual(-25 * v.scale, v.y, accuracy: 1e-9)
        XCTAssertEqual(6.0, NexusMap.fit(NexusMap(["a"], ["A"], ["."], [false], [0.0], [0.0], [-1],
            [], [], [], [], [], []), 4000.0, 3000.0, 24.0).scale, accuracy: 0.0)
    }

    func testAKeptMapSaysHowOldItIs() throws {
        let map = #"{"nodes":[{"id":"a","title":"A","folder":".","kind":"note","x":0,"y":0,"topic":-1}],"edges":[],"topics":[]"#
        XCTAssertNil(try NexusMap.parse(map + "}").savedLine) // a live map from the atrium
        let f = ISO8601DateFormatter()
        let threeHoursAgo = f.string(from: Date().addingTimeInterval(-3 * 3600 - 60))
        let kept = try NexusMap.parse(map + #","saved":""# + threeHoursAgo + #""}"#)
        XCTAssertEqual(threeHoursAgo, kept.saved)
        XCTAssertEqual("Saved map from 3 h ago. The atrium can't be reached. New links show once it's back, or get the on-device linking model in Settings, On-device AI.", kept.savedLine)
    }

    func testAMapWithNoLinksSaysHowToGetThem() throws {
        let node = #"{"id":"a","title":"A","folder":".","kind":"note","x":0,"y":0,"topic":-1}"#
        func plain(_ nodes: String) throws -> NexusMap { try NexusMap.parse(#"{"nodes":["# + nodes + #"],"edges":[],"topics":[],"here":true,"plain":true}"#) }
        XCTAssertEqual("These are your notes as they are. To link related ones, get the on-device linking model in Settings, On-device AI, or pair with an atrium.", try plain(node).savedLine)
        XCTAssertNil(try plain("").savedLine) // the empty page says it
    }

    func testAnEmptyMapWhileTheAtriumIsAwaySaysWhy() throws {
        let empty = #"{"nodes":[],"edges":[],"topics":[],"away":true"#
        let none = try NexusMap.parse(empty + "}")
        XCTAssertEqual(0, none.size)
        XCTAssertEqual("No map from the atrium yet. It can't be reached. Get the on-device linking model in Settings, On-device AI to link your notes here.", none.savedLine)
        let twoHoursAgo = ISO8601DateFormatter().string(from: Date().addingTimeInterval(-2 * 3600 - 60))
        let synced = try NexusMap.parse(empty + #","synced":""# + twoHoursAgo + #""}"#)
        XCTAssertEqual("Last synced with the atrium 2 h ago. The atrium can't be reached. Get the on-device linking model in Settings, On-device AI to link your notes here.", synced.savedLine)
    }

    func testReadinessStaysLoadingWhileCoreStarts() {
        // The core opens a moment after launch: until then the map's skeleton shows, not the linking prompt.
        XCTAssertEqual(.loading, NexusMap.readiness(hasCore: false, openError: nil, hasFolder: true, folderProblem: nil))
        XCTAssertEqual(.off("failed", offer: false), NexusMap.readiness(hasCore: false, openError: "failed", hasFolder: true, folderProblem: nil))
        XCTAssertEqual(.off("missing folder", offer: false), NexusMap.readiness(hasCore: false, openError: nil, hasFolder: false, folderProblem: "missing folder"))
        XCTAssertEqual(.fetch, NexusMap.readiness(hasCore: true, openError: nil, hasFolder: true, folderProblem: nil))
    }

    func testDotsGrowWithLinksUpToTwelve() {
        XCTAssertEqual(6, NexusMap.dot(0)); XCTAssertEqual(12, NexusMap.dot(12)); XCTAssertEqual(12, NexusMap.dot(40))
    }
}
