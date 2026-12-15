import StyliKit
import SwiftUI

/// Along the bottom of the app on every section while recording (RecordingBar in AudireScreen.kt): the red dot, the
/// time and the level, Pause and Stop, and under them the last few seconds as live transcription heard them (a guide:
/// the transcript is made at Stop). Nothing shows while not recording.
struct RecordingDock: View {
    @EnvironmentObject private var core: CoreBridge
    @ObservedObject private var rec = AudireRecorder.shared

    var body: some View {
        if rec.note != nil {
            VStack(alignment: .leading, spacing: StySize.space1) {
                HStack(spacing: StySize.space3) {
                    Circle().fill(rec.paused ? Sty.inkMuted : Color.red).frame(width: 12, height: 12)
                    Text(rec.paused ? "Paused" : "Recording").font(StyType.bodyStrong).foregroundStyle(Sty.ink).lineLimit(1).fixedSize()
                    Text(Audire.clock(rec.elapsedMs)).font(StyType.ui).foregroundStyle(Sty.inkMuted).monospacedDigit().lineLimit(1).fixedSize()
                    GeometryReader { g in
                        ZStack(alignment: .leading) {
                            Capsule().fill(Sty.border)
                            Capsule().fill(Sty.honey).frame(width: g.size.width * CGFloat(rec.paused ? 0 : min(max(rec.level, 0), 1)))
                                .animation(.linear(duration: 0.1), value: rec.level)
                        }
                    }
                    .frame(height: 8)
                    .accessibilityHidden(true)
                    Button { rec.pause(!rec.paused) } label: { SteadyText(rec.paused ? "Resume" : "Pause", all: ["Resume", "Pause"]) }.buttonStyle(StyButtonStyle()).lineLimit(1).fixedSize()
                    Button("Stop") { rec.stop(core) }.buttonStyle(StyButtonStyle(primary: true)).lineLimit(1).fixedSize()
                }
                if !rec.liveText.isEmpty {
                    Text(Audire.lastWords(rec.liveText, 120)).font(StyType.caption).foregroundStyle(Sty.inkMuted)
                        .lineLimit(1).truncationMode(.head)
                        .accessibilityLabel("Heard: \(rec.liveText)")
                }
            }
            .padding(.horizontal, StySize.space4).padding(.vertical, StySize.space3)
            .frame(maxWidth: .infinity, alignment: .leading)
            .styGlass(in: RoundedRectangle(cornerRadius: 22, style: .continuous)) // liquid glass, floating off the edges
            .padding(.horizontal, StySize.space3).padding(.bottom, StySize.space2)
            .accessibilityElement(children: .contain)
            .accessibilityLabel("Recording")
        }
    }
}
