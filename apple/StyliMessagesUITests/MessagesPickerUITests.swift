import XCTest

/// Opens Styli's iMessage app inside the simulator's Messages, the way a person does, to see that it comes up (not the
/// blank sheet) and to photograph it for the App Store's iMessage screenshots. Built only by the iMessage pictures
/// workflow (.github/workflows/imessage.yml), which adds this target to a copy of the project; never part of the app.
final class MessagesPickerUITests: XCTestCase {
    private let out = ProcessInfo.processInfo.environment["STYLI_SHOTS_DIR"] ?? "/tmp/styli-imessage"

    override func setUp() {
        continueAfterFailure = true
        try? FileManager.default.createDirectory(atPath: out, withIntermediateDirectories: true)
    }

    func testStyliInMessages() throws {
        // The honey cards as they come up, for a look at them (not App Store pictures).
        for card in ["113", "1000", "crash", "review", "update"] {
            let app = XCUIApplication()
            app.launchArguments = ["-styliShots", "YES", "-styliCard", card]
            app.launch()
            sleep(5)
            shoot("card-\(card)")
            app.terminate()
        }
        // The folder tab shut and open, and the Nexus, on the sample notes, for a look at them.
        for (name, args) in [("tab-shut", [String]()), ("tab-open", ["-styliPanel", "YES"]), ("nexus", ["-styliSection", "nexus"])] {
            let app = XCUIApplication()
            app.launchArguments = ["-styliShots", "YES", "-styliSample", "YES"] + args
            app.launch()
            sleep(name == "nexus" ? 8 : 5)
            shoot(name)
            if name == "nexus" { // zoomed into a cluster: its name stays
                app.windows.firstMatch.pinch(withScale: 3.5, velocity: 3)
                sleep(3)
                shoot("nexus-zoomed")
            }
            app.terminate()
        }

        // The app writes a sample shelf into the app group, so the picker has notes to show.
        let styli = XCUIApplication()
        styli.launchArguments = ["-styliShots", "YES", "-styliMessagesSample", "YES"]
        styli.launch()
        sleep(6)
        styli.terminate()

        let sms = XCUIApplication(bundleIdentifier: "com.apple.MobileSMS")
        sms.launch()
        sleep(4)
        dismissSheets(sms)
        dump(sms, "1-messages")
        shoot("step-1-messages")

        // A conversation: the first one listed, or a new message to a made-up number.
        // The conversation in the pictures is with George (Brayden's ask): the simulator's sample conversation, its number
        // saved as a contact named George from the conversation's own details, as a person would.
        if !openFirstConversation(sms) { _ = newConversation(sms) }
        sleep(2)
        nameGeorge(sms)
        sleep(2)
        dump(sms, "2-conversation")
        shoot("step-2-conversation")

        // The apps: the plus beside the text field, then Styli, under More when it is not listed at once.
        XCTAssertTrue(tapFirst(sms, ["Apps", "plus", "Add", "More apps"], kinds: [.button]), "no apps button")
        sleep(2)
        dump(sms, "3-apps")
        shoot("step-3-apps")
        // The apps list: Styli is a row in it, often below the first screenful, so the list is scrolled until it shows.
        let styliRow = sms.cells.matching(NSPredicate(format: "identifier CONTAINS 'app.styli.ink.messages' OR label == 'Styli'")).firstMatch
        let anyRow = sms.cells.matching(NSPredicate(format: "identifier CONTAINS 'MSMessageExtensionBalloonPlugin'")).firstMatch
        var tries = 0
        while !(styliRow.exists && styliRow.isHittable) && tries < 8 {
            if anyRow.exists { anyRow.swipeUp() } else { sms.swipeUp() }
            sleep(1)
            tries += 1
        }
        dump(sms, "4-more")
        shoot("step-4-more")
        XCTAssertTrue(styliRow.exists, "Styli is not in the apps")
        if styliRow.exists { styliRow.tap() }
        sleep(6)
        dump(sms, "5-styli")
        shoot("imessage-compact")
        // The expanded sheet, the one the App Store shows.
        let grabber = sms.otherElements["Grabber"]
        if grabber.exists { grabber.swipeUp() } else { sms.swipeUp() }
        sleep(4)
        dump(sms, "6-expanded")
        shoot("imessage-expanded")
        XCTAssertTrue(sms.staticTexts["Folders"].exists || sms.textFields["Search notes and recordings"].exists
                      || sms.staticTexts["No notes yet"].exists, "the Styli picker did not come up")
    }

    // MARK: helpers

    private func dismissSheets(_ app: XCUIApplication) {
        for label in ["Continue", "Not Now", "OK", "Done", "Close", "Later"] {
            let b = app.buttons[label]
            if b.exists && b.isHittable { b.tap(); sleep(1) }
        }
    }

    private func openFirstConversation(_ app: XCUIApplication) -> Bool {
        let cell = app.cells.firstMatch
        guard cell.waitForExistence(timeout: 3), cell.isHittable else { return false }
        cell.tap()
        return true
    }

    private func newConversation(_ app: XCUIApplication) -> Bool {
        guard tapFirst(app, ["compose", "Compose", "New Message", "square.and.pencil"], kinds: [.button]) else { return false }
        sleep(2)
        let to = app.textFields.firstMatch
        guard to.waitForExistence(timeout: 3) else { return false }
        to.tap()
        to.typeText("George")
        sleep(2)
        // The contact's suggestion under the field, if the contacts list offers it; else the name as typed.
        let suggestion = app.cells.containing(NSPredicate(format: "label CONTAINS 'George'")).firstMatch
        if suggestion.waitForExistence(timeout: 3) { suggestion.tap() } else { to.typeText("\n") }
        sleep(1)
        return true
    }

    private enum Kind { case button, cell, staticText, image, any }

    private func tapFirst(_ app: XCUIApplication, _ labels: [String], kinds: [Kind]) -> Bool {
        for label in labels {
            for kind in kinds {
                let q: XCUIElementQuery
                switch kind {
                case .button: q = app.buttons
                case .cell: q = app.cells
                case .staticText: q = app.staticTexts
                case .image: q = app.images
                case .any: q = app.descendants(matching: .any)
                }
                let exact = q[label]
                if exact.exists && exact.isHittable { exact.tap(); return true }
                let like = q.matching(NSPredicate(format: "label CONTAINS[c] %@ OR identifier CONTAINS[c] %@", label, label)).firstMatch
                if like.exists && like.isHittable { like.tap(); return true }
            }
        }
        return false
    }

    private func dump(_ app: XCUIApplication, _ name: String) {
        print("STYLI-TREE-BEGIN \(name)")
        print(app.debugDescription)
        print("STYLI-TREE-END \(name)")
    }

    private func shoot(_ name: String) {
        let shot = XCUIScreen.main.screenshot()
        let a = XCTAttachment(screenshot: shot)
        a.name = name
        a.lifetime = .keepAlways
        add(a)
        try? shot.pngRepresentation.write(to: URL(fileURLWithPath: out).appendingPathComponent("\(name).png"))
    }

    /// From the open conversation: its title, then the details' Create New Contact, named George, Done, and back. Best effort:
    /// the pictures go on with the number if the screens differ (each step's screen is dumped to the log).
    private func nameGeorge(_ sms: XCUIApplication) {
        let title = sms.buttons["ConversationTitle"]
        guard title.waitForExistence(timeout: 3), title.label != "George" else { return }
        title.tap()
        sleep(2)
        dump(sms, "george-1-details")
        if !tapFirst(sms, ["Create New Contact", "Add to Contacts", "Add Contact", "New Contact"], kinds: [.button, .cell, .staticText]) {
            _ = tapFirst(sms, ["info", "Info", "Details"], kinds: [.button])
            sleep(2)
            dump(sms, "george-2-info")
            _ = tapFirst(sms, ["Create New Contact", "Add to Contacts", "Add Contact", "New Contact"], kinds: [.button, .cell, .staticText])
        }
        sleep(3)
        // The new contact form is drawn by Contacts' own view service, not by Messages: its fields are found there.
        let form = [sms, XCUIApplication(bundleIdentifier: "com.apple.ContactsUI.ContactViewViewService"),
                    XCUIApplication(bundleIdentifier: "com.apple.MobileAddressBook")].first { app in
            app.textFields.matching(NSPredicate(format: "identifier == 'First name' OR placeholderValue == 'First name'")).firstMatch.exists
        }
        if let form {
            let first = form.textFields.matching(NSPredicate(format: "identifier == 'First name' OR placeholderValue == 'First name'")).firstMatch
            first.tap(); first.typeText("George")
            if !tapFirst(form, ["Done"], kinds: [.button]) { _ = tapFirst(sms, ["Done"], kinds: [.button]) }
            sleep(2)
        } else {
            dump(XCUIApplication(bundleIdentifier: "com.apple.ContactsUI.ContactViewViewService"), "george-3-service")
            // The form's first field takes the keyboard when it opens: type into whatever has it.
            sms.typeText("George")
            sleep(1)
            if !tapFirst(sms, ["Done"], kinds: [.button]) { sms.typeText("\n") }
            sleep(2)
        }
        dump(sms, "george-4-after")
        // Back to the conversation.
        for _ in 0..<3 where !sms.textFields["messageBodyField"].exists {
            if sms.buttons["close"].exists { sms.buttons["close"].tap() }
            else if sms.buttons["Done"].exists { sms.buttons["Done"].tap() }
            else if sms.buttons["BackButton"].exists { sms.buttons["BackButton"].firstMatch.tap() }
            sleep(1)
        }
    }
}
