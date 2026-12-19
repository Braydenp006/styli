import Foundation
import SwiftUI

/// Checks Apple's public App Store lookup once every 12 hours (no user data sent) to see whether a newer version of
/// Styli is live on the App Store, and exposes it to `UpdateCardOverlay`.
@MainActor
final class UpdateChecker: ObservableObject {
    static let shared = UpdateChecker()

    struct Available: Equatable {
        let version: String
        let storeURL: URL
    }

    @Published var available: Available?

    private static let checkedKey = "styli.update.checkedAt"
    private static let dismissedKey = "styli.update.dismissedVersion"
    private var checking = false

    func checkIfNeeded() {
        guard !UserDefaults.standard.bool(forKey: "styliShots") else { return }
        if UserDefaults.standard.bool(forKey: "styliUpdatePreview") {
            available = Available(
                version: "2.0",
                storeURL: URL(string: "https://apps.apple.com/app/styli/id0000000000")!
            )
            return
        }
        guard !checking, available == nil else { return }
        let last = UserDefaults.standard.double(forKey: Self.checkedKey)
        if last > 0, Date().timeIntervalSince1970 - last < 12 * 3600 { return }
        guard let bundleId = Bundle.main.bundleIdentifier,
              let current = Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String,
              let url = URL(string: "https://itunes.apple.com/lookup?bundleId=\(bundleId)") else { return }

        checking = true
        Task {
            defer { checking = false }
            do {
                let (data, _) = try await URLSession.shared.data(from: url)
                UserDefaults.standard.set(Date().timeIntervalSince1970, forKey: Self.checkedKey)
                guard let root = try JSONSerialization.jsonObject(with: data) as? [String: Any],
                      let results = root["results"] as? [[String: Any]],
                      let first = results.first,
                      let latest = first["version"] as? String,
                      let link = first["trackViewUrl"] as? String,
                      let storeURL = URL(string: link) else { return }
                let dismissed = UserDefaults.standard.string(forKey: Self.dismissedKey)
                if Self.isNewer(latest, than: current), dismissed != latest {
                    available = Available(version: latest, storeURL: storeURL)
                }
            } catch {
                // Offline or lookup unavailable: stay quiet.
            }
        }
    }

    /// Settings, Help: shows the update page as it would look, without asking the App Store or remembering a dismissal.
    private var previewing = false
    func preview() {
        previewing = true
        let current = Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "1.0"
        withAnimation(styMotion(.easeOut(duration: 0.22))) {
            available = Available(version: current, storeURL: URL(string: "https://apps.apple.com/app/styli/id0000000000")!)
        }
    }

    func dismiss() {
        if previewing {
            previewing = false
            withAnimation(styMotion(.easeOut(duration: 0.22))) { available = nil }
            return
        }
        if let v = available?.version {
            UserDefaults.standard.set(v, forKey: Self.dismissedKey)
        }
        withAnimation(styMotion(.easeOut(duration: 0.22))) { available = nil }
    }

    static func isNewer(_ a: String, than b: String) -> Bool {
        let pa = a.split(separator: ".").map { Int($0) ?? 0 }
        let pb = b.split(separator: ".").map { Int($0) ?? 0 }
        for i in 0..<max(pa.count, pb.count) {
            let va = i < pa.count ? pa[i] : 0
            let vb = i < pb.count ? pb[i] : 0
            if va != vb { return va > vb }
        }
        return false
    }
}


/// The page the app shows when a newer Styli is on the App Store: a sheet of honey with the words in Marcellus, the
/// hand-drawn Update Now sign, and the Colosseum (apple/Styli/Sources/Update/UpdateColosseumArt.swift, traced from the
/// mockup). The ink draws itself as the page appears — the ruin from its highest line down, the ground under it, the
/// scribble at the foot — and the words arrive with the strokes. Reduce Motion draws the page at once.
struct UpdateCardOverlay: View {
    @ObservedObject private var checker = UpdateChecker.shared
    @Environment(\.openURL) private var openURL

    /// When the page came up, so the ink knows how far along it is.
    @State private var started = Date()
    /// The ink is down: the timeline stops and the page is still.
    @State private var rested = false

    /// From the first line of the ruin to the last curl of the scribble, in seconds.
    private static let drawTime: TimeInterval = 2.6

    var body: some View {
        if let update = checker.available {
            GeometryReader { geo in
                TimelineView(.animation(minimumInterval: 1 / 60, paused: StyA11y.calm || rested)) { timeline in
                    page(update, size: geo.size, t: StyA11y.calm ? 1 : inked(timeline.date))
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

    /// 0 as the page appears, 1 once all its ink is down.
    private func inked(_ now: Date) -> CGFloat {
        CGFloat(min(1, max(0, now.timeIntervalSince(started) / Self.drawTime)))
    }

    private func page(_ update: UpdateChecker.Available, size: CGSize, t: CGFloat) -> some View {
        let w = size.width, h = size.height
        let column = min(w - StySize.space6, 520)
        let sign = min(w * 0.404, 260)
        let art = min(w, 720)
        return ZStack {
            Sty.honey

            TracedInk(progress: eased(t, 0.16, 1), build: UpdateColosseumArt.paths)
                .frame(width: art, height: art * UpdateColosseumArt.aspect)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottom)
                .padding(.bottom, max(StySize.space3, h * 0.022))
                .accessibilityHidden(true)

            VStack(spacing: 0) {
                Spacer(minLength: 0).frame(height: h * 0.285)
                heading(t: t)
                Spacer(minLength: 0).frame(height: h * 0.05)
                updateButton(update, width: sign, t: t)
                Spacer(minLength: 0).frame(height: h * 0.03)
                later(t: t)
                Spacer(minLength: 0)
            }
            .frame(width: column)
        }
        .contentShape(Rectangle())
        .onTapGesture { checker.dismiss() }
    }

    private func heading(t: CGFloat) -> some View {
        Text("Your current version of\nthe app is out of date")
            .font(StyType.title)
            .foregroundStyle(Sty.onHoney)
            .multilineTextAlignment(.center)
            .lineLimit(2)
            .minimumScaleFactor(0.72)
            .opacity(Double(eased(t, 0, 0.16)))
            .offset(y: (1 - eased(t, 0, 0.16)) * 6)
            .accessibilityAddTraits(.isHeader)
    }

    private func updateButton(_ update: UpdateChecker.Available, width: CGFloat, t: CGFloat) -> some View {
        Button {
            openURL(update.storeURL)
            checker.dismiss()
        } label: {
            ZStack {
                SketchSign(progress: eased(t, 0.04, 0.34))
                Text("Update Now")
                    .font(StyType.bodyStrong)
                    .foregroundStyle(Sty.onHoney)
                    .offset(y: -width * SketchSign.aspect * 0.05) // the sign's front face sits above its middle
                    .opacity(Double(eased(t, 0.28, 0.4)))
            }
            .frame(width: width, height: width * SketchSign.aspect)
            .contentShape(Rectangle())
        }
        .buttonStyle(SketchSignPress())
        .accessibilityLabel("Update Now")
    }

    private func later(t: CGFloat) -> some View {
        Button("Update Later") { checker.dismiss() }
            .font(StyType.ui)
            .foregroundStyle(Sty.onHoney.opacity(0.62))
            .frame(minHeight: StySize.touch)
            .opacity(Double(eased(t, 0.4, 0.56)))
    }
}

/// 0 before [from], 1 after [to], eased between: a stroke starts and finishes softly rather than snapping on.
func eased(_ t: CGFloat, _ from: CGFloat, _ to: CGFloat) -> CGFloat {
    let x = min(1, max(0, (t - from) / max(to - from, 0.0001)))
    return x * x * (3 - 2 * x)
}

/// A traced drawing (the update page's Colosseum, the review page's rostra), stroke by stroke: each one is drawn from
/// its first point to its last as the pen arrives at it, and the pen travels the page from the highest line to the foot.
struct TracedInk: View {
    var progress: CGFloat
    /// Charcoal on the honey cards; the empty pages draw in the theme's gold on its own paper.
    var color: Color = Sty.onHoney
    let build: (CGFloat) -> [Path]

    /// The drawing's paths for the width they were built at, laid out once rather than every frame.
    @State private var paths: [Path] = []

    var body: some View {
        GeometryReader { geo in
            Canvas { context, size in
                guard !paths.isEmpty else { return }
                let pen = StrokeStyle(lineWidth: max(0.9, size.width * 0.0046), lineCap: .round, lineJoin: .round)
                let span: CGFloat = 0.035 // the share of the progress one stroke takes: short, so the pen runs
                let travel = (1 - span) / CGFloat(max(paths.count - 1, 1))
                for (i, path) in paths.enumerated() {
                    let t = (progress - CGFloat(i) * travel) / span
                    if t <= 0 { continue }
                    let drawn = t >= 1 ? path : path.trimmedPath(from: 0, to: t)
                    context.stroke(drawn, with: .color(color), style: pen)
                }
            }
            .task(id: geo.size.width) { paths = build(geo.size.width) }
        }
    }
}

/// The Update Now sign, inked the way it is on paper: a wobbly front face with a facet down either side and its own
/// ground line, each edge drawn by hand rather than measured.
struct SketchSign: View {
    var progress: CGFloat

    /// Height over width of the drawn sign.
    static let aspect: CGFloat = 0.319

    var body: some View {
        Canvas { context, size in
            let ink = StrokeStyle(lineWidth: max(1.3, size.width * 0.0135), lineCap: .round, lineJoin: .round)
            let edges = Self.edges(in: size)
            let span: CGFloat = 0.30
            let travel = (1 - span) / CGFloat(max(edges.count - 1, 1))
            for (i, edge) in edges.enumerated() {
                let path = Self.path(edge)
                let t = (progress - CGFloat(i) * travel) / span
                if t <= 0 { continue }
                let drawn = t >= 1 ? path : path.trimmedPath(from: 0, to: t)
                context.stroke(drawn, with: .color(Sty.onHoney), style: ink)
            }
        }
    }

    private static func path(_ points: [CGPoint]) -> Path {
        var p = Path()
        guard let first = points.first else { return p }
        p.move(to: first)
        for point in points.dropFirst() { p.addLine(to: point) }
        return p
    }

    /// The sign's edges in the order they are drawn: the front face, then the two facets, then the line it stands on.
    private static func edges(in size: CGSize) -> [[CGPoint]] {
        let w = size.width, h = size.height
        func at(_ x: CGFloat, _ y: CGFloat) -> CGPoint { CGPoint(x: x * w, y: y * h) }
        let wobble = max(0.6, w * 0.004)
        func edge(_ a: CGPoint, _ b: CGPoint, _ seed: Double) -> [CGPoint] {
            // A straight line, hand-drawn: four steps along it, each a hair off true.
            var points: [CGPoint] = []
            let dx = b.x - a.x, dy = b.y - a.y
            let len = max(1, (dx * dx + dy * dy).squareRoot())
            for i in 0...4 {
                let f = CGFloat(i) / 4
                let off = (i == 0 || i == 4) ? 0 : sin(seed + Double(i) * 2.3) * Double(wobble)
                points.append(CGPoint(x: a.x + dx * f - dy / len * CGFloat(off),
                                      y: a.y + dy * f + dx / len * CGFloat(off)))
            }
            return points
        }
        let front = [at(0.047, 0.04), at(0.956, 0.04), at(0.956, 0.86), at(0.047, 0.86)]
        let left = [at(0, 0.13), at(0.047, 0.04), at(0.047, 0.86), at(0, 0.95)]
        let right = [at(1, 0.13), at(0.956, 0.04), at(0.956, 0.86), at(1, 0.95)]

        var edges: [[CGPoint]] = []
        for i in 0..<4 {                                  // the front face, edge by edge round it
            edges.append(edge(front[i], front[(i + 1) % 4], Double(i) * 3.1))
        }
        edges.append(edge(left[0], left[1], 5.0))         // each facet: its top, its foot, its outer edge
        edges.append(edge(left[2], left[3], 6.7))
        edges.append(edge(left[3], left[0], 8.1))
        edges.append(edge(right[0], right[1], 9.4))
        edges.append(edge(right[2], right[3], 10.2))
        edges.append(edge(right[3], right[0], 12.6))
        edges.append(edge(at(0.02, 0.95), at(0.98, 0.95), 14.9))  // the line it stands on
        return edges
    }
}

/// Pressing the sign presses the wood: it gives a little, without a highlight or a shadow.
struct SketchSignPress: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .scaleEffect(configuration.isPressed ? 0.985 : 1)
            .animation(styMotion(.easeOut(duration: 0.12)), value: configuration.isPressed)
    }
}
