import XCTest

/// Runs the welcome tour and the mini tours the way a person does, with real taps and a picture of each point. Built only by
/// the tours workflow (.github/workflows/tours.yml), which adds this target to a copy of the project and installs the app
/// afresh for each test; never part of the app.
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
        launch(["-styliSlowNexus", "30"])
        makeNotes()
        XCTAssertTrue(shows("The Nexus"))
        // One tap after another to the Paths step, which holds the tour until Audire is tapped: the slow read, begun at the
        // join step, comes back there, with the sample path on screen.
        let path = app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH 'A path is a route'")).firstMatch
        for _ in 0..<12 where !path.exists { advance(taps: 1) }
        XCTAssertTrue(found(path, "the Paths step"))
        sleep(32)
        alive("fast taps from the join step to Paths")
        shoot("fast-paths")
        // Back and forth, then on to the end, always several taps in one touch event: the test does not wait for the screen in
        // between. Those on a step already left do nothing.
        for _ in 0..<3 {
            own("Back").tap(withNumberOfTaps: 4, numberOfTouches: 1)
            alive("fast taps on Back")
            advance(taps: 5)
        }
        for _ in 0..<30 where !title("That's the whole of it").exists { advance(taps: 4) }
        XCTAssertTrue(shows("That's the whole of it"))
        app.buttons["Open Lisbon"].firstMatch.tap(withNumberOfTaps: 3, numberOfTouches: 1)
        sleep(1)
        alive("fast taps on the last button")
        shoot("fast-end")
    }

    /// The first start as it is for real: through to the closing list, the Markdown row's own tour, and a note made from it.
    func testWelcomeToMarkdown() {
        launch([])
        start()
        app.buttons["Look around with sample notes instead"].firstMatch.tap()
        var mesh = 0
        for _ in 0..<60 where !title("That's the whole of it").exists {
            if title("Keeping your devices in step").exists { sleep(5); mesh += 1; shoot("syncing-\(mesh)") }
            advance(taps: 1)
        }
        XCTAssertEqual(mesh, 4, "the syncing step has four points")
        XCTAssertTrue(shows("That's the whole of it"))
        shoot("closing-list")
        app.buttons["See the Markdown editor"].firstMatch.tap()
        walk("real-markdown", endWith: "New note")
        XCTAssertTrue(app.webViews.firstMatch.waitForExistence(timeout: 15), "New note did not open the editor")
        sleep(2)
        shoot("real-markdown-after")
    }

    /// Each mini tour from For developers, start to finish; each one ends back there.
    func testMiniTours() {
        launch(["-styli.tour.done", "YES", "-styliSection", "settings"])
        let rows = [("markdown", "See the Markdown editor"), ("ink", "See the ink editor"), ("folder", "Make your first folder"),
                    ("daily", "Open today's daily note"), ("import", "Import notes from another app"), ("record", "Record your first meeting"),
                    ("pair", "Link another device")]
        openDevelopers()
        for (id, row) in rows {
            let b = app.buttons[row].firstMatch
            for _ in 0..<5 where !b.isHittable { app.swipeUp() }
            if id == "markdown" { shoot("developers") }
            b.tap()
            walk("mini-\(id)", endWith: "Done")
            XCTAssertTrue(b.waitForExistence(timeout: 15), "\(row) did not end back at For developers")
            sleep(1)
        }
    }

    // MARK: Steps

    private func launch(_ args: [String]) {
        app = XCUIApplication()
        app.launchArguments = args
        app.launch()
    }

    private func title(_ t: String) -> XCUIElement { app.staticTexts[t].firstMatch }
    private func shows(_ t: String) -> Bool { found(title(t), t) }
    private var nextButton: XCUIElement { own("Next") }

    /// The button of that name that can be pressed: Settings has a Next of its own under the tour, off until it is filled in.
    private func own(_ label: String) -> XCUIElement {
        let all = app.buttons.matching(NSPredicate(format: "label == %@ AND enabled == true", label))
        return all.element(boundBy: max(all.count - 1, 0))
    }

    /// Waits for it; if it never comes, what is on screen instead goes in the log.
    private func found(_ e: XCUIElement, _ what: String) -> Bool {
        if e.waitForExistence(timeout: 15) { return true }
        shoot("missing")
        print("TOURS missing: \(what)\n\(app.state == .runningForeground ? app.debugDescription : "the app is not running")\nTOURS end")
        return false
    }

    private func start() {
        let b = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Show me'")).firstMatch
        XCTAssertTrue(b.waitForExistence(timeout: 90), "the welcome did not come up")
        sleep(1)
        shoot("welcome")
        // A simulator just started can lose the first touch: said in the log, so a button that really does nothing shows.
        for k in 1...4 where b.exists {
            print("TOURS tap \(k) on \(b.label), hittable \(b.isHittable)")
            if k < 3 { b.tap() } else { b.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).press(forDuration: 0.1) }
            if title("Start with something of yours").waitForExistence(timeout: 4) { break }
            shoot("after-tap-\(k)")
        }
        XCTAssertTrue(shows("Start with something of yours"))
    }

    /// The welcome, the first step's form filled in, and the Tabularium's points, to the tap that opens the Nexus.
    private func makeNotes() {
        start()
        for (example, text) in [("A course, a trip, a project", "Lisbon"), ("The trams are old and steep", "The trams are old"), ("One thing on each line", "Book the train")] {
            let field = app.descendants(matching: .any).matching(NSPredicate(format: "placeholderValue == %@", example)).firstMatch
            XCTAssertTrue(found(field, "the form's field for \(text)"))
            field.tap()
            app.typeText(text) // to the field with the keyboard: one with words in it has no example to find it by
        }
        app.buttons["Make my notes"].firstMatch.tap()
        XCTAssertTrue(shows("The Tabularium"))
        for _ in 0..<12 where !title("The Nexus").exists { advance(taps: 1) }
    }

    /// One step on: Next, or a tap on the section the point asks for.
    private func advance(taps: Int) {
        alive("on the way")
        if nextButton.exists { nextButton.tap(withNumberOfTaps: taps, numberOfTouches: 1); return }
        let asks = ["Nexus": "tap Nexus", "Audire": "tap Audire", "Trash": "Tap Trash", "Settings": "tap Settings"]
        for (section, words) in asks where app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", words)).firstMatch.exists {
            app.buttons[section].firstMatch.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
            sleep(1)
        }
    }

    /// A mini tour from its first point to its last, with Back once on the way.
    private func walk(_ name: String, endWith last: String) {
        XCTAssertTrue(nextButton.waitForExistence(timeout: 15), "\(name) did not start")
        for k in 1..<12 {
            sleep(2)
            alive(name)
            shoot("\(name)-\(k)")
            guard nextButton.exists else {
                let b = own(last)
                XCTAssertTrue(found(b, "\(last) at the end of \(name)"))
                b.tap()
                return
            }
            if k == 2 {
                press("Back", name)
                XCTAssertTrue(gone("Back"), "Back did nothing in \(name)") // the first point has none
                press("Next", name)
                sleep(1)
            }
            press("Next", name)
        }
        XCTFail("\(name) never ended")
    }

    private func gone(_ label: String) -> Bool {
        for _ in 0..<10 { if !own(label).exists { return true }; usleep(300_000) }
        shoot("missing")
        return false
    }

    private func press(_ label: String, _ tour: String) {
        let b = own(label)
        XCTAssertTrue(found(b, "\(label) in \(tour)"))
        b.tap()
    }

    private func openDevelopers() {
        let row = app.descendants(matching: .any).matching(NSPredicate(format: "label == 'For developers'")).firstMatch
        XCTAssertTrue(app.staticTexts["Settings"].firstMatch.waitForExistence(timeout: 90))
        for _ in 0..<8 where !(row.exists && row.isHittable) { app.swipeUp() }
        XCTAssertTrue(found(row, "For developers"))
        row.tap()
        XCTAssertTrue(found(app.staticTexts["Mini tours"].firstMatch, "the mini tours"))
    }

    private func alive(_ what: String) {
        XCTAssertEqual(app.state, .runningForeground, "the app closed: \(what)")
    }

    private func shoot(_ name: String) {
        try? XCUIScreen.main.screenshot().pngRepresentation.write(to: URL(fileURLWithPath: out).appendingPathComponent("\(name).png"))
    }
}
