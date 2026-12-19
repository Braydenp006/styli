import StyliKit
import SwiftUI

/// The pages shown where there is nothing yet, drawn from Brayden's mockups: the empty Trash (a broken column, "Nothing in
/// here"), the empty Audire (a Roman cornu sounding, with Record Audio) and the empty Nexus (an engraved star chart). They take the theme's own paper and its gold,
/// so they read in light and dark and in every colour theme. For developers can show each one over the app.
@MainActor
final class EmptyCards: ObservableObject {
    static let shared = EmptyCards()
    enum Kind: String { case trash, audire, nexus }
    @Published var showing: Kind?
    func preview(_ k: Kind) { withAnimation(styMotion(.easeInOut(duration: 0.25))) { showing = k } }
    func dismiss() { withAnimation(styMotion(.easeInOut(duration: 0.25))) { showing = nil } }
}

/// One empty page. The drawing inks itself in once, from its highest line down, the first time the page shows.
struct EmptyPage: View {
    let kind: EmptyCards.Kind
    /// The empty Audire's Record Audio: starts a recording, as Record does.
    var onRecord: () -> Void = {}
    @State private var started = Date()
    @State private var rested = false
    private static let drawTime: TimeInterval = 2.2

    var body: some View {
        GeometryReader { geo in
            TimelineView(.animation(minimumInterval: 1 / 60, paused: StyA11y.calm || rested)) { timeline in
                page(size: geo.size, t: StyA11y.calm ? 1 : CGFloat(min(1, max(0, timeline.date.timeIntervalSince(started) / Self.drawTime))))
            }
        }
        .onAppear {
            started = Date()
            rested = false
            Task {
                try? await Task.sleep(nanoseconds: UInt64(Self.drawTime * 1_000_000_000) + 60_000_000)
                rested = true
            }
        }
    }

    @ViewBuilder private func page(size: CGSize, t: CGFloat) -> some View {
        if kind == .nexus { nexusPage(size: size, t: t) } else { drawnPage(size: size, t: t) }
    }

    /// The empty Nexus, as Brayden drew it: the name, the line under it, and the star chart filling the page's middle.
    /// The chart is his engraving kept as a mask, so it takes the theme's gold; it fades in rather than inking itself.
    private func nexusPage(size: CGSize, t: CGFloat) -> some View {
        let w = size.width, h = size.height
        let gold = Sty.honeyText
        let chartW = min(w * 0.91, 620, h * 0.56)
        return VStack(spacing: 0) {
            Spacer(minLength: 0).frame(height: h * 0.1)
            Text("Nexus")
                .font(.custom("Marcellus-Regular", size: min(48, w * 0.12), relativeTo: .largeTitle))
                .foregroundStyle(gold)
                .accessibilityAddTraits(.isHeader)
                .opacity(Double(eased(t, 0, 0.16)))
            Text("Nothing here, start taking notes to make your chart")
                .font(.custom("Marcellus-Regular", size: 22, relativeTo: .title3))
                .foregroundStyle(gold).multilineTextAlignment(.center)
                .frame(maxWidth: 360)
                .padding(.top, StySize.space4)
                .opacity(Double(eased(t, 0, 0.16)))
            Spacer(minLength: StySize.space5)
            Image("EmptyNexusChart").resizable().renderingMode(.template).interpolation(.high)
                .aspectRatio(contentMode: .fit)
                .foregroundStyle(gold)
                .frame(width: chartW)
                .opacity(Double(eased(t, 0.1, 0.7)))
                .accessibilityHidden(true)
            Spacer(minLength: 0)
            Spacer(minLength: 0)
        }
        .padding(.horizontal, StySize.space5)
        .frame(width: w, height: h)
    }

    private func drawnPage(size: CGSize, t: CGFloat) -> some View {
        let w = size.width, h = size.height
        let trash = kind == .trash
        let aspect: CGFloat = trash ? EmptyTrashArt.aspect : EmptyAudireArt.aspect
        // The drawing stands on the page's foot, as wide as the mockup has it, and never taller than half the page.
        let artW = min(w * (trash ? 0.82 : 0.86), 520, h * 0.5 * aspect)
        let gold = Sty.honeyText
        return ZStack {
            TracedInk(progress: eased(t, 0.12, 1), color: gold, build: trash ? EmptyTrashArt.paths : EmptyAudireArt.paths)
                .frame(width: artW, height: artW / aspect)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottom)
                .padding(.bottom, max(StySize.space4, h * 0.04))
                .accessibilityHidden(true)
            VStack(spacing: 0) {
                Spacer(minLength: 0).frame(height: h * (trash ? 0.12 : 0.14))
                if trash {
                    Text("Nothing in here")
                        .font(.custom("Marcellus-Regular", size: min(48, w * 0.12), relativeTo: .largeTitle))
                        .foregroundStyle(gold).multilineTextAlignment(.center)
                        .accessibilityAddTraits(.isHeader)
                    Text("Discarded notes")
                        .font(.custom("Marcellus-Regular", size: 22, relativeTo: .title3))
                        .foregroundStyle(gold.opacity(0.85))
                        .padding(.top, StySize.space2)
                } else {
                    Text("Audio recordings and voice notes")
                        .font(.custom("Marcellus-Regular", size: 22, relativeTo: .title3))
                        .foregroundStyle(gold).multilineTextAlignment(.center)
                        .accessibilityAddTraits(.isHeader)
                    HoneyBlockButton(title: "Record Audio", width: 220, ink: gold, action: onRecord)
                        .padding(.top, StySize.space5)
                }
                Spacer(minLength: 0)
            }
            .padding(.horizontal, StySize.space5)
            .opacity(Double(eased(t, 0, 0.16)))
        }
        .frame(width: w, height: h)
    }
}

/// For developers' preview of an empty page, over the app: a tap on Close takes it away.
struct EmptyCardOverlay: View {
    @ObservedObject private var cards = EmptyCards.shared

    var body: some View {
        if let kind = cards.showing {
            ZStack(alignment: .topTrailing) {
                Sty.bg.ignoresSafeArea()
                EmptyPage(kind: kind) { cards.dismiss() }
                Button("Close") { cards.dismiss() }
                    .font(StyType.ui).foregroundStyle(Sty.honeyText)
                    .frame(minWidth: StySize.touch, minHeight: StySize.touch)
                    .padding(StySize.space4)
            }
            .transition(.opacity)
            .id(kind)
        }
    }
}
