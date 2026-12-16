import StoreKit
import UIKit

/// Gently asks for an App Store rating after meaningful use (Apple's HIG: never on launch, never on an error,
/// and at most once per version with a long cooldown). Apple's system prompt itself caps display to 3×/year.
@MainActor
enum ReviewPrompt {
    private static let firstSeenKey = "styli.review.firstSeen"
    private static let actionsKey = "styli.review.actions"
    private static let lastAskedKey = "styli.review.lastAsked"
    private static let lastVersionKey = "styli.review.lastVersion"

    private static let minActions = 5
    private static let minAgeSeconds: TimeInterval = 3 * 24 * 60 * 60
    private static let cooldownSeconds: TimeInterval = 90 * 24 * 60 * 60

    /// Call once on app start to record when the person first started using Styli.
    static func noteLaunch() {
        let d = UserDefaults.standard
        if d.double(forKey: firstSeenKey) == 0 {
            d.set(Date().timeIntervalSince1970, forKey: firstSeenKey)
        }
    }

    /// Record a completed positive moment (finishing a note or recording) and ask if the time is right.
    static func recordMoment() {
        let d = UserDefaults.standard
        guard !d.bool(forKey: "styliShots") else { return }
        let now = Date().timeIntervalSince1970
        if d.double(forKey: firstSeenKey) == 0 { d.set(now, forKey: firstSeenKey) }

        let count = d.integer(forKey: actionsKey) + 1
        d.set(count, forKey: actionsKey)

        guard count >= minActions else { return }
        guard now - d.double(forKey: firstSeenKey) >= minAgeSeconds else { return }

        let version = Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? ""
        if !version.isEmpty && d.string(forKey: lastVersionKey) == version { return }

        let last = d.double(forKey: lastAskedKey)
        if last > 0 && now - last < cooldownSeconds { return }

        guard let scene = UIApplication.shared.connectedScenes
            .compactMap({ $0 as? UIWindowScene })
            .first(where: { $0.activationState == .foregroundActive }) else { return }

        d.set(now, forKey: lastAskedKey)
        d.set(version, forKey: lastVersionKey)
        if #available(iOS 18.0, *) {
            AppStore.requestReview(in: scene)
        } else {
            SKStoreReviewController.requestReview(in: scene)
        }
    }
}
