import XCTest
@testable import StyliKit

/// A path's ending and quizzes on the tablet; the same cases as the web's itinquiz tests.
final class ItinQuizTest: XCTestCase {
    private let entries = [
        SyncCore.PathEntry(title: "A", path: "a.md", id: "a", comment: "", state: "here"),
        SyncCore.PathEntry(title: "Typed by hand", path: "x.md", id: "", comment: "", state: "missing"),
        SyncCore.PathEntry(title: "B", path: "b.md", id: "b", comment: "", state: "not_here"),
        SyncCore.PathEntry(title: "C", path: "c.md", id: "c", comment: "", state: "trash"),
        SyncCore.PathEntry(title: "D", path: "d.md", id: "d", comment: "", state: "here"),
    ]

    /// assertEquals(notes to focus, ...): a Swift tuple is not Equatable.
    private func assertQuiz(_ notes: [String], _ focus: String, _ got: ([String], String), file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertEqual(notes, got.0, file: file, line: line)
        XCTAssertEqual(focus, got.1, file: file, line: line)
    }

    func testAQuizAtAStopIsOnThatStopAndTheOnesBeforeIt() {
        assertQuiz(["a"], "a", ItinQuiz.quizNotes(entries, 0))
        assertQuiz(["a", "b"], "b", ItinQuiz.quizNotes(entries, 2))
        assertQuiz(["a", "b", "d"], "d", ItinQuiz.quizNotes(entries, 4))
        assertQuiz(["a", "b"], "", ItinQuiz.quizNotes(entries, 3)) // a stop in the trash is no focus
        assertQuiz(["a", "b", "d"], "", ItinQuiz.quizNotes(entries, nil)) // the whole path
        XCTAssertEqual(["a", "b", "d"], ItinQuiz.endingNotes(entries))
        XCTAssertEqual(["A", "D"], ItinQuiz.skippedTitles(entries, ["d", "a"]))
    }

    func testAQuizDeepInALongPathKeepsTheNearestStops() {
        let long = (0..<80).map { SyncCore.PathEntry(title: "N\($0)", path: "n\($0).md", id: "n\($0)", comment: "", state: "here") }
        let (notes, focus) = ItinQuiz.quizNotes(long, 70)
        XCTAssertEqual(ItinQuiz.MAX_PATH_NOTES, notes.count)
        XCTAssertEqual("n70", notes.last)
        XCTAssertEqual("n70", focus)
    }

    func testTheCoresQuizIsReadAndBadQuestionsAreDropped() throws {
        let json = """
            {"questions":[
                {"question":"What rises?","choices":["Dough","Salt","Pan","Oven"],"answer":0,"why":"Yeast.","note":"a"},
                {"question":"No choices","choices":[],"answer":0},
                {"question":"Answer out of range","choices":["x","y"],"answer":5},
                {"question":"Second","choices":["p","q","r","s"],"answer":3}
            ],"skip":["c"]}
            """
        let (qs, skip) = try ItinQuiz.parse(json)
        XCTAssertEqual(2, qs.count)
        XCTAssertEqual(QuizQuestion("What rises?", ["Dough", "Salt", "Pan", "Oven"], 0, "Yeast.", "a"), qs[0])
        XCTAssertEqual("", qs[1].note)
        XCTAssertEqual(["c"], skip)
    }

    func testScoresAreKeptPerPathAndStopNewestPathsFirst() {
        var js: String? = nil
        XCTAssertNil(ItinScores.last(js, "p1", "a"))
        js = ItinScores.set(js, "p1", "a", 3, 5, 1000)
        js = ItinScores.set(js, "p1", ItinQuiz.END, 5, 5, 2000)
        js = ItinScores.set(js, "p2", "a", 1, 5, 3000)
        XCTAssertEqual(QuizScore(3, 5, 1000), ItinScores.last(js, "p1", "a"))
        XCTAssertEqual(QuizScore(5, 5, 2000), ItinScores.last(js, "p1", ItinQuiz.END))
        XCTAssertNil(ItinScores.last(js, "p2", ItinQuiz.END))
        XCTAssertEqual("Last quiz: 3 of 5", ItinQuiz.scoreText(QuizScore(3, 5, 0)))
        XCTAssertNil(ItinScores.last("{not json", "p1", "a"))
        for i in 0..<60 { js = ItinScores.set(js, "q\(i)", "a", 1, 5) }
        XCTAssertNil(ItinScores.last(js, "p1", "a")) // only the 50 most recent paths are kept
        XCTAssertTrue(ItinScores.last(js, "q59", "a") != nil)
    }
}
