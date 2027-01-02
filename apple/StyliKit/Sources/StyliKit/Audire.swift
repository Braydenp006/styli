import Foundation

// Audire on the iPad and iPhone (DESIGN.md, Audire), as android/.../AudireModel.kt: what the core says about recordings,
// the arithmetic the screens and the recorder share, the words Apple's speech recognizer hears made into transcript lines,
// and Ogg Opus (RFC 7845) written and read by hand, since Apple's frameworks encode and decode Opus but don't open Ogg.
// Plain Swift, so `swift test` checks all of it.

/// One line of a transcript: when it was said, in milliseconds, who said it ("" when not split into speakers) and what.
public struct AudireCue: Equatable {
    public var startMs: Int64, endMs: Int64, speaker: String, text: String
    public init(_ startMs: Int64, _ endMs: Int64, _ speaker: String, _ text: String) { self.startMs = startMs; self.endMs = endMs; self.speaker = speaker; self.text = text }
}

/// One recording as the Audire list shows it. [state] is "transcribing", "filling", "transcribed" or "filled".
public struct AudireListed: Equatable, Identifiable {
    public var note: String, title: String, path: String, audio: String
    /// The audio is still in the note (it may not be on this device yet: then [lengthMs] is 0).
    public var hasAudio: Bool
    public var lengthMs: Int64, made: Int64, state: String
    public var id: String { note + "/" + audio }

    public init(note: String, title: String, path: String, audio: String, hasAudio: Bool, lengthMs: Int64, made: Int64, state: String) {
        self.note = note; self.title = title; self.path = path; self.audio = audio
        self.hasAudio = hasAudio; self.lengthMs = lengthMs; self.made = made; self.state = state
    }
}

/// Settings, Audire: fill out by itself or only on a tap.
public struct AudireSettings: Equatable { public var tapOnly: Bool }

/// One of a note's recordings with its transcript and its speakers' names ("you", "1", "2"... to a name).
public struct AudireRecording: Equatable { public var listed: AudireListed; public var cues: [AudireCue]; public var names: [String: String] }

/// What a recording can be written up as: [example] is the Markdown of a note written in it, [own] a template of the person's.
public struct SpeakKind: Equatable, Identifiable, Sendable {
    public var name: String, example: String, own: Bool
    public var id: String { name }
    public init(name: String, example: String, own: Bool) { self.name = name; self.example = example; self.own = own }
}

/// A note's Audire views: its recordings, and its filled-out section if it has one ([edited] by hand, or [changed] since).
/// [spoken]: a note the person spoke, written up in the template [template], or [plain] while it is still only their words.
/// [best]: the template the AI picked, "" when it never did.
public struct AudireNote: Equatable {
    public var recordings: [AudireRecording]; public var filled: Bool, edited: Bool, changed: Bool, filling: Bool
    public var spoken = false, plain = false, template = "", best = ""
    /// The kind it is written up as now: "Meeting", a template's name, or "" while it isn't written up.
    public var writtenAs: String { !filled || plain ? "" : spoken ? template : "Meeting" }
}

public enum Audire {
    /// The line the recording notice copies, to paste into a call's chat.
    public static let chatLine = "Just so you know, I'm recording this to take notes."

    private static func num(_ v: Any?) -> Int64 { let d = CoreJson.double(v, 0); return d.isFinite ? Int64(d) : 0 }
    private static func listed(_ o: [String: Any]) -> AudireListed {
        AudireListed(note: CoreJson.string(o["note"]), title: CoreJson.string(o["title"]), path: CoreJson.string(o["path"]), audio: CoreJson.string(o["audio"]),
                     hasAudio: num(o["audio_file"]) >= 0, lengthMs: num(o["length_ms"]), made: num(o["made"]), state: CoreJson.string(o["state"]))
    }

    /// The core's AudireJSON: every recording, newest first, and the settings.
    public static func parseList(_ json: String) throws -> ([AudireListed], AudireSettings) {
        let o = try CoreJson.object(json)
        let s = o["settings"] as? [String: Any]
        return (try CoreJson.objects(o["recordings"]).map(listed), AudireSettings(tapOnly: CoreJson.bool(s?["tap_only"])))
    }

    /// The Audire folders in the core's AudireJSON ("Audire/Work"), with each first-level folder a recording sits in, sorted
    /// as the web app sorts them. A folder made on this device and still empty is in the core's list only.
    public static func parseFolders(_ json: String, _ list: [AudireListed]) throws -> [String] {
        let o = try CoreJson.object(json)
        var all = Set(((o["folders"] as? [Any]) ?? []).compactMap { $0 as? String })
        for r in list { // and every folder a recording sits in, at any depth
            let parts = r.path.split(separator: "/", omittingEmptySubsequences: false).map(String.init)
            if parts.count > 2 && parts[0] == "Audire" { for k in 2..<parts.count { all.insert(parts[0..<k].joined(separator: "/")) } }
        }
        return all.sorted { $0.lowercased() < $1.lowercased() }
    }

    /// The folders directly inside [parent] ("Audire" for the top), by name.
    public static func children(_ parent: String, _ folders: [String]) -> [String] {
        folders.filter { f in f.hasPrefix(parent + "/") && !f.dropFirst(parent.count + 1).contains("/") }.sorted { folderName($0).lowercased() < folderName($1).lowercased() }
    }

    /// The folder in [folders] a recording shows in, or "" for one in the Audire folder itself or a note elsewhere.
    public static func folderOf(_ r: AudireListed, _ folders: [String]) -> String {
        let dir = r.path.contains("/") ? String(r.path[..<r.path.lastIndex(of: "/")!]) : ""
        return folders.filter { dir == $0 || dir.hasPrefix($0 + "/") }.max { $0.count < $1.count } ?? "" // the deepest
    }

    /// A folder's own name: "Audire/Work" is "Work".
    public static func folderName(_ f: String) -> String { f.split(separator: "/").last.map(String.init) ?? f }

    /// The core's RecordingsJSON for one note.
    public static func parseNote(_ json: String) throws -> AudireNote {
        let o = try CoreJson.object(json)
        let recs = try CoreJson.objects(o["recordings"]).map { r -> AudireRecording in
            let cues = try CoreJson.objects(r["cues"]).map { AudireCue(num($0["start_ms"]), num($0["end_ms"]), CoreJson.string($0["speaker"]), CoreJson.string($0["text"])) }
            var names: [String: String] = [:]
            for (k, v) in (r["names"] as? [String: Any]) ?? [:] { let s = CoreJson.string(v); if !s.isEmpty { names[k] = s } }
            return AudireRecording(listed: listed(r), cues: cues, names: names)
        }
        let sec = o["section"] as? [String: Any]
        return AudireNote(recordings: recs, filled: sec != nil, edited: CoreJson.bool(sec?["edited"]), changed: CoreJson.bool(sec?["changed"]), filling: CoreJson.bool(o["filling"]),
                          spoken: CoreJson.bool(sec?["spoken"]), plain: CoreJson.bool(sec?["plain"]), template: CoreJson.string(sec?["as"]),
                          best: CoreJson.string(sec?["best"]))
    }

    /// The core's SpeakTemplatesJSON: what a recording can be written up as, the person's own first.
    public static func kinds(_ json: String) -> [SpeakKind] {
        ((try? CoreJson.list(json)) ?? []).compactMap { e in
            guard let o = e as? [String: Any], !CoreJson.string(o["name"]).isEmpty else { return nil }
            return SpeakKind(name: CoreJson.string(o["name"]), example: CoreJson.string(o["example"]), own: CoreJson.bool(o["own"]))
        }
    }

    /// What PutTranscriptCues takes: [{"start_ms","end_ms","text"}].
    public static func cuesJson(_ cues: [AudireCue]) -> String {
        let a: [[String: Any]] = cues.map { ["start_ms": $0.startMs, "end_ms": $0.endMs, "text": $0.text] }
        return String(decoding: (try? JSONSerialization.data(withJSONObject: a)) ?? Data("[]".utf8), as: UTF8.self)
    }

    /// What SetSpeakers takes: {"you" or "1".. : name}.
    public static func namesJson(_ names: [String: String]) -> String {
        String(decoding: (try? JSONSerialization.data(withJSONObject: names, options: [.sortedKeys])) ?? Data("{}".utf8), as: UTF8.self)
    }

    /// The key a speaker is named by: "You" is "you", "Speaker 3" is "3" (and "Person 3", as transcripts said before
    /// 2026-12-15); "" for none.
    public static func speakerKey(_ speaker: String) -> String {
        if speaker == "You" { return "you" }
        for p in ["Speaker ", "Person "] where speaker.hasPrefix(p) {
            let k = String(speaker.dropFirst(p.count))
            return !k.isEmpty && k.allSatisfy(\.isASCII) && k.allSatisfy(\.isNumber) ? k : ""
        }
        return ""
    }

    /// How a speaker with no name of its own is shown: You, or Speaker N.
    public static func unnamed(_ key: String) -> String { key == "you" ? "You" : "Speaker \(key)" }

    /// The name a line shows: the name given to its speaker, else You or Speaker N, else the speaker as written.
    public static func shownSpeaker(_ speaker: String, _ names: [String: String]) -> String {
        let k = speakerKey(speaker)
        return names[k] ?? (k.isEmpty ? speaker : unnamed(k))
    }

    /// A length or a moment as the screens write it: 4:05, or 1:02:09 past an hour.
    public static func clock(_ ms: Int64) -> String {
        let t = max(ms, 0) / 1000
        let h = t / 3600, m = t / 60 % 60, s = t % 60
        return h > 0 ? String(format: "%d:%02d:%02d", h, m, s) : String(format: "%d:%02d", m, s)
    }

    /// The end of text, at most n characters, cut at a word: what the recording bar has room for of live transcription.
    public static func lastWords(_ text: String, _ n: Int) -> String {
        let t = Array(text.trimmingCharacters(in: .whitespacesAndNewlines))
        if t.count <= n { return String(t) }
        let end = t[(t.count - n)...]
        if t[t.count - n - 1] == " " { return "…" + String(end) } // it starts on a word already
        if let at = end.firstIndex(of: " ") { return "…" + String(end[(at + 1)...]) }
        return "…" + String(end)
    }

    /// Where a recording stands, in words for the list.
    public static func stateWords(_ state: String) -> String {
        switch state {
        case "transcribing": return "Not transcribed yet"
        case "filling": return "Writing it up"
        case "transcribed": return "Transcribed"
        case "filled": return "Written up"
        default: return state
        }
    }

    /// The loudest of 16-bit samples, from 0 to 1: the recording bar's meter.
    public static func level(_ samples: UnsafeBufferPointer<Int16>) -> Float {
        var peak: Int32 = 0
        for v in samples { let a = abs(Int32(v)); if a > peak { peak = a } }
        return min(Float(peak) / 32768, 1)
    }

    /// Milliseconds of raw recording (16 kHz, 16-bit, mono) in [bytes].
    public static func rawMs(_ bytes: Int64) -> Int64 { bytes / 32 }
    /// Raw recordings shorter than this are dropped: nothing was said.
    public static let minRawBytes: Int64 = 16_000

    /// Whether the recording notice was shown on this device, from the core's SpeechJSON.
    public static func noticeSeen(_ speechJSON: String) -> Bool { CoreJson.bool((try? CoreJson.object(speechJSON))?["notice_seen"]) }

    /// The 44 bytes that make raw recording (16-bit mono at [rate]) of [dataBytes] a WAV file, which Apple's player opens.
    public static func wavHeader(dataBytes: Int, rate: Int = 16000) -> Data {
        func u32(_ v: Int) -> [UInt8] { (0..<4).map { UInt8((v >> (8 * $0)) & 0xFF) } }
        func u16(_ v: Int) -> [UInt8] { [UInt8(v & 0xFF), UInt8((v >> 8) & 0xFF)] }
        var d = Data("RIFF".utf8); d.append(contentsOf: u32(36 + dataBytes)); d.append(Data("WAVEfmt ".utf8))
        d.append(contentsOf: u32(16) + u16(1) + u16(1) + u32(rate) + u32(rate * 2) + u16(2) + u16(16))
        d.append(Data("data".utf8)); d.append(contentsOf: u32(dataBytes))
        return d
    }

    /// Where to cut a long recording into pieces for the speech recognizer: the start of the quietest [frame] samples
    /// between [from] and [to], so a cut falls between words rather than through one.
    public static func quietest(_ s: UnsafeBufferPointer<Int16>, from: Int, to: Int, frame: Int = 800) -> Int {
        let lo = max(0, from), hi = min(s.count, to)
        guard hi - lo >= frame, frame > 0 else { return hi }
        var best = lo, bestSum = Int64.max, at = lo
        while at + frame <= hi {
            var sum: Int64 = 0
            for i in at..<(at + frame) { sum += Int64(abs(Int32(s[i]))) }
            if sum < bestSum { bestSum = sum; best = at }
            at += frame / 2
        }
        return best
    }

    /// A word Apple's speech recognizer heard, at [at] seconds into the piece it was given, for [duration] seconds.
    public struct Heard: Equatable {
        public var text: String, at: Double, duration: Double
        public init(_ text: String, _ at: Double, _ duration: Double) { self.text = text; self.at = at; self.duration = duration }
    }

    /// Words heard in a piece that starts [offsetMs] into the recording, made into transcript lines: a new line after a pause
    /// of [pause] seconds or more, or once a line has run [longest] seconds, so a tap on a line plays from near what was said.
    public static func cues(_ words: [Heard], offsetMs: Int64, pause: Double = 0.8, longest: Double = 12) -> [AudireCue] {
        var out: [AudireCue] = []
        var line: [Heard] = []
        func flush() {
            guard let first = line.first, let last = line.last else { return }
            let text = line.map(\.text).joined(separator: " ").trimmingCharacters(in: .whitespaces)
            if !text.isEmpty { out.append(AudireCue(offsetMs + Int64((first.at * 1000).rounded()), offsetMs + Int64(((last.at + last.duration) * 1000).rounded()), "", text)) }
            line = []
        }
        for w in words where !w.text.trimmingCharacters(in: .whitespaces).isEmpty {
            if let last = line.last, let first = line.first, w.at - (last.at + last.duration) >= pause || w.at - first.at >= longest { flush() }
            line.append(w)
        }
        flush()
        return out
    }
}

// MARK: - Ogg Opus

/// Writes an Ogg Opus file (RFC 7845) from Opus packets of one mono stream, as the other devices' recordings are: the
/// OpusHead and OpusTags pages, then the packets, about a second to a page. Granule positions count 48 kHz samples.
public final class OggOpusWriter {
    private let out: FileHandle
    private let serial: UInt32
    private var seq: UInt32 = 0
    private var granule: Int64 = 0
    private let preSkip: UInt16
    private var pending: [Data] = []
    private var pendingBytes = 0

    /// [preSkip]: the encoder's delay in 48 kHz samples, played and dropped at the start. [inputRate]: the sound's own rate.
    public init(to url: URL, inputRate: UInt32 = 16000, preSkip: UInt16 = 312, serial: UInt32 = UInt32.random(in: 1...UInt32.max), vendor: String = "Styli") throws {
        FileManager.default.createFile(atPath: url.path, contents: nil)
        out = try FileHandle(forWritingTo: url)
        self.serial = serial
        self.preSkip = preSkip
        var head = Data("OpusHead".utf8)
        head.append(1); head.append(1) // version, channels
        head.append(le16(preSkip)); head.append(le32(inputRate)); head.append(le16(0)); head.append(0) // gain, mapping family
        try page([head], granule: 0, flags: 2)
        var tags = Data("OpusTags".utf8)
        tags.append(le32(UInt32(vendor.utf8.count))); tags.append(Data(vendor.utf8)); tags.append(le32(0))
        try page([tags], granule: 0, flags: 0)
    }

    /// Adds one Opus packet that plays [samples48k] samples at 48 kHz (960 for 20 ms).
    public func add(_ packet: Data, samples48k: Int) throws {
        pending.append(packet)
        pendingBytes += packet.count
        granule += Int64(samples48k)
        if pending.count >= 50 || pendingBytes > 4000 { try page(pending, granule: granule, flags: 0); pending = []; pendingBytes = 0 }
    }

    /// Writes the last page (marked the end of the stream) and closes the file.
    public func finish() throws {
        try page(pending, granule: granule, flags: 4)
        pending = []
        try out.close()
    }

    private func page(_ packets: [Data], granule: Int64, flags: UInt8) throws {
        var lacing: [UInt8] = []
        for p in packets {
            var n = p.count
            while n >= 255 { lacing.append(255); n -= 255 }
            lacing.append(UInt8(n))
        }
        precondition(lacing.count <= 255, "too many packets for one Ogg page")
        var d = Data("OggS".utf8)
        d.append(0); d.append(flags)
        d.append(le64(UInt64(bitPattern: granule))); d.append(le32(serial)); d.append(le32(seq)); d.append(le32(0))
        d.append(UInt8(lacing.count)); d.append(contentsOf: lacing)
        for p in packets { d.append(p) }
        let crc = Ogg.crc(d)
        d.replaceSubrange(22..<26, with: le32(crc))
        try out.write(contentsOf: d)
        seq += 1
    }
}

/// Reads the Opus packets of an Ogg Opus file, for Apple's decoder.
public struct OggOpusFile {
    /// The OpusHead's channels, pre-skip (48 kHz samples) and the sound's own rate.
    public var channels: Int, preSkip: Int, inputRate: Int
    /// The sound's packets, in order (OpusHead and OpusTags left out).
    public var packets: [Data]
    /// How long it plays: the last granule position less the pre-skip, in 48 kHz samples.
    public var samples48k: Int64

    public struct Bad: Error, CustomStringConvertible { public let description: String }

    public init(_ data: Data) throws {
        let b = [UInt8](data)
        var i = 0, serial: UInt32?, partial = Data(), all: [Data] = [], last: Int64 = 0
        while i + 27 <= b.count {
            guard b[i] == 0x4F, b[i + 1] == 0x67, b[i + 2] == 0x67, b[i + 3] == 0x53, b[i + 4] == 0 else { throw Bad(description: "this recording isn't an Ogg file") }
            let n = Int(b[i + 26])
            guard i + 27 + n <= b.count else { break }
            let s = Ogg.u32(b, i + 14)
            let lacing = b[(i + 27)..<(i + 27 + n)]
            var at = i + 27 + n
            let size = lacing.reduce(0) { $0 + Int($1) }
            guard at + size <= b.count else { break } // a page cut off at the end: what came before still plays
            if serial == nil { serial = s }
            if s == serial {
                let g = Int64(bitPattern: Ogg.u64(b, i + 6))
                if g >= 0 { last = g }
                for l in lacing {
                    partial.append(contentsOf: b[at..<(at + Int(l))]); at += Int(l)
                    if l < 255 { all.append(partial); partial = Data() }
                }
            }
            i += 27 + n + size
        }
        guard all.count >= 2, all[0].starts(with: Data("OpusHead".utf8)), all[0].count >= 19 else { throw Bad(description: "this recording isn't Ogg Opus") }
        let h = [UInt8](all[0])
        channels = Int(h[9]); preSkip = Int(UInt16(h[10]) | UInt16(h[11]) << 8); inputRate = Int(Ogg.u32(h, 12))
        packets = Array(all.dropFirst(2))
        samples48k = max(last - Int64(preSkip), 0)
    }

    /// How many 48 kHz samples an Opus packet plays, from its TOC byte (RFC 6716, 3.1).
    public static func samples48k(_ packet: Data) -> Int {
        guard let toc = packet.first else { return 0 }
        let config = Int(toc >> 3)
        let frame: Int // 48 kHz samples in one frame
        switch config {
        case 0...11: frame = [480, 960, 1920, 2880][config % 4] // SILK: 10, 20, 40, 60 ms
        case 12...15: frame = [480, 960][config % 2] // hybrid: 10, 20 ms
        default: frame = [120, 240, 480, 960][config % 4] // CELT: 2.5, 5, 10, 20 ms
        }
        let frames: Int
        switch toc & 3 {
        case 0: frames = 1
        case 1, 2: frames = 2
        default: frames = packet.count > 1 ? Int(packet[packet.startIndex + 1] & 0x3F) : 0
        }
        return frame * frames
    }
}

enum Ogg {
    private static let table: [UInt32] = (0..<256).map { i -> UInt32 in
        var r = UInt32(i) << 24
        for _ in 0..<8 { r = r & 0x8000_0000 != 0 ? (r << 1) ^ 0x04C1_1DB7 : r << 1 }
        return r
    }

    /// Ogg's page checksum: CRC-32 with polynomial 0x04C11DB7, no reflection, starting at 0.
    static func crc(_ d: Data) -> UInt32 {
        var c: UInt32 = 0
        for byte in d { c = (c << 8) ^ table[Int(((c >> 24) & 0xFF) ^ UInt32(byte))] }
        return c
    }

    static func u32(_ b: [UInt8], _ i: Int) -> UInt32 { UInt32(b[i]) | UInt32(b[i + 1]) << 8 | UInt32(b[i + 2]) << 16 | UInt32(b[i + 3]) << 24 }
    static func u64(_ b: [UInt8], _ i: Int) -> UInt64 { UInt64(u32(b, i)) | UInt64(u32(b, i + 4)) << 32 }
}

private func le16(_ v: UInt16) -> Data { Data([UInt8(v & 0xFF), UInt8(v >> 8)]) }
private func le32(_ v: UInt32) -> Data { Data((0..<4).map { UInt8((v >> (8 * $0)) & 0xFF) }) }
private func le64(_ v: UInt64) -> Data { Data((0..<8).map { UInt8((v >> (8 * UInt64($0))) & 0xFF) }) }

extension Audire {
    /// The Summary of the filled-out Audire section of a note's Markdown text, as one plain paragraph ("" when it has none).
    public static func summary(_ noteText: String) -> String {
        guard let range = noteText.range(of: "<!-- styli:audire made=") else { return "" }
        let anyHead = try? NSRegularExpression(pattern: "^#{1,6}\\s+")
        let summaryHead = try? NSRegularExpression(pattern: "^#{1,6}\\s+summary\\b", options: [.caseInsensitive])
        let bullet = try? NSRegularExpression(pattern: "^[-*+]\\s+")
        let stamp = try? NSRegularExpression(pattern: "\\s*\\[\\d{1,2}:\\d{2}(?::\\d{2})?\\]\\([^)]*#t=\\d+[^)]*\\)")
        func has(_ re: NSRegularExpression?, _ s: String) -> Bool { re?.firstMatch(in: s, range: NSRange(location: 0, length: (s as NSString).length)) != nil }
        func strip(_ re: NSRegularExpression?, _ s: String) -> String { re?.stringByReplacingMatches(in: s, range: NSRange(location: 0, length: (s as NSString).length), withTemplate: "") ?? s }
        var out: [String] = []
        var inside = false
        for raw in noteText[range.lowerBound...].components(separatedBy: .newlines) {
            let line = raw.trimmingCharacters(in: .whitespaces)
            if line.hasPrefix("<!--") { if inside { break } else { continue } }
            if has(anyHead, line) { if inside { break }; inside = has(summaryHead, line); continue }
            guard inside, !line.isEmpty else { continue }
            let text = strip(stamp, strip(bullet, line)).replacingOccurrences(of: "**", with: "").trimmingCharacters(in: .whitespaces)
            if !text.isEmpty { out.append(text) }
        }
        return out.joined(separator: " ")
    }

    /// Pulls to-do items from the filled-out Audire section of a note's Markdown text.
    public static func actionItems(_ noteText: String) -> [String] {
        guard let range = noteText.range(of: "<!-- styli:audire made=") else { return [] }
        let section = String(noteText[range.lowerBound...])
        let headRe = try? NSRegularExpression(pattern: "^#{1,6}\\s+")
        let actionHeadRe = try? NSRegularExpression(pattern: "^#{1,6}\\s+(?:action items?|to-?dos?|next steps?|follow[- ]?ups?)\\b", options: [.caseInsensitive])
        let taskRe = try? NSRegularExpression(pattern: "^[-*+]\\s+\\[ \\]\\s+(.+)$")
        let bulletRe = try? NSRegularExpression(pattern: "^[-*+]\\s+(.+)$")
        let doneRe = try? NSRegularExpression(pattern: "^\\[[xX]\\]\\s+")
        let stampRe = try? NSRegularExpression(pattern: "(?:\\s*\\[\\d{1,2}:\\d{2}(?::\\d{2})?\\]\\([^)]*#t=\\d+[^)]*\\))+\\s*$")

        var out: [String] = []
        var seen = Set<String>()
        var inActions = false
        for raw in section.components(separatedBy: .newlines) {
            let line = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            if line.isEmpty || line.hasPrefix("<!--") { continue }
            let ns = line as NSString
            let full = NSRange(location: 0, length: ns.length)
            if headRe?.firstMatch(in: line, range: full) != nil {
                inActions = actionHeadRe?.firstMatch(in: line, range: full) != nil
                continue
            }
            var item: String?
            if let m = taskRe?.firstMatch(in: line, range: full), m.numberOfRanges > 1 {
                item = ns.substring(with: m.range(at: 1))
            } else if inActions, let m = bulletRe?.firstMatch(in: line, range: full), m.numberOfRanges > 1 {
                let b = ns.substring(with: m.range(at: 1))
                let bNs = b as NSString
                if doneRe?.firstMatch(in: b, range: NSRange(location: 0, length: bNs.length)) == nil { item = b }
            }
            guard var text = item else { continue }
            if let stampRe {
                text = stampRe.stringByReplacingMatches(in: text, range: NSRange(location: 0, length: (text as NSString).length), withTemplate: "")
            }
            text = text.trimmingCharacters(in: .whitespacesAndNewlines)
            if !text.isEmpty && seen.insert(text.lowercased()).inserted { out.append(text) }
        }
        return out
    }
}
