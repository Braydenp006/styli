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

/// The watch's one screen: an eyebrow so it is clear you are talking to Styli, the clock, the honey record
/// button, and how the recording is getting to the iPhone.
@MainActor
struct WatchRecordView: View {
    @StateObject private var recorder = WatchRecorder()
    @ObservedObject private var transfer = WatchTransfer.shared

    var body: some View {
        ZStack {
            backdrop

            VStack(spacing: 4) {
                eyebrow

                clock

                recordButton

                if recorder.recording {
                    controls
                        .transition(.opacity)
                }

                caption
            }
            .padding(.horizontal, 4)
            .padding(.vertical, 4)
        }
        .animation(.easeInOut(duration: 0.2), value: recorder.recording)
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

    /// Warm charcoal with a honey glow at the top. Never stark black.
    private var backdrop: some View {
        ZStack {
            Styli.background
            RadialGradient(
                colors: [Styli.honey.opacity(0.10), Styli.honey.opacity(0)],
                center: UnitPoint(x: 0.5, y: 0.0),
                startRadius: 0,
                endRadius: 150
            )
        }
        .ignoresSafeArea()
    }

    private var eyebrow: some View {
        HStack(spacing: 4) {
            RecordingDot(live: recorder.recording && !recorder.paused)
                .id(recorder.recording && !recorder.paused)
            Text("AUDIRE")
                .font(.system(size: 9, weight: .semibold))
                .tracking(2.2)
                .foregroundStyle(Styli.muted)
        }
        .accessibilityHidden(true)
    }

    private var clock: some View {
        Text(Self.clock(recorder.elapsedMs))
            .font(.system(size: 21, weight: .medium, design: .monospaced))
            .monospacedDigit()
            .foregroundStyle(Styli.ink)
            .accessibilityLabel(recorder.recording ? "Recording, \(Self.spoken(recorder.elapsedMs))" : "Ready to record")
    }

    private var recordButton: some View {
        Button {
            if recorder.recording {
                recorder.stop()
            } else {
                recorder.start()
            }
        } label: {
            ZStack {
                Circle()
                    .stroke(style: StrokeStyle(lineWidth: 5))
                    .foregroundStyle(Styli.honey.opacity(0.20))
                levelArc
                face
            }
            .frame(width: 88, height: 88)
            .contentShape(Circle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(recorder.recording ? "Stop recording" : "Start recording")
    }

    /// The honey arc follows the microphone, so a quiet room and a loud one look different.
    private var levelArc: some View {
        let fill = CGFloat(recorder.paused ? 0 : min(max(recorder.level, 0), 1))
        return ZStack {
            Circle()
                .trim(from: 0, to: fill)
                .stroke(style: StrokeStyle(lineWidth: 9, lineCap: .round))
                .foregroundStyle(Styli.honey.opacity(0.22))
                .rotationEffect(.degrees(-90))
            Circle()
                .trim(from: 0, to: fill)
                .stroke(style: StrokeStyle(lineWidth: 5, lineCap: .round))
                .foregroundStyle(Styli.honey)
                .rotationEffect(.degrees(-90))
        }
        .animation(.linear(duration: 0.15), value: recorder.level)
    }

    @ViewBuilder
    private var face: some View {
        if recorder.recording {
            ZStack {
                Circle()
                    .fill(Styli.surface)
                    .padding(7)
                Circle()
                    .stroke(style: StrokeStyle(lineWidth: 1))
                    .foregroundStyle(Styli.hairline)
                    .padding(7)
                RoundedRectangle(cornerRadius: 3)
                    .fill(Styli.honey)
                    .frame(width: 20, height: 20)
            }
        } else {
            ZStack {
                Circle()
                    .fill(Styli.honey)
                    .padding(7)
                AudireWaveIcon(size: 34, color: Styli.onHoney)
            }
        }
    }

    private var controls: some View {
        HStack(spacing: 10) {
            tactile(
                recorder.paused ? "play.fill" : "pause.fill",
                tint: Styli.ink,
                label: recorder.paused ? "Resume recording" : "Pause recording"
            ) {
                recorder.pause(!recorder.paused)
            }
            tactile("trash", tint: Styli.muted, label: "Discard this recording") {
                recorder.discard()
            }
        }
    }

    private func tactile(_ symbol: String, tint: Color, label: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            ZStack {
                Circle()
                    .fill(Styli.surface)
                Circle()
                    .strokeBorder(style: StrokeStyle(lineWidth: 1))
                    .foregroundStyle(Styli.hairline)
                Image(systemName: symbol)
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(tint)
            }
            .frame(width: 36, height: 36)
            .contentShape(Circle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label)
    }

    private var caption: some View {
        VStack(spacing: 2) {
            if recorder.paused {
                Text("Paused")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Styli.honey)
            }
            if let status = transfer.lastStatus {
                Text(status)
                    .font(.system(size: 11))
                    .foregroundStyle(Styli.muted)
                    .multilineTextAlignment(.center)
                    .lineLimit(2)
            }
            if transfer.pendingCount > 0 {
                Text(transfer.pendingCount == 1 ? "1 recording waiting for iPhone" : "\(transfer.pendingCount) recordings waiting for iPhone")
                    .font(.system(size: 11))
                    .foregroundStyle(Styli.muted)
                    .multilineTextAlignment(.center)
                    .lineLimit(2)
            }
            if transfer.lastStatus == nil && transfer.pendingCount == 0 && !recorder.recording {
                Text("Meetings record here and land on your iPhone.")
                    .font(.system(size: 11))
                    .foregroundStyle(Styli.muted.opacity(0.8))
                    .multilineTextAlignment(.center)
                    .lineLimit(2)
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

/// Seven rounded bars over a hand-drawn baseline, on a 24-unit grid: the ink-drawn sound wave Styli uses
/// wherever a recording is shown. Wear OS draws the same mark from the same numbers.
private struct AudireWaveShape: Shape {
    /// x and half-height of each bar, on the 24-unit grid.
    private static let bars: [(x: CGFloat, half: CGFloat)] = [
        (3, 2.2), (6, 4.6), (9, 7.0), (12, 3.2), (15, 6.6), (18, 4.2), (21, 2.6)
    ]

    func path(in rect: CGRect) -> Path {
        let unit = min(rect.width, rect.height) / 24
        func point(_ x: CGFloat, _ y: CGFloat) -> CGPoint {
            CGPoint(x: rect.midX + (x - 12) * unit, y: rect.midY + (y - 12) * unit)
        }

        var path = Path()
        for bar in Self.bars {
            path.move(to: point(bar.x, 9.5 - bar.half))
            path.addLine(to: point(bar.x, 9.5 + bar.half))
        }
        // Three shallow arcs under the bars, hand-drawn rather than ruled.
        path.move(to: point(2, 19.6))
        path.addCurve(to: point(8, 19.6), control1: point(4, 17.2), control2: point(6, 22.0))
        path.addCurve(to: point(14, 19.6), control1: point(10, 17.2), control2: point(12, 22.0))
        path.addCurve(to: point(20, 19.6), control1: point(16, 17.2), control2: point(18, 22.0))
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
