package app.styli.ink

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AudireModelTest {
    @Test fun theListAndItsSettingsAreRead() {
        val (list, s) = Audire.parseList(
            """{"recordings":[{"note":"n1","title":"Dec 13 14.02","path":"Audire/Dec 13 14.02.md","audio":"a.opus","audio_file":1,""" +
                """"transcript_file":-1,"length_ms":65000,"made":1765650000000,"state":"transcribing"},""" +
                """{"note":"n2","title":"Old","path":"Old.md","audio":"b.opus","audio_file":-1,"transcript_file":2,"length_ms":0,"made":0,"state":"transcribed"}],""" +
                """"settings":{"tap_only":true,"here":false,"reader":{"server":"http://x","model":"m"}}}""",
        )
        assertEquals(2, list.size)
        assertEquals(AudireListed("n1", "Dec 13 14.02", "Audire/Dec 13 14.02.md", "a.opus", true, 65000, 1765650000000, "transcribing"), list[0])
        assertFalse(list[1].hasAudio)
        assertEquals(AudireSettings(tapOnly = true, here = false, server = "http://x", model = "m"), s)
    }

    @Test fun foldersComeFromTheCoreAndFromWhereRecordingsSit() {
        fun rec(path: String) = AudireListed(path, "", path, "", true, 0, 0, "")
        val list = listOf(rec("Audire/a.md"), rec("Audire/work/b.md"), rec("Audire/Work 2/deep/c.md"), rec("Other/d.md"))
        val f = Audire.parseFolders("""{"recordings":[],"folders":["Audire/Empty"]}""", list)
        assertEquals(listOf("Audire/Empty", "Audire/work", "Audire/Work 2", "Audire/Work 2/deep"), f)
        assertEquals("", Audire.folderOf(list[0], f))
        assertEquals("Audire/work", Audire.folderOf(list[1], f))
        assertEquals("Audire/Work 2/deep", Audire.folderOf(list[2], f))
        assertEquals(listOf("Audire/Empty", "Audire/work", "Audire/Work 2"), Audire.children("Audire", f))
        assertEquals(listOf("Audire/Work 2/deep"), Audire.children("Audire/Work 2", f))
        assertEquals("", Audire.folderOf(list[3], f))
        assertEquals("Work 2", Audire.folderName("Audire/Work 2"))
        assertEquals(emptyList<String>(), Audire.parseFolders("""{"recordings":[]}""", emptyList()))
    }

    @Test fun aNotesRecordingsCuesAndNamesAreRead() {
        val n = Audire.parseNote(
            """{"recordings":[{"note":"n1","title":"T","path":"p","audio":"a.opus","audio_file":1,"length_ms":5000,"made":1,"state":"transcribed",""" +
                """"cues":[{"start_ms":0,"end_ms":1500,"speaker":"You","text":"Hello"},{"start_ms":1500,"end_ms":3000,"text":"there"}],""" +
                """"names":{"you":"Brayden","1":""}}],"section":{"edited":true,"changed":false,"written":"x"},"filling":false}""",
        )
        val r = n.recordings.single()
        assertEquals(listOf(AudireCue(0, 1500, "You", "Hello"), AudireCue(1500, 3000, "", "there")), r.cues)
        assertEquals(mapOf("you" to "Brayden"), r.names) // an empty name is no name
        assertTrue(n.filled); assertTrue(n.edited); assertFalse(n.changed); assertFalse(n.filling)
        assertFalse(Audire.parseNote("""{"recordings":[],"section":null,"filling":true}""").filled)
    }

    @Test fun theSpeechModelsAndTheirDownloadAreRead() {
        val s = Audire.parseSpeech(
            """{"model":"/x/ggml-base.bin","live_model":"/x/ggml-tiny.bin","models":[{"key":"base","about":"Fast","size":147951465,"here":true,"in_use":true},""" +
                """{"key":"small","about":"Better","size":487601967,"here":false,"in_use":false}],"download":{"key":"small","done":10,"size":20,"over":false},"notice_seen":true}""",
        )
        assertEquals("/x/ggml-base.bin", s.model)
        assertEquals("/x/ggml-tiny.bin", s.liveModel)
        assertEquals(SpeechModel("base", "Fast", 147951465, here = true, inUse = true), s.models[0])
        assertEquals(SpeechDownload("small", 10, 20, "", false), s.download)
        assertTrue(s.noticeSeen)
        assertNull(Audire.parseSpeech("""{"model":"","models":[],"download":null,"notice_seen":false}""").download)
    }

    @Test fun liveTranscriptionShowsWordsOnly() {
        assertEquals("Hello there.", Audire.said(" [BLANK_AUDIO] Hello (music) there. "))
        assertEquals("[Yes, really.]", Audire.said("[Yes, really.]")) // a bracketed sentence is speech
        assertEquals("…three four", Audire.lastWords("one two three four", 10))
        assertEquals("…lmnop", Audire.lastWords("abcdefghijklmnop", 5))
        assertEquals("short", Audire.lastWords(" short ", 90))
    }

    @Test fun theAudioTailKeepsTheLastSeconds() {
        val t = AudioTail(4)
        t.add(byteArrayOf(1, 2, 3), 3)
        assertEquals(listOf<Byte>(1, 2, 3), t.snapshot().toList())
        t.add(byteArrayOf(4, 5, 6), 2) // only n bytes count
        assertEquals(listOf<Byte>(2, 3, 4, 5), t.snapshot().toList())
        t.add(byteArrayOf(7, 8, 9, 10, 11, 12), 6)
        assertEquals(listOf<Byte>(9, 10, 11, 12), t.snapshot().toList())
        t.clear()
        assertEquals(0, t.snapshot().size)
    }

    @Test fun cuesAndNamesAreWrittenAsTheCoreReadsThem() {
        val json = Audire.cuesJson(listOf(AudireCue(0, 1200, "", "She said \"hi\"\nthen\tleft \\")))
        assertEquals("""[{"start_ms":0,"end_ms":1200,"text":"She said \"hi\"\nthen\tleft \\"}]""", json)
        // Written, then read back the way the core's answer is read: the same text.
        val back = MiniJson.parse("""{"c":$json}""")["c"] as List<*>
        assertEquals("She said \"hi\"\nthen\tleft \\", (back[0] as Map<*, *>)["text"])
        assertEquals("""{"you":"Me","2":"Sam"}""", Audire.namesJson(linkedMapOf("you" to "Me", "2" to "Sam")))
    }

    @Test fun whispersSegmentsBecomeCuesAndSilenceIsDropped() {
        assertEquals(AudireCue(1230, 4560, "", "Hello there."), Audire.parseSegment("1230\t4560\t Hello there. "))
        assertNull(Audire.parseSegment("0\t1000\t [BLANK_AUDIO]"))
        assertNull(Audire.parseSegment("0\t1000\t  "))
        assertNull(Audire.parseSegment("x\t1000\thi"))
        assertNull(Audire.parseSegment("broken"))
        assertEquals("a\tb", Audire.parseSegment("0\t1\ta\tb")!!.text) // a tab in the words stays
    }

    @Test fun speakersAndTimesAreShownInWords() {
        assertEquals("you", Audire.speakerKey("You")); assertEquals("3", Audire.speakerKey("Person 3")); assertEquals("", Audire.speakerKey("Person x"))
        assertEquals("Sam", Audire.shownSpeaker("Person 2", mapOf("2" to "Sam"))); assertEquals("Speaker 1", Audire.shownSpeaker("Person 1", emptyMap())); assertEquals("4", Audire.speakerKey("Speaker 4")); assertEquals("Speaker 4", Audire.shownSpeaker("Speaker 4", emptyMap()))
        assertEquals("0:00", Audire.clock(-5)); assertEquals("4:05", Audire.clock(245_999)); assertEquals("1:02:09", Audire.clock(3_729_000))
        assertEquals("148 MB", Audire.size(147_951_465)); assertEquals("1.5 GB", Audire.size(1_533_294_080))
        assertEquals(1000, Audire.rawMs(32_000))
    }

    @Test fun theMeterReadsTheLoudestSample() {
        val b = byteArrayOf(0, 0, 0x00, 0x40, 0x00, 0xC0.toByte(), 1, 0) // 0, 16384, -16384, 1
        assertEquals(0.5f, Audire.level(b, b.size), 1e-4f)
        assertEquals(0f, Audire.level(b, 2), 0f)
        assertEquals(1f, Audire.level(byteArrayOf(0, 0x80.toByte()), 2), 1e-4f) // -32768
    }

    @Test fun sixteenKilohertzPassesThrough() {
        val r = Resampler16k(16000)
        assertArrayEquals(shortArrayOf(1, 2, 3), r.push(shortArrayOf(1, 2, 3, 9), 3))
    }

    @Test fun fortyEightKilohertzIsThirdedAcrossPushes() {
        // A ramp at 48 kHz: every third sample, whether it comes in one push or in odd pieces.
        val ramp = ShortArray(300) { it.toShort() }
        val whole = Resampler16k(48000).push(ramp, ramp.size)
        assertEquals(100, whole.size)
        whole.forEachIndexed { i, v -> assertEquals((i * 3).toShort(), v) }
        val r = Resampler16k(48000)
        val pieces = ArrayList<Short>()
        var at = 0
        for (n in listOf(7, 1, 50, 2, 100, 140)) { pieces += r.push(ramp.copyOfRange(at, at + n), n).toList(); at += n }
        assertEquals(whole.toList(), pieces)
    }

    @Test fun fortyFourKilohertzInterpolates() {
        val ramp = ShortArray(441) { (it * 10).toShort() }
        val out = Resampler16k(44100).push(ramp, ramp.size)
        assertTrue(out.size in 159..160)
        out.forEachIndexed { i, v -> assertEquals(i * 44100.0 / 16000 * 10, v.toDouble(), 1.0) }
    }

    @Test fun theFilledOutSummaryIsReadAsOneParagraph() {
        val text = "# Standup\n\nmy own line\n\n<!-- styli:audire made=1 -->\n### Summary\nWe went over the **launch** [0:44](a.opus#t=44).\nIt ends on Friday.\n\n### Launch\n- Sam asked about it [1:02](a.opus#t=62)\n\n### Action items\n- [ ] Sam: send the deck\n"
        assertEquals("We went over the launch. It ends on Friday.", audireSummary(text))
        assertEquals("", audireSummary("### Summary\nNot filled out by Audire"))
        assertEquals(listOf("Sam: send the deck"), audireActionItems(text))
    }

    @Test fun importedSoundInAnyDepthBecomesSixteenBit() {
        val b = java.nio.ByteBuffer.allocate(16).order(java.nio.ByteOrder.LITTLE_ENDIAN)
        b.putFloat(4, -0.5f)
        assertEquals(-16383, AudireAudio.sampleAt(b, 0, 1, 4)) // AudioFormat.ENCODING_PCM_FLOAT
        b.put(4, 7); b.putShort(5, -1234) // 24-bit: one low byte, then the two that count
        assertEquals(-1234, AudireAudio.sampleAt(b, 1, 1, 21))
        b.putShort(2, 321)
        assertEquals(321, AudireAudio.sampleAt(b, 0, 1, 2))
    }

    @Test fun speakKindsAreReadAndBrokenOnesSkipped() {
        val list = Audire.kinds(
            """[{"name":"Meeting","example":"## Notes","own":false},{"name":"","example":"skip","own":true},{"name":"Chores","example":"- [ ] Wash","own":true}]""",
        )
        assertEquals(listOf(SpeakKind("Meeting", "## Notes", false), SpeakKind("Chores", "- [ ] Wash", true)), list)
        assertEquals(emptyList<SpeakKind>(), Audire.kinds("not json"))
    }

    @Test fun writtenAsAndBestComeFromTheSection() {
        assertEquals("", Audire.parseNote("""{"recordings":[],"section":null}""").writtenAs)
        assertEquals("", Audire.parseNote("""{"recordings":[],"section":{"plain":true,"spoken":true,"as":"Chores"}}""").writtenAs)
        val spoken = Audire.parseNote("""{"recordings":[],"section":{"spoken":true,"as":"Chores","best":"Chores"}}""")
        assertEquals("Chores", spoken.writtenAs)
        assertEquals("Chores", spoken.best)
        assertEquals("Meeting", Audire.parseNote("""{"recordings":[],"section":{"spoken":false,"plain":false,"best":"Standup"}}""").writtenAs)
    }

    @Test fun exampleBlocksParseMarkdownPreview() {
        val md = """
            <!-- comment -->
            ## **Today** `now`
            - [ ] Open `task`
            - [X] Done **task**
            - Bullet item
            1. First **step**
            | Task | When |
            | --- | --- |
            | Honey run | Today |
            | Tidy |
            Plain `line`
        """.trimIndent()
        assertEquals(
            listOf(
                ExampleBlock.Heading("Today now"),
                ExampleBlock.Task("Open task", false),
                ExampleBlock.Task("Done task", true),
                ExampleBlock.Bullet("Bullet item"),
                ExampleBlock.Numbered("1.", "First step"),
                ExampleBlock.Table(listOf(listOf("Task", "When"), listOf("Honey run", "Today"), listOf("Tidy", ""))),
                ExampleBlock.Plain("Plain line"),
            ),
            Audire.exampleBlocks(md),
        )
    }
}
