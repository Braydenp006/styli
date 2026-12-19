import StoreKit
import StyliKit
import SwiftUI
import UIKit

/// The review page, opened only from the review button at the bottom of Settings and from For developers. App Store rule 5.6.1 bars a page of our own before
/// Apple's rating sheet, so ReviewPrompt asks with Apple's sheet alone and never shows this page.
@MainActor
final class ReviewCard: ObservableObject {
    static let shared = ReviewCard()
    @Published var showing = false

    func preview() { withAnimation(styMotion(.easeInOut(duration: 0.25))) { showing = true } }
    func dismiss() { withAnimation(styMotion(.easeInOut(duration: 0.25))) { showing = false } }

    /// The App Store's own write-a-review page for Styli, once the page has gone. Its address comes from the App Store's
    /// public lookup (the same one the update check asks), kept once found. Before Styli is on the store (TestFlight),
    /// the lookup finds nothing and Apple's rating sheet is asked for instead.
    func leaveReview() {
        dismiss()
        Task { @MainActor in
            try? await Task.sleep(nanoseconds: 300_000_000)
            if let id = await Self.storeId(), let url = URL(string: "https://apps.apple.com/app/id\(id)?action=write-review") {
                await UIApplication.shared.open(url)
                return
            }
            guard let scene = UIApplication.shared.connectedScenes.compactMap({ $0 as? UIWindowScene })
                .first(where: { $0.activationState == .foregroundActive }) else { return }
            if #available(iOS 18.0, *) { AppStore.requestReview(in: scene) } else { SKStoreReviewController.requestReview(in: scene) }
        }
    }

    private static let storeIdKey = "styliStoreTrackId"

    /// Styli's App Store number, from the lookup by bundle id.
    private static func storeId() async -> Int? {
        let saved = UserDefaults.standard.integer(forKey: storeIdKey)
        if saved > 0 { return saved }
        guard let bundleId = Bundle.main.bundleIdentifier,
              let url = URL(string: "https://itunes.apple.com/lookup?bundleId=\(bundleId)") else { return nil }
        guard let (data, _) = try? await URLSession.shared.data(from: url),
              let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let first = (json["results"] as? [[String: Any]])?.first,
              let id = first["trackId"] as? Int else { return nil }
        UserDefaults.standard.set(id, forKey: storeIdKey)
        return id
    }
}

/// "Enjoying the app? Leave us a review" on the honey page, the update page's twin: the rostra drawn in charcoal as
/// the page appears, the hand-drawn sign to press, and Review Later under it.
struct ReviewCardOverlay: View {
    @ObservedObject private var card = ReviewCard.shared
    @State private var started = Date()
    @State private var rested = false
    private static let drawTime: TimeInterval = 2.6

    var body: some View {
        if card.showing {
            GeometryReader { geo in
                TimelineView(.animation(minimumInterval: 1 / 60, paused: StyA11y.calm || rested)) { timeline in
                    page(size: geo.size, t: StyA11y.calm ? 1 : CGFloat(min(1, max(0, timeline.date.timeIntervalSince(started) / Self.drawTime))))
                }
            }
            .ignoresSafeArea()
            .transition(.opacity)
            .onAppear {
                started = Date()
                rested = false
                Task {
                    try? await Task.sleep(nanoseconds: UInt64(Self.drawTime * 1_000_000_000) + 60_000_000)
                    rested = true
                }
            }
        }
    }

    private func page(size: CGSize, t: CGFloat) -> some View {
        let w = size.width, h = size.height
        let column = min(w - StySize.space6, 520)
        let sign = min(w * 0.5, 300)
        let art = min(w, 720)
        return ZStack {
            Sty.honey
            TracedInk(progress: eased(t, 0.16, 1), build: ReviewRostraArt.paths)
                .frame(width: art, height: art * ReviewRostraArt.aspect)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottom)
                .padding(.bottom, max(StySize.space3, h * 0.03))
                .accessibilityHidden(true)
            VStack(spacing: 0) {
                Spacer(minLength: 0).frame(height: h * 0.285)
                Text("Enjoying the app?\nLeave us a review")
                    .font(StyType.title)
                    .foregroundStyle(Sty.onHoney)
                    .multilineTextAlignment(.center)
                    .lineLimit(2)
                    .minimumScaleFactor(0.72)
                    .opacity(Double(eased(t, 0, 0.16)))
                    .offset(y: (1 - eased(t, 0, 0.16)) * 6)
                    .accessibilityAddTraits(.isHeader)
                Spacer(minLength: 0).frame(height: h * 0.05)
                Button { card.leaveReview() } label: {
                    ZStack {
                        SketchSign(progress: eased(t, 0.04, 0.34))
                        Text("Leave a Review")
                            .font(StyType.bodyStrong)
                            .foregroundStyle(Sty.onHoney)
                            .offset(y: -sign * SketchSign.aspect * 0.05)
                            .opacity(Double(eased(t, 0.28, 0.4)))
                    }
                    .frame(width: sign, height: sign * SketchSign.aspect)
                    .contentShape(Rectangle())
                }
                .buttonStyle(SketchSignPress())
                .accessibilityLabel("Leave a Review")
                Spacer(minLength: 0).frame(height: h * 0.03)
                Button("Review Later") { card.dismiss() }
                    .font(StyType.ui)
                    .foregroundStyle(Sty.onHoney.opacity(0.62))
                    .frame(minHeight: StySize.touch)
                    .opacity(Double(eased(t, 0.4, 0.56)))
                Spacer(minLength: 0)
            }
            .frame(width: column)
        }
        .contentShape(Rectangle())
        .onTapGesture { card.dismiss() }
    }
}
