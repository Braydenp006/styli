// UNTESTED: written on Linux, never compiled or run. Check AVFoundation's Opus encoder and decoder, and Speech's on-device
// recognition, the first time it is built on a Mac and tried on an iPad.

import AVFoundation
import Foundation
import Speech
import StyliKit
import Stylicore
import UIKit

/// A recording the person speaks a note into, rather than one of a meeting: kept beside the sound as speak.json, so one cut
/// off is still written up the next time.
struct Spoken: Codable {
    /// The template chosen for a new note, "" to let the AI pick.
    var template = ""
    /// Where in the note that is open it goes (the editor's speakHere, JSON), or nil for a note of its own.
    var place: String?
}

/// The Markdown editor that is open, which takes what was said into its note itself.
@MainActor
protocol SpokenEditor: AnyObject {
    var noteId: String? { get }
    func putSpoken(_ json: String, at place: String) async -> Bool
}

/// Audire's recorder on the iPad and iPhone (DESIGN.md, Audire), as android/.../AudireService.kt: the microphone goes to raw
/// sound (16 kHz, 16-bit, mono) in the app's own folder first, one folder per recording (Application Support/audire/<time>/).
/// The microphone waits for nothing else: the note is made while it already records.
/// When it stops, the sound is made into Ogg Opus, put in its note, transcribed on this device by Apple's speech recognizer,
/// and the transcript saved. The folder is removed only after all of that, so a recording cut off by a crash or the app
/// being closed is finished the next time ([leftovers]), never lost. Recording goes on with the screen locked (the app's
/// background audio mode).
@MainActor
final class AudireRecorder: ObservableObject {
    static let shared = AudireRecorder()

    /// The note being recorded into: nil when not recording, "" while its note is still being made.
    @Published private(set) var note: String?
    /// True from the tap on Record until the microphone is open: the pill shows its skeleton meanwhile.
    @Published private(set) var starting = false
    @Published private(set) var elapsedMs: Int64 = 0
    @Published private(set) var level: Float = 0
    @Published private(set) var paused = false
    /// Live transcription while recording, all of it so far (up to 20,000 characters): a guide for the recording bar
    /// and its full-screen view ("" until heard). The transcript kept is made from the whole recording at Stop.
    @Published private(set) var liveText = ""
    /// The recording shown full screen (RecordingFullView) rather than as the bar.
    @Published var expanded = false
    /// What went wrong last, in words, until shown.
    @Published var problem: String?
    /// Notes being saved or transcribed here, with how far.
    @Published private(set) var working: [String: String] = [:]
    /// Bumped when a recording was saved or transcribed, so the lists read again.
    @Published private(set) var changes = 0
    /// Notes whose recording has stopped and is being saved: the list shows a skeleton row for each until the note is in it.
    @Published private(set) var finishing: [String] = []

    /// The Markdown editor on screen, if one is.
    weak var editor: SpokenEditor?

    private var engine: AVAudioEngine?
    private var dir: URL?
    /// The note made for this recording at the start (when Record made one), so [attach] can send it to the trash.
    private var autoCreatedNote: String?
    /// Whether the note being recorded into was made for it: only then does Discard take the note away too.
    var madeNote: Bool { autoCreatedNote != nil || note == "" }
    private var making: Task<Void, Never>? // the note being made for the recording in hand
    private let capture = Capture()
    private let live = AudireLiveSpeech()
    private var jobs: Task<Void, Never>? // saving and transcribing, one recording at a time
    private var queued = Set<String>() // the folders waiting for that, so none is saved twice

    /// Whether the recording notice was read on this device, so Record needn't ask the core first.
    static var noticeSeen: Bool {
        get { UserDefaults.standard.bool(forKey: "styli.audire.noticeSeen") }
        set { UserDefaults.standard.set(newValue, forKey: "styli.audire.noticeSeen") }
    }

    private static let session = "note.txt", raw = "mic.raw", opus = "audio.opus", added = "added.txt", spoken = "speak.json"
    private nonisolated static let imports = "imports" // copies of the files being imported, each in a folder of its own

    private nonisolated static func root() throws -> URL {
        var d = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
            .appendingPathComponent("audire", isDirectory: true)
        try FileManager.default.createDirectory(at: d, withIntermediateDirectories: true)
        var v = URLResourceValues(); v.isExcludedFromBackup = true // recordings live in the notes; this is only the way there
        try? d.setResourceValues(v)
        return d
    }

    // MARK: Recording

    /// Shows the skeleton at once, before a caller's own checks (the recording notice) that take a core call: the tap on
    /// Record answers straight away. [start] follows, or [cancelStarting] if the person did not go on.
    func showStarting() { if note == nil { starting = true } }

    /// Takes the skeleton away again when Record was not followed by [start] (the notice was cancelled).
    func cancelStarting() { if note == nil && !launching { starting = false } }

    private var launching = false // start() is under way: a second tap while it comes up would start two recordings

    /// Starts recording into an existing note (`noteId`, or the one `find` looks up), or a new note in the Audire folder (or
    /// `into` inside Audire). With `speak`, what is said is written up as a note (or into that one) instead of kept as a meeting.
    func start(_ core: CoreBridge, into: String? = nil, noteId: String? = nil, find: (() async throws -> String)? = nil, speak: Spoken? = nil) async {
        guard note == nil, !launching else { return }
        launching = true
        defer { launching = false }
        starting = true // the pill shows its skeleton at once: the microphone takes a moment
        guard await AVAudioApplication.requestRecordPermission() else {
            starting = false
            problem = "Styli needs the microphone to record. Allow it in Settings, Styli."
            return
        }
        // Speech permission is asked for before the microphone starts, so its one prompt comes before the recording:
        // asked after the audio session was live, it could arrive mid-recording and hold the live words back.
        if SFSpeechRecognizer.authorizationStatus() == .notDetermined {
            await withCheckedContinuation { k in SFSpeechRecognizer.requestAuthorization { _ in k.resume() } }
        }
        var folder: URL?
        do {
            let d = try Self.root().appendingPathComponent(String(Int64(Date().timeIntervalSince1970 * 1000)), isDirectory: true)
            folder = d
            try FileManager.default.createDirectory(at: d, withIntermediateDirectories: true)
            if let speak { try JSONEncoder().encode(speak).write(to: d.appendingPathComponent(Self.spoken), options: .atomic) }
            // With no note yet: a recording cut off now still gets one, in its folder, from [finish].
            try Self.write(d, note: noteId ?? "", folder: into ?? "")
            let raw = d.appendingPathComponent(Self.raw), cap = capture, heard = live
            // Opening the microphone can take a good part of a second: off the main thread, so the skeleton keeps moving.
            let e = try await offMain {
                try Self.openMicrophone(raw, cap, heard) { [weak self] ms, lvl in
                    Task { @MainActor [weak self] in self?.elapsedMs = ms; self?.level = lvl }
                }
            }
            engine = e; dir = d; note = noteId ?? ""; autoCreatedNote = nil; elapsedMs = 0; level = 0; paused = false; liveText = ""; starting = false
            if noteId == nil { making = Task { await makeNote(d, core, find) } }
            GettingStarted.shared.complete(.record)
        } catch {
            starting = false
            problem = "Recording couldn't start: \(whyText(error, "the microphone couldn't be opened"))"
            capture.close()
            try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
            if let folder { try? FileManager.default.removeItem(at: folder) } // nothing was recorded
            return
        }
        // Getting the live words ready can take a moment too. When they can't be, the reason shows where they would.
        let d = dir
        let why = await live.start { [weak self] text in Task { @MainActor [weak self] in if self?.note != nil { self?.liveText = text } } }
        if let why, dir == d, note != nil { liveText = why }
    }

    private nonisolated static func openMicrophone(_ raw: URL, _ cap: Capture, _ heard: AudireLiveSpeech, _ report: @escaping (Int64, Float) -> Void) throws -> AVAudioEngine {
        let s = AVAudioSession.sharedInstance()
        Speed.mark("mic asked")
        try s.setCategory(.record, mode: .default, options: [.allowBluetooth])
        try s.setActive(true)
        let e = AVAudioEngine()
        let input = e.inputNode
        let from = input.outputFormat(forBus: 0)
        guard from.sampleRate > 0, from.channelCount > 0 else { throw IOException("The microphone couldn't be opened.") }
        try cap.open(raw, from: from, report: report)
        input.installTap(onBus: 0, bufferSize: 4096, format: from) { buf, _ in cap.take(buf); heard.take(buf) }
        e.prepare()
        try e.start()
        return e
    }

    /// The note and the folder written beside a recording: the note's id ("" until it is made), then where a new one goes.
    private static func write(_ d: URL, note: String, folder: String = "") throws {
        try "\(note)\n\(folder)".write(to: d.appendingPathComponent(session), atomically: true, encoding: .utf8)
    }

    /// What [write] wrote, or nil when the recording was thrown away.
    private static func read(_ d: URL) -> (note: String, folder: String)? {
        guard let s = try? String(contentsOf: d.appendingPathComponent(session), encoding: .utf8) else { return nil }
        let l = s.components(separatedBy: "\n").map { $0.trimmingCharacters(in: .whitespaces) }
        return (l[0], l.count > 1 ? l[1] : "")
    }

    /// Finds or makes the note of the recording in [d], which already runs. If it can't be done now, [finish] makes one.
    private func makeNote(_ d: URL, _ core: CoreBridge, _ find: (() async throws -> String)?) async {
        await core.opened()
        let into = Self.read(d)?.folder ?? ""
        var id = "", made = false
        if let find {
            id = (try? await find()) ?? ""
            if id.isEmpty, dir == d { problem = "That note isn't ready to record into yet, so this recording gets a note of its own." }
        }
        if id.isEmpty { id = (try? await core.callSlow { try $0.newRecording("", folder: into) }) ?? ""; made = true }
        guard !id.isEmpty else { return }
        if Self.read(d)?.note == "", (try? Self.write(d, note: id)) != nil {
            if dir == d { note = id; autoCreatedNote = made ? id : nil }
        } else if made { // attached to another note, or thrown away, meanwhile
            queue(core) { try await core.call { try $0.deleteEverywhere(id) } }
        }
    }

    /// The note being recorded into, once it is made.
    func noteId() async -> String? {
        await making?.value
        return note.flatMap { $0.isEmpty ? nil : $0 }
    }

    func pause(_ p: Bool) { capture.paused = p; live.paused = p; paused = p; if p { level = 0 } }

    /// Stops recording, then saves and transcribes it.
    func stop(_ core: CoreBridge) {
        let n = note, made = making
        guard let d = halt() else { return }
        queued.insert(d.path)
        let first = n.flatMap { $0.isEmpty ? nil : $0 } ?? d.path // the skeleton row's name, until the note is known
        finishing.insert(first, at: 0)
        queue(core) {
            var row = first
            defer { self.finishing.removeAll { $0 == row } }
            await made?.value
            if let id = Self.read(d)?.note, !id.isEmpty, let i = self.finishing.firstIndex(of: row) { self.finishing[i] = id; row = id }
            try await self.finish(d, core)
        }
    }

    /// Stops recording and throws it away, once the person has said so: the sound, never put in the note, is deleted, and
    /// the note made for it at the start goes to the trash (everywhere, like Delete everywhere), where it can be brought back.
    /// A note that was there before the recording stays.
    func discard(_ core: CoreBridge) {
        let made = autoCreatedNote // one still being made goes too, once it is ([makeNote])
        guard let d = halt() else { return }
        try? FileManager.default.removeItem(at: d) // only this recording's own folder; [leftovers] would otherwise save it
        guard let id = made else { return }
        queue(core) { try await core.call { try $0.deleteEverywhere(id) } }
    }

    /// Moves the recording in hand to another note, so Stop saves and transcribes it there: the session in its folder is
    /// rewritten first, so a crash before Stop finishes it in the right note. The note made for it at the start (when
    /// Record made one) goes to the trash, everywhere, where it can be brought back.
    func attach(to noteId: String, _ core: CoreBridge) {
        guard let d = dir, let previous = note, !noteId.isEmpty, noteId != previous else { return }
        do {
            try Self.write(d, note: noteId)
        } catch {
            problem = "Couldn't attach recording: \(whyText(error, "could not update session"))"
            return
        }
        note = noteId
        if let shell = autoCreatedNote, shell == previous {
            autoCreatedNote = nil
            queue(core) { try await core.call { try $0.deleteEverywhere(shell) } }
        }
    }

    /// Lets go of the microphone; the folder the recording is in, or nil when not recording.
    private func halt() -> URL? {
        guard engine != nil, let d = dir else { return nil }
        engine?.inputNode.removeTap(onBus: 0)
        engine?.stop()
        capture.close()
        live.stop()
        engine = nil // before the session goes: taken apart after it, the engine can wait on the audio system until iOS closes the app
        try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
        dir = nil; note = nil; making = nil; autoCreatedNote = nil; level = 0; paused = false; liveText = ""; expanded = false
        return d
    }

    // MARK: Saving and transcribing

    private func queue(_ core: CoreBridge, _ job: @escaping @MainActor () async throws -> Void) {
        let before = jobs
        jobs = Task { @MainActor in
            await before?.value
            await core.opened()
            // The work can carry on a little while the app is put away; a recording not finished then is finished next time.
            let bg = UIApplication.shared.beginBackgroundTask(withName: "Audire")
            defer { UIApplication.shared.endBackgroundTask(bg) }
            do { try await job() } catch { problem = whyText(error, "Something went wrong with the recording") }
            changes += 1
            core.coreDidChange()
        }
    }

    private func say(_ note: String, _ what: String?) { working[note] = what }

    /// CI's screenshot of a recording being saved (-styliAudireMaking YES): its skeleton row, with nothing behind it.
    func makingForShots() {
        if UserDefaults.standard.bool(forKey: "styliAudireMaking") && finishing.isEmpty { finishing = ["__shot__"] }
    }

    /// Something about the recordings changed outside the queue (a rename), so the Audire screens read them again.
    func noteChanged() { changes += 1 }

    /// Saves the recording in [d] into its note and transcribes it, then removes [d].
    private func finish(_ d: URL, _ core: CoreBridge) async throws {
        defer { queued.remove(d.path) }
        let fm = FileManager.default
        guard let written = Self.read(d) else { return }
        var id = written.note
        let raw = d.appendingPathComponent(Self.raw)
        let size = (try? fm.attributesOfItem(atPath: raw.path)[.size] as? Int64) ?? 0
        if size < Audire.minRawBytes { try? fm.removeItem(at: d); return } // nothing was said
        let addedFile = d.appendingPathComponent(Self.added)
        let audio: String
        if let lines = try? String(contentsOf: addedFile, encoding: .utf8).split(separator: "\n").map(String.init), lines.count >= 2 {
            id = lines[0]; audio = lines[1]
        } else {
            if id.isEmpty { // its note couldn't be made while it was recorded
                id = try await core.call { try $0.newRecording("", folder: written.folder) }
                try Self.write(d, note: id)
            }
            say(id, "Saving")
            defer { say(id, nil) }
            let opus = d.appendingPathComponent(Self.opus)
            try await offMain { try AudireAudio.encode(raw: raw, to: opus) }
            let path = opus.path
            do {
                let n = id
                audio = try await core.call { try $0.addRecordingFile(n, file: path) }
            } catch {
                // The note was deleted or became a notebook meanwhile: a new note in the Audire folder keeps the recording.
                id = try await core.call { try $0.newRecording("", folder: written.folder) }
                let n = id
                audio = try await core.call { try $0.addRecordingFile(n, file: path) }
            }
            try "\(id)\n\(audio)\n".write(to: addedFile, atomically: true, encoding: .utf8)
            try? fm.removeItem(at: opus)
            changes += 1 // in the note now: the list reads it, and its row keeps the skeleton while it is transcribed
        }
        if let b = try? Data(contentsOf: d.appendingPathComponent(Self.spoken)), let s = try? JSONDecoder().decode(Spoken.self, from: b) {
            try await writeUp(s, raw, id, audio, core)
        } else {
            try await transcribe(raw, id, audio, core)
        }
        try? fm.removeItem(at: d)
    }

    /// Transcribes what the person spoke and has it written up: as the note, or into the one they were in. The words are in
    /// the note either way, so a reader that fails only says why.
    private func writeUp(_ s: Spoken, _ raw: URL, _ id: String, _ audio: String, _ core: CoreBridge) async throws {
        say(id, "Transcribing")
        defer { say(id, nil) }
        let cues = try await AudireSpeech.transcribe(raw) { [weak self] p in Task { @MainActor in self?.say(id, "Transcribing \(p)%") } }
        let json = Audire.cuesJson(cues), rawPath = s.template == "Meeting" ? raw.path : "" // only a meeting has speakers to tell apart
        try await core.call { try $0.putWords(id, audio: audio, cuesJSON: json, rawPath: rawPath) }
        say(id, "Writing it up")
        guard let place = s.place else {
            do { try await core.callSlow { try $0.writeSpoken(id, audio: audio, kind: s.template, replace: false) } } catch { problem = whyText(error, "Your words are in the note, but they couldn't be written up") }
            return
        }
        let add: String
        do { add = try await core.callSlow { try $0.addSpoken(id, placeJSON: place, audio: audio) } } catch { problem = whyText(error, "What you said couldn't be added; the recording is in the note"); return }
        if let e = editor, e.noteId == id, await e.putSpoken(add, at: place) { return }
        // The note is not open any more (or the app was closed meanwhile): it goes at the note's end.
        struct Added: Decodable { var text: String; var why: String? }
        let a = try JSONDecoder().decode(Added.self, from: Data(add.utf8))
        try await core.call { try $0.appendSpoken(id, text: a.text) }
        if let why = a.why { problem = why }
    }

    /// Transcribes a recording already in a note (made elsewhere, or one whose transcribing failed).
    func transcribeAgain(_ id: String, _ audio: String, _ core: CoreBridge) {
        queue(core) {
            let file = try await core.call { try $0.recordingFile(id, audio: audio) }
            let tmp = FileManager.default.temporaryDirectory.appendingPathComponent("audire-again.raw")
            defer { try? FileManager.default.removeItem(at: tmp) }
            self.say(id, "Reading the recording")
            try await offMain { try AudireAudio.decode(URL(fileURLWithPath: file), toRaw: tmp) }
            try await self.transcribe(tmp, id, audio, core)
        }
    }

    /// Takes a recording the watch sent (WatchReceiver) as if it were made here: raw sound in a folder of its own, its note
    /// made, then the sound put in the note. The file in the watch inbox goes once the folder holds raw sound and note.
    func ingestWatchFile(_ audioURL: URL, _ core: CoreBridge) { ingest(audioURL, core) }

    /// Import audio files: each is copied into the app first (the person's own file is only read), then becomes a recording
    /// named after it, in [folder] inside Audire when one is open. A copy the app was closed on is taken up at the next start.
    func importFiles(_ urls: [URL], into folder: String?, _ core: CoreBridge) {
        Task { @MainActor in
            for url in urls {
                let name = url.lastPathComponent
                do {
                    let copy = try await offMain { () -> URL in
                        let scoped = url.startAccessingSecurityScopedResource()
                        defer { if scoped { url.stopAccessingSecurityScopedResource() } }
                        let d = try Self.root().appendingPathComponent(Self.imports, isDirectory: true)
                            .appendingPathComponent("\(Int64(Date().timeIntervalSince1970 * 1000))-\(UUID().uuidString.prefix(8))", isDirectory: true)
                        try FileManager.default.createDirectory(at: d, withIntermediateDirectories: true)
                        let to = d.appendingPathComponent(name)
                        let part = d.appendingPathComponent(".copying") // renamed once it is whole, so half a file is never taken for a recording
                        do { try FileManager.default.copyItem(at: url, to: part); try FileManager.default.moveItem(at: part, to: to) } catch { try? FileManager.default.removeItem(at: d); throw error }
                        return to
                    }
                    ingest(copy, core, imported: true, into: folder)
                } catch { problem = "“\(name)” couldn't be imported: \(whyText(error, "it couldn't be opened"))" }
            }
        }
    }

    /// An import is named after its file, and one that can't be read is let go of (the person has the original); a watch
    /// recording exists nowhere else, so it stays and is tried again at the next start.
    private func ingest(_ audio: URL, _ core: CoreBridge, imported: Bool = false, into folder: String? = nil) {
        guard !queued.contains(audio.path) else { return }
        queued.insert(audio.path)
        if imported { finishing.append(audio.path) } // its skeleton row, until its note is made
        let done = imported ? audio.deletingLastPathComponent() : audio
        queue(core) {
            defer { self.queued.remove(audio.path); self.finishing.removeAll { $0 == audio.path } }
            let fm = FileManager.default
            let d = try Self.root().appendingPathComponent("\(Int64(Date().timeIntervalSince1970 * 1000))", isDirectory: true)
            let raw = d.appendingPathComponent(Self.raw)
            do {
                try fm.createDirectory(at: d, withIntermediateDirectories: true)
                try await offMain { try AudireAudio.decodeAny(audio, toRaw: raw) }
                let size = (try? fm.attributesOfItem(atPath: raw.path)[.size] as? Int64) ?? 0
                if size < Audire.minRawBytes { throw IOException("there is no sound in it") }
            } catch {
                try? fm.removeItem(at: d)
                guard imported else { throw error }
                try? fm.removeItem(at: done)
                throw IOException("“\(audio.lastPathComponent)” couldn't be imported: \((error as? IOException)?.message ?? "this device can't read that kind of audio file")")
            }
            let id = try await core.call { c -> String in
                let id = try c.newRecording("", folder: folder ?? "")
                if imported { // named before its sound goes in, which takes the note's name; a name that can't be used keeps the date
                    let name = audio.deletingPathExtension().lastPathComponent
                    for n in 1..<20 where (try? c.renameNote(id, name: n == 1 ? name : "\(name) \(n)")) != nil { break }
                }
                return id
            }
            try Self.write(d, note: id)
            try? fm.removeItem(at: done) // in the folder now, and finished from it; nothing lost if this fails
            self.finishing.removeAll { $0 == audio.path }
            try await self.finish(d, core)
        }
    }

    private func transcribe(_ raw: URL, _ id: String, _ audio: String, _ core: CoreBridge) async throws {
        say(id, "Transcribing")
        defer { say(id, nil) }
        let cues = try await AudireSpeech.transcribe(raw) { [weak self] p in Task { @MainActor in self?.say(id, "Transcribing \(p)%") } }
        let json = Audire.cuesJson(cues), rawPath = raw.path
        if (try? await core.call({ $0.voiceModelJSON() }))?.contains("\"here\":true") == true { say(id, "Telling speakers apart") }
        _ = try await core.call { c -> Bool in
            var started = ObjCBool(false)
            try c.putTranscriptCues(id, audio: audio, cuesJSON: json, speaker: "", rawPath: rawPath, ret0_: &started)
            return started.boolValue
        }
    }

    /// Finishes recordings an earlier run left (cut off, or not yet saved). Call once the core is open.
    func leftovers(_ core: CoreBridge) {
        guard let r = try? Self.root() else { return }
        let imports = r.appendingPathComponent(Self.imports, isDirectory: true)
        for d in (try? FileManager.default.contentsOfDirectory(at: imports, includingPropertiesForKeys: nil)) ?? [] {
            if let f = try? FileManager.default.contentsOfDirectory(at: d, includingPropertiesForKeys: nil, options: .skipsHiddenFiles).first { ingest(f, core, imported: true) }
        }
        guard note == nil else { return }
        let dirs = ((try? FileManager.default.contentsOfDirectory(at: r, includingPropertiesForKeys: nil)) ?? []).sorted { $0.lastPathComponent < $1.lastPathComponent }
        // Only the folders named by their time are recordings: the watch's inbox and the imports wait beside them.
        for d in dirs where Int64(d.lastPathComponent) != nil && d != dir && !queued.contains(d.path) {
            if !FileManager.default.fileExists(atPath: d.appendingPathComponent(Self.session).path) { try? FileManager.default.removeItem(at: d); continue }
            queued.insert(d.path)
            queue(core) { try await self.finish(d, core) }
        }
    }
}

/// Takes the microphone's buffers on the audio thread, turns them into 16 kHz 16-bit mono and appends them to the raw file.
final class Capture: @unchecked Sendable {
    private let lock = NSLock()
    private var out: FileHandle?
    private var conv: AVAudioConverter?
    private let to = AVAudioFormat(commonFormat: .pcmFormatInt16, sampleRate: 16000, channels: 1, interleaved: true)!
    private var written: Int64 = 0
    private var lastFlush = Date()
    private var report: ((Int64, Float) -> Void)?
    var paused: Bool { get { lock.withLock { _paused } } set { lock.withLock { _paused = newValue } } }
    private var _paused = false

    func open(_ url: URL, from: AVAudioFormat, report: @escaping (Int64, Float) -> Void) throws {
        FileManager.default.createFile(atPath: url.path, contents: nil)
        let h = try FileHandle(forWritingTo: url)
        guard let c = AVAudioConverter(from: from, to: to) else { throw IOException("The microphone's sound couldn't be read.") }
        lock.withLock { out = h; conv = c; written = 0; _paused = false; self.report = report }
    }

    func take(_ buf: AVAudioPCMBuffer) {
        lock.lock(); defer { lock.unlock() }
        guard let out, let conv, !_paused else { return }
        let cap = AVAudioFrameCount(Double(buf.frameLength) * to.sampleRate / buf.format.sampleRate) + 32
        guard let o = AVAudioPCMBuffer(pcmFormat: to, frameCapacity: cap) else { return }
        var given = false
        var err: NSError?
        conv.convert(to: o, error: &err) { _, status in
            if given { status.pointee = .noDataNow; return nil }
            given = true; status.pointee = .haveData; return buf
        }
        guard err == nil, o.frameLength > 0, let p = o.int16ChannelData else { return }
        Speed.mark("mic heard")
        let n = Int(o.frameLength)
        let data = Data(bytes: p[0], count: n * 2)
        try? out.write(contentsOf: data)
        written += Int64(data.count)
        if Date().timeIntervalSince(lastFlush) > 1 { try? out.synchronize(); lastFlush = Date() } // at most a second lost to a crash
        let lvl = Audire.level(UnsafeBufferPointer(start: p[0], count: n))
        report?(Audire.rawMs(written), lvl)
    }

    func close() {
        lock.withLock {
            try? out?.synchronize(); try? out?.close()
            out = nil; conv = nil; report = nil
        }
    }
}

/// Live transcription while recording: Apple's recognizer on this device hears the microphone as it goes, for the
/// recording bar and its full-screen view. Only a guide: the transcript kept is made from the whole recording at Stop. A
/// recognition runs under a minute, so a new one starts every 50 seconds (and after a quiet spell ends one), carrying what
/// was heard over (up to 20,000 characters).
final class AudireLiveSpeech: @unchecked Sendable {
    private let lock = NSLock()
    private var rec: SFSpeechRecognizer?
    private var req: SFSpeechAudioBufferRecognitionRequest?
    private var task: SFSpeechRecognitionTask?
    private var began = Date()
    private var gen = 0 // which recognition is current, so an old one's late words are dropped
    private var carried = "" // the last words of the recognition before
    private var current = ""
    private var heard: (@Sendable (String) -> Void)?
    var paused: Bool { get { lock.withLock { _paused } } set { lock.withLock { _paused = newValue; if newValue { endLocked() } } } }
    private var _paused = false

    /// Starts hearing, if speech recognition is allowed and works on this device in this language. Returns a sentence
    /// saying why not when it can't (shown where the live words would be, instead of silence: live text "sometimes never
    /// showing" was this, gone unanswered).
    func start(heard: @escaping @Sendable (String) -> Void) async -> String? {
        let ok = await withCheckedContinuation { k in SFSpeechRecognizer.requestAuthorization { k.resume(returning: $0 == .authorized) } }
        guard ok else { return "Speech recognition isn't allowed, so the live words are off." }
        guard let r = SFSpeechRecognizer() ?? SFSpeechRecognizer(locale: Locale(identifier: "en-US")), r.supportsOnDeviceRecognition else {
            return "This device can't hear this language on its own, so the live words are off."
        }
        lock.withLock { rec = r; self.heard = heard; carried = ""; current = "" }
        return nil
    }

    /// Hears a buffer from the microphone (the audio thread).
    func take(_ buf: AVAudioPCMBuffer) {
        lock.lock(); defer { lock.unlock() }
        guard let rec, !_paused else { return }
        if req != nil, Date().timeIntervalSince(began) > 50 { endLocked() }
        if req == nil { beginLocked(rec) }
        req?.append(buf)
    }

    func stop() {
        lock.withLock { endLocked(); task?.cancel(); task = nil; rec = nil; heard = nil; _paused = false }
    }

    private func beginLocked(_ rec: SFSpeechRecognizer) {
        let r = SFSpeechAudioBufferRecognitionRequest()
        r.requiresOnDeviceRecognition = true
        r.shouldReportPartialResults = true
        r.addsPunctuation = true
        gen += 1
        let mine = gen
        req = r; began = Date()
        task = rec.recognitionTask(with: r) { [weak self] result, error in
            guard let self else { return }
            self.lock.lock()
            guard mine == self.gen else { self.lock.unlock(); return }
            if let result { self.current = result.bestTranscription.formattedString }
            let text = (self.carried + " " + self.current).trimmingCharacters(in: .whitespaces)
            if error != nil || result?.isFinal == true { self.endLocked() } // the next buffer starts a new one
            let say = self.heard
            self.lock.unlock()
            if result != nil { say?(Audire.lastWords(text, 20000)) }
        }
    }

    /// Ends the recognition in hand, keeping its last words to show before the next one's.
    private func endLocked() {
        guard let r = req else { return }
        r.endAudio()
        req = nil
        gen += 1 // its late words are not wanted: what it heard is carried
        carried = Audire.lastWords((carried + " " + current).trimmingCharacters(in: .whitespaces), 20000)
        current = ""
    }
}

/// Ogg Opus to and from raw sound, with Apple's own Opus encoder and decoder and StyliKit's Ogg pages.
enum AudireAudio {
    private static let pcm16k = AVAudioFormat(commonFormat: .pcmFormatInt16, sampleRate: 16000, channels: 1, interleaved: true)!

    private static func opusFormat(rate: Double, frames: UInt32, channels: UInt32 = 1) -> AVAudioFormat? {
        var d = AudioStreamBasicDescription(mSampleRate: rate, mFormatID: kAudioFormatOpus, mFormatFlags: 0, mBytesPerPacket: 0,
                                            mFramesPerPacket: frames, mBytesPerFrame: 0, mChannelsPerFrame: channels, mBitsPerChannel: 0, mReserved: 0)
        return AVAudioFormat(streamDescription: &d)
    }

    /// Raw 16 kHz 16-bit mono to Ogg Opus, mono, about 20 kbit/s (about 9 MB an hour), as every device writes it.
    static func encode(raw: URL, to out: URL) throws {
        guard let opus = opusFormat(rate: 16000, frames: 320), let conv = AVAudioConverter(from: pcm16k, to: opus) else { throw IOException("This device can't make Opus audio.") }
        conv.bitRate = 20000
        let input = try FileHandle(forReadingFrom: raw)
        defer { try? input.close() }
        let w = try OggOpusWriter(to: out, inputRate: 16000, preSkip: UInt16(clamping: max(conv.primeInfo.leadingFrames * 3, 312)))
        var ended = false
        let maxPacket = max(conv.maximumOutputPacketSize, 1500)
        while true {
            let buf = AVAudioCompressedBuffer(format: opus, packetCapacity: 50, maximumPacketSize: maxPacket)
            var err: NSError?
            let st = conv.convert(to: buf, error: &err) { want, status in
                if ended { status.pointee = .endOfStream; return nil }
                let frames = max(AVAudioFrameCount(want), 320) * 4
                let chunk = (try? input.read(upToCount: Int(frames) * 2)) ?? Data()
                if chunk.count < 2 { ended = true; status.pointee = .endOfStream; return nil }
                guard let b = AVAudioPCMBuffer(pcmFormat: pcm16k, frameCapacity: AVAudioFrameCount(chunk.count / 2)) else { status.pointee = .endOfStream; return nil }
                b.frameLength = AVAudioFrameCount(chunk.count / 2)
                chunk.withUnsafeBytes { src in b.int16ChannelData![0].update(from: src.bindMemory(to: Int16.self).baseAddress!, count: Int(b.frameLength)) }
                status.pointee = .haveData
                return b
            }
            if let err { throw IOException("The recording couldn't be made into Opus audio: \(err.localizedDescription)") }
            if let descs = buf.packetDescriptions {
                for i in 0..<Int(buf.packetCount) {
                    let d = descs[i]
                    let packet = Data(bytes: buf.data.advanced(by: Int(d.mStartOffset)), count: Int(d.mDataByteSize))
                    try w.add(packet, samples48k: OggOpusFile.samples48k(packet))
                }
            }
            if st == .endOfStream || st == .error || (buf.packetCount == 0 && ended) { break }
        }
        try w.finish()
    }

    /// Any sound file this device can read to raw 16 kHz 16-bit mono. Apple's reader doesn't know Ogg, so Opus goes through ours.
    static func decodeAny(_ file: URL, toRaw out: URL) throws {
        let h = try FileHandle(forReadingFrom: file)
        let ogg = try h.read(upToCount: 4) == Data("OggS".utf8)
        try? h.close()
        if ogg { try decode(file, toRaw: out) } else { try WatchReceiver.decodeToRaw(file, toRaw: out) }
    }

    /// Ogg Opus (from any device) to raw 16 kHz 16-bit mono, to transcribe or play.
    static func decode(_ file: URL, toRaw out: URL) throws {
        let f = try OggOpusFile(Data(contentsOf: file, options: .mappedIfSafe))
        guard f.channels >= 1, let opus = opusFormat(rate: 48000, frames: 960, channels: UInt32(f.channels)),
              let conv = AVAudioConverter(from: opus, to: pcm16k) else { throw IOException("This device can't read Opus audio.") }
        FileManager.default.createFile(atPath: out.path, contents: nil)
        let h = try FileHandle(forWritingTo: out)
        defer { try? h.close() }
        var next = 0
        var skip = f.preSkip / 3 // the encoder's delay, in 16 kHz samples
        let biggest = f.packets.map(\.count).max() ?? 1
        while true {
            guard let o = AVAudioPCMBuffer(pcmFormat: pcm16k, frameCapacity: 16000) else { break }
            var err: NSError?
            let st = conv.convert(to: o, error: &err) { _, status in
                guard next < f.packets.count else { status.pointee = .endOfStream; return nil }
                let p = f.packets[next]; next += 1
                let b = AVAudioCompressedBuffer(format: opus, packetCapacity: 1, maximumPacketSize: max(biggest, 1))
                p.withUnsafeBytes { b.data.copyMemory(from: $0.baseAddress!, byteCount: p.count) }
                b.packetDescriptions?[0] = AudioStreamPacketDescription(mStartOffset: 0, mVariableFramesInPacket: 0, mDataByteSize: UInt32(p.count))
                b.packetCount = 1
                b.byteLength = UInt32(p.count)
                status.pointee = .haveData
                return b
            }
            if let err { throw IOException("The recording couldn't be read: \(err.localizedDescription)") }
            if o.frameLength > 0, let s = o.int16ChannelData {
                let n = Int(o.frameLength), drop = min(skip, n)
                skip -= drop
                if n > drop { try h.write(contentsOf: Data(bytes: s[0].advanced(by: drop), count: (n - drop) * 2)) }
            }
            if st == .endOfStream || st == .error { break }
        }
    }
}

/// Apple's speech recognizer, on this device only (nothing leaves it), over a long recording in pieces of under a minute,
/// each cut at a quiet moment.
enum AudireSpeech {
    static func transcribe(_ raw: URL, progress: @escaping @Sendable (Int) -> Void) async throws -> [AudireCue] {
        let ok = await withCheckedContinuation { k in SFSpeechRecognizer.requestAuthorization { k.resume(returning: $0 == .authorized) } }
        guard ok else { throw IOException("Styli needs speech recognition to transcribe. Allow it in Settings, Styli.") }
        guard let rec = SFSpeechRecognizer() ?? SFSpeechRecognizer(locale: Locale(identifier: "en-US")), rec.supportsOnDeviceRecognition else {
            throw IOException("This device can't transcribe on its own in this language yet. The recording is kept in its note.")
        }
        let data = try Data(contentsOf: raw, options: .mappedIfSafe)
        let samples: [Int16] = data.withUnsafeBytes { Array($0.bindMemory(to: Int16.self)) }
        // Short pieces, cut where it is quietest: the recognizer is asked about each on its own, so one that goes wrong loses
        // little, and none runs past the length it hears best.
        let rate = 16000, piece = 20 * rate
        var out: [AudireCue] = []
        var at = 0
        while at < samples.count {
            var end = min(at + piece, samples.count)
            if end < samples.count { end = samples.withUnsafeBufferPointer { Audire.quietest($0, from: end - 4 * rate, to: end) } }
            if end <= at { end = min(at + piece, samples.count) }
            let words = try await hear(rec, samples[at..<end])
            out += Audire.cues(words, offsetMs: Int64(at) * 1000 / Int64(rate))
            at = end
            progress(Int(Int64(at) * 100 / Int64(max(samples.count, 1))))
        }
        return out
    }

    private static func hear(_ rec: SFSpeechRecognizer, _ s: ArraySlice<Int16>) async throws -> [Audire.Heard] {
        let fmt = AVAudioFormat(commonFormat: .pcmFormatFloat32, sampleRate: 16000, channels: 1, interleaved: false)!
        guard let buf = AVAudioPCMBuffer(pcmFormat: fmt, frameCapacity: AVAudioFrameCount(s.count)) else { return [] }
        buf.frameLength = AVAudioFrameCount(s.count)
        let f = buf.floatChannelData![0]
        for (i, v) in s.enumerated() { f[i] = Float(v) / 32768 }
        let req = SFSpeechAudioBufferRecognitionRequest()
        req.requiresOnDeviceRecognition = true
        // On the device the recognizer starts over after each pause: its final answer holds only what was said after the
        // last one, and the rest comes in the answers before it, each ending an utterance (they carry metadata). So every
        // such answer is kept, not only the last: a long recording otherwise kept one line in every piece (Dec 21).
        req.shouldReportPartialResults = true
        req.addsPunctuation = true
        req.append(buf)
        req.endAudio()
        return try await withCheckedThrowingContinuation { k in
            var done = false
            var kept: [Audire.Heard] = [] // the utterances heard to the end
            var keptLast: [Audire.Heard] = [] // the last of them, which the final answer often repeats
            var hearing: [Audire.Heard] = [] // the utterance being heard now
            func keep(_ u: [Audire.Heard]) {
                guard !u.isEmpty, u.map(\.text) != keptLast.map(\.text) else { return }
                kept += u; keptLast = u
            }
            _ = rec.recognitionTask(with: req) { result, error in
                if done { return }
                if let result {
                    let heard = result.bestTranscription.segments.map { Audire.Heard($0.substring, $0.timestamp, $0.duration) }
                    if result.isFinal || result.speechRecognitionMetadata != nil { keep(heard); hearing = [] } else { hearing = heard }
                    if result.isFinal {
                        done = true
                        k.resume(returning: kept.sorted { $0.at < $1.at })
                    }
                } else if let error {
                    done = true
                    keep(hearing) // what was heard before it stopped is still worth keeping
                    // "No speech detected" is a quiet piece, not a failure.
                    if (error as NSError).code == 1110 || !kept.isEmpty { k.resume(returning: kept.sorted { $0.at < $1.at }) }
                    else { k.resume(throwing: IOException("Transcribing stopped: \(error.localizedDescription)")) }
                }
            }
        }
    }
}
