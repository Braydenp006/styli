import StyliKit
import Stylicore
import SwiftUI
import UIKit

// The first-run tour (docs/TOUR.md). Each step shows the real screen, filled with the core's sample (MobileTourSample: a
// small library, its trash, two recordings and a large made-up Nexus map) in place of the notes folder, so nothing the
// tour shows is read from or written to the vault. The screens take no touches while it runs: the tour's own layer is
// over them. What a step explains is marked in the screen's own code with .tourTarget, and the tour spotlights it.

/// The tour's state, and where the marked parts of the screens are.
@MainActor
final class TourState: ObservableObject {
    static let shared = TourState()
    private static let doneKey = "styli.tour.done"
    static let hideHelpKey = "styli.tour.hideHelp"

    @Published var active = false
    @Published var step = 0
    @Published var sub = 0 // which of the step's points is shown
    @Published var sectionFilter: AppSection? = nil // non-nil when replaying the tour for just one section
    @Published var hideHelp: Bool = UserDefaults.standard.bool(forKey: hideHelpKey)
    private(set) var feed: TourFeed?
    /// Where each part marked with .tourTarget is, in the window. Kept even while no tour runs, as a screen measures its
    /// parts when it first shows; the tour draws again only while it runs.
    var frames: [String: CGRect] = [:] { didSet { if (active || EditorTour.shared.running != nil) && frames != oldValue { objectWillChange.send() } } }

    var isDone: Bool { UserDefaults.standard.bool(forKey: Self.doneKey) }

    func setHideHelp(_ hide: Bool) {
        hideHelp = hide
        UserDefaults.standard.set(hide, forKey: Self.hideHelpKey)
    }

    func start(fromIntro: Bool = false) {
        if feed == nil { feed = TourFeed.make() }
        sectionFilter = nil
        step = fromIntro ? 0 : 1; sub = 0
        active = true
    }

    /// Replays only the tour steps belonging to `section` (invoked from the screen's `?` help button).
    func start(section: AppSection) {
        guard let first = TOUR.indices.first(where: { $0 > 0 && TOUR[$0].section == section }) else { return }
        if feed == nil { feed = TourFeed.make() }
        sectionFilter = section
        step = first; sub = 0
        active = true
    }

    /// The first start, on an empty notes folder: offer the tour once.
    func maybeOffer(isEmpty: Bool) {
        guard !UserDefaults.standard.bool(forKey: "styliShots") else { return }
        if !active && isEmpty && !isDone { start(fromIntro: true) }
    }

    func dismiss() {
        UserDefaults.standard.set(true, forKey: Self.doneKey)
        active = false; sectionFilter = nil; feed = nil
    }

    /// What the screens are given in place of the notes folder at this step, or nil for the real one.
    var shown: TourFeed? {
        guard active, var f = feed, TOUR.indices.contains(step), TOUR[step].sample else { return nil }
        f.reveal = TOUR[step].id == "nexus"
        f.showPath = TOUR[step].id == "paths"
        return f
    }
}

/// The sample, as the screens take it.
struct TourFeed {
    let library: LibraryModel
    let map: NexusMap
    let path: [Int]
    let audire: String // as the core's AudireJSON
    var reveal = false // the Nexus builds itself, topic by topic
    var showPath = false // the Nexus shows the sample path

    /// The sample path as the Nexus draws a route: each leg is a link on the map.
    var route: PathRules.Route {
        PathRules.Route(path, zip(path, path.dropFirst()).map { PathRules.Leg($0, $1, true) })
    }

    @MainActor static func make() -> TourFeed? {
        guard let o = try? JSONSerialization.jsonObject(with: Data(MobileTourSample().utf8)) as? [String: Any],
              let nexus = o["nexus"], let n = try? JSONSerialization.data(withJSONObject: nexus),
              let map = try? NexusMap.parse(String(decoding: n, as: UTF8.self)),
              let rec = o["audire"], let a = try? JSONSerialization.data(withJSONObject: rec) else { return nil }
        func kind(_ s: Any?) -> FileKind { s as? String == "markdown" ? .markdown : s as? String == "pdf" ? .pdf : .ink }
        let folders = (o["library"] as? [[String: Any]] ?? []).map { f in
            (f["folder"] as? String ?? "", (f["notes"] as? [[String: Any]] ?? []).map { ($0["name"] as? String ?? "", kind($0["kind"])) })
        }
        let trash = (o["trash"] as? [[String: Any]] ?? []).map { t in
            (t["name"] as? String ?? "", kind(t["kind"]), t["from"] as? String ?? "", t["at"] as? Int ?? 0)
        }
        return TourFeed(library: LibraryModel.tourSample(folders, trash), map: map, path: o["path"] as? [Int] ?? [],
                        audire: String(decoding: a, as: UTF8.self))
    }
}

private struct TourFeedKey: EnvironmentKey { static let defaultValue: TourFeed? = nil }
extension EnvironmentValues {
    /// The tour's sample while a step shows it; the Nexus and Audire read it in place of the core.
    var tourFeed: TourFeed? {
        get { self[TourFeedKey.self] }
        set { self[TourFeedKey.self] = newValue }
    }
}

extension View {
    /// Marks a part of a screen the tour can point at. Global frames, as the sections sit in hosting views of their own.
    @MainActor func tourTarget(_ id: String) -> some View {
        background(GeometryReader { g in
            Color.clear
                .onAppear { TourState.shared.frames[id] = g.frame(in: .global) }
                .onChange(of: g.frame(in: .global)) { _, f in TourState.shared.frames[id] = f }
        })
    }
}

// MARK: The steps

/// A point of a step: what it spotlights and says. A point with `tap` asks the person to tap that section in the tab bar
/// (or the rail), and the tour goes on when they do: they learn the way round as they go.
private struct TourPoint { let target: String?; let text: String; var tap: AppSection? = nil }

private struct TourStep {
    let id: String
    let section: AppSection
    let sample: Bool // the screen shows the sample, not the notes folder
    let title: String
    let points: [TourPoint]
}

private func P(_ target: String?, _ text: String) -> TourPoint { TourPoint(target: target, text: text) }
private func Tap(_ s: AppSection, _ text: String) -> TourPoint { TourPoint(target: "bar.\(s.rawValue)", text: text, tap: s) }

private let MESH_TEXT = "Styli works on its own. Link your phone, tablet and computer through an atrium at home to keep every note in step, hand heavy AI jobs to the strongest machine, and keep backups, with no cloud in between."

private let AI_TEXT = "An AI you run yourself, on your atrium or on your phone or tablet, reads your handwriting into Markdown, turns sketches into diagrams, links related notes and writes up your recordings. Your notes never go to anyone else's server."

/// The steps drawn as a chart on a plain page, with no spotlight.
private let CHART_STEPS: Set<String> = ["mesh", "ai"]

private let TOUR: [TourStep] = [
    TourStep(id: "welcome", section: .tabularium, sample: false, title: "Welcome to Styli", points: [
        P(nil, "A short tour of your notes, the Nexus, Audire and Trash. It uses sample notes, so nothing of yours changes."),
    ]),
    TourStep(id: "tabularium", section: .tabularium, sample: true, title: "Your Tabularium", points: [
        P("tab.search", "Every notebook, Markdown note and PDF lives here. Search them by name."),
        P("tab.kinds", "Show only handwritten notes, Markdown or PDFs."),
        P("tab.recent", "The notes you opened last stay at hand."),
        P("tab.folders", "Folders keep related notes together, with folders inside them as deep as you like. Swipe right to see them all, or to go back out of one."),
        P("tab.add", "Make a new folder or note here."),
        P("tab.quick", "Tap Quick note to jot something down fast, or hold it for a handwritten note or today's daily note."),
        Tap(.nexus, "Now tap Nexus to see how your notes link together."),
    ]),
    TourStep(id: "nexus", section: .nexus, sample: true, title: "Your Nexus", points: [
        P(nil, "As you write, Styli links related notes and gathers them into topics, until your notes form a map of what you know. This one is made up; yours grows with your notes."),
    ]),
    TourStep(id: "nexus-views", section: .nexus, sample: true, title: "Clusters and the list", points: [
        P("nexus.clusters", "Clusters shows the map by topic. Each topic's name sits over its notes, and the notes are named as you zoom in."),
        P("nexus.search", "Search for a note to find it on the map, or pick one cluster from All clusters to see it on its own."),
        P("nexus.list", "List shows the same notes as a list, grouped by topic, biggest first. Tap a note there to find it on the map."),
    ]),
    TourStep(id: "paths", section: .nexus, sample: true, title: "Paths", points: [
        P("nexus.paths", "A path is a route through your notes: a course, a project, a reading list. On the map it runs stop by stop, each one numbered."),
        Tap(.audire, "Next, tap Audire for your recordings."),
    ]),
    TourStep(id: "audire", section: .audire, sample: true, title: "Audire", points: [
        P("audire.record", "Record a meeting or a voice note. Styli writes the transcript and fills out a note from it."),
        P("audire.list", "Each recording keeps its audio and its transcript, with who said what."),
        P("audire.sort", "Sort the recordings by date, name or length."),
        P("audire.row", "Tap a recording to open it: play it back, read the transcript, name who spoke and fill out its note."),
        P("bar.audire", "While a recording runs, it sits in this bar at the bottom of every screen. Tap it there to open the full recording view, with the live note, pause and stop."),
        Tap(.trash, "Tap Trash to see where deleted notes go."),
    ]),
    TourStep(id: "trash", section: .trash, sample: true, title: "Trash", points: [
        P("trash.items", "Deleted notes wait here first, so nothing is lost by accident. Restore them, or delete them for good from this device or everywhere."),
        Tap(.settings, "Last, tap Settings: your other devices."),
    ]),
    TourStep(id: "mesh", section: .settings, sample: false, title: "Beyond one device", points: [P(nil, MESH_TEXT)]),
    TourStep(id: "ai", section: .settings, sample: false, title: "What your AI does", points: [P(nil, AI_TEXT)]),
    TourStep(id: "pair", section: .settings, sample: false, title: "Link your first device", points: [
        P(nil, "Pick one device as your atrium, an always-on computer or tablet at home, then pair the others with four magic words over your Wi-Fi or VPN. Replay this tour any time from Settings, Help."),
    ]),
    TourStep(id: "next", section: .tabularium, sample: false, title: "Where to next?", points: [
        P(nil, "Pick one to try now. The ink and Markdown editors each have a short tour of their own. Each help button keeps this list until you have tried them all."),
    ]),
]

// MARK: The tour's layer

struct TourOverlay: View {
    @ObservedObject private var tour = TourState.shared
    @ObservedObject private var start = GettingStarted.shared
    let section: AppSection // the section shown: a tap on the one a point asks for moves the tour on
    let onSelectSection: (AppSection) -> Void
    var onStartPairing: () -> Void = {}
    @State private var card = CGRect.zero
    @State private var drawn: CGFloat = 0 // how much of the trail is drawn
    @State private var lastHole: CGRect? // kept while the next part is not measured yet, so the spotlight never blinks off

    private var reduced: Bool { StyA11y.calm }

    var body: some View {
        if tour.active, TOUR.indices.contains(tour.step) {
            let step = TOUR[tour.step]
            let pts = visiblePoints(step)
            let point = pts[min(tour.sub, pts.count - 1)]
            GeometryReader { g in
                let origin = g.frame(in: .global).origin
                let safe = TabBarSpots.safeInsets()
                let topInset = max(g.safeAreaInsets.top, safe.top)
                let bottomInset = max(g.safeAreaInsets.bottom, safe.bottom)
                let found = point.target.flatMap { tour.frames[$0] ?? point.tap.flatMap(TabBarSpots.frame) }
                    .map { $0.offsetBy(dx: -origin.x, dy: -origin.y).insetBy(dx: point.tap != nil ? 0 : -6, dy: point.tap != nil ? 0 : -6) }
                    .flatMap { $0.intersects(CGRect(origin: .zero, size: g.size)) ? $0 : nil }
                let hole = found ?? (point.target != nil && !CHART_STEPS.contains(step.id) ? lastHole : nil)
                let cardOnTop = (hole?.midY ?? 0) > g.size.height * 0.55
                ZStack {
                    if CHART_STEPS.contains(step.id) {
                        Sty.bg
                        Group { if step.id == "ai" { AiTablet() } else { MeshChart() } }.padding(.horizontal, StySize.space5)
                            .frame(maxWidth: 420).frame(maxHeight: .infinity, alignment: .top)
                            .padding(.top, topInset + StySize.space5)
                    } else {
                        // The dim, with a hole round what this point is about. It takes every touch, so the screen under
                        // the tour can't be changed.
                        Path { p in
                            p.addRect(CGRect(origin: .zero, size: g.size))
                            if let hole {
                                let r: CGFloat = point.tap != nil ? 12 : 14
                                p.addRoundedRect(in: hole, cornerSize: CGSize(width: r, height: r))
                            }
                        }
                        .fill(Color.black.opacity(step.id == "nexus" ? 0.15 : 0.5), style: FillStyle(eoFill: true))
                        .animation(styMotion(.spring(duration: 0.4)), value: hole)
                    }
                    if let hole {
                        RoundedRectangle(cornerRadius: point.tap != nil ? 12 : 14, style: .continuous).stroke(Sty.honey, lineWidth: 2)
                            .frame(width: hole.width, height: hole.height).position(x: hole.midX, y: hole.midY)
                            .allowsHitTesting(false)
                            .animation(styMotion(.spring(duration: 0.4)), value: hole)
                        if card != .zero {
                            HandTrail(from: trailStart(card, hole, cardOnTop), to: trailEnd(hole, cardOnTop))
                                .trim(from: 0, to: drawn)
                                .stroke(Sty.honey, style: StrokeStyle(lineWidth: 2.2, lineCap: .round, lineJoin: .round))
                        }
                    }
                    caption(step, point)
                        .background(GeometryReader { c in Color.clear.onAppear { card = c.frame(in: .named("tour")) }
                            .onChange(of: c.frame(in: .named("tour"))) { _, f in card = f } })
                        .padding(.horizontal, StySize.space4)
                        .padding(.top, topInset + StySize.space3)
                        .padding(.bottom, bottomInset + StySize.space4)
                        .frame(maxHeight: .infinity, alignment: step.id == "welcome" ? .center : (cardOnTop ? .top : .bottom))
                }
                .coordinateSpace(name: "tour")
                .animation(styMotion(.spring(duration: 0.4)), value: cardOnTop)
                // The screens under the tour take no touches, but for the tab a point asks for: taps there go through.
                .contentShape(Path { p in
                    p.addRect(CGRect(origin: .zero, size: g.size))
                    if point.tap != nil, let hole { p.addRect(hole.insetBy(dx: -18, dy: -18)) }
                }, eoFill: true)
                .onTapGesture {}
                .onChange(of: found) { _, f in if let f { lastHole = f } }
                .onAppear { if let found { lastHole = found } }
            }
            .ignoresSafeArea()
            .transition(.opacity)
            .onChange(of: tour.step, initial: true) { _, s in enter(s) }
            .onChange(of: tour.sub) { _, _ in drawTrail() }
            .onChange(of: start.request) { _, b in
                guard b != nil, TOUR.indices.contains(tour.step), TOUR[tour.step].id == "next" else { return }
                tour.dismiss()
            }
            .onChange(of: section) { _, s in
                guard TOUR.indices.contains(tour.step) else { return }
                let st = TOUR[tour.step]
                if st.points[min(tour.sub, st.points.count - 1)].tap == s { withAnimation(styMotion(.easeInOut(duration: 0.25))) { tour.sub = 0; tour.step += 1 } }
            }
            // CI App Preview recording (-styliPreview YES): auto-plays the tour in ~26s (Apple's 15–30s preview window).
            .task(id: "\(tour.step)-\(tour.sub)") {
                guard UserDefaults.standard.bool(forKey: "styliPreview"), TOUR.indices.contains(tour.step) else { return }
                try? await Task.sleep(for: .seconds(Self.previewDwell(step: tour.step, sub: tour.sub)))
                guard !Task.isCancelled, tour.active, TOUR.indices.contains(tour.step) else { return }
                let st = TOUR[tour.step]
                if tour.step == TOUR.count - 1 && tour.sub >= st.points.count - 1 {
                    finish()
                } else {
                    next(st)
                }
            }
        }
    }

    /// Scales each tour point's dwell time so the full tour always fits Apple's 15–30s App Preview window (~26s).
    private static func previewDwell(step: Int, sub: Int) -> Double {
        func weight(_ s: TourStep, _ p: TourPoint) -> Double {
            if p.tap != nil { return 0.65 }
            if s.id == "nexus" { return 2.8 }
            if s.id == "paths" || CHART_STEPS.contains(s.id) || s.id == "pair" { return 1.5 }
            return 1.0
        }
        let total = TOUR.dropFirst().reduce(0.0) { acc, s in acc + s.points.reduce(0.0) { $0 + weight(s, $1) } }
        guard total > 0, TOUR.indices.contains(step) else { return 1.5 }
        let s = TOUR[step]
        let p = s.points[min(sub, s.points.count - 1)]
        return 26.0 * weight(s, p) / total
    }

    private func enter(_ s: Int) {
        guard TOUR.indices.contains(s) else { return }
        lastHole = nil
        if section != TOUR[s].section { onSelectSection(TOUR[s].section) }
        if TOUR[s].section == .settings { AppSettingsStore.shared.open(.sync) }
        drawTrail()
    }

    /// The trail draws itself in like a pen stroke, once the screen has settled under it.
    private func drawTrail() {
        drawn = 0
        if reduced { drawn = 1; return }
        withAnimation(.easeOut(duration: 0.7).delay(0.35)) { drawn = 1 }
    }

    private func trailStart(_ card: CGRect, _ hole: CGRect, _ cardOnTop: Bool) -> CGPoint {
        CGPoint(x: min(max(hole.midX, card.minX + 40), card.maxX - 40), y: cardOnTop ? card.maxY + 6 : card.minY - 6)
    }

    private func trailEnd(_ hole: CGRect, _ cardOnTop: Bool) -> CGPoint {
        CGPoint(x: hole.midX, y: cardOnTop ? hole.minY - 6 : hole.maxY + 6)
    }

    private func visiblePoints(_ step: TourStep) -> [TourPoint] {
        guard tour.sectionFilter != nil else { return step.points }
        let kept = step.points.filter { $0.tap == nil }
        return kept.isEmpty ? step.points : kept
    }

    private func isLastStep() -> Bool {
        guard let filter = tour.sectionFilter else { return tour.step == TOUR.count - 1 }
        return !TOUR.indices.contains { $0 > tour.step && TOUR[$0].section == filter }
    }

    private func isFirstStep() -> Bool {
        guard let filter = tour.sectionFilter else { return tour.step == 0 }
        return !TOUR.indices.contains { $0 > 0 && $0 < tour.step && TOUR[$0].section == filter }
    }

    private func caption(_ step: TourStep, _ point: TourPoint) -> some View {
        let pts = visiblePoints(step)
        let lastPoint = tour.sub >= pts.count - 1
        let last = isLastStep()
        let scoped = tour.sectionFilter != nil
        let count = TOUR.count - 1 // the welcome is not counted
        return VStack(alignment: .leading, spacing: StySize.space2) {
            if !scoped && tour.step > 0 {
                Text("\(PathRules.roman(tour.step)) of \(PathRules.roman(count))").font(StyType.caption).foregroundStyle(Sty.inkMuted)
            }
            Text(step.title).font(StyType.heading).foregroundStyle(Sty.ink).accessibilityAddTraits(.isHeader)
            Text(point.text).font(StyType.body).foregroundStyle(Sty.inkMuted).fixedSize(horizontal: false, vertical: true)
            if step.id == "welcome" { ComingFromPicker().padding(.top, StySize.space2) }
            if step.id == "next" { GettingStartedList(showDone: false).multilineTextAlignment(.leading) }
            HStack(spacing: 6) {
                if !scoped && tour.step > 0 {
                    ForEach(1...count, id: \.self) { i in
                        Capsule().fill(i == tour.step ? Sty.honey : (i < tour.step ? Sty.borderStrong : Sty.border))
                            .frame(width: i == tour.step ? 18 : 6, height: 6)
                    }
                }
                Spacer(minLength: StySize.space2)
                Button(tour.step == 0 ? "Not now" : (last && !scoped ? "Do it later" : "Skip")) { finish() }
                    .font(StyType.ui).foregroundStyle(Sty.inkMuted).frame(minHeight: StySize.touch).padding(.horizontal, StySize.space2)
                if !isFirstStep() || tour.sub > 0 {
                    Button("Back") { back() }
                        .font(StyType.ui).foregroundStyle(Sty.ink).frame(minHeight: StySize.touch).padding(.horizontal, StySize.space2)
                }
                if step.id == "next" && !scoped {
                    Button("Pair a device") { finish(); onStartPairing() }.buttonStyle(StyButtonStyle())
                }
                if point.tap == nil {
                    Button(tour.step == 0 ? "Take the tour" : (last && lastPoint ? "Done" : "Next")) { next(step) }
                        .buttonStyle(StyButtonStyle(primary: true))
                }
            }
            .padding(.top, StySize.space2)
            .animation(styMotion(.spring(duration: 0.3)), value: tour.step)
        }
        .padding(StySize.space5)
        .frame(maxWidth: 480, alignment: .leading)
        .stySurface(in: StyShape.lg, depth: .card)
        .animation(styMotion(.easeInOut(duration: 0.2)), value: "\(tour.step)-\(tour.sub)")
        .accessibilityElement(children: .contain)
    }

    private func next(_ step: TourStep) {
        let pts = visiblePoints(step)
        if tour.sub < pts.count - 1 { tour.sub += 1; return }
        if let filter = tour.sectionFilter {
            if let nextIdx = TOUR.indices.first(where: { $0 > tour.step && TOUR[$0].section == filter }) {
                withAnimation(styMotion(.easeInOut(duration: 0.25))) { tour.sub = 0; tour.step = nextIdx }
            } else {
                tour.dismiss()
            }
            return
        }
        if tour.step == TOUR.count - 1 { finish(); return }
        withAnimation(styMotion(.easeInOut(duration: 0.25))) { tour.sub = 0; tour.step += 1 }
    }

    private func back() {
        if tour.sub > 0 { tour.sub -= 1; return }
        if let filter = tour.sectionFilter {
            guard let prev = TOUR.indices.last(where: { $0 > 0 && $0 < tour.step && TOUR[$0].section == filter }) else { return }
            let pts = visiblePoints(TOUR[prev])
            withAnimation(styMotion(.easeInOut(duration: 0.25))) { tour.sub = max(0, pts.count - 1); tour.step = prev }
            return
        }
        guard tour.step > 0 else { return }
        let prev = tour.step - 1
        let pts = TOUR[prev].points
        // Skip trailing tap-tab prompts when going backwards so the previous screen opens directly.
        let targetSub = pts.lastIndex(where: { $0.tap == nil }) ?? 0
        withAnimation(styMotion(.easeInOut(duration: 0.25))) { tour.sub = targetSub; tour.step = prev }
    }

    private func finish() {
        let scoped = tour.sectionFilter != nil
        let atList = TOUR.indices.contains(tour.step) && TOUR[tour.step].id == "next"
        tour.dismiss()
        if !scoped { onSelectSection(.tabularium) }
        // A full tour left before its last step still offers the list of what to try first; at that step it was shown.
        if !scoped && !atList && !GettingStarted.shared.open.isEmpty { GettingStarted.shared.showing = true }
    }
}

/// Where a section's button is in the phone's tab bar. SwiftUI's TabView can't mark its own buttons, so they are found
/// in the window's UIKit views; failing that, the bar is split evenly between the sections.
@MainActor private enum TabBarSpots {
    static func safeInsets() -> UIEdgeInsets {
        UIApplication.shared.connectedScenes.compactMap { ($0 as? UIWindowScene)?.keyWindow }.first?.safeAreaInsets ?? .zero
    }

    static func frame(_ s: AppSection) -> CGRect? {
        guard let window = UIApplication.shared.connectedScenes.compactMap({ ($0 as? UIWindowScene)?.keyWindow }).first,
              let bar = find(window), let i = AppSection.allCases.firstIndex(of: s) else { return nil }
        // First look for the exact UILabel matching the section's title inside the tab bar: its horizontal centre and
        // the icon directly above it track the exact icon on every iPhone/iPad (including iOS 26 floating pill bars).
        if let label = findLabel(bar, title: s.title) {
            let lf = label.convert(label.bounds, to: nil)
            if lf.width > 0 {
                return CGRect(x: lf.midX - 20, y: lf.minY - 30, width: 40, height: 32)
            }
        }
        var buttons: [UIView] = []
        collect(bar, &buttons)
        buttons = buttons.filter { !$0.isHidden && $0.alpha > 0 && $0.bounds.width > 0 }
            .sorted { $0.convert($0.bounds, to: nil).minX < $1.convert($1.bounds, to: nil).minX }
        if buttons.count == AppSection.allCases.count {
            let bf = buttons[i].convert(buttons[i].bounds, to: nil)
            return CGRect(x: bf.midX - 20, y: bf.minY + 4, width: 40, height: 32)
        }
        let f = bar.convert(bar.bounds, to: nil), w = f.width / CGFloat(AppSection.allCases.count)
        return CGRect(x: f.minX + w * CGFloat(i) + (w - 40) / 2, y: f.minY + 6, width: 40, height: 32)
    }

    private static func findLabel(_ v: UIView, title: String) -> UILabel? {
        if let l = v as? UILabel, !l.isHidden, l.text == title { return l }
        for sub in v.subviews { if let found = findLabel(sub, title: title) { return found } }
        return nil
    }

    private static func find(_ v: UIView) -> UITabBar? {
        if let b = v as? UITabBar, !b.isHidden { return b }
        for sub in v.subviews { if let b = find(sub) { return b } }
        return nil
    }

    private static func collect(_ v: UIView, _ out: inout [UIView]) {
        for sub in v.subviews {
            let name = String(describing: type(of: sub))
            if name.contains("TabBarButton") || name.contains("TabButton") { out.append(sub) } else { collect(sub, &out) }
        }
    }
}

/// A trail that looks drawn by hand: a gentle curve with a slight, steady wobble, as the tour's mesh chart.
private struct HandTrail: SwiftUI.Shape {
    let from: CGPoint
    let to: CGPoint

    func path(in rect: CGRect) -> Path {
        let dx = to.x - from.x, dy = to.y - from.y
        let len = max(hypot(dx, dy), 1)
        let nx = -dy / len, ny = dx / len // across the line
        let bow = min(len * 0.18, 40) * (dx >= 0 ? 1 : -1)
        let c = CGPoint(x: (from.x + to.x) / 2 + nx * bow, y: (from.y + to.y) / 2 + ny * bow)
        var p = Path()
        let steps = max(Int(len / 6), 8)
        for k in 0...steps {
            let t = CGFloat(k) / CGFloat(steps), u = 1 - t
            let x = u * u * from.x + 2 * u * t * c.x + t * t * to.x
            let y = u * u * from.y + 2 * u * t * c.y + t * t * to.y
            let w = (sin(CGFloat(k) * 0.9) * 0.6 + sin(CGFloat(k) * 0.37) * 0.5) * sin(.pi * t) // none at the ends
            let q = CGPoint(x: x + nx * w, y: y + ny * w)
            if k == 0 { p.move(to: q) } else { p.addLine(to: q) }
        }
        return p
    }
}

// MARK: The mesh chart

/// Step VII's chart: the phone, tablet and computer, each joined to the atrium at home, drawn in like a pen sketch
/// (docs/TOUR.md, mockup A). Drawn on a 342 by 452 grid, scaled to fit.
struct MeshChart: View {
    @Environment(\.colorScheme) private var scheme
    @State private var start = Date()
    private var reduced: Bool { StyA11y.calm }

    private static let rawGeometry: [([CGPoint], Double, Bool)] = {
        func rrect(_ x: CGFloat, _ y: CGFloat, _ w: CGFloat, _ h: CGFloat, _ r: CGFloat) -> [CGPoint] {
            var pts: [CGPoint] = []
            let corners = [(x + w - r, y + r, -90.0), (x + w - r, y + h - r, 0.0), (x + r, y + h - r, 90.0), (x + r, y + r, 180.0)]
            for (cx, cy, a0) in corners {
                for k in 0...6 { let a = (a0 + Double(k) * 15) * .pi / 180; pts.append(CGPoint(x: cx + r * cos(a), y: cy + r * sin(a))) }
            }
            pts.append(pts[0])
            return pts
        }
        func line(_ pts: [(CGFloat, CGFloat)]) -> [CGPoint] { pts.map { CGPoint(x: $0.0, y: $0.1) } }
        func quad(_ a: CGPoint, _ c: CGPoint, _ b: CGPoint) -> [CGPoint] {
            (0...20).map { k in let t = CGFloat(k) / 20, u = 1 - t; return CGPoint(x: u * u * a.x + 2 * u * t * c.x + t * t * b.x, y: u * u * a.y + 2 * u * t * c.y + t * t * b.y) }
        }
        func wave(_ x: CGFloat, _ y: CGFloat, _ n: Int) -> [CGPoint] {
            (0...(n * 8)).map { k in CGPoint(x: x + CGFloat(k) * 2, y: y - 5 * sin(CGFloat(k) / 8 * .pi)) }
        }
        func circle(_ cx: CGFloat, _ cy: CGFloat, _ r: CGFloat) -> [CGPoint] {
            (0...16).map { k in let a = Double(k) / 16 * 2 * .pi; return CGPoint(x: cx + r * cos(a), y: cy + r * sin(a)) }
        }
        let ink: [([CGPoint], Double)] = [
            (line([(134, 190), (171, 164), (208, 190), (134, 190)]), 0), (line([(138, 196), (204, 196)]), 0),
            (line([(146, 200), (146, 230)]), 0.3), (line([(160, 200), (160, 230)]), 0.35), (line([(182, 200), (182, 230)]), 0.4), (line([(196, 200), (196, 230)]), 0.45),
            (line([(132, 234), (210, 234)]), 0.5), (line([(128, 240), (214, 240)]), 0.55),
            (rrect(44, 40, 54, 94, 10), 1.5), (line([(62, 50), (80, 50)]), 1.7), (circle(71, 122, 3), 1.7),
            (rrect(236, 30, 86, 114, 10), 1.7), (wave(252, 70, 3), 2.0), (wave(252, 90, 2), 2.05), (line([(298, 164), (332, 120)]), 2.1),
            (rrect(122, 314, 98, 62, 6), 1.9), (line([(106, 378), (236, 378), (228, 390), (114, 390), (106, 378)]), 2.1),
        ]
        let honey: [([CGPoint], Double)] = [
            (quad(CGPoint(x: 100, y: 104), CGPoint(x: 126, y: 132), CGPoint(x: 140, y: 180)), 0.9),
            (quad(CGPoint(x: 232, y: 114), CGPoint(x: 212, y: 142), CGPoint(x: 200, y: 180)), 1.1),
            (quad(CGPoint(x: 171, y: 310), CGPoint(x: 166, y: 282), CGPoint(x: 171, y: 250)), 1.3),
        ]
        return ink.enumerated().map { (MeshChart.sketchPoints($1.0, seed: $0), $1.1, false) }
             + honey.enumerated().map { (MeshChart.sketchPoints($1.0, seed: 40 + $0), $1.1, true) }
    }()

    /// Sketchy point lists for seeding the iPad sample notebook with the "Beyond one device" ink drawing.
    static let sampleStrokes: [([CGPoint], Bool)] = rawGeometry.map { ($0.0, $0.2) }

    /// Each stroke with when it starts drawing (seconds) and whether it is a honey link.
    private static let strokes: [(Path, Double, Bool)] = rawGeometry.map { pts, at, honey in
        var p = Path()
        for (i, pt) in pts.enumerated() { if i == 0 { p.move(to: pt) } else { p.addLine(to: pt) } }
        return (p, at, honey)
    }

    /// The points as a pen would draw them: each run cut into short steps that wander a little either side.
    static func sketchPoints(_ pts: [CGPoint], seed: Int) -> [CGPoint] {
        var out: [CGPoint] = []
        var k = 0
        for i in pts.indices {
            if i == 0 { out.append(pts[0]); continue }
            let a = pts[i - 1], b = pts[i]
            let len = hypot(b.x - a.x, b.y - a.y)
            let n = max(Int(len / 5), 1)
            for j in 1...n {
                let t = CGFloat(j) / CGFloat(n)
                let w = j == n && i == pts.count - 1 ? 0 : (sin(CGFloat(k + seed) * 1.3) * 0.5 + sin(CGFloat(k + seed) * 0.45) * 0.45)
                let nx = len > 0 ? -(b.y - a.y) / len : 0, ny = len > 0 ? (b.x - a.x) / len : 0
                out.append(CGPoint(x: a.x + (b.x - a.x) * t + nx * w, y: a.y + (b.y - a.y) * t + ny * w))
                k += 1
            }
        }
        return out
    }

    /// The points as a SwiftUI Path.
    fileprivate static func sketch(_ pts: [CGPoint], seed: Int) -> Path {
        var p = Path()
        for (i, pt) in sketchPoints(pts, seed: seed).enumerated() {
            if i == 0 { p.move(to: pt) } else { p.addLine(to: pt) }
        }
        return p
    }

    static let labels: [(String, CGFloat, CGFloat, CGFloat, Bool, Bool)] = [ // text, x, y, size, strong, honey; x 104 is a right edge, the rest centres
        ("your atrium", 104, 210, 24, true, true), ("at home", 104, 232, 19, false, false),
        ("phone", 71, 156, 24, true, false), ("voice, reading", 71, 176, 19, false, false),
        ("tablet", 279, 180, 24, true, false), ("ink, handwriting", 279, 200, 19, false, false),
        ("computer", 171, 412, 24, true, false), ("typing, heavy AI jobs", 171, 434, 19, false, false),
    ]

    var body: some View {
        TimelineView(.animation(paused: reduced)) { tl in
            let t = reduced ? 10 : tl.date.timeIntervalSince(start)
            Canvas { g, size in
                let s = min(size.width / 342, size.height / 452)
                g.translateBy(x: (size.width - 342 * s) / 2, y: 0)
                g.scaleBy(x: s, y: s)
                for (path, at, honey) in Self.strokes {
                    let p = min(max((t - at) / 0.8, 0), 1)
                    if p <= 0 { continue }
                    g.stroke(path.trimmedPath(from: 0, to: CGFloat(1 - pow(1 - p, 3))), with: .color(honey ? Sty.honey : Sty.ink),
                             style: StrokeStyle(lineWidth: honey ? 2.2 : 2, lineCap: .round, lineJoin: .round))
                }
                let fade = min(max((t - 2.4) / 0.6, 0), 1)
                for (text, x, y, size, strong, honey) in Self.labels {
                    let colour = honey ? Sty.honeyText : (strong ? Sty.ink : Sty.inkMuted)
                    let r = g.resolve(Text(text).font(.custom("Caveat-SemiBold", size: size)).foregroundColor(colour.opacity(fade)))
                    g.draw(r, at: CGPoint(x: x, y: y), anchor: x == 104 ? .trailing : .center)
                }
            }
        }
        .aspectRatio(342 / 452, contentMode: .fit)
        .onAppear { start = Date() }
        .accessibilityElement()
        .accessibilityLabel("A sketch: your phone, tablet and computer, each joined by a line to your atrium at home in the middle")
    }
}

// MARK: The AI tablet

/// The AI step's chart: a carved tablet listing what the AI does, I to IV, each row coming in with a small honey sketch of
/// it (docs/TOUR.md, mockup IV). Drawn on the mesh chart's 342 by 452 grid, scaled to fit.
private struct AiTablet: View {
    @State private var start = Date()
    private var reduced: Bool { StyA11y.calm }

    /// Each stroke with when it starts drawing (seconds) and whether it is honey.
    private static let strokes: [(Path, Double, Bool)] = {
        func rrect(_ x: CGFloat, _ y: CGFloat, _ w: CGFloat, _ h: CGFloat, _ r: CGFloat) -> [CGPoint] {
            var pts: [CGPoint] = []
            for (cx, cy, a0) in [(x + w - r, y + r, -90.0), (x + w - r, y + h - r, 0.0), (x + r, y + h - r, 90.0), (x + r, y + r, 180.0)] {
                for k in 0...6 { let a = (a0 + Double(k) * 15) * .pi / 180; pts.append(CGPoint(x: cx + r * cos(a), y: cy + r * sin(a))) }
            }
            pts.append(pts[0])
            return pts
        }
        func line(_ pts: [(CGFloat, CGFloat)]) -> [CGPoint] { pts.map { CGPoint(x: $0.0, y: $0.1) } }
        func wave(_ x: CGFloat, _ y: CGFloat, _ n: Int) -> [CGPoint] { (0...(n * 8)).map { k in CGPoint(x: x + CGFloat(k) * 2, y: y - 4 * sin(CGFloat(k) / 8 * .pi)) } }
        func circle(_ cx: CGFloat, _ cy: CGFloat, _ r: CGFloat) -> [CGPoint] { (0...16).map { k in let a = Double(k) / 16 * 2 * .pi; return CGPoint(x: cx + r * cos(a), y: cy + r * sin(a)) } }
        let ink: [([CGPoint], Double)] = [(rrect(14, 16, 314, 420, 14), 0), (rrect(24, 26, 294, 400, 8), 0.3)]
        let row = { (k: Int) in 0.9 + 0.7 * Double(k) }
        let honey: [([CGPoint], Double)] = [
            (wave(262, 98, 3), row(0)), (wave(262, 116, 2), row(0) + 0.15),                                        // writing
            (rrect(258, 184, 26, 20, 3), row(1)), (rrect(290, 210, 26, 20, 3), row(1) + 0.15), (line([(284, 196), (292, 212)]), row(1) + 0.3), // a diagram
            (circle(268, 296, 7), row(2)), (circle(308, 284, 7), row(2) + 0.15), (line([(275, 294), (301, 286)]), row(2) + 0.3), // two linked notes
            (line([(262, 384), (262, 372)]), row(3)), (line([(274, 390), (274, 366)]), row(3) + 0.06), (line([(286, 384), (286, 372)]), row(3) + 0.12),
            (line([(298, 394), (298, 362)]), row(3) + 0.18), (line([(310, 384), (310, 372)]), row(3) + 0.24),                      // sound
        ]
        return ink.enumerated().map { (MeshChart.sketch($1.0, seed: $0), $1.1, false) } + honey.enumerated().map { (MeshChart.sketch($1.0, seed: 60 + $0), $1.1, true) }
    }()

    private static let rows: [(String, String, String)] = [
        ("I", "Handwriting", "read into Markdown"), ("II", "Sketches", "turned into diagrams"),
        ("III", "Links", "found between your notes"), ("IV", "Recordings", "written up as notes"),
    ]

    var body: some View {
        TimelineView(.animation(paused: reduced)) { tl in
            let t = reduced ? 10 : tl.date.timeIntervalSince(start)
            Canvas { g, size in
                let s = min(size.width / 342, size.height / 452)
                g.translateBy(x: (size.width - 342 * s) / 2, y: 0)
                g.scaleBy(x: s, y: s)
                for (path, at, honey) in Self.strokes {
                    let p = min(max((t - at) / 0.7, 0), 1)
                    if p <= 0 { continue }
                    g.stroke(path.trimmedPath(from: 0, to: CGFloat(1 - pow(1 - p, 3))), with: .color(honey ? Sty.honey : Sty.ink),
                             style: StrokeStyle(lineWidth: honey ? 2.2 : 2, lineCap: .round, lineJoin: .round))
                }
                for (k, (numeral, title, line)) in Self.rows.enumerated() {
                    let fade = min(max((t - 0.9 - 0.7 * Double(k)) / 0.4, 0), 1)
                    let y = 100 + CGFloat(k) * 90
                    g.draw(g.resolve(Text(numeral).font(.custom("Marcellus", size: 26)).foregroundColor(Sty.honeyText.opacity(fade))), at: CGPoint(x: 70, y: y), anchor: .trailing)
                    g.draw(g.resolve(Text(title).font(.custom("Marcellus", size: 22)).foregroundColor(Sty.ink.opacity(fade))), at: CGPoint(x: 86, y: y - 10), anchor: .leading)
                    g.draw(g.resolve(Text(line).font(.custom("Caveat-SemiBold", size: 19)).foregroundColor(Sty.inkMuted.opacity(fade))), at: CGPoint(x: 86, y: y + 14), anchor: .leading)
                }
            }
        }
        .aspectRatio(342 / 452, contentMode: .fit)
        .onAppear { start = Date() }
        .accessibilityElement()
        .accessibilityLabel("A carved tablet: I, handwriting read into Markdown; II, sketches turned into diagrams; III, links found between your notes; IV, recordings written up as notes")
    }
}


/// A page's `?` help button, in its header beside the page's other buttons and drawn the same way they are: `look`
/// names theirs. It replays the tour for `section`, or hides help buttons from now on. Hidden while a tour runs, after
/// "Hide help buttons", and in CI screenshots.
struct HelpButton: View {
    enum Look { case glass, bordered, capsule }

    let section: AppSection
    var look: Look = .bordered
    @ObservedObject private var tour = TourState.shared
    @ObservedObject private var start = GettingStarted.shared

    var body: some View {
        if !tour.active && !tour.hideHelp && !UserDefaults.standard.bool(forKey: "styliShots") {
            Menu {
                if !start.open.isEmpty {
                    Section("Getting started") {
                        ForEach(start.open) { b in Button { start.go(b) } label: { Label(b.title, systemImage: b.icon) } }
                    }
                }
                Button("Replay tour for \(section.title)") { tour.start(section: section) }
                Button("Hide help buttons", role: .destructive) { tour.setHideHelp(true) }
            } label: { label }
            .menuStyle(.button)
            .buttonStyle(.plain)
            .accessibilityLabel("Help for \(section.title)")
        }
    }

    @ViewBuilder private var label: some View {
        let mark = Image(systemName: "questionmark").font(StyType.ui.weight(.semibold))
        switch look {
        case .glass:
            mark.foregroundStyle(Sty.ink).styGlassButton()
        case .bordered:
            // The bordered button's look (StyButtonStyle), square like the icon buttons beside it.
            mark.foregroundStyle(Sty.ink)
                .frame(width: StySize.touch, height: StySize.touch)
                .stySoft(in: StyShape.md, fill: Sty.raise, edge: Sty.borderStrong, sunk: false)
                .contentShape(StyShape.md)
        case .capsule:
            // The Nexus's Map, List and Paths buttons.
            mark.foregroundStyle(Sty.ink)
                .frame(width: StySize.touch, height: StySize.touch)
                .background(Sty.surface, in: Capsule()).overlay { Capsule().strokeBorder(Sty.edge, lineWidth: 1) }
                .contentShape(Capsule())
        }
    }
}
