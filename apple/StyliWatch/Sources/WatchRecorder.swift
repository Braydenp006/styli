import AVFoundation
import Foundation

/// Records a meeting on the watch: 16 kHz mono AAC to Application Support, metered for the level ring, and handed to
/// `WatchTransfer` when stopped. Pausing keeps one file, so the iPhone gets a single recording.
@MainActor
final class WatchRecorder: NSObject, ObservableObject {
    @Published private(set) var recording = false
    @Published private(set) var paused = false
    @Published private(set) var elapsedMs: Int64 = 0
    @Published private(set) var level: Float = 0
    @Published var problem: String?

    private var recorder: AVAudioRecorder?
    private var meter: Timer?
    private var recorded: TimeInterval = 0
    private var runningSince: Date?

    func start() {
        guard !recording else { return }
        problem = nil
        Task {
            let granted = await AVAudioApplication.requestRecordPermission()
            guard granted else {
                problem = "Microphone access is off. Turn it on in Settings."
                return
            }
            begin()
        }
    }

    func pause(_ p: Bool) {
        guard recording, paused != p, let recorder else { return }
        if p {
            if let since = runningSince { recorded += Date().timeIntervalSince(since) }
            runningSince = nil
            recorder.pause()
            level = 0
        } else {
            runningSince = Date()
            recorder.record()
        }
        paused = p
    }

    func stop() {
        guard let recorder else { return }
        let durationMs = Int64(elapsed * 1000)
        let url = recorder.url
        finish(recorder)
        if durationMs > 0, FileManager.default.fileExists(atPath: url.path) {
            WatchTransfer.shared.sendRecording(at: url, durationMs: durationMs)
        } else {
            try? FileManager.default.removeItem(at: url)
        }
        reset()
    }

    func discard() {
        guard let recorder else { return }
        let url = recorder.url
        finish(recorder)
        try? FileManager.default.removeItem(at: url)
        reset()
    }

    /// Debug/CI only: paints a screenshot state without touching the microphone (`-styliShots YES`).
    func applyShotState(_ state: String) {
        switch state {
        case "recording":
            recording = true
            paused = false
            elapsedMs = 84_000
            level = 0.72
            problem = nil
        default:
            recording = false
            paused = false
            elapsedMs = 0
            level = 0
            problem = nil
        }
    }

    private func begin() {
        do {
            let session = AVAudioSession.sharedInstance()
            try session.setCategory(.record, mode: .default)
            try session.setActive(true)

            let url = try Self.newRecordingURL()
            let settings: [String: Any] = [
                AVFormatIDKey: Int(kAudioFormatMPEG4AAC),
                AVSampleRateKey: 16_000.0,
                AVNumberOfChannelsKey: 1,
                AVEncoderBitRateKey: 24_000,
                AVEncoderAudioQualityKey: AVAudioQuality.medium.rawValue,
            ]
            let recorder = try AVAudioRecorder(url: url, settings: settings)
            recorder.isMeteringEnabled = true
            guard recorder.record() else {
                problem = "Recording could not start."
                return
            }
            self.recorder = recorder
            recorded = 0
            runningSince = Date()
            elapsedMs = 0
            level = 0
            paused = false
            recording = true
            startMetering()
        } catch {
            problem = "Recording could not start: \(error.localizedDescription)"
        }
    }

    /// Stops the recorder, the meter and the audio session; the caller decides what happens to the file.
    private func finish(_ recorder: AVAudioRecorder) {
        recorder.stop()
        meter?.invalidate()
        meter = nil
        self.recorder = nil
        try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
    }

    private func reset() {
        recorded = 0
        runningSince = nil
        recording = false
        paused = false
        elapsedMs = 0
        level = 0
    }

    private var elapsed: TimeInterval {
        recorded + (runningSince.map { Date().timeIntervalSince($0) } ?? 0)
    }

    private func startMetering() {
        meter?.invalidate()
        let timer = Timer(timeInterval: 0.15, repeats: true) { [weak self] _ in
            Task { @MainActor in self?.tick() }
        }
        RunLoop.main.add(timer, forMode: .common)
        meter = timer
    }

    private func tick() {
        guard let recorder, recording else { return }
        recorder.updateMeters()
        elapsedMs = Int64(elapsed * 1000)
        guard !paused else {
            level = 0
            return
        }
        let power = recorder.averagePower(forChannel: 0)
        guard power.isFinite else { return }
        // -60 dB…0 dB into 0…1, so the ring reads the room rather than the noise floor.
        let normalised = Float((Double(power) + 60) / 60)
        level = min(max(normalised, 0), 1)
    }

    private static func newRecordingURL() throws -> URL {
        let support = try FileManager.default.url(
            for: .applicationSupportDirectory,
            in: .userDomainMask,
            appropriateFor: nil,
            create: true
        )
        let folder = support.appendingPathComponent("watch-recordings", isDirectory: true)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let stamp = Int(Date().timeIntervalSince1970 * 1000)
        return folder.appendingPathComponent("\(stamp).m4a")
    }
}
