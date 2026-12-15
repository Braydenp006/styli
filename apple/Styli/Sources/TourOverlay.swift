import SwiftUI
import UIKit

/// Interactive first-run tour state. All demo content is 100% ephemeral in-memory UI;
/// nothing in the tour ever touches the user's real vault or files on disk.
@MainActor
final class TourState: ObservableObject {
    static let shared = TourState()
    private static let doneKey = "styli.tour.done"

    @Published var active = false
    @Published var step = 0

    var isDone: Bool {
        UserDefaults.standard.bool(forKey: Self.doneKey)
    }

    func markDone() {
        UserDefaults.standard.set(true, forKey: Self.doneKey)
    }

    func start(fromIntro: Bool = false) {
        step = fromIntro ? 0 : 1
        active = true
    }

    func maybeOffer(isEmpty: Bool) {
        guard !UserDefaults.standard.bool(forKey: "styliShots") else { return }
        if !active && isEmpty && !isDone {
            step = 0
            active = true
        }
    }

    func dismiss() {
        markDone()
        active = false
    }
}

private enum TourEmphasis {
    case none, trail, ring
}

private struct TourStepInfo: Identifiable {
    let id: String
    let section: AppSection
    let title: String
    let body: String
    let emphasis: TourEmphasis
    let curveBias: CGFloat
}

private let tourSteps: [TourStepInfo] = [
    TourStepInfo(
        id: "welcome",
        section: .nexus,
        title: "Welcome to Styli",
        body: "Take a quick tour to see how your notes, map, recordings, and trash come together. Everything shown in the tour is sample data and never touches your vault.",
        emphasis: .none,
        curveBias: 1
    ),
    TourStepInfo(
        id: "tabularium",
        section: .tabularium,
        title: "Tabularium",
        body: "Your library for handwritten notebooks, Markdown notes, and folders. Group related notes into folders, filter by type, or search by name.",
        emphasis: .trail,
        curveBias: 1
    ),
    TourStepInfo(
        id: "nexus-grow",
        section: .nexus,
        title: "Nexus",
        body: "As you write and link notes, Nexus builds a live map of how your ideas connect. Filter by topic to focus on one area at a time.",
        emphasis: .trail,
        curveBias: -1
    ),
    TourStepInfo(
        id: "nexus-path",
        section: .nexus,
        title: "Paths in Nexus",
        body: "Trace a path through linked notes to turn a loose cluster into a sequence, with sticky notes and to-dos pinned right onto each stop.",
        emphasis: .ring,
        curveBias: 1
    ),
    TourStepInfo(
        id: "audire",
        section: .audire,
        title: "Audire",
        body: "Record meetings or voice memos and get clean transcripts with speaker labels and summaries, ready to turn into notes.",
        emphasis: .trail,
        curveBias: 0.85
    ),
    TourStepInfo(
        id: "trash",
        section: .trash,
        title: "Trash",
        body: "Deleted notes always go to Trash first so nothing is lost by accident. Restore anything before it expires, or clear it when you are sure.",
        emphasis: .ring,
        curveBias: 1
    ),
    TourStepInfo(
        id: "ai-mesh",
        section: .settings,
        title: "Beyond one device: your Styli mesh",
        body: "That's the core app — and Styli works great on its own, with optional on-device AI for handwriting, audio, and note linking. Link your Phone, Tablet, and Laptop through an Atrium to unlock private syncing, offloading heavier AI jobs to a stronger machine, and automatic backups without any third-party cloud.",
        emphasis: .trail,
        curveBias: -0.9
    ),
    TourStepInfo(
        id: "first-link",
        section: .settings,
        title: "Link your first device",
        body: "Pick one device to act as your Atrium (a desktop, server, or always-on tablet), then pair your other devices with a short code over Wi-Fi, LAN, or VPN. Want to link your first device now? You can replay this tour anytime from Settings -> About.",
        emphasis: .ring,
        curveBias: 1
    ),
]

struct TourOverlay: View {
    @ObservedObject private var tour = TourState.shared
    let onSelectSection: (AppSection) -> Void
    var onStartPairing: () -> Void = {}

    @State private var trailProgress: CGFloat = 0

    private var reducedMotion: Bool { UIAccessibility.isReduceMotionEnabled }

    var body: some View {
        if tour.active {
            let idx = min(max(tour.step, 0), tourSteps.count - 1)
            let current = tourSteps[idx]

            ZStack {
                Sty.bg.opacity(0.80)
                    .ignoresSafeArea()
                    .contentShape(Rectangle())
                    .onTapGesture {}

                VStack(spacing: 0) {
                    Spacer(minLength: StySize.space2)

                    stage(for: current)
                        .frame(maxWidth: 560)
                        .padding(current.emphasis == .ring ? 4 : 0)
                        .background(
                            current.emphasis == .ring
                                ? Sty.honeyTint.opacity(0.35)
                                : Color.clear,
                            in: StyShape.lg
                        )
                        .overlay {
                            StyShape.lg.stroke(
                                current.emphasis == .ring ? Sty.honey : Sty.border,
                                lineWidth: current.emphasis == .ring ? 2.5 : 1
                            )
                        }

                    if current.emphasis == .trail {
                        CurvedHoneyTrail(progress: trailProgress, bias: current.curveBias)
                            .frame(maxWidth: 560)
                            .frame(height: 64)
                    } else {
                        Spacer().frame(height: StySize.space3)
                    }

                    tourCard(step: current, index: idx)
                        .frame(maxWidth: 520)

                    Spacer(minLength: StySize.space2)
                }
                .padding(.horizontal, StySize.space4)
                .padding(.vertical, StySize.space4)
            }
            .transition(.opacity)
            .onAppear {
                syncStep(current)
            }
            .onChange(of: tour.step) { _, newStep in
                let clamped = min(max(newStep, 0), tourSteps.count - 1)
                syncStep(tourSteps[clamped])
            }
        }
    }

    private func syncStep(_ current: TourStepInfo) {
        onSelectSection(current.section)
        if current.emphasis == .trail {
            if reducedMotion {
                trailProgress = 1
            } else {
                trailProgress = 0
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.12) {
                    withAnimation(.easeInOut(duration: 0.76)) {
                        trailProgress = 1
                    }
                }
            }
        } else {
            trailProgress = 0
        }
    }

    @ViewBuilder
    private func stage(for step: TourStepInfo) -> some View {
        switch step.id {
        case "welcome":
            TourEmptyNexusPreview()
        case "tabularium":
            TourTabulariumPreview()
        case "nexus-grow":
            TourNexusPreview(showPath: false, reducedMotion: reducedMotion)
        case "nexus-path":
            TourNexusPreview(showPath: true, reducedMotion: reducedMotion)
        case "audire":
            TourAudirePreview()
        case "trash":
            TourTrashPreview()
        case "ai-mesh":
            TourMeshPreview(reducedMotion: reducedMotion)
        case "first-link":
            TourFirstLinkPreview()
        default:
            Color.clear.frame(height: 1)
        }
    }

    private func tourCard(step: TourStepInfo, index: Int) -> some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            HStack(alignment: .center) {
                Text(step.title)
                    .font(StyType.heading)
                    .foregroundStyle(Sty.ink)
                Spacer(minLength: StySize.space2)
                HStack(spacing: 6) {
                    ForEach(tourSteps.indices, id: \.self) { i in
                        Circle()
                            .fill(i == index ? Sty.honey : Sty.border)
                            .frame(width: i == index ? 8 : 6, height: i == index ? 8 : 6)
                    }
                }
            }

            Text(step.body)
                .font(StyType.body)
                .foregroundStyle(Sty.inkMuted)
                .fixedSize(horizontal: false, vertical: true)

            HStack {
                if index == 0 {
                    Button("Skip") { tour.dismiss() }
                        .buttonStyle(.plain)
                        .font(StyType.ui)
                        .foregroundStyle(Sty.inkMuted)
                        .padding(.horizontal, StySize.space2)
                        .frame(minHeight: StySize.touch)
                    Spacer()
                    Button("Take a tour") { tour.step = 1 }
                        .buttonStyle(StyButtonStyle(primary: true))
                } else if step.id == "first-link" {
                    HStack(spacing: StySize.space2) {
                        Button("Back") { tour.step = index - 1 }
                            .buttonStyle(StyButtonStyle())
                        Button("Do it later") {
                            tour.dismiss()
                            onSelectSection(.tabularium)
                        }
                        .buttonStyle(.plain)
                        .font(StyType.ui)
                        .foregroundStyle(Sty.inkMuted)
                        .padding(.horizontal, StySize.space2)
                        .frame(minHeight: StySize.touch)
                    }
                    Spacer()
                    Button("Pair my first device") {
                        tour.dismiss()
                        onStartPairing()
                    }
                    .buttonStyle(StyButtonStyle(primary: true))
                } else {
                    HStack(spacing: StySize.space2) {
                        Button("Skip") { tour.dismiss() }
                            .buttonStyle(.plain)
                            .font(StyType.ui)
                            .foregroundStyle(Sty.inkMuted)
                            .padding(.horizontal, StySize.space2)
                            .frame(minHeight: StySize.touch)
                        if index > 1 {
                            Button("Back") { tour.step = index - 1 }
                                .buttonStyle(StyButtonStyle())
                        }
                    }
                    Spacer()
                    Button("Next") { tour.step = index + 1 }
                        .buttonStyle(StyButtonStyle(primary: true))
                }
            }
            .padding(.top, StySize.space1)
        }
        .padding(StySize.space5)
        .background(Sty.surface, in: StyShape.lg)
        .overlay { StyShape.lg.stroke(Sty.border, lineWidth: 1) }
    }
}

/// Natural cubic Bézier S-curve honey dotted trail drawn progressively dash-by-dash.
private struct CurvedHoneyTrail: View {
    let progress: CGFloat
    let bias: CGFloat

    var body: some View {
        GeometryReader { geo in
            let w = geo.size.width
            let h = geo.size.height
            let shape = CurvedTrailShape(bias: bias)
            let p = min(max(progress, 0), 1)
            let tip = shape.point(at: p, in: CGRect(x: 0, y: 0, width: w, height: h))

            ZStack {
                shape
                    .trimmedPath(from: 0, to: p)
                    .stroke(
                        Sty.honey,
                        style: StrokeStyle(lineWidth: 2.75, lineCap: .round, dash: [6, 7])
                    )

                if p > 0.02 {
                    Circle()
                        .fill(Sty.honey.opacity(0.24))
                        .frame(width: 16, height: 16)
                        .position(tip)
                    Circle()
                        .fill(Sty.honey)
                        .frame(width: 8, height: 8)
                        .position(tip)
                }
            }
        }
    }
}

private struct CurvedTrailShape: Shape {
    let bias: CGFloat

    func path(in rect: CGRect) -> Path {
        let pts = controlPoints(in: rect)
        var p = Path()
        p.move(to: pts.0)
        p.addCurve(to: pts.3, control1: pts.1, control2: pts.2)
        return p
    }

    func point(at t: CGFloat, in rect: CGRect) -> CGPoint {
        let (p0, p1, p2, p3) = controlPoints(in: rect)
        let u = 1 - t
        let x = u * u * u * p0.x + 3 * u * u * t * p1.x + 3 * u * t * t * p2.x + t * t * t * p3.x
        let y = u * u * u * p0.y + 3 * u * u * t * p1.y + 3 * u * t * t * p2.y + t * t * t * p3.y
        return CGPoint(x: x, y: y)
    }

    private func controlPoints(in rect: CGRect) -> (CGPoint, CGPoint, CGPoint, CGPoint) {
        let w = rect.width
        let h = rect.height
        let p0 = CGPoint(x: w * (0.5 - 0.14 * bias), y: h - 4)
        let p1 = CGPoint(x: w * (0.5 - 0.34 * bias), y: h * 0.62)
        let p2 = CGPoint(x: w * (0.5 + 0.32 * bias), y: h * 0.36)
        let p3 = CGPoint(x: w * (0.5 + 0.12 * bias), y: 6)
        return (p0, p1, p2, p3)
    }
}

private struct TourEmptyNexusPreview: View {
    var body: some View {
        VStack(spacing: StySize.space2) {
            Text("Nexus")
                .font(StyType.heading)
                .foregroundStyle(Sty.ink)
            Text("Your map starts quiet and fills in as you write and link notes.")
                .font(StyType.small)
                .foregroundStyle(Sty.inkMuted)
                .multilineTextAlignment(.center)
            Circle()
                .fill(Sty.honeyTint)
                .overlay { Circle().stroke(Sty.honey, lineWidth: 2) }
                .frame(width: 18, height: 18)
                .padding(.top, StySize.space1)
        }
        .frame(maxWidth: .infinity)
        .padding(StySize.space5)
        .background(Sty.surface, in: StyShape.lg)
    }
}

private struct TourTabulariumPreview: View {
    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            Text("Sample library")
                .font(StyType.caption)
                .foregroundStyle(Sty.inkMuted)

            HStack(spacing: StySize.space2) {
                ForEach(["Work", "Reading", "Ideas"], id: \.self) { folder in
                    HStack(spacing: StySize.space2) {
                        Circle().fill(Sty.honey).frame(width: 8, height: 8)
                        Text(folder).font(StyType.body).foregroundStyle(Sty.ink)
                    }
                    .padding(.horizontal, StySize.space3)
                    .padding(.vertical, StySize.space2)
                    .background(Sty.bg, in: StyShape.md)
                    .overlay { StyShape.md.stroke(Sty.border, lineWidth: 1) }
                }
            }

            VStack(spacing: StySize.space2) {
                TourSampleRow(title: "Weekly plan.md", subtitle: "Markdown · Work")
                TourSampleRow(title: "Project sketch.ink", subtitle: "Handwritten · Ideas")
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(StySize.space4)
        .background(Sty.surface, in: StyShape.lg)
    }
}

private struct TourDemoNode {
    let label: String
    let x: CGFloat
    let y: CGFloat
}

private let demoNodes: [TourDemoNode] = [
    TourDemoNode(label: "Weekly plan", x: 0.22, y: 0.26),
    TourDemoNode(label: "Project sketch", x: 0.54, y: 0.22),
    TourDemoNode(label: "Reading notes", x: 0.80, y: 0.34),
    TourDemoNode(label: "Team standup", x: 0.28, y: 0.68),
    TourDemoNode(label: "Design review", x: 0.64, y: 0.66),
    TourDemoNode(label: "Ideas", x: 0.84, y: 0.74),
]

private let demoEdges: [(Int, Int)] = [(0, 1), (1, 2), (0, 3), (1, 4), (3, 4), (4, 5)]
private let demoPath: [Int] = [0, 1, 4]

private struct TourNexusPreview: View {
    let showPath: Bool
    let reducedMotion: Bool

    @State private var visibleCount = 0
    @State private var pathProgress: CGFloat = 0

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            HStack(spacing: StySize.space2) {
                ForEach(Array(["All topics", "Work", "Design", "Reading"].enumerated()), id: \.offset) { idx, topic in
                    let active = (showPath && topic == "Design") || (!showPath && idx == 0)
                    Text(topic)
                        .font(StyType.caption)
                        .foregroundStyle(active ? Sty.honeyText : Sty.inkMuted)
                        .padding(.horizontal, StySize.space3)
                        .padding(.vertical, 4)
                        .background(active ? Sty.honeyTint : Sty.bg, in: Capsule())
                }
            }

            ZStack(alignment: .bottomLeading) {
                Canvas { ctx, size in
                    let w = size.width
                    let h = size.height

                    for (a, b) in demoEdges where a < visibleCount && b < visibleCount {
                        var line = Path()
                        line.move(to: CGPoint(x: demoNodes[a].x * w, y: demoNodes[a].y * h))
                        line.addLine(to: CGPoint(x: demoNodes[b].x * w, y: demoNodes[b].y * h))
                        ctx.stroke(line, with: .color(Sty.border), lineWidth: 2)
                    }

                    if showPath && pathProgress > 0.01 {
                        let p0 = demoNodes[demoPath[0]]
                        let p1 = demoNodes[demoPath[1]]
                        let p2 = demoNodes[demoPath[2]]
                        var route = Path()
                        route.move(to: CGPoint(x: p0.x * w, y: p0.y * h))
                        route.addQuadCurve(
                            to: CGPoint(x: p1.x * w, y: p1.y * h),
                            control: CGPoint(x: ((p0.x + p1.x) / 2) * w, y: (min(p0.y, p1.y) - 0.12) * h)
                        )
                        route.addQuadCurve(
                            to: CGPoint(x: p2.x * w, y: p2.y * h),
                            control: CGPoint(x: ((p1.x + p2.x) / 2 + 0.08) * w, y: ((p1.y + p2.y) / 2) * h)
                        )
                        let trimmed = route.trimmedPath(from: 0, to: pathProgress)
                        ctx.stroke(
                            trimmed,
                            with: .color(Sty.honey),
                            style: StrokeStyle(lineWidth: 3, lineCap: .round, dash: [6, 6])
                        )
                    }

                    for idx in 0..<min(visibleCount, demoNodes.count) {
                        let node = demoNodes[idx]
                        let pt = CGPoint(x: node.x * w, y: node.y * h)
                        let onPath = showPath && demoPath.contains(idx)
                        if onPath {
                            let halo = CGRect(x: pt.x - 14, y: pt.y - 14, width: 28, height: 28)
                            ctx.fill(Path(ellipseIn: halo), with: .color(Sty.honeyTint))
                        }
                        let r: CGFloat = onPath ? 8 : 6.5
                        let dot = CGRect(x: pt.x - r, y: pt.y - r, width: r * 2, height: r * 2)
                        ctx.fill(Path(ellipseIn: dot), with: .color(onPath ? Sty.honey : Sty.honeyText.opacity(0.78)))
                    }
                }
                .frame(height: 175)
                .background(Sty.bg, in: StyShape.md)

                Text(
                    showPath
                        ? "Path: Weekly plan -> Project sketch -> Design review"
                        : "\(visibleCount) of \(demoNodes.count) notes linked"
                )
                .font(StyType.caption)
                .foregroundStyle(Sty.inkMuted)
                .padding(StySize.space2)
            }

            if showPath {
                VStack(alignment: .leading, spacing: 4) {
                    Text("Stop 2 · Project sketch")
                        .font(StyType.caption)
                        .foregroundStyle(Sty.honeyText)
                    Text("Note: Check the curved trail timing")
                        .font(StyType.small)
                        .foregroundStyle(Sty.ink)
                    Text("[ ] Sketch the mobile layout")
                        .font(StyType.small)
                        .foregroundStyle(Sty.inkMuted)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(StySize.space3)
                .background(Sty.honeyTint.opacity(0.45), in: StyShape.md)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(StySize.space4)
        .background(Sty.surface, in: StyShape.lg)
        .task(id: showPath) {
            if !showPath {
                pathProgress = 0
                if reducedMotion {
                    visibleCount = demoNodes.count
                } else {
                    visibleCount = 0
                    for i in 1...demoNodes.count {
                        try? await Task.sleep(nanoseconds: 320_000_000)
                        if Task.isCancelled { return }
                        visibleCount = i
                    }
                }
            } else {
                visibleCount = demoNodes.count
                if reducedMotion {
                    pathProgress = 1
                } else {
                    pathProgress = 0
                    try? await Task.sleep(nanoseconds: 140_000_000)
                    if Task.isCancelled { return }
                    withAnimation(.easeInOut(duration: 0.9)) {
                        pathProgress = 1
                    }
                }
            }
        }
    }
}

private struct TourAudirePreview: View {
    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            Text("Sample recordings")
                .font(StyType.caption)
                .foregroundStyle(Sty.inkMuted)
            TourSampleRow(title: "Team standup · 12 min", subtitle: "Speakers: You, Dana · Summary ready")
            TourSampleRow(title: "Design review · 28 min", subtitle: "Speakers: You, Sam · Transcript saved")
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(StySize.space4)
        .background(Sty.surface, in: StyShape.lg)
    }
}

private struct TourTrashPreview: View {
    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            Text("Sample trash")
                .font(StyType.caption)
                .foregroundStyle(Sty.inkMuted)
            TourSampleRow(title: "Old draft.md", subtitle: "28 days left · Tap to restore")
            TourSampleRow(title: "Scratch pad.ink", subtitle: "14 days left · Tap to restore")
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(StySize.space4)
        .background(Sty.surface, in: StyShape.lg)
    }
}

private struct TourMeshPreview: View {
    let reducedMotion: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            HStack {
                Text("Your Styli mesh")
                    .font(StyType.caption)
                    .foregroundStyle(Sty.honeyText)
                Spacer()
                Text("Great standalone · even better linked")
                    .font(StyType.caption)
                    .foregroundStyle(Sty.inkMuted)
            }

            ZStack {
                TimelineView(.animation(paused: reducedMotion)) { timeline in
                    let pulse: CGFloat = reducedMotion
                        ? 0.45
                        : CGFloat((timeline.date.timeIntervalSinceReferenceDate.truncatingRemainder(dividingBy: 2.8)) / 2.8)

                    Canvas { ctx, size in
                        let cx = size.width * 0.5
                        let cy = size.height * 0.5
                        let rx = min(size.width * 0.34, 150)
                        let ry = min(size.height * 0.36, 72)

                        // Concentric Roman astrolabe / compass rings
                        let outer = CGRect(x: cx - rx * 1.12, y: cy - ry * 1.12, width: rx * 2.24, height: ry * 2.24)
                        ctx.stroke(Path(ellipseIn: outer), with: .color(Sty.border.opacity(0.75)), lineWidth: 1)
                        let inner = CGRect(x: cx - rx * 0.62, y: cy - ry * 0.62, width: rx * 1.24, height: ry * 1.24)
                        ctx.stroke(Path(ellipseIn: inner), with: .color(Sty.border.opacity(0.7)), style: StrokeStyle(lineWidth: 1, dash: [4, 6]))

                        let angles: [Double] = [-Double.pi * 0.78, -Double.pi * 0.22, Double.pi * 0.5]
                        let colors: [Color] = [Sty.honey, Color(red: 0.31, green: 0.50, blue: 0.77), Color(red: 0.37, green: 0.62, blue: 0.45)]
                        let pts = angles.map { a in
                            CGPoint(x: cx + CGFloat(cos(a)) * rx, y: cy + CGFloat(sin(a)) * ry)
                        }

                        func quadPt(_ a: CGPoint, _ c: CGPoint, _ b: CGPoint, _ t: CGFloat) -> CGPoint {
                            let u = 1 - t
                            return CGPoint(
                                x: u * u * a.x + 2 * u * t * c.x + t * t * b.x,
                                y: u * u * a.y + 2 * u * t * c.y + t * t * b.y
                            )
                        }

                        // Peer-to-peer curved Roman arcs around the ring
                        for (idx, pair) in [(0, 1), (1, 2), (2, 0)].enumerated() {
                            let a = pts[pair.0], b = pts[pair.1]
                            let ctrl = CGPoint(x: cx + ((a.x + b.x) / 2 - cx) * 1.38, y: cy + ((a.y + b.y) / 2 - cy) * 1.38)
                            var arc = Path()
                            arc.move(to: a)
                            arc.addQuadCurve(to: b, control: ctrl)
                            ctx.stroke(arc, with: .color(Sty.inkMuted.opacity(0.28)), style: StrokeStyle(lineWidth: 1.4, dash: [5, 7]))
                            let t = (pulse + CGFloat(idx) * 0.33).truncatingRemainder(dividingBy: 1)
                            let p = quadPt(a, ctrl, b, t)
                            ctx.fill(Path(ellipseIn: CGRect(x: p.x - 3, y: p.y - 3, width: 6, height: 6)), with: .color(Sty.honey.opacity(0.75)))
                        }

                        // Curved honey spokes connecting each device to the central Atrium hub
                        for (idx, p) in pts.enumerated() {
                            let dx = p.x - cx, dy = p.y - cy
                            let ctrl = CGPoint(x: (cx + p.x) / 2 - dy * 0.14, y: (cy + p.y) / 2 + dx * 0.14)
                            var spoke = Path()
                            spoke.move(to: CGPoint(x: cx, y: cy))
                            spoke.addQuadCurve(to: p, control: ctrl)
                            ctx.stroke(spoke, with: .color(Sty.honey.opacity(0.48)), lineWidth: 2)

                            let phase = (pulse + CGFloat(idx) * 0.34).truncatingRemainder(dividingBy: 1)
                            let t = phase < 0.5 ? phase * 2 : (1 - phase) * 2
                            let dot = quadPt(CGPoint(x: cx, y: cy), ctrl, p, t)
                            ctx.fill(Path(ellipseIn: CGRect(x: dot.x - 7, y: dot.y - 7, width: 14, height: 14)), with: .color(Sty.honey.opacity(0.25)))
                            ctx.fill(Path(ellipseIn: CGRect(x: dot.x - 3.5, y: dot.y - 3.5, width: 7, height: 7)), with: .color(Sty.honey))
                        }

                        // Central Roman Atrium medallion
                        let hub = CGRect(x: cx - 28, y: cy - 28, width: 56, height: 56)
                        ctx.fill(Path(ellipseIn: hub), with: .color(Sty.surface))
                        ctx.stroke(Path(ellipseIn: hub), with: .color(Sty.honey), lineWidth: 2.2)
                        let hubOuter = CGRect(x: cx - 33, y: cy - 33, width: 66, height: 66)
                        ctx.stroke(Path(ellipseIn: hubOuter), with: .color(Sty.honey.opacity(0.35)), lineWidth: 1)

                        // Orbiting device medallions
                        for (idx, p) in pts.enumerated() {
                            let ring = CGRect(x: p.x - 13, y: p.y - 13, width: 26, height: 26)
                            ctx.fill(Path(ellipseIn: ring), with: .color(Sty.surface))
                            ctx.stroke(Path(ellipseIn: ring), with: .color(colors[idx]), lineWidth: 2)
                            let core = CGRect(x: p.x - 4.5, y: p.y - 4.5, width: 9, height: 9)
                            ctx.fill(Path(ellipseIn: core), with: .color(colors[idx]))
                        }
                    }
                }

                Text("ATRIUM")
                    .font(StyType.caption)
                    .foregroundStyle(Sty.ink)

                VStack {
                    HStack {
                        Text("Tablet · Ink").font(StyType.caption).foregroundStyle(Sty.ink)
                        Spacer()
                        Text("Laptop · Heavy AI").font(StyType.caption).foregroundStyle(Sty.ink)
                    }
                    Spacer()
                    Text("Phone · Voice & local AI").font(StyType.caption).foregroundStyle(Sty.ink)
                }
                .padding(StySize.space2)
            }
            .frame(height: 195)
            .background(Sty.bg, in: StyShape.md)

            Text("No third-party cloud: your devices sync, offload heavier AI, and back up directly over Wi-Fi, LAN, or VPN.")
                .font(StyType.caption)
                .foregroundStyle(Sty.inkMuted)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(StySize.space4)
        .background(Sty.surface, in: StyShape.lg)
    }
}

private struct TourFirstLinkPreview: View {
    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            Text("How to set up your mesh")
                .font(StyType.caption)
                .foregroundStyle(Sty.honeyText)
            TourRomanStep(num: "I", title: "Choose your Atrium", desc: "Open Settings on your desktop, server, or always-on tablet to host your home vault.")
            TourRomanStep(num: "II", title: "Pair your devices", desc: "Tap Pair a device, enter the short code, and confirm the matching emoji.")
            TourRomanStep(num: "III", title: "Sync, offload AI & back up", desc: "Notes flow between Phone, Tablet, and Laptop automatically — on your own network.")
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(StySize.space4)
        .background(Sty.surface, in: StyShape.lg)
    }
}

private struct TourRomanStep: View {
    let num: String
    let title: String
    let desc: String

    var body: some View {
        HStack(alignment: .top, spacing: StySize.space3) {
            Text(num)
                .font(StyType.caption)
                .foregroundStyle(Sty.honeyText)
                .frame(width: 26, height: 26)
                .background(Sty.honeyTint, in: Circle())
            VStack(alignment: .leading, spacing: 2) {
                Text(title).font(StyType.bodyStrong).foregroundStyle(Sty.ink)
                Text(desc).font(StyType.small).foregroundStyle(Sty.inkMuted)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, StySize.space3)
        .padding(.vertical, StySize.space2)
        .background(Sty.bg, in: StyShape.md)
    }
}

private struct TourSampleRow: View {
    let title: String
    let subtitle: String

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(title)
                .font(StyType.bodyStrong)
                .foregroundStyle(Sty.ink)
            Text(subtitle)
                .font(StyType.small)
                .foregroundStyle(Sty.inkMuted)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, StySize.space3)
        .padding(.vertical, StySize.space2)
        .background(Sty.bg, in: StyShape.md)
        .overlay { StyShape.md.stroke(Sty.border, lineWidth: 1) }
    }
}
