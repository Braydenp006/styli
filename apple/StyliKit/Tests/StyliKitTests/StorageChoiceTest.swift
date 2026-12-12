import XCTest
@testable import StyliKit

final class StorageChoiceTest: XCTestCase {
    func testChoices() {
        for c in StorageChoice.allCases { XCTAssertEqual(c, storageChoiceOf(c.kinds)) }
        XCTAssertEqual(nil, storageChoiceOf(["pdf"]))
    }

    func testCacheLimit() {
        XCTAssertEqual("No limit", cacheLimitText(0))
        XCTAssertEqual("2 GB", cacheLimitText(2048))
        XCTAssertEqual("1.5 GB", cacheLimitText(1536))
        XCTAssertEqual(0, parseCacheGb(""))
        XCTAssertEqual(0, parseCacheGb("0"))
        XCTAssertEqual(2048, parseCacheGb("2"))
        XCTAssertEqual(1536, parseCacheGb("1.5"))
        XCTAssertEqual(3072, parseCacheGb(" 3 "))
        XCTAssertEqual(nil, parseCacheGb("-1"))
        XCTAssertEqual(nil, parseCacheGb("abc"))
    }

    func testSetupStorage() throws {
        let fresh = #"{"online_only":["markdown","ink","pdf"],"cache_limit_mb":0,"maid_off":true,"trash_retention_days":7,"history":null,"atrium_trash_retention_days":30,"atrium_history":{},"full_sync_pending":false}"#
        // What a newly paired device starts on: nothing to save.
        XCTAssertNil(try setupStorage(fresh, .default, 0))
        // Full sync ignores the room typed.
        let full = try XCTUnwrap(setupStorage(fresh, .full, 2048))
        let o = try XCTUnwrap(JSONSerialization.jsonObject(with: Data(full.utf8)) as? [String: Any])
        XCTAssertEqual([], o["online_only"] as? [String])
        XCTAssertEqual(0, o["cache_limit_mb"] as? Int)
        // Every other setting is kept: SetStorage replaces them all.
        XCTAssertEqual(true, o["maid_off"] as? Bool)
        XCTAssertEqual(7, o["trash_retention_days"] as? Int)
        XCTAssertTrue(o["history"] is NSNull)
        let text = try XCTUnwrap(setupStorage(fresh, .keepText, 1536))
        let t = try XCTUnwrap(JSONSerialization.jsonObject(with: Data(text.utf8)) as? [String: Any])
        XCTAssertEqual(["ink", "pdf"], t["online_only"] as? [String])
        XCTAssertEqual(1536, t["cache_limit_mb"] as? Int)
        XCTAssertThrowsError(try setupStorage("[]", .default, 0))
    }
}
