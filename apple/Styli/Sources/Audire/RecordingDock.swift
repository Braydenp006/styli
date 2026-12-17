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

    var body: some View {
        // A single row is a sleek pill; with the live words under it, a softer rounded card.
        let pillShape = RoundedRectangle(cornerRadius: rec.liveText.isEmpty ? 32 : 24, style: .continuous)
        if (rec.note != nil || rec.starting) && !rec.expanded {
            RecordingDockContent()
                .background {
                    // Liquid glass, floating off the edges; the same glass as the full view's, so it grows into it.
                    if morphs { pillShape.fill(Color.clear).styGlass(in: pillShape).matchedGeometryEffect(id: Self.glassID, in: space) }
                    else { pillShape.fill(Color.clear).styGlass(in: pillShape) }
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
        if (rec.note != nil || rec.starting) && !rec.expanded {
            VStack(alignment: .leading, spacing: StySize.space1) {
                if rec.starting {
                    RecordingSkeleton().transition(.opacity)
                } else {
                HStack(spacing: StySize.space2) {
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
                    .frame(minWidth: 32)
                    .accessibilityHidden(true)
                    Button { rec.pause(!rec.paused) } label: {
                        Image(systemName: rec.paused ? "play.fill" : "pause.fill").font(.system(size: 14, weight: .semibold))
                            .foregroundStyle(Sty.ink)
                            .frame(width: 34, height: 34).background(Sty.raise.opacity(0.75), in: Circle())
                            .frame(minWidth: StySize.touch, minHeight: StySize.touch).contentShape(Circle())
                    }
                    .buttonStyle(.plain).accessibilityLabel(rec.paused ? "Resume recording" : "Pause recording")
                    Button { withAnimation(RecordingDock.morph(calm)) { rec.stop(core) } } label: {
                        Image(systemName: "stop.fill").font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(Sty.onHoney)
                            .frame(width: 34, height: 34).background(Sty.honey, in: Circle())
                            .frame(minWidth: StySize.touch, minHeight: StySize.touch).contentShape(Circle())
                    }
                    .buttonStyle(.plain).accessibilityLabel("Stop recording")
                }
                }
                if !rec.liveText.isEmpty {
                    Text(Audire.lastWords(rec.liveText, 120)).font(StyType.caption).foregroundStyle(Sty.inkMuted)
                        .lineLimit(1).truncationMode(.head)
                        .accessibilityLabel("Heard: \(rec.liveText)")
                }
            }
            .padding(.horizontal, StySize.space3).padding(.vertical, StySize.space2)
            .frame(maxWidth: .infinity, alignment: .leading)
            .contentShape(Rectangle())
            .onTapGesture { withAnimation(RecordingDock.morph(calm)) { rec.expanded = true } }
            .accessibilityElement(children: .contain)
            .accessibilityLabel("Recording")
            .accessibilityAction(named: "Show full screen") { withAnimation(RecordingDock.morph(calm)) { rec.expanded = true } }
        }
    }
}

/// Vertical recording strip integrated into the iPad landscape left pill bar: dot, clock, vertical level bar, and icon
/// Pause/Stop buttons. Tapping it grows the pill into RecordingFullView.
struct RecordingDockVerticalContent: View {
    @EnvironmentObject private var core: CoreBridge
    @ObservedObject private var rec = AudireRecorder.shared
    private var calm: Bool { StyA11y.calm }

    var body: some View {
        if (rec.note != nil || rec.starting) && !rec.expanded {
            VStack(spacing: StySize.space2) {
                if rec.starting {
                    RecordingSkeleton(vertical: true).transition(.opacity)
                } else {
                Circle().fill(rec.paused ? Sty.inkMuted : Color.red).frame(width: 10, height: 10)
                Text(Audire.clock(rec.elapsedMs)).font(StyType.caption).foregroundStyle(Sty.inkMuted).monospacedDigit().lineLimit(1).minimumScaleFactor(0.75)
                GeometryReader { g in
                    ZStack(alignment: .bottom) {
                        Capsule().fill(Sty.border)
                        Capsule().fill(Sty.honey).frame(height: g.size.height * CGFloat(rec.paused ? 0 : min(max(rec.level, 0), 1)))
                            .animation(styMotion(.linear(duration: 0.1)), value: rec.level)
                    }
                }
                .frame(width: 6, height: 52)
                .accessibilityHidden(true)
                Button { rec.pause(!rec.paused) } label: {
                    Image(systemName: rec.paused ? "play.fill" : "pause.fill").font(.system(size: 14, weight: .semibold))
                        .foregroundStyle(Sty.ink)
                        .frame(width: 34, height: 34).background(Sty.raise.opacity(0.75), in: Circle())
                        .frame(minWidth: StySize.touch, minHeight: StySize.touch).contentShape(Circle())
                }
                .buttonStyle(.plain).accessibilityLabel(rec.paused ? "Resume recording" : "Pause recording")
                Button { withAnimation(RecordingDock.morph(calm)) { rec.stop(core) } } label: {
                    Image(systemName: "stop.fill").font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(Sty.onHoney)
                        .frame(width: 34, height: 34).background(Sty.honey, in: Circle())
                        .frame(minWidth: StySize.touch, minHeight: StySize.touch).contentShape(Circle())
                }
                .buttonStyle(.plain).accessibilityLabel("Stop recording")
                }
            }
            .padding(.vertical, StySize.space3).padding(.horizontal, StySize.space1)
            .frame(width: 64)
            .contentShape(Rectangle())
            .onTapGesture { withAnimation(RecordingDock.morph(calm)) { rec.expanded = true } }
            .accessibilityElement(children: .contain)
            .accessibilityLabel("Recording")
            .accessibilityAction(named: "Show full screen") { withAnimation(RecordingDock.morph(calm)) { rec.expanded = true } }
        }
    }
}

/// While the recorder comes up (RecordingSkeleton in AudireScreen.kt): a quiet pulsing stand-in for the row, so the
/// bar answers the tap at once instead of after the microphone and the note are ready.
struct RecordingSkeleton: View {
    var vertical = false
    @State private var lit = false
    private var calm: Bool { StyA11y.calm }

    var body: some View {
        Group {
            if vertical {
                VStack(spacing: StySize.space2) {
                    Circle().fill(Sty.raise).frame(width: 10, height: 10)
                    Capsule().fill(Sty.raise).frame(width: 40, height: 12)
                    Capsule().fill(Sty.raise).frame(width: 6, height: 52)
                    Circle().fill(Sty.raise).frame(width: 34, height: 34)
                    Circle().fill(Sty.raise).frame(width: 34, height: 34)
                }
            } else {
                HStack(spacing: StySize.space2) {
                    Circle().fill(Sty.raise).frame(width: 12, height: 12)
                    Capsule().fill(Sty.raise).frame(width: 84, height: 12)
                    GeometryReader { g in
                        ZStack(alignment: .leading) {
                            Capsule().fill(Sty.border)
                            Capsule().fill(Sty.raise).frame(width: g.size.width * 0.3)
                        }
                    }
                    .frame(height: 8).frame(minWidth: 32)
                    Circle().fill(Sty.raise).frame(width: 34, height: 34)
                    Circle().fill(Sty.raise).frame(width: 34, height: 34)
                }
            }
        }
        .opacity(lit ? 0.45 : 0.9)
        .onAppear {
            guard !calm else { return }
            withAnimation(.easeInOut(duration: 0.6).repeatForever(autoreverses: true)) { lit = true }
        }
        .accessibilityHidden(true) // the pill around it says "Recording"
    }
}
