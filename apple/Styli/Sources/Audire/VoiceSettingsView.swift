import AVFoundation
import StyliKit
import SwiftUI

/// Settings, On-device AI, "Your voice": the voice model that tells Audire's speakers apart (Speaker 1, Speaker 2…),
/// and "Remember my voice", which keeps a voiceprint so the person's own lines show as You (core/mobile/voiceprint.go).
/// Only the voiceprint is kept, on this device; the recording of the sentence is deleted once it is read.
/// As VoiceSettings.kt on the tablet.
struct VoiceSettingsView: View {
    @EnvironmentObject private var core: CoreBridge
    @State private var model = false
    @State private var voice = false
    @State private var busy: String?
    @State private var reading = false
    @State private var left = 0
    @State private var toast: String?

    static let sentence = "I'm reading this so Styli knows my voice. In meetings I take notes, ask a few questions, and read back what we decided before we finish."
    static let seconds = 10

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            Text("Your voice").font(StyType.heading).foregroundStyle(Sty.ink)
            if let toast { Note(text: toast) }
            if !model {
                Note(text: "Audire can tell the people in a recording apart, as Speaker 1, Speaker 2 and so on, on this device. It needs the CAM++ voice model, run by sherpa-onnx, about 30 MB.")
                Button(busy == "Downloading" ? "Downloading…" : "Download voice model") {
                    busy = "Downloading"
                    Task {
                        do { try await core.call { try $0.downloadVoiceModel() } } catch { toast = whyText(error, "the voice model could not be downloaded") }
                        busy = nil
                        await reload()
                    }
                }
                .buttonStyle(StyButtonStyle(primary: true)).disabled(busy != nil)
            } else {
                Note(text: voice ? "Audire tells speakers apart on this device with the CAM++ voice model, and knows your voice: your lines show as You."
                    : "Audire tells speakers apart on this device with the CAM++ voice model. Read a sentence aloud once and your own lines will show as You. Only a voiceprint is kept, on this device; the recording is deleted.")
                HStack(spacing: StySize.space2) {
                    if voice {
                        Button("Forget my voice") {
                            Task {
                                do { try await core.call { try $0.deleteVoiceprint() }; toast = "Your voice is forgotten on this device." } catch { toast = whyText(error, "your voice could not be forgotten") }
                                await reload()
                            }
                        }.buttonStyle(StyButtonStyle())
                    } else {
                        Button("Remember my voice") { reading = true }.buttonStyle(StyButtonStyle(primary: true))
                    }
                    Button("Remove voice model") {
                        Task {
                            do { try await core.call { try $0.deleteVoiceModel() } } catch { toast = whyText(error, "the voice model could not be removed") }
                            await reload()
                        }
                    }.buttonStyle(StyButtonStyle()).disabled(busy != nil)
                }
            }
        }
        .styCard()
        .task { await reload() }
        .sheet(isPresented: $reading) { readSheet.presentationDetents([.medium]).interactiveDismissDisabled(busy != nil) }
    }

    private var readSheet: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            Text("Remember my voice").font(StyType.heading).foregroundStyle(Sty.ink)
            Text(busy == nil ? "Tap Start, then read this aloud in your normal voice:" : left > 0 ? "Listening… \(left) s" : "Remembering…")
                .font(StyType.body).foregroundStyle(Sty.inkMuted)
            Text(Self.sentence).font(StyType.heading).foregroundStyle(Sty.ink).fixedSize(horizontal: false, vertical: true)
            HStack(spacing: StySize.space2) {
                Button("Start") { Task { await listen() } }.buttonStyle(StyButtonStyle(primary: true))
                Button("Cancel") { reading = false }.buttonStyle(StyButtonStyle())
            }.disabled(busy != nil)
            Spacer()
        }
        .padding(StySize.space4)
    }

    private func reload() async {
        model = ((try? await core.call { $0.voiceModelJSON() }) ?? "").contains("\"here\":true")
        voice = (try? await core.call { $0.hasVoiceprint() }) ?? false
    }

    private func listen() async {
        guard await AVAudioApplication.requestRecordPermission() else {
            toast = "Styli needs the microphone to hear your voice. Allow it in Settings, Styli."
            return
        }
        busy = "Listening"
        let raw = FileManager.default.temporaryDirectory.appendingPathComponent("my-voice.raw")
        defer { try? FileManager.default.removeItem(at: raw) }
        do {
            try await record(raw)
            left = 0
            let path = raw.path
            try await core.call { try $0.enrollVoice(path) }
            toast = "Your voice is remembered on this device. Your lines will show as You."
        } catch {
            toast = whyText(error, "your voice could not be remembered")
        }
        busy = nil; reading = false
        await reload()
    }

    /// Records the seconds of the microphone into raw as 16 kHz, 16-bit, mono PCM, through Audire's own capture.
    private func record(_ raw: URL) async throws {
        let s = AVAudioSession.sharedInstance()
        try s.setCategory(.record, mode: .default, options: [.allowBluetooth])
        try s.setActive(true)
        defer { try? s.setActive(false, options: .notifyOthersOnDeactivation) }
        let e = AVAudioEngine(), cap = Capture()
        let from = e.inputNode.outputFormat(forBus: 0)
        guard from.sampleRate > 0, from.channelCount > 0 else { throw IOException("The microphone couldn't be opened.") }
        try cap.open(raw, from: from) { _, _ in }
        e.inputNode.installTap(onBus: 0, bufferSize: 4096, format: from) { buf, _ in cap.take(buf) }
        defer { e.inputNode.removeTap(onBus: 0); e.stop(); cap.close() }
        e.prepare()
        try e.start()
        for n in stride(from: Self.seconds, to: 0, by: -1) {
            left = n
            try await Task.sleep(for: .seconds(1))
        }
    }
}
