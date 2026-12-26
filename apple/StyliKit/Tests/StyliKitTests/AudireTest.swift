import XCTest
@testable import StyliKit

// As android/.../AudireModelTest.kt, plus what only the iPad and iPhone need: Apple's heard words made into lines, and the
// Ogg Opus pages written and read by hand.

final class AudireTest: XCTestCase {
    func testTheListAndItsSettingsAreRead() throws {
        let (list, s) = try Audire.parseList(
            #"{"recordings":[{"note":"n1","title":"Dec 13 14.02","path":"Audire/Dec 13 14.02.md","audio":"a.opus","audio_file":1,"# +
                #""transcript_file":-1,"length_ms":65000,"made":1765650000000,"state":"transcribing"},"# +
                #"{"note":"n2","title":"Old","path":"Old.md","audio":"b.opus","audio_file":-1,"length_ms":0,"made":0,"state":"transcribed"}],"# +
                #""settings":{"tap_only":true,"here":false}}"#)
        XCTAssertEqual(list.count, 2)
        XCTAssertEqual(list[0], AudireListed(note: "n1", title: "Dec 13 14.02", path: "Audire/Dec 13 14.02.md", audio: "a.opus", hasAudio: true, lengthMs: 65000, made: 1_765_650_000_000, state: "transcribing"))
        XCTAssertFalse(list[1].hasAudio)
        XCTAssertTrue(s.tapOnly)
    }

    func testFoldersComeFromTheCoreAndFromWhereRecordingsSit() throws {
        func rec(_ path: String) -> AudireListed { AudireListed(note: path, title: "", path: path, audio: "", hasAudio: true, lengthMs: 0, made: 0, state: "") }
        let list = [rec("Audire/a.md"), rec("Audire/work/b.md"), rec("Audire/Work 2/deep/c.md"), rec("Other/d.md")]
        let f = try Audire.parseFolders(#"{"recordings":[],"folders":["Audire/Empty"]}"#, list)
        XCTAssertEqual(f, ["Audire/Empty", "Audire/work", "Audire/Work 2", "Audire/Work 2/deep"])
        XCTAssertEqual(Audire.folderOf(list[0], f), "")
        XCTAssertEqual(Audire.folderOf(list[1], f), "Audire/work")
        XCTAssertEqual(Audire.folderOf(list[2], f), "Audire/Work 2/deep")
        XCTAssertEqual(Audire.children("Audire", f), ["Audire/Empty", "Audire/work", "Audire/Work 2"])
        XCTAssertEqual(Audire.children("Audire/Work 2", f), ["Audire/Work 2/deep"])
        XCTAssertEqual(Audire.folderOf(list[3], f), "")
        XCTAssertEqual(Audire.folderName("Audire/Work 2"), "Work 2")
        XCTAssertEqual(try Audire.parseFolders(#"{"recordings":[]}"#, []), [])
    }

    func testANotesRecordingsCuesAndNamesAreRead() throws {
        let n = try Audire.parseNote(
            #"{"recordings":[{"note":"n1","title":"T","path":"p","audio":"a.opus","audio_file":1,"length_ms":5000,"made":1,"state":"transcribed","# +
                #""cues":[{"start_ms":0,"end_ms":1500,"speaker":"You","text":"Hello"},{"start_ms":1500,"end_ms":3000,"text":"there"}],"# +
                #""names":{"you":"Brayden","1":""}}],"section":{"edited":true,"changed":false},"filling":false}"#)
        let r = try XCTUnwrap(n.recordings.first)
        XCTAssertEqual(r.cues, [AudireCue(0, 1500, "You", "Hello"), AudireCue(1500, 3000, "", "there")])
        XCTAssertEqual(r.names, ["you": "Brayden"]) // an empty name is no name
        XCTAssertTrue(n.filled); XCTAssertTrue(n.edited); XCTAssertFalse(n.changed); XCTAssertFalse(n.filling)
        XCTAssertFalse(try Audire.parseNote(#"{"recordings":[],"section":null,"filling":true}"#).filled)
    }

    func testCuesAndNamesAreWrittenAsTheCoreReadsThem() throws {
        let json = Audire.cuesJson([AudireCue(0, 1200, "", "She said \"hi\"\nthen")])
        let back = try XCTUnwrap(try JSONSerialization.jsonObject(with: Data(json.utf8)) as? [[String: Any]])
        XCTAssertEqual(back.first?["text"] as? String, "She said \"hi\"\nthen")
        XCTAssertEqual((back.first?["end_ms"] as? NSNumber)?.int64Value, 1200)
        XCTAssertEqual(Audire.namesJson(["you": "Me", "2": "Sam"]), #"{"2":"Sam","you":"Me"}"#)
    }

    func testTheRecordingBarShowsTheEndOfWhatWasHeard() {
        XCTAssertEqual(Audire.lastWords("  short ", 90), "short")
        XCTAssertEqual(Audire.lastWords("one two three four", 10), "…three four")
        XCTAssertEqual(Audire.lastWords("abcdefghijklmnop", 5), "…lmnop")
    }

    func testSpeakersAndTimesAreShownInWords() {
        XCTAssertEqual(Audire.speakerKey("You"), "you"); XCTAssertEqual(Audire.speakerKey("Person 3"), "3"); XCTAssertEqual(Audire.speakerKey("Person x"), "")
        XCTAssertEqual(Audire.shownSpeaker("Person 2", ["2": "Sam"]), "Sam"); XCTAssertEqual(Audire.shownSpeaker("Person 1", [:]), "Speaker 1")
        XCTAssertEqual(Audire.speakerKey("Speaker 4"), "4"); XCTAssertEqual(Audire.shownSpeaker("Speaker 4", [:]), "Speaker 4")
        XCTAssertEqual(Audire.clock(-5), "0:00"); XCTAssertEqual(Audire.clock(245_999), "4:05"); XCTAssertEqual(Audire.clock(3_729_000), "1:02:09")
        XCTAssertEqual(Audire.rawMs(32_000), 1000)
        let s: [Int16] = [0, 16384, -16384, 1]
        s.withUnsafeBufferPointer { XCTAssertEqual(Audire.level($0), 0.5, accuracy: 1e-4) }
        [Int16.min].withUnsafeBufferPointer { XCTAssertEqual(Audire.level($0), 1, accuracy: 1e-4) }
    }

    func testHeardWordsBecomeLinesAtPausesAndInPiecesOfTwelveSeconds() {
        let words = [Audire.Heard("Good", 0.5, 0.3), Audire.Heard("morning", 0.9, 0.4), Audire.Heard("everyone", 1.4, 0.5), // one breath
                     Audire.Heard("First", 3.0, 0.4), Audire.Heard("item", 3.5, 0.3), Audire.Heard(" ", 3.9, 0.1)] // a pause of 1.1 s before it
        XCTAssertEqual(Audire.cues(words, offsetMs: 60_000), [AudireCue(60_500, 61_900, "", "Good morning everyone"), AudireCue(63_000, 63_800, "", "First item")])
        let talk = (0..<30).map { Audire.Heard("w\($0)", Double($0) * 0.5, 0.4) } // no pause at all for 15 seconds
        let lines = Audire.cues(talk, offsetMs: 0)
        XCTAssertEqual(lines.count, 2)
        XCTAssertEqual(lines[1].startMs, 12_000)
        XCTAssertTrue(Audire.cues([], offsetMs: 5).isEmpty)
    }

    func testTheNoticeAndTheWavHeader() {
        XCTAssertTrue(Audire.noticeSeen(#"{"model":"","notice_seen":true}"#))
        XCTAssertFalse(Audire.noticeSeen(#"{"model":""}"#)); XCTAssertFalse(Audire.noticeSeen("not json"))
        let h = [UInt8](Audire.wavHeader(dataBytes: 32000))
        XCTAssertEqual(h.count, 44)
        XCTAssertEqual(Array(h[0..<4]), Array("RIFF".utf8)); XCTAssertEqual(Array(h[8..<16]), Array("WAVEfmt ".utf8)); XCTAssertEqual(Array(h[36..<40]), Array("data".utf8))
        XCTAssertEqual(Ogg.u32(h, 4), 36 + 32000); XCTAssertEqual(Ogg.u32(h, 24), 16000); XCTAssertEqual(Ogg.u32(h, 28), 32000); XCTAssertEqual(Ogg.u32(h, 40), 32000)
        XCTAssertEqual(h[22], 1); XCTAssertEqual(h[34], 16) // mono, 16-bit
    }

    func testAPieceIsCutAtTheQuietestMoment() {
        var s = [Int16](repeating: 9000, count: 16000)
        for i in 9600..<10400 { s[i] = 3 } // a pause
        s.withUnsafeBufferPointer { b in
            XCTAssertEqual(Audire.quietest(b, from: 8000, to: 16000), 9600)
            XCTAssertEqual(Audire.quietest(b, from: 15900, to: 20000), 16000) // too little to look at: cut at the end
        }
    }

    func testOggsChecksum() {
        XCTAssertEqual(Ogg.crc(Data("123456789".utf8)), 0x89A1_897F) // CRC-32, polynomial 0x04C11DB7, not reflected, from 0
    }

    func testTheOpusPacketsOwnLength() {
        XCTAssertEqual(OggOpusFile.samples48k(Data([0x78, 0])), 960) // hybrid 20 ms (config 15), one frame
        XCTAssertEqual(OggOpusFile.samples48k(Data([0x08])), 960) // SILK narrowband 20 ms
        XCTAssertEqual(OggOpusFile.samples48k(Data([0xF9, 0])), 1920) // CELT fullband 20 ms, two frames
        XCTAssertEqual(OggOpusFile.samples48k(Data([0xFB, 0x03])), 2880) // CELT 20 ms, code 3 with three frames
        XCTAssertEqual(OggOpusFile.samples48k(Data()), 0)
    }

    func testOggOpusIsWrittenAndReadBack() throws {
        let url = FileManager.default.temporaryDirectory.appendingPathComponent("audire-\(UUID().uuidString).opus")
        defer { try? FileManager.default.removeItem(at: url) }
        let w = try OggOpusWriter(to: url, inputRate: 16000, preSkip: 312, serial: 77)
        // 120 packets of 20 ms, some large enough to need more than one lacing value: pages of about a second.
        let packets = (0..<120).map { i in Data([0x48] + [UInt8](repeating: UInt8(i & 0xFF), count: (i % 7) * 90 + 3)) }
        for p in packets { try w.add(p, samples48k: 960) }
        try w.finish()

        let d = try Data(contentsOf: url)
        XCTAssertEqual(Array(d.prefix(4)), Array("OggS".utf8))
        XCTAssertEqual(d[5], 2) // the first page begins the stream
        let f = try OggOpusFile(d)
        XCTAssertEqual(f.channels, 1); XCTAssertEqual(f.preSkip, 312); XCTAssertEqual(f.inputRate, 16000)
        XCTAssertEqual(f.packets, packets)
        XCTAssertEqual(f.samples48k, 120 * 960 - 312)

        // Every page's checksum holds, the pages count up, and the last one ends the stream (as the Go core's Duration reads it).
        let b = [UInt8](d)
        var i = 0, seq: UInt32 = 0, lastFlags: UInt8 = 0
        while i < b.count {
            let n = Int(b[i + 26]), size = b[(i + 27)..<(i + 27 + n)].reduce(0) { $0 + Int($1) }
            var page = Data(b[i..<(i + 27 + n + size)])
            let want = Ogg.u32(b, i + 22)
            page.replaceSubrange(22..<26, with: Data(count: 4))
            XCTAssertEqual(Ogg.crc(page), want)
            XCTAssertEqual(Ogg.u32(b, i + 18), seq); XCTAssertEqual(Ogg.u32(b, i + 14), 77)
            seq += 1; lastFlags = b[i + 5]
            i += 27 + n + size
        }
        XCTAssertEqual(lastFlags, 4)
        XCTAssertGreaterThan(seq, 3)
    }

    func testAFileCutOffMidPageStillReadsWhatCameBefore() throws {
        let url = FileManager.default.temporaryDirectory.appendingPathComponent("audire-cut-\(UUID().uuidString).opus")
        defer { try? FileManager.default.removeItem(at: url) }
        let w = try OggOpusWriter(to: url, serial: 9)
        for _ in 0..<200 { try w.add(Data([0x48, 1, 2, 3]), samples48k: 960) }
        try w.finish()
        let d = try Data(contentsOf: url)
        let f = try OggOpusFile(d.prefix(d.count - 40)) // the empty last page, and the end of the one before it
        XCTAssertEqual(f.packets.count, 150) // that page's 50 packets are gone
        XCTAssertThrowsError(try OggOpusFile(Data("not ogg at all, not even close......".utf8)))
    }

    func testTheFilledOutSummaryIsReadAsOneParagraph() {
        let text = "# Standup\n\nmy own line\n\n<!-- styli:audire made=1 -->\n### Summary\nWe went over the **launch** [0:44](a.opus#t=44).\nIt ends on Friday.\n\n### Launch\n- Sam asked about it [1:02](a.opus#t=62)\n\n### Action items\n- [ ] Sam: send the deck\n"
        XCTAssertEqual(Audire.summary(text), "We went over the launch. It ends on Friday.")
        XCTAssertEqual(Audire.summary("### Summary\nNot filled out by Audire"), "")
        XCTAssertEqual(Audire.actionItems(text), ["Sam: send the deck"])
    }

    func testASpokenNote() throws {
        let n = try Audire.parseNote(#"{"recordings":[],"section":{"edited":false,"changed":false,"written":"a","spoken":true,"as":"Job log","plain":true},"filling":false}"#)
        XCTAssertTrue(n.spoken && n.plain && n.filled); XCTAssertEqual(n.template, "Job log")
        XCTAssertFalse(try Audire.parseNote(#"{"recordings":[],"section":{"edited":true},"filling":false}"#).spoken)
    }

    func testWhatARecordingCanBeWrittenUpAs() throws {
        XCTAssertEqual(Audire.kinds(##"[{"name":"Visit","example":"# V","own":true},{"name":"Hours","example":"# H","own":false},{"example":"x"}]"##),
                       [SpeakKind(name: "Visit", example: "# V", own: true), SpeakKind(name: "Hours", example: "# H", own: false)])
        XCTAssertEqual(Audire.kinds("oops"), [])
        XCTAssertEqual(try Audire.parseNote(#"{"recordings":[],"section":{"spoken":false,"plain":false},"filling":false}"#).writtenAs, "Meeting")
        XCTAssertEqual(try Audire.parseNote(#"{"recordings":[],"section":{"spoken":true,"as":"Hours","plain":false},"filling":false}"#).writtenAs, "Hours")
        XCTAssertEqual(try Audire.parseNote(#"{"recordings":[],"section":{"spoken":true,"as":"Hours","plain":true},"filling":false}"#).writtenAs, "")
        XCTAssertEqual(try Audire.parseNote(#"{"recordings":[],"section":null,"filling":false}"#).writtenAs, "")
        XCTAssertEqual(try Audire.parseNote(#"{"recordings":[],"section":{"best":"Idea"},"filling":false}"#).best, "Idea")
        XCTAssertEqual(try Audire.parseNote(#"{"recordings":[],"section":{},"filling":false}"#).best, "")
    }
}
