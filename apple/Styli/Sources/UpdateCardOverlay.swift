import SwiftUI
import UIKit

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

    func dismiss() {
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

/// Editorial hand-drawn update card styled after Styli's search preview: an animated ink landscape draws itself in the
/// background behind a centered "Go to update" ink button whose sketched border gently shifts to catch the eye.
struct UpdateCardOverlay: View {
    @ObservedObject private var checker = UpdateChecker.shared
    @Environment(\.openURL) private var openURL
    @State private var drawProgress: CGFloat = 0

    var body: some View {
        if let update = checker.available {
            ZStack {
                Color.black.opacity(0.42)
                    .ignoresSafeArea()
                    .onTapGesture { checker.dismiss() }

                card(update)
                    .padding(StySize.space4)
                    .transition(.scale(scale: 0.94).combined(with: .opacity))
            }
            .onAppear {
                drawProgress = StyA11y.calm ? 1 : 0
                if !StyA11y.calm {
                    withAnimation(.easeOut(duration: 1.35)) { drawProgress = 1 }
                }
            }
        }
    }

    private func card(_ update: UpdateChecker.Available) -> some View {
        ZStack {
            // Animated ink-drawn landscape background (rolling hills, atrium crest, warm sun/stars).
            UpdateLandscapeCanvas(progress: drawProgress)

            VStack(spacing: StySize.space4) {
                Text("UPDATE AVAILABLE")
                    .font(StyType.caption.weight(.semibold))
                    .tracking(1.6)
                    .foregroundStyle(Sty.honeyText)
                    .padding(.horizontal, StySize.space3)
                    .padding(.vertical, 5)
                    .background(Sty.honeyTint, in: Capsule())

                VStack(spacing: StySize.space2) {
                    Text("A newer Styli is ready")
                        .font(StyType.title)
                        .foregroundStyle(Sty.ink)
                        .multilineTextAlignment(.center)
                    Text("Version \(update.version) is out on the App Store with the latest improvements.")
                        .font(StyType.body)
                        .foregroundStyle(Sty.inkMuted)
                        .multilineTextAlignment(.center)
                }
                .padding(.horizontal, StySize.space3)

                Spacer(minLength: StySize.space3)

                ShiftingInkUpdateButton {
                    openURL(update.storeURL)
                    checker.dismiss()
                }

                Button("Not now") { checker.dismiss() }
                    .font(StyType.ui)
                    .foregroundStyle(Sty.inkMuted)
                    .frame(minHeight: StySize.touch)
            }
            .padding(.horizontal, StySize.space5)
            .padding(.vertical, StySize.space5)
        }
        .frame(maxWidth: 420, minHeight: 390, maxHeight: 440)
        .background(Sty.surface)
        .clipShape(StyShape.lg)
        .overlay { StyShape.lg.strokeBorder(Sty.border, lineWidth: 1) }
        .styDepth(.focal, in: StyShape.lg)
    }
}

/// Centered honey button with a hand-drawn ink outline and tiny sparks that gently boil/shift around it.
private struct ShiftingInkUpdateButton: View {
    let action: () -> Void
    @State private var pressed = false

    var body: some View {
        TimelineView(.animation(minimumInterval: 1.0 / 7.0, paused: StyA11y.calm)) { timeline in
            let tick = StyA11y.calm ? 0 : Int(timeline.date.timeIntervalSinceReferenceDate * 6.5)
            Button(action: action) {
                Text("Go to update")
                    .font(StyType.bodyStrong)
                    .foregroundStyle(Sty.onHoney)
                    .padding(.horizontal, 34)
                    .frame(minHeight: 52)
                    .background(Sty.honey, in: Capsule())
                    .overlay {
                        Canvas { ctx, size in
                            drawShiftingInkHalo(ctx: ctx, size: size, tick: tick)
                        }
                        .padding(-16)
                        .allowsHitTesting(false)
                    }
            }
            .buttonStyle(.plain)
            .scaleEffect(pressed ? 0.97 : 1)
            .simultaneousGesture(
                DragGesture(minimumDistance: 0)
                    .onChanged { _ in pressed = true }
                    .onEnded { _ in pressed = false }
            )
            .accessibilityLabel("Go to update on the App Store")
        }
    }

    private func drawShiftingInkHalo(ctx: GraphicsContext, size: CGSize, tick: Int) {
        let inset: CGFloat = 15
        let rect = CGRect(x: inset, y: inset, width: size.width - inset * 2, height: size.height - inset * 2)
        let ink = Sty.ink

        // Two hand-drawn wobbly capsule outlines whose phase shifts each tick (classic animated ink boil).
        for pass in 0..<2 {
            let seed = Double(tick * 7 + pass * 19)
            let p = sketchyCapsule(rect: rect.insetBy(dx: pass == 0 ? -1.5 : 1.0, dy: pass == 0 ? -1.5 : 1.0),
                                   seed: seed, wobble: pass == 0 ? 2.2 : 1.5)
            ctx.stroke(p, with: .color(ink.opacity(pass == 0 ? 0.88 : 0.45)),
                       style: StrokeStyle(lineWidth: pass == 0 ? 2.2 : 1.4, lineCap: .round, lineJoin: .round))
        }

        // Small hand-drawn ink sparks radiating around the button, shifting subtly with the boil.
        let cx = size.width / 2, cy = size.height / 2
        let rx = rect.width / 2 + 7, ry = rect.height / 2 + 7
        for i in 0..<6 {
            let baseA = Double(i) * (.pi / 3.0) + 0.25
            let jitter = sin(Double(tick + i * 3) * 1.4) * 0.08
            let a = baseA + jitter
            let len = 5.5 + 2.5 * abs(sin(Double(tick + i * 5) * 0.9))
            let sx = cx + cos(a) * rx
            let sy = cy + sin(a) * ry
            let ex = cx + cos(a) * (rx + len)
            let ey = cy + sin(a) * (ry + len)
            var ray = Path()
            ray.move(to: CGPoint(x: sx, y: sy))
            ray.addLine(to: CGPoint(x: ex, y: ey))
            ctx.stroke(ray, with: .color(Sty.honeyText.opacity(0.65)),
                       style: StrokeStyle(lineWidth: 1.8, lineCap: .round))
        }
    }

    private func sketchyCapsule(rect: CGRect, seed: Double, wobble: CGFloat) -> Path {
        let r = rect.height / 2
        var pts: [CGPoint] = []
        let steps = 48
        let straight = max(0, rect.width - 2 * r)
        let perim = 2 * straight + 2 * .pi * r
        for i in 0...steps {
            let d = perim * CGFloat(i) / CGFloat(steps)
            let pt: CGPoint
            let nx: CGFloat, ny: CGFloat
            if d < straight {
                pt = CGPoint(x: rect.minX + r + d, y: rect.minY)
                nx = 0; ny = -1
            } else if d < straight + .pi * r {
                let a = -.pi / 2 + (d - straight) / r
                pt = CGPoint(x: rect.maxX - r + cos(a) * r, y: rect.midY + sin(a) * r)
                nx = cos(a); ny = sin(a)
            } else if d < 2 * straight + .pi * r {
                let dd = d - straight - .pi * r
                pt = CGPoint(x: rect.maxX - r - dd, y: rect.maxY)
                nx = 0; ny = 1
            } else {
                let a = .pi / 2 + (d - 2 * straight - .pi * r) / r
                pt = CGPoint(x: rect.minX + r + cos(a) * r, y: rect.midY + sin(a) * r)
                nx = cos(a); ny = sin(a)
            }
            let w = CGFloat(sin(Double(i) * 1.7 + seed) * 0.6 + cos(Double(i) * 0.9 - seed * 0.7) * 0.4) * wobble
            pts.append(CGPoint(x: pt.x + nx * w, y: pt.y + ny * w))
        }
        var p = Path()
        if let first = pts.first { p.move(to: first) }
        for pt in pts.dropFirst() { p.addLine(to: pt) }
        p.closeSubpath()
        return p
    }
}

/// Hand-drawn rolling landscape + atrium silhouette that draws itself stroke-by-stroke across the card's background.
private struct UpdateLandscapeCanvas: View, Animatable {
    var progress: CGFloat
    var animatableData: CGFloat {
        get { progress }
        set { progress = newValue }
    }

    var body: some View {
        Canvas { ctx, size in
            let w = size.width, h = size.height

            // Soft warm amber horizon glow behind the hills.
            let glow = Gradient(colors: [Sty.honey.opacity(0.16), Sty.honey.opacity(0.0)])
            ctx.fill(
                Path(CGRect(origin: .zero, size: size)),
                with: .radialGradient(glow, center: CGPoint(x: w * 0.78, y: h * 0.34), startRadius: 8, endRadius: w * 0.72)
            )

            // Back rolling hill
            var hillBack = Path()
            hillBack.move(to: CGPoint(x: -10, y: h * 0.64))
            hillBack.addCurve(
                to: CGPoint(x: w + 10, y: h * 0.56),
                control1: CGPoint(x: w * 0.32, y: h * 0.48),
                control2: CGPoint(x: w * 0.68, y: h * 0.68)
            )
            // Front rolling hill
            var hillFront = Path()
            hillFront.move(to: CGPoint(x: -10, y: h * 0.76))
            hillFront.addCurve(
                to: CGPoint(x: w + 10, y: h * 0.72),
                control1: CGPoint(x: w * 0.36, y: h * 0.84),
                control2: CGPoint(x: w * 0.64, y: h * 0.58)
            )
            // Subtle warm hill fills fading in as the lines draw
            var fillBack = hillBack
            fillBack.addLine(to: CGPoint(x: w + 10, y: h + 10))
            fillBack.addLine(to: CGPoint(x: -10, y: h + 10))
            fillBack.closeSubpath()
            ctx.fill(fillBack, with: .color(Sty.sidebar.opacity(0.45 * Double(progress))))

            var fillFront = hillFront
            fillFront.addLine(to: CGPoint(x: w + 10, y: h + 10))
            fillFront.addLine(to: CGPoint(x: -10, y: h + 10))
            fillFront.closeSubpath()
            ctx.fill(fillFront, with: .color(Sty.honey.opacity(0.09 * Double(progress))))

            // Animated ink contours
            let p1 = min(1, max(0, progress * 1.4))
            let p2 = min(1, max(0, (progress - 0.15) * 1.4))
            let p3 = min(1, max(0, (progress - 0.35) * 1.5))

            ctx.stroke(hillBack.trimmedPath(from: 0, to: p1), with: .color(Sty.inkMuted.opacity(0.32)),
                       style: StrokeStyle(lineWidth: 1.8, lineCap: .round))
            ctx.stroke(hillFront.trimmedPath(from: 0, to: p2), with: .color(Sty.inkMuted.opacity(0.46)),
                       style: StrokeStyle(lineWidth: 2.0, lineCap: .round))

            // Small hand-drawn sun & rays on the upper right horizon
            let sun = CGPoint(x: w * 0.80, y: h * 0.36)
            var sunCircle = Path()
            sunCircle.addEllipse(in: CGRect(x: sun.x - 16, y: sun.y - 16, width: 32, height: 32))
            ctx.stroke(sunCircle.trimmedPath(from: 0, to: p3), with: .color(Sty.honey.opacity(0.55)),
                       style: StrokeStyle(lineWidth: 1.8, lineCap: .round))

            // Minimal hand-drawn atrium silhouette perched on the left hill crest
            let ax = w * 0.22, ay = h * 0.565
            var atrium = Path()
            atrium.move(to: CGPoint(x: ax - 24, y: ay - 10))
            atrium.addLine(to: CGPoint(x: ax, y: ay - 26))
            atrium.addLine(to: CGPoint(x: ax + 24, y: ay - 10))
            atrium.closeSubpath()
            for dx in [-15.0, -5.0, 5.0, 15.0] {
                atrium.move(to: CGPoint(x: ax + dx, y: ay - 10))
                atrium.addLine(to: CGPoint(x: ax + dx, y: ay + 8))
            }
            atrium.move(to: CGPoint(x: ax - 26, y: ay + 9))
            atrium.addLine(to: CGPoint(x: ax + 26, y: ay + 9))
            ctx.stroke(atrium.trimmedPath(from: 0, to: p3), with: .color(Sty.inkMuted.opacity(0.38)),
                       style: StrokeStyle(lineWidth: 1.6, lineCap: .round, lineJoin: .round))
        }
    }
}
