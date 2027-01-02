import StyliKit
import SwiftUI

/// The recording bar's shared look and motion (RecordingBar in AudireScreen.kt). The bar itself lives in the section
/// pill (RecordingDockContent, RecordingDockVerticalContent below); a note or the Markdown editor open shows RecordingMic
/// at the top right instead (AppShell), which grows into RecordingFullView.
enum RecordingDock {
    static let glassID = "recordingGlass"
    /// The grow and shrink: a spring with a little give, like Liquid Glass; none when the system asks for less motion.
    static func morph(_ calm: Bool) -> Animation { calm ? .easeInOut(duration: 0.2) : .spring(duration: 0.45, bounce: 0.18) }
    /// The shrink back into the bar: the same spring with no give, so the bar does not overshoot and flicker as it lands.
    static func fold(_ calm: Bool) -> Animation { calm ? .easeInOut(duration: 0.2) : .spring(duration: 0.4, bounce: 0) }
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
                            .frame(width: 34, height: 34).stySoft(in: StyShape.md, fill: Sty.raise, edge: Sty.borderStrong, sunk: false)
                            .frame(minWidth: StySize.touch, minHeight: StySize.touch).contentShape(Rectangle())
                    }
                    .buttonStyle(.plain).accessibilityLabel(rec.paused ? "Resume recording" : "Pause recording")
                    Button { withAnimation(RecordingDock.morph(calm)) { rec.stop(core) } } label: {
                        Image(systemName: "stop.fill").font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(Sty.onHoney)
                            .frame(width: 34, height: 34).background(Sty.honey, in: StyShape.md)
                            .frame(minWidth: StySize.touch, minHeight: StySize.touch).contentShape(Rectangle())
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

/// Vertical recording strip integrated into the iPad landscape left pill bar: the pill grows upward, the strip sitting
/// over the tabs (never a panel out to the side of the bar). Dot, clock, vertical level bar, and icon Pause/Stop
/// buttons, all in the pill's own width. Tapping it grows the pill into RecordingFullView.
struct RecordingDockVerticalContent: View {
    @EnvironmentObject private var core: CoreBridge
    @ObservedObject private var rec = AudireRecorder.shared
    private var calm: Bool { StyA11y.calm }

    var body: some View {
        if (rec.note != nil || rec.starting) && !rec.expanded {
            VStack(spacing: StySize.space2) {
                if rec.starting {
                    RecordingSkeleton(kind: .standing).transition(.opacity)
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
                        .frame(width: 34, height: 34).stySoft(in: StyShape.md, fill: Sty.raise, edge: Sty.borderStrong, sunk: false)
                        .frame(minWidth: StySize.touch, minHeight: StySize.touch).contentShape(Rectangle())
                }
                .buttonStyle(.plain).accessibilityLabel(rec.paused ? "Resume recording" : "Pause recording")
                Button { withAnimation(RecordingDock.morph(calm)) { rec.stop(core) } } label: {
                    Image(systemName: "stop.fill").font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(Sty.onHoney)
                        .frame(width: 34, height: 34).background(Sty.honey, in: StyShape.md)
                        .frame(minWidth: StySize.touch, minHeight: StySize.touch).contentShape(Rectangle())
                }
                .buttonStyle(.plain).accessibilityLabel("Stop recording")
                }
            }
            .padding(.vertical, StySize.space3).padding(.horizontal, StySize.space1)
            .frame(width: 44)
            .contentShape(Rectangle())
            .onTapGesture { withAnimation(RecordingDock.morph(calm)) { rec.expanded = true } }
            .accessibilityElement(children: .contain)
            .accessibilityLabel("Recording")
            .accessibilityAction(named: "Show full screen") { withAnimation(RecordingDock.morph(calm)) { rec.expanded = true } }
        }
    }
}

/// While the recorder comes up (RecordingSkeleton in AudireScreen.kt): the row it will be, with grey bars for its words and
/// empty buttons, so the bar answers the tap at once and nothing moves when the microphone and the note are ready.
struct RecordingSkeleton: View {
    enum Kind { case row, standing, popover }
    var kind = Kind.row

    var body: some View {
        Group {
            switch kind {
            case .row:
                HStack(spacing: StySize.space2) {
                    Circle().fill(Sty.borderStrong).frame(width: 12, height: 12)
                    words("Recording", StyType.bodyStrong)
                    words("0:00", StyType.ui)
                    Capsule().fill(Sty.border).frame(height: 8).frame(minWidth: 32)
                    button(34, StySize.touch); button(34, StySize.touch)
                }
            case .standing:
                VStack(spacing: StySize.space2) {
                    Circle().fill(Sty.borderStrong).frame(width: 10, height: 10)
                    words("0:00", StyType.caption)
                    Capsule().fill(Sty.border).frame(width: 6, height: 52)
                    button(34, StySize.touch); button(34, StySize.touch)
                }
            case .popover:
                HStack(spacing: StySize.space2) {
                    button(36, 36); button(36, 36)
                    HStack(spacing: 5) {
                        Circle().fill(Sty.borderStrong).frame(width: 8, height: 8)
                        words("0:00", StyType.caption)
                    }
                }
            }
        }
        .stySkeleton() // the pill around it says "Recording"
    }

    private func words(_ text: String, _ font: Font) -> some View {
        Text(text).font(font).monospacedDigit().foregroundStyle(Sty.inkMuted).lineLimit(1).fixedSize().redacted(reason: .placeholder)
    }

    private func button(_ size: CGFloat, _ room: CGFloat) -> some View {
        StyShape.md.fill(Sty.raise).overlay { StyShape.md.strokeBorder(Sty.border, lineWidth: 1) }
            .frame(width: size, height: size).frame(width: room, height: room)
    }
}
