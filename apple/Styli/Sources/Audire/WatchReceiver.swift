// UNTESTED: written on Linux, never compiled or run. Check WCSession's file transfer and the audio conversion the first
// time it is built on a Mac with a paired Apple Watch.

import AVFoundation
import Foundation
import StyliKit
import WatchConnectivity

/// Takes the recordings the Apple Watch sends (WatchConnectivity) and hands them to Audire's recorder. WatchConnectivity
/// deletes the file it hands over as soon as the callback returns, so each one is copied into the app's own inbox first
/// (Application Support/audire/watch-inbox/), there to wait until the core is open and has taken it into a note.
@MainActor
final class WatchReceiver: NSObject, WCSessionDelegate {
    static let shared = WatchReceiver()

    private weak var core: CoreBridge?
    private var activated = false

    /// Starts listening for the watch's recordings and takes the ones already waiting. Call once the core is open.
    func start(core: CoreBridge?) {
        self.core = core
        if WCSession.isSupported(), !activated {
            activated = true
            WCSession.default.delegate = self
            WCSession.default.activate()
        }
        if core?.api != nil { drainInbox() }
    }

    /// Where the watch's recordings wait. Kept out of the backup: they are only on their way into a note.
    nonisolated static func inboxDir() throws -> URL {
        var d = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
            .appendingPathComponent("audire", isDirectory: true)
            .appendingPathComponent("watch-inbox", isDirectory: true)
        try FileManager.default.createDirectory(at: d, withIntermediateDirectories: true)
        var v = URLResourceValues(); v.isExcludedFromBackup = true
        try? d.setResourceValues(v)
        return d
    }

    /// A recording arrived from the watch: copied here, synchronously, because WatchConnectivity removes the original as
    /// soon as this returns.
    nonisolated func session(_ session: WCSession, didReceive file: WCSessionFile) {
        guard let dir = try? Self.inboxDir() else { return }
        let stamp = Int64(Date().timeIntervalSince1970 * 1000)
        let dst = dir.appendingPathComponent("\(stamp)-\(UUID().uuidString.prefix(8)).m4a")
        try? FileManager.default.copyItem(at: file.fileURL, to: dst)
        Task { @MainActor in self.drainInbox() }
    }

    // MARK: WCSessionDelegate

    nonisolated func session(_ session: WCSession, activationDidCompleteWith activationState: WCSessionActivationState, error: Error?) {}

    nonisolated func sessionDidBecomeInactive(_ session: WCSession) {}

    nonisolated func sessionDidDeactivate(_ session: WCSession) { session.activate() }

    /// Gives each recording waiting in the inbox to the recorder, oldest first (ingestWatchFile queues them one at a time).
    func drainInbox() {
        guard let core, core.api != nil, let dir = try? Self.inboxDir(),
              let files = try? FileManager.default.contentsOfDirectory(at: dir, includingPropertiesForKeys: nil) else { return }
        let waiting = files.filter { $0.pathExtension.lowercased() == "m4a" }.sorted { $0.lastPathComponent < $1.lastPathComponent }
        for url in waiting { AudireRecorder.shared.ingestWatchFile(url, core) }
    }

    /// Converts a recording into raw sound (16 kHz, 16-bit, mono), as [AudireRecorder]'s own microphone recordings are.
    nonisolated static func decodeToRaw(_ src: URL, toRaw dst: URL) throws {
        let file = try AVAudioFile(forReading: src)
        let from = file.processingFormat
        let to = AVAudioFormat(commonFormat: .pcmFormatInt16, sampleRate: 16000, channels: 1, interleaved: true)!
        guard let conv = AVAudioConverter(from: from, to: to) else { throw IOException("The watch's recording couldn't be read.") }
        FileManager.default.createFile(atPath: dst.path, contents: nil)
        let out = try FileHandle(forWritingTo: dst)
        defer { try? out.close() }
        let frames: AVAudioFrameCount = 8192
        let capacity = AVAudioFrameCount((Double(frames) * to.sampleRate / from.sampleRate).rounded(.up)) + 64
        guard let inBuf = AVAudioPCMBuffer(pcmFormat: from, frameCapacity: frames),
              let outBuf = AVAudioPCMBuffer(pcmFormat: to, frameCapacity: capacity) else {
            throw IOException("The watch's recording couldn't be read.")
        }
        // One turn of the converter: takes [input], or signals endOfStream when nil, and writes what came out.
        func turn(_ input: AVAudioPCMBuffer?) throws -> AVAudioConverterOutputStatus {
            outBuf.frameLength = 0
            var once = false
            var err: NSError?
            let status = conv.convert(to: outBuf, error: &err) { _, state in
                guard let input else { state.pointee = .endOfStream; return nil }
                if once { state.pointee = .noDataNow; return nil }
                once = true
                state.pointee = .haveData
                return input
            }
            if let err { throw err }
            if status == .error { throw IOException("The watch's recording couldn't be read.") }
            if outBuf.frameLength > 0, let p = outBuf.int16ChannelData?[0] {
                try out.write(contentsOf: Data(bytes: p, count: Int(outBuf.frameLength) * MemoryLayout<Int16>.size))
            }
            return status
        }
        while file.framePosition < file.length {
            inBuf.frameLength = 0
            try file.read(into: inBuf, frameCount: frames)
            if inBuf.frameLength == 0 { break }
            _ = try turn(inBuf)
        }
        while try turn(nil) == .haveData {} // flush what the converter still held back
    }
}
