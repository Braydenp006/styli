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

/// The watch's one screen: a big honey button, the clock, and how the recording is getting to the iPhone.
@MainActor
struct WatchRecordView: View {
    @StateObject private var recorder = WatchRecorder()
    @ObservedObject private var transfer = WatchTransfer.shared

    private let honey = Color(red: 0.949, green: 0.635, blue: 0.059) // #F2A20F
    private let raise = Color.white.opacity(0.14)

    var body: some View {
        ZStack {
            LinearGradient(
                colors: [Color(red: 0.11, green: 0.08, blue: 0.03), Color.black],
                startPoint: .top,
                endPoint: .bottom
            )
            .ignoresSafeArea()

            VStack(spacing: 8) {
                clock

                recordButton

                if recorder.recording {
                    controls
                        .transition(.opacity)
                }

                caption
            }
            .padding(.horizontal, 4)
            .padding(.vertical, 6)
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

    private var clock: some View {
        Text(Self.clock(recorder.elapsedMs))
            .font(.system(size: 22, weight: .semibold, design: .rounded))
            .monospacedDigit()
            .foregroundStyle(recorder.recording ? .white : .white.opacity(0.55))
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
                    .stroke(honey.opacity(0.22), lineWidth: 9)
                Circle()
                    .trim(from: 0, to: CGFloat(recorder.paused ? 0 : min(max(recorder.level, 0), 1)))
                    .stroke(honey, style: StrokeStyle(lineWidth: 9, lineCap: .round))
                    .rotationEffect(.degrees(-90))
                    .animation(.linear(duration: 0.15), value: recorder.level)
                Circle()
                    .fill(recorder.recording ? raise : honey)
                    .padding(9)
                Image(systemName: recorder.recording ? "stop.fill" : "mic.fill")
                    .font(.system(size: 24, weight: .semibold))
                    .foregroundStyle(recorder.recording ? honey : .black)
            }
            .frame(width: 96, height: 96)
            .contentShape(Circle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(recorder.recording ? "Stop recording" : "Start recording")
    }

    private var controls: some View {
        HStack(spacing: 10) {
            Button {
                recorder.pause(!recorder.paused)
            } label: {
                Image(systemName: recorder.paused ? "play.fill" : "pause.fill")
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(.white)
                    .frame(width: 38, height: 38)
                    .background(raise, in: Circle())
                    .contentShape(Circle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel(recorder.paused ? "Resume recording" : "Pause recording")

            Button {
                recorder.discard()
            } label: {
                Image(systemName: "trash")
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(.white.opacity(0.8))
                    .frame(width: 38, height: 38)
                    .background(raise, in: Circle())
                    .contentShape(Circle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Discard this recording")
        }
    }

    private var caption: some View {
        VStack(spacing: 2) {
            if recorder.paused {
                Text("Paused")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(honey)
            }
            if let status = transfer.lastStatus {
                Text(status)
                    .font(.system(size: 11))
                    .foregroundStyle(.white.opacity(0.6))
                    .multilineTextAlignment(.center)
                    .lineLimit(2)
            }
            if transfer.pendingCount > 0 {
                Text(transfer.pendingCount == 1 ? "1 recording waiting for iPhone" : "\(transfer.pendingCount) recordings waiting for iPhone")
                    .font(.system(size: 11))
                    .foregroundStyle(.white.opacity(0.6))
                    .multilineTextAlignment(.center)
                    .lineLimit(2)
            }
            if transfer.lastStatus == nil && transfer.pendingCount == 0 && !recorder.recording {
                Text("Meetings record here and land on your iPhone.")
                    .font(.system(size: 11))
                    .foregroundStyle(.white.opacity(0.45))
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

#Preview {
    WatchRecordView()
}
