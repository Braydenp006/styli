import XCTest

/// Runs the welcome tour the way a person does, on a fresh install, with real taps. Built only by the tours workflow
/// (.github/workflows/tours.yml), which adds this target to a copy of the project; never part of the app.
final class ToursUITests: XCTestCase {
    private let out = ProcessInfo.processInfo.environment["STYLI_SHOTS_DIR"] ?? "/tmp/styli-tours"
    private var app: XCUIApplication!

    override func setUp() {
        continueAfterFailure = false
        try? FileManager.default.createDirectory(atPath: out, withIntermediateDirectories: true)
    }

    /// Taps through quickly while the device's own map is still being read. On Dec 29 that map landed on top of the
    /// sample one, and the sample path was drawn on it: the app closed.
    func testFastTaps() {
        launch(["-styliSlowNexus", "YES"])
        makeNotes()
        XCTAssertTrue(app.staticTexts["The Nexus"].waitForExistence(timeout: 10))
        next(taps: 6)
        XCTAssertTrue(app.staticTexts["Paths"].waitForExistence(timeout: 10), "the fast taps did not reach the Paths step")
        sleep(5) // the slow read comes back about now
        alive("fast taps from the join step to Paths")
        shoot("fast-paths")
    }

    // MARK: Steps

    private func launch(_ args: [String]) {
        app = XCUIApplication()
        app.launchArguments = args
        app.launch()
    }

    /// The welcome, the first step's form filled in, and the Tabularium's points, to the tap that opens the Nexus.
    private func makeNotes() {
        let start = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Show me'")).firstMatch
        XCTAssertTrue(start.waitForExistence(timeout: 60), "the welcome did not come up")
        start.tap()
        let words = ["Name": "Lisbon", "What you know so far": "The trams are old", "What needs doing": "Book the train"]
        for (label, text) in words.sorted(by: { $0.key < $1.key }) {
            let f = field(label)
            XCTAssertTrue(f.waitForExistence(timeout: 10), "no field \(label)")
            f.tap(); f.typeText(text)
        }
        app.buttons["Make my notes"].tap()
        XCTAssertTrue(app.staticTexts["The Tabularium"].waitForExistence(timeout: 10))
        open("Nexus")
    }

    private func field(_ label: String) -> XCUIElement {
        app.descendants(matching: .any).matching(NSPredicate(format: "(elementType == 49 OR elementType == 52) AND (label == %@ OR placeholderValue == %@)", label, label)).firstMatch
    }

    /// Goes on to the point that asks for this section, and opens it as asked.
    private func open(_ section: String) {
        for _ in 0..<12 where nextButton.exists { nextButton.tap() }
        app.buttons[section].firstMatch.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
    }

    private var nextButton: XCUIElement { app.buttons["Next"].firstMatch }

    /// This many quick taps on Next, as one touch event: the test does not wait for the screen in between.
    private func next(taps: Int) {
        XCTAssertTrue(nextButton.waitForExistence(timeout: 10))
        nextButton.tap(withNumberOfTaps: taps, numberOfTouches: 1)
    }

    private func alive(_ what: String) {
        XCTAssertEqual(app.state, .runningForeground, "the app closed: \(what)")
    }

    private func shoot(_ name: String) {
        let shot = XCUIScreen.main.screenshot()
        try? shot.pngRepresentation.write(to: URL(fileURLWithPath: out).appendingPathComponent("\(name).png"))
    }
}
