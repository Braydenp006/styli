import AVFoundation
import Foundation
import StyliKit

/// Copies the newest Audire recordings into the app group as .m4a files (the Opus in the notes is not something Messages
/// plays), with an index the iMessage app reads to send a recording together with its note.
@MainActor
enum SharedAudioSync {
    private static let maxClips = 20
    private static var running = false

    static func refresh(_ core: CoreBridge) async {
        guard !running, core.api != nil, let group = AppGroup.containerURL else { return }
        running = true
        defer { running = false }
        guard let json = try? await core.callSlow({ try $0.audireJSON() }), let list = (try? Audire.parseList(json))?.0 else { return }
        let fm = FileManager.default
        let dir = group.appendingPathComponent("shared-audio", isDirectory: true)
        try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
        var clips: [SharedClipEntry] = []
        for r in list.filter({ $0.hasAudio && $0.lengthMs > 0 }).sorted(by: { $0.made > $1.made }).prefix(maxClips) {
            let name = fileName(r)
            let dst = dir.appendingPathComponent(name)
            if !fm.fileExists(atPath: dst.path) {
                guard let src = try? await core.call({ try $0.recordingFile(r.note, audio: r.audio) }) else { continue }
                try? await offMain { try AudireAudio.encodeM4A(URL(fileURLWithPath: src), to: dst) }
            }
            guard fm.fileExists(atPath: dst.path) else { continue }
            clips.append(SharedClipEntry(id: r.id, title: r.title, notePath: r.path, file: name, lengthMs: r.lengthMs, madeMs: r.made))
        }
        try? AppGroupStore.save(SharedClipsIndex(clips: clips), filename: AppGroupStore.clipsIndexFile)
        // Recordings that left the list (deleted, or older than the newest few) leave the app group too.
        let kept = Set(clips.map(\.file))
        for f in (try? fm.contentsOfDirectory(atPath: dir.path)) ?? [] where !kept.contains(f) {
            try? fm.removeItem(at: dir.appendingPathComponent(f))
        }
    }

    /// A name that is the same each time for the same recording, safe as a file name.
    private static func fileName(_ r: AudireListed) -> String {
        let base = (r.note + "-" + r.audio).unicodeScalars.map { CharacterSet.alphanumerics.contains($0) ? Character($0) : "-" }
        return String(String(base).suffix(120)) + "-\(r.lengthMs).m4a"
    }
}

extension AudireAudio {
    /// The recording at [src] (Ogg Opus) written as AAC in an .m4a at [dst], the kind of file Messages plays.
    static func encodeM4A(_ src: URL, to dst: URL) throws {
        let fm = FileManager.default
        let raw = dst.deletingLastPathComponent().appendingPathComponent(".\(UUID().uuidString).raw")
        let tmp = dst.deletingLastPathComponent().appendingPathComponent(".\(UUID().uuidString).m4a")
        defer { try? fm.removeItem(at: raw); try? fm.removeItem(at: tmp) }
        try decode(src, toRaw: raw)
        let body = try Data(contentsOf: raw, options: .mappedIfSafe)
        guard let pcm = AVAudioFormat(commonFormat: .pcmFormatInt16, sampleRate: 16000, channels: 1, interleaved: true) else { return }
        do {
            let settings: [String: Any] = [AVFormatIDKey: kAudioFormatMPEG4AAC, AVSampleRateKey: 16000, AVNumberOfChannelsKey: 1, AVEncoderBitRateKey: 32000]
            let out = try AVAudioFile(forWriting: tmp, settings: settings, commonFormat: .pcmFormatInt16, interleaved: true)
            let total = body.count / 2
            let step = 16000
            var at = 0
            while at < total {
                let n = min(step, total - at)
                guard let buf = AVAudioPCMBuffer(pcmFormat: pcm, frameCapacity: AVAudioFrameCount(n)), let ch = buf.int16ChannelData else { break }
                buf.frameLength = AVAudioFrameCount(n)
                body.withUnsafeBytes { p in
                    guard let base = p.baseAddress else { return }
                    memcpy(ch[0], base.advanced(by: at * 2), n * 2)
                }
                try out.write(from: buf)
                at += n
            }
        } // the file is finished when `out` goes
        try? fm.removeItem(at: dst)
        try fm.moveItem(at: tmp, to: dst)
    }
}
