import XCTest
@testable import StyliKit

// "Import notes": the core writes the notebooks (its own tests cover the reading); here, what the person reads afterwards,
// and that a notebook the core wrote into Imported shows in the library once the disk is looked at.
// testBringInCopiesEachFileAndCollectsTheAnswers is Swift only: it checks NoteImport.bringIn, the port of importNotes's logic.
final class NoteImportTest: XCTestCase {
    private var dir: URL!

    override func setUp() { dir = makeTempDir("import") }
    override func tearDown() { try? FileManager.default.removeItem(at: dir) }

    func testTheSummarySaysWhatCameInAndWhatWasLeftOut() {
        XCTAssertEqual("Brought in \"Lecture 3\" to Imported.", NoteImport.summary(["Lecture 3"], [], []))
        XCTAssertEqual(
            "Brought in 2 notes to Imported. Left out: 2 audio recordings. old.goodnotes: GoodNotes files can't be imported yet.",
            NoteImport.summary(["A", "B"], ["2 audio recordings"], ["old.goodnotes: GoodNotes files can't be imported yet."]))
        XCTAssertEqual("No notes were brought in.", NoteImport.summary([], [], []))
    }

    func testTheCoresErrorsReadAsSentences() {
        XCTAssertEqual("old.goodnotes: GoodNotes files can't be brought in yet.", NoteImport.errorText("old.goodnotes", "goodnotes: GoodNotes files can't be brought in yet."))
        XCTAssertEqual("big.zip: That file is too large.", NoteImport.errorText("big.zip", "too_large: That file is too large."))
        XCTAssertEqual("a.note could not be read: zip: not a valid zip file", NoteImport.errorText("a.note", "zip: not a valid zip file"))
        XCTAssertEqual("a.note could not be read.", NoteImport.errorText("a.note", nil))
    }

    func testWhatWasLeftOutIsCountedOnceAcrossFiles() {
        XCTAssertEqual(
            ["3 audio recordings", "2 text boxes", "1 GoodNotes file"],
            NoteImport.mergeSkipped(["2 audio recordings", "1 text box", "1 audio recording", "1 text box", "1 GoodNotes file"]))
    }

    func testANotebookWrittenIntoImportedAppears() throws {
        let v = Vault(dir); v.settleMs = -1
        let lib = v.load()
        XCTAssertTrue(v.save(lib).isEmpty); v.mark()
        let nb = file(dir, "\(NoteImport.FOLDER)/Lecture 3.ink")
        try FileManager.default.createDirectory(atPath: nb.path, withIntermediateDirectories: true)
        file(nb, "note.json").writeText(#"{"title":"Lecture 3","kind":"ink","made":1700000000000}"#)
        file(nb, "page-001-0123456789abcdef.stylog").writeBytes(Data())
        let r = v.rescan(lib, v.look(), nil)
        XCTAssertTrue(r.changed)
        let folder = try lib.root.folders.filter { $0.name == NoteImport.FOLDER }.single
        XCTAssertEqual("Lecture 3", try folder.files.single.name)
    }

    func testBringInCopiesEachFileAndCollectsTheAnswers() {
        let notes = file(dir, "notes"), cache = file(dir, "cache"), picked = file(dir, "picked")
        for d in [notes, cache, picked] { try! FileManager.default.createDirectory(atPath: d.path, withIntermediateDirectories: true) }
        let a = file(picked, "Lecture.note"); a.writeText("ink")
        let b = file(picked, "old.goodnotes"); b.writeText("x")
        var asked: [String] = []
        let got = NoteImport.bringIn([(a, " Lecture.note "), (b, "old.goodnotes"), (file(picked, "gone"), "")], vault: Vault(notes), ui: LibUi(), cacheDir: cache) { path, name, root in
            asked.append(name)
            XCTAssertEqual(notes.path, root)
            if name == "old.goodnotes" { throw NSError(domain: "go", code: 1, userInfo: [NSLocalizedDescriptionKey: "goodnotes: GoodNotes files can't be brought in yet."]) }
            XCTAssertEqual("ink", fileAt(path).text) // the picked file, copied to the cache
            return #"{"notes":[{"title":"Lecture","folder":"Imported/Lecture.ink"}],"skipped":["2 audio recordings"]}"#
        }
        XCTAssertEqual(["Lecture.note", "old.goodnotes"], asked) // a file that cannot be opened never reaches the core
        XCTAssertEqual(NoteImport.Imported(titles: ["Lecture"], skipped: ["2 audio recordings"],
                                           failed: ["old.goodnotes: GoodNotes files can't be brought in yet.", "The file could not be read: it could not be opened"]), got)
        XCTAssertEqual([], try! FileManager.default.contentsOfDirectory(atPath: cache.path)) // the copies are gone
    }
}
