import SwiftUI

@main
struct StyliWatchApp: App {
    init() {
        WatchTransfer.shared.activate()
    }

    var body: some Scene {
        WindowGroup {
            WatchRecordView()
        }
    }
}

/// Warm charcoal, cream ink and honey: the same palette every Styli screen uses, dark because a watch is
/// looked at in a dark room far more often than in daylight.
private enum Styli {
    static let background = Color(red: 0.075, green: 0.067, blue: 0.055) // #13110E
    static let surface = Color(red: 0.133, green: 0.118, blue: 0.094) // #221E18
    static let hairline = Color(red: 0.227, green: 0.204, blue: 0.169) // #3A342B
    static let ink = Color(red: 0.961, green: 0.945, blue: 0.918) // #F5F1EA
    static let muted = Color(red: 0.639, green: 0.608, blue: 0.561) // #A39B8F
    static let honey = Color(red: 0.902, green: 0.635, blue: 0.118) // #E6A21E
    static let onHoney = Color(red: 0.122, green: 0.086, blue: 0.0) // #1F1600
    static let recording = Color(red: 0.839, green: 0.271, blue: 0.271) // #D64545
}

/// The watch's one screen: spacious layout with a squircle record button matching the Apple Watch silhouette.
@MainActor
struct WatchRecordView: View {
    @StateObject private var recorder = WatchRecorder()
    @ObservedObject private var transfer = WatchTransfer.shared

    var body: some View {
        GeometryReader { geo in
            let compact = geo.size.height < 210
            let btnSize: CGFloat = recorder.recording ? (compact ? 66 : 74) : (compact ? 80 : 90)
            let btnRadius: CGFloat = btnSize * 0.29

            ZStack {
                backdrop

                VStack(spacing: 0) {
                    VStack(spacing: 3) {
                        eyebrow
                        clock(compact: compact)
                    }
                    .padding(.top, compact ? 4 : 8)

                    Spacer(minLength: 6)

                    recordButton(size: btnSize, radius: btnRadius)

                    Spacer(minLength: 6)

                    if recorder.recording {
                        controls
                            .transition(.opacity.combined(with: .scale(scale: 0.96)))
                            .padding(.bottom, compact ? 4 : 8)
                    } else {
                        caption
                            .transition(.opacity)
                            .padding(.bottom, compact ? 4 : 8)
                    }
                }
                .padding(.horizontal, 12)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .animation(.easeInOut(duration: 0.22), value: recorder.recording)
        .alert(
            "Recording",
            isPresented: Binding(
                get: { recorder.problem != nil },
                set: { shown in if !shown { recorder.problem = nil } }
            )
        ) {
            Button("OK", role: .cancel) { recorder.problem = nil }
        } message: {
            Text(recorder.problem ?? "")
        }
        .onAppear {
            if UserDefaults.standard.bool(forKey: "styliShots"),
               let state = UserDefaults.standard.string(forKey: "styliWatchState") {
                recorder.applyShotState(state)
                transfer.applyShotState(state)
            }
        }
    }

    /// The app's own dark ground, flat, as the Tabularium and Audire screens are.
    private var backdrop: some View {
        Styli.background.ignoresSafeArea()
    }

    /// The section's name, as the app's headers write it, with the live dot beside it.
    private var eyebrow: some View {
        HStack(spacing: 6) {
            RecordingDot(live: recorder.recording && !recorder.paused)
                .id(recorder.recording && !recorder.paused)
            Text(recorder.paused ? "Paused" : recorder.recording ? "Recording" : "Audire")
                .font(.system(size: 13, weight: .semibold, design: .serif))
                .foregroundStyle(recorder.paused ? Styli.honey : Styli.ink)
        }
        .accessibilityHidden(true)
    }

    private func clock(compact: Bool) -> some View {
        Text(Self.clock(recorder.elapsedMs))
            .font(.system(size: compact ? 22 : 26, weight: .medium))
            .monospacedDigit()
            .foregroundStyle(recorder.recording ? Styli.ink : Styli.muted)
            .accessibilityLabel(recorder.recording ? "Recording, \(Self.spoken(recorder.elapsedMs))" : "Ready to record")
    }

    private func recordButton(size: CGFloat, radius: CGFloat) -> some View {
        let outerShape = RoundedRectangle(cornerRadius: radius, style: .continuous)
        return Button {
            if recorder.recording {
                recorder.stop()
            } else {
                recorder.start()
            }
        } label: {
            ZStack {
                outerShape
                    .stroke(Styli.hairline, lineWidth: 2)
                levelTrack(radius: radius)
                face(size: size, radius: radius)
            }
            .frame(width: size, height: size)
            .contentShape(outerShape)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(recorder.recording ? "Stop recording" : "Start recording")
    }

    /// The honey meter follows the microphone around the squircle rim.
    private func levelTrack(radius: CGFloat) -> some View {
        let fill = CGFloat(recorder.paused ? 0 : min(max(recorder.level, 0), 1))
        let shape = RoundedRectangle(cornerRadius: radius, style: .continuous)
        return ZStack {
            shape
                .trim(from: 0, to: fill)
                .stroke(Styli.honey, style: StrokeStyle(lineWidth: 3, lineCap: .round))
        }
        .animation(.linear(duration: 0.15), value: recorder.level)
    }

    @ViewBuilder
    private func face(size: CGFloat, radius: CGFloat) -> some View {
        let inset: CGFloat = 7
        let innerShape = RoundedRectangle(cornerRadius: max(10, radius - inset * 0.72), style: .continuous)
        if recorder.recording {
            ZStack {
                innerShape
                    .fill(Styli.surface)
                    .padding(inset)
                innerShape
                    .strokeBorder(Styli.hairline, lineWidth: 1)
                    .padding(inset)
                RoundedRectangle(cornerRadius: 6, style: .continuous)
                    .fill(Styli.honey)
                    .frame(width: size * 0.28, height: size * 0.28)
            }
        } else {
            ZStack {
                innerShape
                    .fill(Styli.honey)
                    .padding(inset)
                AudireWaveIcon(size: size * 0.40, color: Styli.onHoney)
            }
        }
    }

    private var controls: some View {
        HStack(spacing: 14) {
            tactile(
                recorder.paused ? "play.fill" : "pause.fill",
                tint: Styli.ink,
                label: recorder.paused ? "Resume recording" : "Pause recording"
            ) {
                recorder.pause(!recorder.paused)
            }
            tactile("trash", tint: Styli.recording, label: "Discard this recording") {
                recorder.discard()
            }
        }
    }

    private func tactile(_ symbol: String, tint: Color, label: String, action: @escaping () -> Void) -> some View {
        let shape = RoundedRectangle(cornerRadius: 12, style: .continuous) // the app's squircle buttons
        return Button(action: action) {
            ZStack {
                shape.fill(Styli.surface)
                shape.strokeBorder(Styli.hairline, lineWidth: 1)
                Image(systemName: symbol)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(tint)
            }
            .frame(width: 52, height: 40)
            .contentShape(shape)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label)
    }

    private var caption: some View {
        VStack(spacing: 3) {
            if let status = transfer.lastStatus {
                Text(status)
                    .font(.system(size: 11.5, weight: .medium))
                    .foregroundStyle(Styli.muted)
                    .multilineTextAlignment(.center)
                    .lineLimit(2)
            }
            if transfer.pendingCount > 0 {
                Text(transfer.pendingCount == 1 ? "1 waiting for iPhone" : "\(transfer.pendingCount) waiting for iPhone")
                    .font(.system(size: 11))
                    .foregroundStyle(Styli.honey)
                    .multilineTextAlignment(.center)
                    .lineLimit(1)
            }
            if transfer.lastStatus == nil && transfer.pendingCount == 0 {
                Text("Tap to record to iPhone")
                    .font(.system(size: 11.5))
                    .foregroundStyle(Styli.muted.opacity(0.85))
                    .multilineTextAlignment(.center)
                    .lineLimit(1)
            }
        }
        .frame(maxWidth: .infinity)
    }

    private static func clock(_ ms: Int64) -> String {
        let seconds = Int(max(ms, 0) / 1000)
        return String(format: "%d:%02d", seconds / 60, seconds % 60)
    }

    private static func spoken(_ ms: Int64) -> String {
        let seconds = Int(max(ms, 0) / 1000)
        let minutes = seconds / 60
        let rest = seconds % 60
        return minutes > 0 ? "\(minutes) min \(rest) s" : "\(rest) s"
    }
}

/// The recording dot: breathing honey-red while the microphone is live, still and grey when paused.
private struct RecordingDot: View {
    let live: Bool

    @State private var pulse = false

    var body: some View {
        Circle()
            .fill(live ? Styli.recording : Styli.muted)
            .frame(width: 4, height: 4)
            .opacity(live ? (pulse ? 0.35 : 1) : 0.8)
            .onAppear {
                guard live else { return }
                withAnimation(.easeInOut(duration: 0.9).repeatForever(autoreverses: true)) {
                    pulse = true
                }
            }
    }
}

/// Seven straight rounded bars on a 24-unit grid: the sound mark Styli uses wherever a recording is shown (StyIcons
/// .audire). Wear OS draws the same mark from the same numbers.
private struct AudireWaveShape: Shape {
    /// x and half-height of each bar, on the 24-unit grid.
    private static let bars: [(x: CGFloat, half: CGFloat)] = [
        (3, 2), (6, 4.5), (9, 3), (12, 7.5), (15, 4), (18, 5.5), (21, 2.5)
    ]

    func path(in rect: CGRect) -> Path {
        let unit = min(rect.width, rect.height) / 24
        func point(_ x: CGFloat, _ y: CGFloat) -> CGPoint {
            CGPoint(x: rect.midX + (x - 12) * unit, y: rect.midY + (y - 12) * unit)
        }

        var path = Path()
        for bar in Self.bars {
            path.move(to: point(bar.x, 12 - bar.half))
            path.addLine(to: point(bar.x, 12 + bar.half))
        }
        return path
    }
}

private struct AudireWaveIcon: View {
    var size: CGFloat = 30
    var color: Color = Styli.onHoney

    var body: some View {
        AudireWaveShape()
            .stroke(style: StrokeStyle(lineWidth: size * 1.55 / 24, lineCap: .round, lineJoin: .round))
            .foregroundStyle(color)
            .frame(width: size, height: size)
    }
}

#Preview {
    WatchRecordView()
}
