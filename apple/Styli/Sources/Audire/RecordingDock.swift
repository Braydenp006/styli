import StyliKit
import SwiftUI

/// Along the bottom of the app on every section while recording (RecordingBar in AudireScreen.kt): the red dot, the
/// time and the level, Pause and Stop, and under them the last few seconds as live transcription heard them (a guide:
/// the transcript is made at Stop). Nothing shows while not recording. A tap on it grows it into RecordingFullView: the
/// bar's glass and the full view's share `glassID` in `space`, so the one turns into the other.
struct RecordingDock: View {
    let space: Namespace.ID
    var morphs = true // false on the tabs not shown: one bar only may take part in the morph
    @ObservedObject private var rec = AudireRecorder.shared

    static let glassID = "recordingGlass"
    /// The grow and shrink: a spring with a little give, like Liquid Glass; none when the system asks for less motion.
    static func morph(_ calm: Bool) -> Animation { calm ? .easeInOut(duration: 0.2) : .spring(duration: 0.45, bounce: 0.18) }
    /// The shrink back into the bar: the same spring with no give, so the bar does not overshoot and flicker as it lands.
    static func fold(_ calm: Bool) -> Animation { calm ? .easeInOut(duration: 0.2) : .spring(duration: 0.4, bounce: 0) }

    private let shape = RoundedRectangle(cornerRadius: 22, style: .continuous)

    var body: some View {
        if rec.note != nil && !rec.expanded {
            RecordingDockContent()
                .background {
                    // Liquid glass, floating off the edges; the same glass as the full view's, so it grows into it.
                    if morphs { shape.fill(Color.clear).styGlass(in: shape).matchedGeometryEffect(id: Self.glassID, in: space) }
                    else { shape.fill(Color.clear).styGlass(in: shape) }
                }
                // Like the full view (AppShell): no fade, so the one glass never dips while it turns into the other.
                .padding(.horizontal, StySize.space3).padding(.bottom, StySize.space2)
                .transition(.identity)
        }
    }
}

/// What the recording bar holds, without its glass: the section bar grows it upward out of its own pill while recording.
/// A tap grows it into RecordingFullView (the full view's glass shares `RecordingDock.glassID` in its space).
struct RecordingDockContent: View {
    @EnvironmentObject private var core: CoreBridge
    @ObservedObject private var rec = AudireRecorder.shared
    private var calm: Bool { StyA11y.calm }

    var body: some View {
        if rec.note != nil && !rec.expanded {
            VStack(alignment: .leading, spacing: StySize.space1) {
                HStack(spacing: StySize.space3) {
                    Circle().fill(rec.paused ? Sty.inkMuted : Color.red).frame(width: 12, height: 12)
                    Text(rec.paused ? "Paused" : "Recording").font(StyType.bodyStrong).foregroundStyle(Sty.ink).lineLimit(1).fixedSize()
                    Text(Audire.clock(rec.elapsedMs)).font(StyType.ui).foregroundStyle(Sty.inkMuted).monospacedDigit().lineLimit(1).fixedSize()
                    GeometryReader { g in
                        ZStack(alignment: .leading) {
                            Capsule().fill(Sty.border)
                            Capsule().fill(Sty.honey).frame(width: g.size.width * CGFloat(rec.paused ? 0 : min(max(rec.level, 0), 1)))
                                .animation(styMotion(.linear(duration: 0.1)), value: rec.level)
                        }
                    }
                    .frame(height: 8)
                    .accessibilityHidden(true)
                    Button { rec.pause(!rec.paused) } label: { SteadyText(rec.paused ? "Resume" : "Pause", all: ["Resume", "Pause"]) }.buttonStyle(StyButtonStyle()).lineLimit(1).fixedSize()
                    Button("Stop") { withAnimation(RecordingDock.morph(calm)) { rec.stop(core) } }.buttonStyle(StyButtonStyle(primary: true)).lineLimit(1).fixedSize()
                }
                if !rec.liveText.isEmpty {
                    Text(Audire.lastWords(rec.liveText, 120)).font(StyType.caption).foregroundStyle(Sty.inkMuted)
                        .lineLimit(1).truncationMode(.head)
                        .accessibilityLabel("Heard: \(rec.liveText)")
                }
            }
            .padding(.horizontal, StySize.space4).padding(.vertical, StySize.space3)
            .frame(maxWidth: .infinity, alignment: .leading)
            .contentShape(Rectangle())
            .onTapGesture { withAnimation(RecordingDock.morph(calm)) { rec.expanded = true } }
            .accessibilityElement(children: .contain)
            .accessibilityLabel("Recording")
            .accessibilityAction(named: "Show full screen") { withAnimation(RecordingDock.morph(calm)) { rec.expanded = true } }
        }
    }
}
