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
}
