import Foundation
import WatchConnectivity
import Combine

/// Hands finished recordings to the iPhone. A file transfer survives the phone being out of reach: it waits in
/// `outstandingFileTransfers` and goes out as soon as the phone is nearby again.
@MainActor
final class WatchTransfer: NSObject, ObservableObject, WCSessionDelegate {
    static let shared = WatchTransfer()

    @Published private(set) var pendingCount = 0
    @Published private(set) var lastStatus: String?
    @Published private(set) var isReachable = false

    private var activated = false

    func activate() {
        guard WCSession.isSupported() else { return }
        let session = WCSession.default
        session.delegate = self
        if !activated {
            activated = true
            session.activate()
        }
        isReachable = session.isReachable
        pendingCount = session.outstandingFileTransfers.count
    }

    /// Debug/CI only: paints a screenshot state without a real transfer (`-styliShots YES`).
    func applyShotState(_ state: String) {
        pendingCount = 0
        lastStatus = state == "synced" ? "Saved · synced to atrium" : nil
    }

    func sendRecording(at url: URL, durationMs: Int64) {
        guard WCSession.isSupported() else {
            lastStatus = "Will retry when iPhone is nearby"
            return
        }
        let session = WCSession.default
        let metadata: [String: Any] = [
            "recordedAt": Int64(Date().timeIntervalSince1970 * 1000),
            "durationMs": durationMs,
            "source": "watch",
        ]
        session.transferFile(url, metadata: metadata)
        pendingCount = session.outstandingFileTransfers.count
        lastStatus = "Sending to iPhone…"
    }
}

extension WatchTransfer {
    nonisolated func session(
        _ session: WCSession,
        activationDidCompleteWith activationState: WCSessionActivationState,
        error: Error?
    ) {
        let pending = session.outstandingFileTransfers.count
        let reachable = session.isReachable
        let problem = error?.localizedDescription
        Task { @MainActor in
            self.pendingCount = pending
            self.isReachable = reachable
            if let problem { self.lastStatus = problem }
        }
    }

    nonisolated func sessionReachabilityDidChange(_ session: WCSession) {
        let reachable = session.isReachable
        Task { @MainActor in
            self.isReachable = reachable
        }
    }

    nonisolated func session(_ session: WCSession, didFinish fileTransfer: WCSessionFileTransfer, error: Error?) {
        let url = fileTransfer.file.fileURL
        if error == nil {
            // Only clear the local copy once the iPhone has the whole file.
            try? FileManager.default.removeItem(at: url)
        }
        let pending = session.outstandingFileTransfers.count
        let status = error == nil ? "Sent to iPhone" : "Will retry when iPhone is nearby"
        Task { @MainActor in
            self.pendingCount = pending
            self.lastStatus = status
        }
    }
}
