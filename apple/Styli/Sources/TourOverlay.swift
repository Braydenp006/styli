import StyliKit
import Stylicore
import SwiftUI
import UIKit

// The first-run tour (docs/TOUR.md). Each step shows the real screen, filled with the core's sample (MobileTourSample: a
// small library, its trash, two recordings and a large made-up Nexus map) in place of the notes folder, so nothing the
// tour shows is read from or written to the vault. At the first start it opens on something of the person's own: a few
// notes about one thing, made for real, which the steps after it then show in the Tabularium and the Nexus. The screens take no touches while it runs: the tour's own layer is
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
    @Published var mine: TourMine? = nil // the notes made at the first step
    @Published var order: [Int] = [] // the order they are being joined in
    @Published var joined = false // and they are a path now
    @Published var joinFailed = false
    private(set) var firstStart = false // the first start, not a replay
    /// For developers' run of a first start on a device with notes: the same steps on a made-up library, and nothing kept.
    private(set) var trial = false
    private(set) var feed: TourFeed?
    private var own: LibraryModel? // the trial's library: empty, then with the notes made
    /// Where each part marked with .tourTarget is, in the window. Kept even while no tour runs, as a screen measures its
    /// parts when it first shows; the tour draws again only while it runs.
    var frames: [String: CGRect] = [:] { didSet { if (active || MiniTour.shared.running != nil) && frames != oldValue { objectWillChange.send() } } }

    var isDone: Bool { UserDefaults.standard.bool(forKey: Self.doneKey) }

    func setHideHelp(_ hide: Bool) {
        hideHelp = hide
        UserDefaults.standard.set(hide, forKey: Self.hideHelpKey)
    }

    func start(fromIntro: Bool = false, firstStart: Bool = false, trial: Bool = false) {
        if feed == nil { feed = TourFeed.make() }
        sectionFilter = nil; mine = nil; order = []; joined = false; joinFailed = false
        self.firstStart = firstStart; self.trial = trial
        own = trial ? LibraryModel.tourSample([], []) : nil
        step = fromIntro ? 0 : after(0); sub = 0
        active = true
    }

    // The steps this tour has: a replay makes no notes, and the step that joins them needs two.
    func has(_ i: Int) -> Bool { TOUR[i].when(self) && (sectionFilter == nil || (i > 0 && TOUR[i].section == sectionFilter)) }
    func after(_ i: Int) -> Int { TOUR.indices.first { $0 > i && has($0) } ?? TOUR.count }
    func before(_ i: Int) -> Int? { TOUR.indices.last { $0 < i && has($0) } }

    /// The first step's notes in a trial: as LibraryModel.makeFirst makes them, but only in the made-up library.
    func makeTrial(_ first: FirstNotes) throws -> TourMine {
        let made = try first.made()
        let l = LibraryModel.tourSample([(made.folder, made.notes.map { ($0.title, FileKind.markdown) })], [])
        own = l
        return TourMine(subject: first.name, folder: l.lib?.root.folders.first, notes: made.notes.map { ($0.title, "") })
    }

    /// CI's picture of one step, with made-up notes where the step shows the person's own (-styliTour <step>).
    func showForShots(_ id: String) {
        guard let i = TOUR.firstIndex(where: { $0.id == id }) else { return }
        start(fromIntro: true, firstStart: true)
        if id == "join" { mine = TourMine(subject: "Lisbon trip", folder: nil, notes: ["What I know", "What to do", "What I wonder"].map { ($0, "") }); order = [0, 1] }
        step = i
    }

    /// Replays only the tour steps belonging to `section` (invoked from the screen's `?` help button).
    func start(section: AppSection) {
        if feed == nil { feed = TourFeed.make() }
        sectionFilter = section; mine = nil; firstStart = false; trial = false; own = nil
        step = after(0); sub = 0
        active = step < TOUR.count
    }

    /// The first start, on an empty notes folder: offer the tour once.
    func maybeOffer(isEmpty: Bool) {
        guard !UserDefaults.standard.bool(forKey: "styliShots") else { return }
        if !active && isEmpty && !isDone { start(fromIntro: true, firstStart: true) }
    }

    func dismiss() {
        if !trial { UserDefaults.standard.set(true, forKey: Self.doneKey) }
        active = false; sectionFilter = nil; feed = nil; mine = nil; firstStart = false; trial = false; own = nil
    }

    /// What the screens are given in place of the notes folder at this step, or nil for the real one.
    var shown: TourFeed? {
        guard active, var f = feed, TOUR.indices.contains(step) else { return nil }
        if !TOUR[step].sample(self) {
            // A trial's own steps show its made-up library, never the notes folder.
            guard let own, TOUR[step].section == .tabularium else { return nil }
            f.library = own
            return f
        }
        f.reveal = TOUR[step].id == "nexus"
        f.showPath = TOUR[step].id == "paths"
        return f
    }
}

/// The notes made at the first step: their folder, and each one's title and path from the top of the notes folder.
struct TourMine {
    let subject: String
    let folder: Folder?
    let notes: [(title: String, path: String)]
}

/// The sample, as the screens take it.
struct TourFeed {
    var library: LibraryModel
    let map: NexusMap
    let path: [Int]
    let audire: String // as the core's AudireJSON
    let charts: [TourChart]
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
        let drawn = o["charts"].flatMap { try? JSONSerialization.data(withJSONObject: $0) }.flatMap { try? JSONDecoder().decode([TourChart].self, from: $0) } ?? []
        return TourFeed(library: LibraryModel.tourSample(folders, trash), map: map, path: o["path"] as? [Int] ?? [],
                        audire: String(decoding: a, as: UTF8.self), charts: drawn)
    }
}

/// One of the sample's pictures for the syncing step (the core's tour.Chart), on the mesh chart's 342 by 452 grid.
struct TourChart: Decodable {
    struct Stroke: Decodable { let pts: [CGFloat], at: Double, honey: Bool }
    struct Label: Decodable { let text: String, x: CGFloat, y: CGFloat, size: CGFloat, look: String }
    let alt: String, strokes: [Stroke], labels: [Label]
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

/// What a point says, which can depend on what was made at the first step.
private typealias Say = @MainActor (TourState) -> String

/// A point of a step: what it spotlights and says. A point with `tap` asks the person to tap that section in the tab bar
/// (or the rail), and the tour goes on when they do: they learn the way round as they go.
private struct TourPoint { let target: String?; let text: Say; var tap: AppSection? = nil }

private struct TourStep {
    let id: String
    let section: AppSection
    let sample: @MainActor (TourState) -> Bool // the screen shows the sample, not the notes folder
    let title: String
    let when: @MainActor (TourState) -> Bool
    let points: [TourPoint]

    init(_ id: String, _ section: AppSection, sample: @escaping @MainActor (TourState) -> Bool = { _ in false }, _ title: String,
         when: @escaping @MainActor (TourState) -> Bool = { _ in true }, _ points: [TourPoint]) {
        self.id = id; self.section = section; self.sample = sample; self.title = title; self.when = when; self.points = points
    }
}

private func P(_ target: String?, _ text: String) -> TourPoint { TourPoint(target: target, text: { _ in text }) }
private func Ask(_ target: String?, _ text: @escaping Say) -> TourPoint { TourPoint(target: target, text: text) }
private func Tap(_ s: AppSection, _ text: String) -> TourPoint { TourPoint(target: "bar.\(s.rawValue)", text: { _ in text }, tap: s) }

/// How devices keep in step, each point under its own picture: the mesh chart, then the sample's three (core/internal/tour/charts.go).
private let MESH_POINTS = [
    "Styli works on one device, with nothing else to set up. Add more and they stay in step through one of them, the atrium, which holds every note. There's no account and no cloud.",
    "The atrium is a computer or a small server of yours that stays on. Open Styli there, choose Make this the atrium when it asks, and back up its notes folder.",
    "To add this device, open File on the atrium, then Pair new device. Type the four magic words it shows here, in Settings under Sync, and check that both screens show the same six symbols.",
    "At home your devices find the atrium over Wi-Fi. Away, they reach it through your own VPN. With neither, keep writing: changes catch up later, and if two devices changed the same words, Styli keeps both and asks you.",
]

/// Where the other apps are. The site's front page, with no link: its downloads open with the first release.
private let SITE = "styli.ink"

private let AI_TEXT = "An AI you run yourself, on your atrium or on your phone or tablet, reads your handwriting into Markdown, turns sketches into diagrams, links related notes and writes up your recordings. Your notes never go to anyone else's server."

/// The steps drawn as a chart on a plain page, with no spotlight.
private let CHART_STEPS: Set<String> = ["mesh", "ai", "join"]

@MainActor private func sayRecent(_ t: TourState) -> String {
    if t.mine == nil { return "Everything you write is kept here, newest first. Tap a note to read it or carry on writing. These ones are samples." }
    return "Everything you write is kept here, newest first. These are the notes you just made. Tap one to read it or carry on writing."
}

@MainActor private func sayFolders(_ t: TourState) -> String {
    guard let folder = t.mine?.folder else {
        return "Folders keep related notes together, with folders inside them as deep as you like. Swipe right to see them all, or to go back out of one."
    }
    return "Folders keep related notes together. Yours are in \(folder.name). Swipe right to see all your folders, or to go back out of one."
}

@MainActor private func sayJoin(_ t: TourState) -> String {
    if t.joined { return "That's a path now, called \(t.mine?.subject ?? ""). A path leads through your notes in the order you choose. You'll find it here, under Paths." }
    if t.joinFailed { return "The path couldn't be saved. Draw it again, or go on without it." }
    return "The Nexus is a map of your notes, and these are yours so far. Draw a line from one to the next, in the order you'd read them."
}

@MainActor private func sayReady(_ t: TourState) -> String {
    let yours = t.mine.map { "\($0.subject) is in your Tabularium whenever you want it." } ?? "Your Tabularium is ready for your first note."
    return yours + " When you have a minute, these are worth a try. Each help button keeps the list."
}

@MainActor private let TOUR: [TourStep] = [
    TourStep("welcome", .tabularium, "Welcome to Styli", [
        P(nil, "Write by hand, type or record. Styli keeps it all as plain files on your own devices, and shows you how your notes connect."),
    ]),
    TourStep("first", .tabularium, "Start with something of yours", when: { $0.firstStart && $0.mine == nil }, [
        P(nil, "Name one thing you're working on or thinking about, and put down what comes to mind. Each part becomes a note."),
    ]),
    TourStep("tabularium", .tabularium, sample: { $0.mine == nil }, "The Tabularium", [
        Ask("tab.recent", sayRecent),
        Ask("tab.folders", sayFolders),
        P("tab.search", "Search your notes here."),
        P("tab.kinds", "Show only handwritten notes, Markdown or PDFs."),
        P("tab.add", "Make a new folder or note here."),
        P("tab.quick", "Tap Quick note to jot something down fast, or hold it for a handwritten note or today's daily note."),
        Tap(.nexus, "Now tap Nexus to see how your notes link together."),
    ]),
    TourStep("join", .nexus, "The Nexus", when: { ($0.mine?.notes.count ?? 0) > 1 }, [
        Ask(nil, sayJoin),
    ]),
    TourStep("nexus", .nexus, sample: { _ in true }, "As it grows", [
        P(nil, "With an AI of your own set up, Styli links related notes for you and gathers them into topics. This map is made up, to show what a few hundred notes come to."),
    ]),
    TourStep("nexus-views", .nexus, sample: { _ in true }, "Finding your way on the map", [
        P("nexus.clusters", "Clusters shows the map by topic. Each topic's name sits over its notes, and the notes are named as you zoom in."),
        P("nexus.search", "Search for a note to find it on the map, or pick one cluster from All clusters to see it on its own."),
        P("nexus.list", "List shows the same notes as a list, grouped by topic. Tap a note there to find it on the map."),
    ]),
    TourStep("paths", .nexus, sample: { _ in true }, "Paths", [
        P("nexus.paths", "A path is a route through your notes: a course, a project, a reading list. On the map it runs stop by stop, each one numbered."),
        Tap(.audire, "Next, tap Audire for your recordings."),
    ]),
    TourStep("audire", .audire, sample: { _ in true }, "Audire", [
        P("audire.record", "Audire is for what's said out loud: a meeting, a lecture, a thought. Record it here, and Styli writes the transcript and a note from it."),
        P("audire.list", "Each recording keeps its audio and its transcript, with who said what."),
        P("audire.row", "Tap a recording to open it: play it back, read the transcript, name who spoke and fill out its note."),
        P("bar.audire", "While a recording runs, it sits in this bar at the bottom of every screen. Tap it there for the live note, pause and stop."),
        Tap(.trash, "Tap Trash to see where deleted notes go."),
    ]),
    TourStep("trash", .trash, sample: { _ in true }, "Trash", [
        P("trash.items", "Deleted notes wait here first, so nothing is lost by accident. Restore them, or delete them for good from this device or everywhere."),
        Tap(.settings, "Last, tap Settings, to see how your devices work together."),
    ]),
    TourStep("mesh", .settings, "Keeping your devices in step", MESH_POINTS.map { P(nil, $0) }),
    TourStep("ai", .settings, "What your AI does", [P(nil, AI_TEXT)]),
    TourStep("devices", .settings, "Styli on your other devices", [
        P(nil, "Styli has an app for your phone, tablet and computer, and a server for the machine that stays on. You'll find them all at \(SITE). Install one, then pair it here in Settings, under Sync."),
    ]),
    TourStep("ready", .tabularium, sample: { $0.mine == nil }, "That's the whole of it", when: { $0.sectionFilter == nil }, [
        Ask(nil, sayReady),
    ]),
]

// MARK: The tour's layer

struct TourOverlay: View {
    @ObservedObject private var tour = TourState.shared
    let section: AppSection // the section shown: a tap on the one a point asks for moves the tour on
    let onSelectSection: (AppSection) -> Void
    var onStartPairing: () -> Void = {}
    var onMakeFirst: (FirstNotes) throws -> TourMine = { _ in throw CancellationError() } // the first step's notes, made for real
    var onJoin: (TourMine, [Int]) async throws -> Void = { _, _ in } // and kept as a path, in this order
    var onOpenMine: (Folder) -> Void = { _ in }
    var onTrialOver: () -> Void = {}
    @State private var card = CGRect.zero
    @State private var drawn: CGFloat = 0 // how much of the trail is drawn
    @ObservedObject private var keyboard = KeyboardWatch.shared
    @Environment(\.horizontalSizeClass) private var width
    @State private var first = FirstNotes() // what is typed at the first step, kept if they go back
    @State private var firstError: String?
    @State private var formH: CGFloat = 0 // the form's own height, so it scrolls only when the keyboard leaves it less
    @FocusState private var typing: FirstNotes.Field?
    @State private var lastHole: CGRect? // kept while the next part is not measured yet, so the spotlight never blinks off

    private var reduced: Bool { StyA11y.calm }

    var body: some View {
        if tour.active, TOUR.indices.contains(tour.step) {
            let step = TOUR[tour.step]
            let pts = visiblePoints(step)
            let point = pts[min(tour.sub, pts.count - 1)]
            let middle = step.id == "welcome" || step.id == "first" || step.id == "ready" || step.id == "devices"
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
                        Group {
                            if step.id == "ai" { AiTablet() } else if step.id == "join", let mine = tour.mine { JoinChart(mine: mine, onJoin: join) } else if tour.sub > 0, let c = tour.feed?.charts, c.indices.contains(tour.sub - 1) { MeshChart(chart: c[tour.sub - 1]).id(tour.sub) } else { MeshChart() }
                        }.padding(.horizontal, StySize.space5)
                            .frame(maxWidth: 420).frame(maxHeight: max(200, g.size.height - topInset - bottomInset - 320), alignment: .top) // clear of the caption
                            .frame(maxHeight: .infinity, alignment: .top)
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
                    caption(step, point, room: g.size.height - topInset - max(bottomInset, keyboard.height) - StySize.space3 - StySize.space4)
                        .background(GeometryReader { c in Color.clear.onAppear { card = c.frame(in: .named("tour")) }
                            .onChange(of: c.frame(in: .named("tour"))) { _, f in card = f } })
                        .padding(.horizontal, StySize.space4)
                        .padding(.top, topInset + StySize.space3)
                        .padding(.bottom, max(bottomInset, keyboard.height) + StySize.space4)
                        .frame(maxHeight: .infinity, alignment: middle ? .center : (cardOnTop ? .top : .bottom))
                }
                .coordinateSpace(name: "tour")
                .animation(styMotion(.spring(duration: 0.4)), value: cardOnTop)
                // The screens under the tour take no touches, but for the tab a point asks for: taps there go through.
                .contentShape(Path { p in
                    p.addRect(CGRect(origin: .zero, size: g.size))
                    if point.tap != nil, let hole { p.addRect(hole.insetBy(dx: -18, dy: -18)) }
                }, eoFill: true)
                .onTapGesture { typing = nil }
                .onChange(of: found) { _, f in if let f { lastHole = f } }
                .onAppear { if let found { lastHole = found } }
            }
            .ignoresSafeArea()
            .transition(.opacity)
            .onChange(of: tour.step, initial: true) { _, s in enter(s) }
            .onChange(of: tour.sub) { _, _ in drawTrail() }
            .onChange(of: section) { _, s in
                guard TOUR.indices.contains(tour.step) else { return }
                let st = TOUR[tour.step]
                if st.points[min(tour.sub, st.points.count - 1)].tap == s { withAnimation(styMotion(.easeInOut(duration: 0.25))) { tour.sub = 0; tour.step = tour.after(tour.step) } }
            }
            // CI App Preview recording (-styliPreview YES): auto-plays the tour in ~26s (Apple's 15–30s preview window).
            .task(id: "\(tour.step)-\(tour.sub)") {
                guard UserDefaults.standard.bool(forKey: "styliPreview"), TOUR.indices.contains(tour.step) else { return }
                try? await Task.sleep(for: .seconds(Self.previewDwell(step: tour.step, sub: tour.sub)))
                guard !Task.isCancelled, tour.active, TOUR.indices.contains(tour.step) else { return }
                let st = TOUR[tour.step]
                if tour.after(tour.step) == TOUR.count && tour.sub >= st.points.count - 1 {
                    finish()
                } else {
                    next(st)
                }
            }
        }
    }

    /// Scales each tour point's dwell time so the full tour always fits Apple's 15–30s App Preview window (~26s).
    @MainActor private static func previewDwell(step: Int, sub: Int) -> Double {
        func weight(_ s: TourStep, _ p: TourPoint) -> Double {
            if p.tap != nil { return 0.65 }
            if s.id == "nexus" { return 2.8 }
            if s.id == "paths" || s.id == "ai" { return 1.5 }
            return 1.0
        }
        let shown = TOUR.indices.filter { $0 > 0 && TourState.shared.has($0) }.map { TOUR[$0] }
        let total = shown.reduce(0.0) { acc, s in acc + s.points.reduce(0.0) { $0 + weight(s, $1) } }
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

    private var isLastStep: Bool { tour.after(tour.step) == TOUR.count }

    @ViewBuilder private func caption(_ step: TourStep, _ point: TourPoint, room: CGFloat) -> some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            if step.id == "first" {
                // The form scrolls when the keyboard leaves it less room than it needs; its buttons stay in sight.
                ScrollView {
                    VStack(alignment: .leading, spacing: StySize.space2) { words(step, point); form }
                        .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { formH = $0 }
                }
                .scrollBounceBehavior(.basedOnSize).scrollDismissesKeyboard(.interactively)
                .frame(height: min(formH, max(120, room - StySize.touch - StySize.space5 * 2 - StySize.space4)))
            } else {
                words(step, point)
                if step.id == "welcome" {
                    ComingFromPicker(trial: tour.trial).padding(.top, StySize.space2)
                    link("I already use Styli on another device") { let trial = tour.trial; finish(offerList: false); if !trial { onStartPairing() } }
                }
                if step.id == "ready" { GettingStartedList(showDone: false, trial: tour.trial, before: { tour.dismiss() }).multilineTextAlignment(.leading) }
            }
            // The dots go where they and the buttons don't fit on a phone.
            ViewThatFits(in: .horizontal) { actions(step, point, dots: true); actions(step, point, dots: false) }
        }
        .padding(StySize.space5)
        .frame(maxWidth: 480, alignment: .leading)
        .stySurface(in: StyShape.lg, depth: .card)
        .animation(styMotion(.easeInOut(duration: 0.2)), value: "\(tour.step)-\(tour.sub)-\(tour.joined)")
        .accessibilityElement(children: .contain)
    }

    @ViewBuilder private func words(_ step: TourStep, _ point: TourPoint) -> some View {
        Text(step.title).font(StyType.heading).foregroundStyle(Sty.ink).accessibilityAddTraits(.isHeader)
        Text(point.text(tour)).font(StyType.body).foregroundStyle(Sty.inkMuted).fixedSize(horizontal: false, vertical: true)
    }

    private func actions(_ step: TourStep, _ point: TourPoint, dots shown: Bool) -> some View {
        let lastPoint = tour.sub >= visiblePoints(step).count - 1
        let last = isLastStep
        let scoped = tour.sectionFilter != nil
        let dots = TOUR.indices.filter { $0 > 0 && (tour.has($0) || $0 < tour.step) } // the welcome has none
        return HStack(spacing: StySize.space1) {
            if shown && !scoped && tour.step > 0 && step.id != "ready" {
                ForEach(dots, id: \.self) { i in
                    Capsule().fill(i == tour.step ? Sty.honey : (i < tour.step ? Sty.borderStrong : Sty.border))
                        .frame(width: i == tour.step ? 14 : 5, height: 5)
                }
            }
            Spacer(minLength: StySize.space2)
            if !last || scoped { plain(tour.step == 0 ? "Not now" : "Skip", Sty.inkMuted) { finish() } }
            if tour.before(tour.step) != nil || tour.sub > 0 { plain("Back", Sty.ink) { back() } }
            if step.id == "first" {
                Button("Make my notes") { makeFirst() }.buttonStyle(StyButtonStyle(primary: true)).fixedSize()
            } else if step.id == "ready" {
                let ink = tour.mine != nil && width == .regular // a tablet's first page by hand goes with the notes just made
                Button(tour.mine.map { "Open \($0.subject)" } ?? "Start writing") { finish() }.buttonStyle(StyButtonStyle(primary: !ink)).lineLimit(1)
                if ink { Button("Write a page by hand") { let trial = tour.trial; finish(); if !trial { GettingStarted.shared.request = .ink } }.buttonStyle(StyButtonStyle(primary: true)) }
            } else if point.tap == nil {
                Button(tour.step == 0 ? "Show me around" : (last && lastPoint ? "Done" : "Next")) { next(step) }
                    .buttonStyle(StyButtonStyle(primary: true))
            }
        }
        .padding(.top, StySize.space2)
        .animation(styMotion(.spring(duration: 0.3)), value: tour.step)
    }

    private func plain(_ text: String, _ colour: Color, _ act: @escaping () -> Void) -> some View {
        Button(action: act) { // the room round the word is inside the button, so all of it takes the tap
            Text(text).font(StyType.ui).foregroundStyle(colour).lineLimit(1).fixedSize()
                .frame(minHeight: StySize.touch).padding(.horizontal, StySize.space2).contentShape(Rectangle())
        }
    }

    private func link(_ text: String, _ act: @escaping () -> Void) -> some View {
        Button(action: act) { Text(text).font(StyType.ui).foregroundStyle(Sty.honeyText).frame(minHeight: StySize.touch).contentShape(Rectangle()) }.buttonStyle(.plain)
    }

    // The first step's form: a name, and up to three things about it (the core's tour.First says what notes they become).
    private var form: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            field(.subject, $first.subject, "Name", "A course, a trip, a project")
            field(.know, $first.know, "What you know so far", "The trams are old and steep")
            field(.todo, $first.todo, "What needs doing", "One thing on each line")
            field(.wonder, $first.wonder, "What you want to find out", "Is it warm in May?")
            if let firstError { Text(firstError).font(StyType.small).foregroundStyle(Sty.danger) }
            link("Look around with sample notes instead") { typing = nil; forward() }
        }
        .padding(.top, StySize.space1)
        .onChange(of: first) { firstError = nil }
    }

    private func field(_ f: FirstNotes.Field, _ text: Binding<String>, _ label: String, _ example: String) -> some View {
        VStack(alignment: .leading, spacing: StySize.space1) {
            Text(label).font(StyType.caption).foregroundStyle(Sty.inkMuted).accessibilityHidden(true)
            Group {
                if f == .subject { TextField(label, text: text, prompt: Text(example).foregroundColor(Sty.inkMuted)).submitLabel(.next).onSubmit { typing = .know } }
                else { TextField(label, text: text, prompt: Text(example).foregroundColor(Sty.inkMuted), axis: .vertical).lineLimit(1...4) }
            }
            .textFieldStyle(.plain).font(StyType.body).foregroundStyle(Sty.ink)
            .focused($typing, equals: f)
            .padding(.horizontal, StySize.space3).padding(.vertical, StySize.space2).frame(minHeight: StySize.touch)
            .stySurface(in: StyShape.md, border: Sty.borderStrong)
        }
    }

    private func makeFirst() {
        guard !first.isBlank else { firstError = "Give it a name and write something in at least one part."; return }
        do {
            tour.mine = try tour.trial ? tour.makeTrial(first) : onMakeFirst(first)
            first = FirstNotes()
            typing = nil
            forward()
        } catch { firstError = "Your notes couldn't be made. Try again." }
    }

    /// The last note joined: kept as a path. The line stands at once; if it can't be saved, it comes off and can be drawn again.
    private func join() {
        guard let mine = tour.mine else { return }
        let order = tour.order
        withAnimation(styMotion(.easeInOut(duration: 0.3))) { tour.joined = true; tour.joinFailed = false }
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        if tour.trial { return } // nothing is kept
        Task {
            do { try await onJoin(mine, order) } catch {
                guard tour.mine != nil else { return }
                withAnimation(styMotion(.easeInOut(duration: 0.3))) { tour.joined = false; tour.joinFailed = true; tour.order = [] }
            }
        }
    }

    private func forward() { withAnimation(styMotion(.easeInOut(duration: 0.25))) { tour.sub = 0; tour.step = tour.after(tour.step) } }

    private func next(_ step: TourStep) {
        guard tour.active, TOUR.indices.contains(tour.step), TOUR[tour.step].id == step.id else { return } // a fast second tap on a step already left
        if tour.sub < visiblePoints(step).count - 1 { tour.sub += 1; return }
        if isLastStep { finish() } else { forward() }
    }

    private func back() {
        if tour.sub > 0 { tour.sub -= 1; return }
        guard let prev = tour.before(tour.step) else { return }
        // Skip trailing tap-tab prompts when going backwards so the previous screen opens directly.
        let targetSub = visiblePoints(TOUR[prev]).lastIndex(where: { $0.tap == nil }) ?? 0
        withAnimation(styMotion(.easeInOut(duration: 0.25))) { tour.sub = targetSub; tour.step = prev }
    }

    private func finish(offerList: Bool = true) {
        guard tour.active else { return } // a second tap before the card has gone
        let scoped = tour.sectionFilter != nil
        let atList = TOUR.indices.contains(tour.step) && TOUR[tour.step].id == "ready"
        let folder = tour.mine?.folder
        let trial = tour.trial
        typing = nil
        tour.dismiss()
        if trial { onTrialOver(); return }
        if !scoped { onSelectSection(.tabularium) }
        if let folder { onOpenMine(folder) }
        // A full tour left before its last step still offers the list of what to try first; at that step it was shown.
        if offerList && !scoped && !atList && !GettingStarted.shared.open.isEmpty { GettingStarted.shared.showing = true }
    }
}

/// What is typed at the first step.
struct FirstNotes: Equatable {
    enum Field { case subject, know, todo, wonder }
    var subject = "", know = "", todo = "", wonder = ""

    /// No name, or nothing about it (the core's tour.ErrBlank).
    var isBlank: Bool {
        func none(_ s: String) -> Bool { s.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
        return none(subject) || [know, todo, wonder].allSatisfy(none)
    }

    var name: String { subject.trimmingCharacters(in: .whitespacesAndNewlines) }

    struct Made: Decodable { struct Note: Decodable { let title: String, text: String }; let folder: String, notes: [Note] }

    /// The folder and notes these become (the core's TourFirstNotes).
    func made() throws -> Made {
        let o = try JSONEncoder().encode(["subject": subject, "know": know, "do": todo, "wonder": wonder])
        return try JSONDecoder().decode(Made.self, from: Data(try CoreBridge.tourFirstNotes(String(decoding: o, as: UTF8.self)).utf8))
    }
}

/// Where a section's button is in the phone's tab bar. SwiftUI's TabView can't mark its own buttons, so they are found
/// in the window's UIKit views; failing that, the bar is split evenly between the sections.
@MainActor enum TabBarSpots {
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

// MARK: The join chart

/// The Nexus step's chart: the notes just made, joined by drawing a line through them (or by tapping each in turn).
/// Drawn on a 342 by 300 grid, scaled to fit.
private struct JoinChart: View {
    let mine: TourMine
    let onJoin: () -> Void
    @ObservedObject private var tour = TourState.shared
    @State private var finger: CGPoint?

    private static let spots = [CGPoint(x: 74, y: 214), CGPoint(x: 168, y: 84), CGPoint(x: 270, y: 190)]
    private var spots: [CGPoint] { Array(Self.spots.prefix(mine.notes.count)) }

    var body: some View {
        GeometryReader { geo in
            let s = geo.size.width / 342
            Canvas { g, _ in
                g.scaleBy(x: s, y: s)
                let pen = StrokeStyle(lineWidth: 2.2, lineCap: .round, lineJoin: .round)
                for (a, b) in zip(tour.order, tour.order.dropFirst()) {
                    g.stroke(HandTrail(from: spots[a], to: spots[b]).path(in: .zero), with: .color(Sty.honey), style: pen)
                }
                if let finger, let last = tour.order.last, !tour.joined {
                    g.stroke(Path { $0.move(to: spots[last]); $0.addLine(to: finger) }, with: .color(Sty.honey.opacity(0.5)), style: pen)
                }
                for (i, p) in spots.enumerated() {
                    let on = tour.order.contains(i)
                    let star = Path { q in
                        q.addLines((0..<8).map { k in
                            let r: CGFloat = k % 2 == 1 ? 5 : 14, a = CGFloat(k) * .pi / 4
                            return CGPoint(x: p.x + r * sin(a), y: p.y - r * cos(a))
                        })
                        q.closeSubpath()
                    }
                    g.fill(star, with: .color(on ? Sty.honey : Sty.ink))
                    g.draw(Text(mine.notes[i].title).font(.custom("Caveat-SemiBold", size: 22)).foregroundColor(Sty.ink),
                           at: CGPoint(x: p.x, y: p.y < 100 ? p.y - 28 : p.y + 32))
                }
                if tour.joined {
                    g.draw(Text(mine.subject).font(.custom("Marcellus", size: 22)).foregroundColor(Sty.honeyText), at: CGPoint(x: 171, y: 278))
                }
            }
            .contentShape(Rectangle())
            .gesture(DragGesture(minimumDistance: 0).onChanged { v in
                let p = CGPoint(x: v.location.x / s, y: v.location.y / s)
                finger = p
                if let i = spots.firstIndex(where: { hypot($0.x - p.x, $0.y - p.y) < 34 }) { add(i) } // a finger's width round it
            }.onEnded { _ in finger = nil })
        }
        .aspectRatio(342 / 300, contentMode: .fit)
        .accessibilityLabel("Your notes")
        .accessibilityChildren {
            ForEach(mine.notes.indices, id: \.self) { i in
                Button(mine.notes[i].title) { add(i) }.accessibilityAddTraits(tour.order.contains(i) ? .isSelected : [])
            }
        }
    }

    private func add(_ i: Int) {
        guard !tour.joined, !tour.order.contains(i) else { return }
        tour.order.append(i)
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        if tour.order.count == mine.notes.count { finger = nil; onJoin() }
    }
}

// MARK: The mesh chart

/// The mesh step's chart: the phone, tablet and computer, each joined to the atrium at home, drawn in like a pen sketch
/// (docs/TOUR.md, mockup A). Drawn on a 342 by 452 grid, scaled to fit.
struct MeshChart: View {
    @Environment(\.colorScheme) private var scheme
    private let drawn: [(Path, Double, Bool)]
    private let words: [(String, CGFloat, CGFloat, CGFloat, Bool, Bool)]
    private let says: String
    @State private var start = Date()

    init() {
        (drawn, words) = (Self.strokes, Self.labels)
        says = "A sketch: your phone, tablet and computer, each joined by a line to your atrium at home in the middle"
    }

    /// The same pen and paper, with one of the sample's own pictures on it.
    init(chart c: TourChart) {
        drawn = c.strokes.enumerated().map { k, s in
            let pts = stride(from: 0, to: s.pts.count - 1, by: 2).map { CGPoint(x: s.pts[$0], y: s.pts[$0 + 1]) }
            return (Self.sketch(pts, seed: k), s.at, s.honey)
        }
        words = c.labels.map { ($0.text, $0.x, $0.y - $0.size * 0.25, $0.size, $0.look == "strong", $0.look == "honey") } // drawn by its middle, not its baseline
        says = c.alt
    }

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
                for (path, at, honey) in drawn {
                    let p = min(max((t - at) / 0.8, 0), 1)
                    if p <= 0 { continue }
                    g.stroke(path.trimmedPath(from: 0, to: CGFloat(1 - pow(1 - p, 3))), with: .color(honey ? Sty.honey : Sty.ink),
                             style: StrokeStyle(lineWidth: honey ? 2.2 : 2, lineCap: .round, lineJoin: .round))
                }
                let fade = min(max((t - 2.4) / 0.6, 0), 1)
                for (text, x, y, size, strong, honey) in words {
                    let colour = honey ? Sty.honeyText : (strong ? Sty.ink : Sty.inkMuted)
                    let r = g.resolve(Text(text).font(.custom("Caveat-SemiBold", size: size)).foregroundColor(colour.opacity(fade)))
                    g.draw(r, at: CGPoint(x: x, y: y), anchor: x == 104 ? .trailing : .center)
                }
            }
        }
        .aspectRatio(342 / 452, contentMode: .fit)
        .onAppear { start = Date() }
        .accessibilityElement()
        .accessibilityLabel(says)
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
                .stySoft(in: StyShape.md, fill: Sty.raise, edge: Sty.borderStrong, sunk: false)
                .contentShape(StyShape.md)
        }
    }
}
