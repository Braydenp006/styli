// Untested: written on Linux, not yet built or run.
import StyliKit
import SwiftUI

/// The recording bar grown to the whole screen (a tap on the bar): the live transcript so far, a microphone that fills
/// with the sound level, and Discard, Pause and Stop. The bar's glass grows into this one and shrinks back (the morph is
/// the shared `recordingGlass` geometry, see RecordingDock); a drag down from the top or the chevron folds it away.
struct RecordingFullView: View {
    let space: Namespace.ID
    @EnvironmentObject private var core: CoreBridge
    @ObservedObject private var rec = AudireRecorder.shared
    private var calm: Bool { StyA11y.calm }
    @State private var drag: CGFloat = 0 // how far the view is pulled down
    @State private var shown = false // the contents fade in once the glass has started growing
    @State private var discarding = false
    @State private var marked: String? // brief confirmation of the last marked moment

    private let shape = RoundedRectangle(cornerRadius: 40, style: .continuous)

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space4) {
            top
            Text("Live. The final transcript is made when you stop.")
                .font(StyType.caption).foregroundStyle(Sty.inkMuted)
            ScrollView {
                Text(rec.liveText.isEmpty ? "Listening…" : rec.liveText)
                    .font(StyType.body).foregroundStyle(rec.liveText.isEmpty ? Sty.inkMuted : Sty.ink)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .textSelection(.enabled)
            }
            .defaultScrollAnchor(.bottom) // the newest words in view as they come
            .accessibilityLabel("Heard so far")
            buttons
        }
        .padding(.horizontal, StySize.space5).padding(.bottom, StySize.space4)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        .opacity(shown ? 1 : 0)
        .background {
            shape.fill(Sty.bg.opacity(0.72)).styGlass(in: shape, tinted: true)
                .ignoresSafeArea()
                .matchedGeometryEffect(id: RecordingDock.glassID, in: space)
        }
        .offset(y: drag)
        .scaleEffect(1 - min(drag / 3000, 0.08), anchor: .top)
        .onAppear { withAnimation(.easeOut(duration: 0.2).delay(calm ? 0 : 0.12)) { shown = true } }
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Recording, full screen")
        .accessibilityAction(.escape) { fold() }
        .alert("Discard this recording?", isPresented: $discarding) {
            Button("Discard", role: .destructive) { withAnimation(RecordingDock.morph(calm)) { rec.discard(core) } }
            Button("Keep recording", role: .cancel) {}
        } message: {
            Text(!rec.madeNote ? "The sound is deleted and can't be brought back. The note stays as it is." : "The sound is deleted. Its note goes to the trash on this device and, when it syncs, everywhere. You can bring the note back from the trash, but not the sound.")
        }
    }

    /// The handle, the state and time, and the microphone: a drag down anywhere here folds the view away.
    private var top: some View {
        VStack(spacing: StySize.space3) {
            Capsule().fill(Sty.borderStrong).frame(width: 40, height: 5).padding(.top, StySize.space2)
            HStack(spacing: StySize.space3) {
                Circle().fill(rec.paused ? Sty.inkMuted : Color.red).frame(width: 12, height: 12)
                Text(rec.paused ? "Paused" : "Recording").font(StyType.bodyStrong).foregroundStyle(Sty.ink)
                Text(Audire.clock(rec.elapsedMs)).font(StyType.ui).foregroundStyle(Sty.inkMuted).monospacedDigit()
                Spacer()
                Button { fold() } label: {
                    Image(systemName: "chevron.down").font(StyType.ui).foregroundStyle(Sty.ink).styGlassButton()
                }
                .buttonStyle(.plain).accessibilityLabel("Back to the recording bar")
            }
            LevelMic(level: rec.paused ? 0 : CGFloat(min(max(rec.level, 0), 1)))
                .frame(height: 150).frame(maxWidth: .infinity)
                .padding(.vertical, StySize.space3)
        }
        .contentShape(Rectangle())
        // Measured on the screen: the view moves under the finger.
        .gesture(DragGesture(minimumDistance: 8, coordinateSpace: .global)
            // No animation on the move itself: the live text and the level animate all the time, and an update carried
            // along with them made the pull stutter.
            .onChanged { g in var t = Transaction(); t.disablesAnimations = true; withTransaction(t) { drag = max(0, g.translation.height) } }
            .onEnded { g in
                if g.translation.height > 120 || g.predictedEndTranslation.height > 320 { fold() }
                else { withAnimation(styMotion(.spring(duration: 0.3))) { drag = 0 } }
            })
    }

    private var buttons: some View {
        HStack(spacing: StySize.space3) {
            Button("Discard") { discarding = true }.buttonStyle(DangerButtonStyle())
            Spacer()
            Button(marked.map { "Marked \($0)" } ?? "Mark") {
                guard rec.note != nil else { return }
                let stamp = Audire.clock(rec.elapsedMs)
                marked = stamp
                Task {
                    guard let noteId = await rec.noteId() else { return } // a moment, while the note is still being made
                    _ = try? await offMain { try coreCards(noteId, core.api).put(NoteCard("", NoteCards.STICKY, "Marked moment: \(stamp)"), at: -1) }
                    try? await Task.sleep(for: .seconds(2))
                    if marked == stamp { marked = nil }
                }
            }
            .buttonStyle(StyButtonStyle())
            Button { rec.pause(!rec.paused) } label: { SteadyText(rec.paused ? "Resume" : "Pause", all: ["Resume", "Pause"]) }
                .buttonStyle(StyButtonStyle())
            Button("Stop") { withAnimation(RecordingDock.morph(calm)) { rec.stop(core) } }.buttonStyle(StyButtonStyle(primary: true))
        }
    }

    /// Shrinks back into the bar from where it was pulled to, with no bounce: the bounce, and the pull jumping back up as it
    /// shrank, were the flicker at the end. The view goes with it, so the pull is never reset.
    private func fold() {
        withAnimation(RecordingDock.fold(calm)) { rec.expanded = false }
    }
}

/// Sound waves that fill with honey from left to right as the sound gets louder.
private struct LevelMic: View {
    let level: CGFloat

    var body: some View {
        ZStack {
            StyIcon(ic: .audire, color: Sty.border, size: 150)
            StyIcon(ic: .audire, color: Sty.honey, size: 150)
                .mask {
                    GeometryReader { g in
                        Rectangle().frame(width: g.size.width * level).frame(maxWidth: .infinity, alignment: .leading)
                    }
                }
        }
        .animation(styMotion(.spring(duration: 0.15)), value: level)
        .accessibilityHidden(true)
    }
}
