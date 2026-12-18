// Untested: written on Linux from NexusScreen.kt; not compiled until it is built on a Mac.
import CoreMotion
import SwiftUI
import UIKit
import StyliKit

// The app's NexusView (the screen) shadows StyliKit's NexusView (the camera), so the camera goes by this name here.
typealias NexusCam = StyliKit.NexusView

private enum NexusLoad {
    case loading
    case off(String)
    case ready(NexusMap)
}

private let CARD_DOCK: Double = 170 // half the card and its margin: a picked note sits in the middle of what is left
private let PATH_PANEL: Double = 340 // the Paths panel's width on a wide screen, beside the map
private let REVEAL_GAP = 0.45 // the tour's reveal: seconds between one constellation starting and the next, round the chart
private let REVEAL_END = 3.4 // and how long the last one takes, its name included
private let ZOOM_OUT = "M11 4a7 7 0 100 14 7 7 0 100-14M20 20l-4.3-4.3M8 11h6" // a magnifier with a minus

/// The page's own head room (its name, its pills, its search): the map's buttons keep clear of it.
private struct ChromeHeightKey: PreferenceKey {
    static var defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) { value = max(value, nextValue()) }
}

/// The Nexus: the atrium's map of how notes link, drawn as clusters — each topic a wash of its own colour around its
/// notes, its name written into it, the notes named where they do not run over each other. Drag to pan, pinch to zoom,
/// tap a note for its card; the atrium arranges the map, this only draws it. The page's own head holds the map's tools:
/// the topics as pills (one picked steps the rest of the map back), a search that does the same by name, and the way to
/// the list. Paths (DESIGN.md, Nexus paths) are drawn on it: picking one dims the notes off it and draws the route
/// through its stops. The core keeps the last map, so while the atrium can't be
/// reached the kept one shows, with a line saying how old it is; with no kept map the chart shows empty, with a line saying why. Everything is drawn in points, so the web's sizes carry over unchanged.
struct NexusView: View {
    @EnvironmentObject private var core: CoreBridge
    @Environment(\.tourFeed) private var tour // the first-run tour's made-up map, shown in place of the atrium's
    @EnvironmentObject private var folder: NotesFolder
    var visible = true // false while another section shows over it on iPad, which keeps it so the map is not rebuilt
    var newPath: Binding<Bool> = .constant(false) // the menu bar's Nexus shortcut asks for a new path
    @State private var load = NexusLoad.loading
    @State private var local: [String: LocalNote]? // the notes on this device, by the atrium's id
    @State private var savedGone = false // the "Saved map from…" line goes 8 seconds after the Nexus opens
    @State private var asList = false // the map or the list of it; the map stays, so the camera and picked note survive a switch
    @State private var opening: LocalNote?
    @StateObject private var paths = PathController()
    @State private var pathsOpen = false // the Paths section: a panel beside the map, or a sheet under it on a narrower screen
    @State private var fromTour = false // the tour's map is showing: it goes as soon as the tour ends
    @State private var lastMap: String? // the map as last read, so a read with nothing new leaves the chart as it is
    @State private var loads = 0 // each map read is a new chart, so nothing of an older map is kept
    @State private var openGroups: Set<Int> = []
    @State private var showing: Int? // a note picked in the list, for the map to show with its card
    @State private var onlyTopic: Int? // a topic picked in the list, shown on the map with the rest stepped back
    @State private var query = "" // the map's search: the notes that do not match are stepped back
    @State private var chrome: CGFloat = 0 // the page's own head room, so the map's buttons clear it

    /// The notes the search asks for, nil when it is empty. Matching is on the note's own name and its folder.
    private func matched(_ m: NexusMap) -> [Bool]? {
        let term = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !term.isEmpty else { return nil }
        return (0..<m.size).map {
            m.titles[$0].localizedCaseInsensitiveContains(term) || m.folders[$0].localizedCaseInsensitiveContains(term)
        }
    }

    private func showPaths(_ open: Bool) { pathsOpen = open; if !open && paths.id != nil { paths.open(nil) } }

    var body: some View {
        Group {
            switch load {
            case .loading: message("Nexus", "Asking the atrium for the map…")
            case .off(let why): message("Nexus", why)
            case .ready(let m):
                // An empty map while the atrium is away still draws the chart, with the line saying why it is empty.
                if m.size == 0 && m.savedLine == nil { message("Nexus", "No notes on the map yet.") } else {
                    ZStack(alignment: .topLeading) {
                        NexusChart(m: m, local: local, shown: !asList && visible, showing: $showing, paths: paths, pathsOpen: pathsOpen, showPaths: showPaths, onlyTopic: onlyTopic, matched: matched(m), chrome: chrome, onOpen: { opening = $0 },
                                   reveal: tour?.reveal == true, tourRoute: tour?.showPath == true ? tour?.route : nil)
                            .id(loads).opacity(asList ? 0 : 1).allowsHitTesting(!asList)
                        if asList {
                            // The list sits under the page's own head room, clear of its name and its chips.
                            NexusListView(m: m, onPick: { asList = false; showing = $0 }, open: $openGroups, local: local, onOnlyTopic: { onlyTopic = $0; asList = false }).background(Sty.bg)
                                .padding(.top, chrome + StySize.space2)
                        }
                        // The page's own chrome: its name, the map's topics as a row of cluster pills, and the search.
                        VStack(alignment: .leading, spacing: StySize.space3) {
                            HStack(alignment: .firstTextBaseline) {
                                Text("Nexus").font(StyType.title).foregroundStyle(Sty.ink)
                                Spacer(minLength: 0)
                                if !asList {
                                    Button("Paths") { showPaths(!pathsOpen) }
                                        .font(StyType.ui).foregroundStyle(pathsOpen ? Sty.honeyText : Sty.ink)
                                        .padding(.horizontal, StySize.space4).frame(minHeight: StySize.touch)
                                        .background(pathsOpen ? Sty.honeyTint : Sty.surface, in: Capsule()).overlay { Capsule().strokeBorder(Sty.edge, lineWidth: 1) }
                                        .accessibilityAddTraits(pathsOpen ? .isSelected : [])
                                        .tourTarget("nexus.paths")
                                }
                                HelpButton(section: .nexus, look: .capsule)
                            }
                            if !asList {
                                topicPills(m)
                                HStack(spacing: StySize.space2) {
                                    searchField
                                    filterChip
                                }
                            } else {
                                filterChip
                            }
                            // While the atrium can't be reached the map says so: how old the kept map is, or why there is none yet.
                            if let line = m.savedLine, !savedGone {
                                Text(line).font(StyType.small).foregroundStyle(Sty.inkMuted)
                                    .padding(.horizontal, StySize.space3).padding(.vertical, StySize.space2)
                                    .background(Sty.surface, in: RoundedRectangle(cornerRadius: StySize.radiusMd))
                                    .overlay { RoundedRectangle(cornerRadius: StySize.radiusMd).strokeBorder(Sty.edge, lineWidth: 1) }
                                    .frame(maxWidth: 360, alignment: .leading)
                                    .transition(.opacity)
                            }
                        }
                        .padding(StySize.space4)
                        .background(alignment: .top) {
                            GeometryReader { g in Color.clear.preference(key: ChromeHeightKey.self, value: g.size.height) }
                        }
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(Sty.bg.ignoresSafeArea())
        .onPreferenceChange(ChromeHeightKey.self) { chrome = $0 }
        .task(id: "\(core.api != nil)-\(tour != nil)") {
            paths.core = core; paths.root = folder.url
            await read()
            // A first ask can fail while the core is still finding out that the atrium is out of reach; asked again a
            // moment later it knows, and the empty chart shows without a tap.
            if case .off = load, let api = core.api, (try? await offMain { api.paired() }) == true {
                try? await Task.sleep(for: .seconds(3))
                if !Task.isCancelled { await read() }
            }
        }
        .opensNote($opening, root: folder.url, core: core)
        .notice($paths.notice)
        .onAppear { savedGone = false }
        .onChange(of: newPath.wrappedValue, initial: true) { _, on in
            guard on else { return }
            newPath.wrappedValue = false
            asList = false
            paths.open(nil)
            showPaths(true)
            paths.creatingPath = true
        }
        .task { try? await Task.sleep(for: .seconds(8)); withAnimation(styMotion(.easeOut(duration: 0.3))) { savedGone = true } }
    }

    private func read() async {
        if let tour { load = .ready(tour.map); lastMap = nil; loads += 1; fromTour = true; return }
        if fromTour { fromTour = false; load = .loading } // not a moment of the sample map once the tour is over
        let pair = "Pair this device with an atrium in Settings, and the Nexus shows how your notes link."
        guard let api = core.api, (try? await offMain { api.paired() }) == true else { load = .off(pair); return }
        do {
            let json = try await offMain { try api.nexus() }
            // The tab is read again each time it shows; an unchanged map keeps the chart, and with it where the view was.
            var same = json == lastMap
            if case .ready = load {} else { same = false }
            if !same {
                let map = try NexusMap.parse(json)
                load = .ready(map)
                await WidgetSync.refreshNexus(map) // the widget's chart is the map as last read
                lastMap = json
                loads += 1; openGroups = []
            }
        } catch {
            load = .off(whyText(error, "The atrium could not be reached."))
        }
        guard let root = folder.url else { local = [:]; return }
        local = try? await offMain {
            let ids = (try? api.idsByPath()) ?? [:]
            var out: [String: LocalNote] = [:]
            for (rel, note) in LocalNotes.scan(root) { if let id = ids[rel] { out[id] = note } }
            return out
        }
    }

    private func message(_ title: String, _ blurb: String) -> some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            Text(title).font(StyType.title).foregroundStyle(Sty.ink)
            Text(blurb).font(StyType.body).foregroundStyle(Sty.inkMuted)
        }
        .padding(.horizontal, StySize.space6).padding(.vertical, StySize.space5)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }

    /// The map's topics as a row of pills: the clusters the map draws, the biggest first. One picked steps the rest of the
    /// map back — the list's "Show only this topic on the map", on the page itself now.
    private func topicPills(_ m: NexusMap) -> some View {
        let topics = m.groups().filter { $0.topic >= 0 }
        return ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: StySize.space2) {
                ForEach(topics, id: \.topic) { g in
                    let on = onlyTopic == g.topic
                    Button {
                        withAnimation(styMotion(.easeInOut(duration: 0.2))) { onlyTopic = on ? nil : g.topic }
                    } label: {
                        Text(m.topicName[g.topic].isEmpty ? "Topic \(g.topic + 1)" : m.topicName[g.topic])
                            .font(StyType.ui).lineLimit(1)
                            .foregroundStyle(on ? Sty.honeyText : Sty.ink)
                            .padding(.horizontal, StySize.space3).frame(minHeight: StySize.touch)
                            .background(on ? Sty.honeyTint : Sty.surface, in: Capsule())
                            .overlay { Capsule().strokeBorder(on ? Sty.honeyText.opacity(0.55) : Sty.edge, lineWidth: 1) }
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("\(m.topicName[g.topic]), \(g.notes.count) \(g.notes.count == 1 ? "note" : "notes")")
                    .accessibilityAddTraits(on ? [.isSelected] : [])
                }
            }
            .padding(.vertical, 1)
        }
    }

    /// The search: what is typed steps the rest of the map back, as picking a topic does, and names what it finds.
    private var searchField: some View {
        HStack(spacing: StySize.space2) {
            Image(systemName: "magnifyingglass").font(StyType.caption).foregroundStyle(Sty.inkMuted)
            TextField("Search notes", text: $query)
                .textInputAutocapitalization(.never).autocorrectionDisabled()
                .font(StyType.small).foregroundStyle(Sty.ink)
        }
        .padding(.horizontal, StySize.space3).frame(minHeight: StySize.touch)
        .background(Sty.surface, in: Capsule())
        .overlay { Capsule().strokeBorder(Sty.edge, lineWidth: 1) }
        .accessibilityLabel("Search the map")
    }

    /// The way between the map and its list, a chip beside the search: the list is where a big map is sifted.
    private var filterChip: some View {
        Button { withAnimation(styMotion(.easeInOut(duration: 0.2))) { asList.toggle(); if asList { query = "" } } } label: {
            HStack(spacing: StySize.space1) {
                Image(systemName: "line.3.horizontal.decrease").font(StyType.caption)
                Text(asList ? "Map" : "Filter").font(StyType.ui)
            }
            .foregroundStyle(asList ? Sty.honeyText : Sty.ink)
            .padding(.horizontal, StySize.space3).frame(minHeight: StySize.touch)
            .background(asList ? Sty.honeyTint : Sty.surface, in: Capsule())
            .overlay { Capsule().strokeBorder(asList ? Sty.honeyText.opacity(0.55) : Sty.edge, lineWidth: 1) }
        }
        .buttonStyle(.plain)
        .accessibilityLabel(asList ? "Back to the map" : "Filter the map in a list")
    }
}

/// The colour of `v` (0xAARRGGBB, as StyliKit keeps colours).
private func argb(_ v: UInt32) -> Color {
    Color(.sRGB, red: Double((v >> 16) & 0xFF) / 255, green: Double((v >> 8) & 0xFF) / 255, blue: Double(v & 0xFF) / 255, opacity: Double((v >> 24) & 0xFF) / 255)
}

/// The channels of a token colour as the light or dark scheme shows it, 0 to 255.
private func channels(_ c: Color, dark: Bool) -> (Double, Double, Double) {
    let ui = UIColor(c).resolvedColor(with: UITraitCollection(userInterfaceStyle: dark ? .dark : .light))
    var r: CGFloat = 0, g: CGFloat = 0, b: CGFloat = 0, a: CGFloat = 0
    ui.getRed(&r, green: &g, blue: &b, alpha: &a)
    return (Double(r) * 255, Double(g) * 255, Double(b) * 255)
}

/// What a map needs drawn every frame, worked out once: each topic's cluster bubble and the links grouped by strength.
private struct NexusPrep {
    /// Each topic of two or more notes: the bubble its notes sit in, centre and half-extents, air included.
    let clusters: [(topic: Int, x: Double, y: Double, rx: Double, ry: Double)]
    /// Links of one rounded strength go in one path: a handful of strokes a frame, not one per link.
    let links: [(alpha: Double, path: Path)]
    let dotScale: CGFloat
    /// Each topic's centre: where the tour's reveal gathers its notes from.
    let centres: [(x: Double, y: Double)]
    let many: Double // how dense the map is, 0 to 1
    /// The tour's reveal: each topic's turn, in the order they lie round the chart from the top, clockwise (a sweep across
    /// the sky), and how long after its turn each note appears: the best-linked first, as the brightest stars of a constellation.
    let revealRank: [Double]
    let revealDelay: [Double]
    /// A link's strength as the alpha it is drawn with.
    func alpha(_ score: Double) -> Double { (0.12 + 0.68 * score) * (1 - 0.6 * many) }
    /// Each note's index on the map, by the atrium's id: where a path's stops are.
    let indexOf: [String: Int]

    /// Dots shrink with the map when zoomed out (to a third of their size at most), so notes do not run together into a
    /// smudge; zoomed in they stay their size (DESIGN.md, iPhone layout).
    func dots(_ scale: Double) -> CGFloat { dotScale * CGFloat(scale.squareRoot().coerceIn(0.33, 1)) }

    init(_ m: NexusMap) {
        var members = Array(repeating: [Int](), count: m.tone.count)
        for i in 0..<m.size where m.topic[i] >= 0 { members[m.topic[i]].append(i) }
        let centres = members.map { l in l.isEmpty ? (0.0, 0.0) : (l.map { m.x[$0] }.reduce(0, +) / Double(l.count), l.map { m.y[$0] }.reduce(0, +) / Double(l.count)) }
        self.centres = centres.map { (x: $0.0, y: $0.1) }
        let angle = centres.map { c -> Double in let a = atan2(c.0, -c.1); return a < 0 ? a + 2 * .pi : a }
        var rank = Array(repeating: 0.0, count: angle.count)
        for (k, t) in angle.indices.sorted(by: { angle[$0] < angle[$1] }).enumerated() { rank[t] = Double(k) }
        revealRank = rank
        var most = Array(repeating: 1, count: members.count)
        for i in 0..<m.size where m.topic[i] >= 0 { most[m.topic[i]] = max(most[m.topic[i]], m.links[i].count) }
        revealDelay = (0..<m.size).map { i in
            let top = m.topic[i] >= 0 ? Double(most[m.topic[i]]) : 1
            return 0.5 * (1 - Double(m.links[i].count) / top) + 0.15 * Double((i * 7919) % 101) / 101
        }
        clusters = members.enumerated().compactMap { t, list in
            if list.count < 2 { return nil }
            let xs = list.map { m.x[$0] }, ys = list.map { m.y[$0] }
            let air = 28.0 // the app's 28 map units of air from a note to what holds it
            let (x0, x1, y0, y1) = (xs.min() ?? 0, xs.max() ?? 0, ys.min() ?? 0, ys.max() ?? 0)
            return (t, (x0 + x1) / 2, (y0 + y1) / 2, (x1 - x0) / 2 + air, (y1 - y0) / 2 + air)
        }
        // A dense map: smaller dots and fainter links, so the links weave together instead of turning into a blot (nexus.js).
        let many = (Double(m.size - 150) / 850).coerceIn(0, 1)
        self.many = many
        dotScale = CGFloat(1 - 0.55 * many)
        var by: [Int: Path] = [:]
        for e in m.ea.indices {
            let k = Int(((0.12 + 0.68 * m.score[e]) * (1 - 0.6 * many) * 20).rounded()) // alpha(score), before self is whole
            by[k, default: Path()].move(to: CGPoint(x: m.x[m.ea[e]], y: m.y[m.ea[e]]))
            by[k]!.addLine(to: CGPoint(x: m.x[m.eb[e]], y: m.y[m.eb[e]]))
        }
        links = by.map { (Double($0.key) / 20, $0.value) }
        var ix: [String: Int] = [:]
        for (i, id) in m.ids.enumerated() { ix[id] = i }
        indexOf = ix
    }
}

/// The tablet's tilt, read from Core Motion's gravity, as the offset the notes lean by (StyliKit's NexusTilt).
@MainActor
private final class TiltReader: ObservableObject {
    @Published var tilt: (Float, Float) = (0, 0)
    private let motion = CMMotionManager()

    /// Android's display rotation (0 to 3) for the screen's orientation now.
    private static func rotation() -> Int {
        switch (UIApplication.shared.connectedScenes.first as? UIWindowScene)?.interfaceOrientation {
        case .landscapeRight: return 1
        case .portraitUpsideDown: return 2
        case .landscapeLeft: return 3
        default: return 0
        }
    }

    func start() {
        guard !StyA11y.calm, motion.isDeviceMotionAvailable, !motion.isDeviceMotionActive else { return }
        var base: (Float, Float)? // the reading with the tablet level
        var sx: Float = 0, sy: Float = 0
        motion.deviceMotionUpdateInterval = 1.0 / 16 // Android's SENSOR_DELAY_UI
        motion.startDeviceMotionUpdates(to: .main) { [weak self] reading, _ in
            MainActor.assumeIsolated { // the updates come on the main queue
                guard let self, let g = reading?.gravity else { return }
                // Android's gravity sensor reads away from the ground in m/s²; Core Motion's gravity points at it, in g.
                let x = Float(-g.x * 9.81), y = Float(-g.y * 9.81)
                if base == nil { sx = x; sy = y; base = (sx, sy) } else { sx += 0.15 * (x - sx); sy += 0.15 * (y - sy) } // a low-pass, so a shake does not flicker
                guard let at = base else { return }
                let next = NexusTilt.offset(sx, sy, at.0, at.1, Self.rotation())
                if NexusTilt.moved(next, self.tilt) { self.tilt = next }
            }
        }
    }

    func stop() {
        motion.stopDeviceMotionUpdates()
        tilt = (0, 0)
    }
}

private struct NexusChart: View {
    let m: NexusMap
    let local: [String: LocalNote]?
    let shown: Bool
    @Binding var showing: Int?
    @ObservedObject var paths: PathController
    let pathsOpen: Bool
    let showPaths: (Bool) -> Void
    let onlyTopic: Int? // one topic to show on its own, the rest stepped back
    var matched: [Bool]? = nil // the search's notes, the rest stepped back; nil when the search is empty
    var chrome: CGFloat = 0 // the page's own head room, so the map's own buttons clear it
    let onOpen: (LocalNote) -> Void
    var reveal = false // the tour: the map builds itself, one topic after another
    var tourRoute: PathRules.Route? // the tour: its sample path, in place of a picked one
    @State private var revealAt: Double? // seconds into the reveal, while it runs
    @Environment(\.colorScheme) private var scheme
    @Environment(\.displayScale) private var displayScale
    @Environment(\.horizontalSizeClass) private var width
    @Environment(\.bottomBarDocked) private var bottomBarDocked
    @Environment(\.onScrollMinimize) private var onMinimize
    @ObservedObject private var settings = AppSettingsStore.shared
    @StateObject private var tilt = TiltReader()
    @State private var prep: NexusPrep?
    @State private var stage = CGSize.zero
    @State private var view: NexusCam?
    @State private var picked = -1
    @State private var settleTask: Task<Void, Never>? = nil // the bar comes back once the map goes still
    @State private var flight: Task<Void, Never>?
    // A pinch or drag under way: the view it started from, and how far it has gone.
    @State private var base: NexusCam?
    @State private var zoom: CGFloat = 1
    @State private var anchor = CGPoint.zero
    @State private var pan = CGSize.zero
    @State private var pickedStop = -1 // which stop the picked note is, when a note is a stop more than once
    @State private var sheet = 1 // the Paths sheet: 0 folded, 1 half, 2 tall
    @State private var home: NexusCam? // the view the map opens at, for the way back out after zooming in
    @State private var offMap: String? // why a stop has no spot on the map

    private var dark: Bool {
        let (r, g, b) = channels(Sty.bg, dark: scheme == .dark)
        return 0.299 * r + 0.587 * g + 0.114 * b < 128
    }

    private func fly(_ to: NexusCam) {
        guard let from = view else { return }
        flight?.cancel()
        flight = Task { @MainActor in
            let start = Date()
            while !Task.isCancelled {
                let t = Date().timeIntervalSince(start) * 1000 / Double(NexusCamera.FOCUS_MS)
                view = NexusCamera.tweenView(from, to, min(t, 1)) // tweenView eases
                if t >= 1 { break }
                try? await Task.sleep(for: .milliseconds(16))
            }
        }
    }

    /// The Paths sheet's height at size `s` (0 folded, 1 half, 2 tall).
    private func sheetHeight(_ s: Int, hasStop: Bool = false) -> CGFloat {
        switch s {
        case 0: return hasStop ? 132 : 96
        case 1: return min(max(stage.height * 0.42, 240), 380)
        default: return min(max(stage.height * 0.78, 420), 640)
        }
    }

    /// A wide screen has the Paths panel beside the map; a narrower one has a sheet along the bottom.
    private var wide: Bool { width == .regular && stage.width >= 900 }
    /// What is shown is centred in the room left of the Paths panel.
    private var shift: Double { pathsOpen && wide ? PATH_PANEL / 2 : 0 }

    /// The picked path on the map: each stop's note, and the route through them.
    private var route: PathRules.Route? {
        if let tourRoute { return tourRoute }
        guard paths.id != nil, paths.ready, let prep else { return nil }
        return PathRules.route(paths.entries, { prep.indexOf[$0] }, { a, b in m.links[a].contains { m.ea[$0] == b || m.eb[$0] == b } })
    }

    private func focus(_ i: Int) {
        picked = i
        guard let v = view else { return }
        // The card docks on the right of a wide screen; on a narrow one it sits at the bottom, so the note stays in the middle.
        let isStop = pathsOpen && route?.at.contains(i) == true // a stop has no card docked on the right: it shows in the paths panel
        var to = NexusCamera.focusView(m.x[i], m.y[i], v.scale.coerceIn(1.6, 3.0), (width == .regular && !isStop ? CARD_DOCK : 0) - shift)
        // A stop on a phone: the note sits in the top third, above the paths sheet, with room for its cover beside it.
        if width != .regular && isStop { to.y -= stage.height * 0.2 }
        fly(to)
    }

    /// Shows stop `k` of the picked path: its note on the map with the stop's card, or why it has no spot.
    private func focusStop(_ k: Int) {
        guard let r = route, r.at.indices.contains(k) else { return }
        let at = r.at[k]
        if at < 0 { offMap = PathRules.offMapText(paths.entries.indices.contains(k) ? paths.entries[k].state : ""); return }
        pickedStop = k
        if width != .regular && sheet == 0 { sheet = 1 } // the stop shows in the sheet
        focus(at)
    }

    /// A path opened afresh: the map shows the whole of it.
    private func fitPath() {
        let placed = Array(Set((route?.at ?? []).filter { $0 >= 0 }))
        if let v = fitPoints(placed.map { m.x[$0] }, placed.map { m.y[$0] }, stage.width, stage.height, 48, offsetX: -shift) { picked = -1; fly(v) }
    }

    private func applyGesture() {
        guard let b = base else { return }
        let cx = Double(anchor.x - stage.width / 2), cy = Double(anchor.y - stage.height / 2)
        let s = (b.scale * Double(zoom)).coerceIn(0.15, 6.0)
        let k = s / b.scale // the world point under the fingers stays under them
        view = NexusCam(s, cx - (cx - b.x) * k + Double(pan.width), cy - (cy - b.y) * k + Double(pan.height))
    }

    private func begin() {
        if base == nil { base = view; flight?.cancel() }
    }

    private var gestures: some Gesture {
        SimultaneousGesture(
            MagnifyGesture().onChanged { v in begin(); zoom = v.magnification; anchor = v.startLocation; tuckBar(); applyGesture() },
            DragGesture().onChanged { v in begin(); pan = v.translation; if abs(v.translation.width) + abs(v.translation.height) > 20 { tuckBar() }; applyGesture() }
        )
        .onEnded { _ in base = nil; zoom = 1; pan = .zero; bringBarBack() }
    }

    /// Moving around the map tucks the bar away, as a scroll does on the other pages; coming to rest brings it back.
    private func tuckBar() {
        settleTask?.cancel()
        onMinimize(true)
    }

    private func bringBarBack() {
        settleTask?.cancel()
        settleTask = Task { try? await Task.sleep(for: .milliseconds(700)); guard !Task.isCancelled else { return }; onMinimize(false) }
    }

    private func tap(_ p: CGPoint) {
        guard let v = view, let prep else { return }
        var best = -1, bestD = Double.greatestFiniteMagnitude
        let (tx, ty) = (Double(tilt.tilt.0), Double(tilt.tilt.1))
        for i in 0..<m.size {
            let d = hypot(stage.width / 2 + v.x + tx + m.x[i] * v.scale - p.x, stage.height / 2 + v.y + ty + m.y[i] * v.scale - p.y)
            // A finger is wider than a pointer.
            if d < bestD && d <= Double(NexusMap.dot(m.links[i].count)) * Double(prep.dots(v.scale)) + 12 { best = i; bestD = d }
        }
        if best >= 0 && paths.adding && paths.id != nil && paths.ready && !paths.conflict {
            paths.addNote(m.ids[best], m.titles[best], local?[m.ids[best]]) // adding by taps: each note goes on the end
        } else if best >= 0 { focus(best) } else { picked = -1 }
    }

    var body: some View {
        GeometryReader { geo in
            let r = route
            let stop = r == nil || picked < 0 ? -1 : (r!.at.indices.contains(pickedStop) && r!.at[pickedStop] == picked ? pickedStop : (r!.at.firstIndex(of: picked) ?? -1))
            let showPathsSheet = pathsOpen && !(width != .regular && picked >= 0 && stop < 0)
            let showNoteCard = picked >= 0 && stop < 0
            let dockPaths = shown && bottomBarDocked && showPathsSheet
            let dockCard = shown && bottomBarDocked && showNoteCard
            ZStack(alignment: .top) {
                Canvas { g, size in draw(g, size, r) }
                    .contentShape(Rectangle())
                    .gesture(gestures)
                    .simultaneousGesture(SpatialTapGesture().onEnded { tap($0.location) })
                    .accessibilityLabel("Nexus map")
                    .accessibilityValue(picked >= 0 ? "\(m.titles[picked]) picked, \(m.links[picked].count) links" : "")

                // A stop shows in the paths panel, with its cover floating beside its note on the map.
                if stop >= 0, let v = view, let file = local?[m.ids[picked]] {
                    let px = geo.size.width / 2 + v.x + m.x[picked] * v.scale, py = geo.size.height / 2 + v.y + m.y[picked] * v.scale
                    StopCover(file: file)
                        .position(x: min(max(px + 56, 52), geo.size.width - 52), y: min(max(py - 60, 76), geo.size.height - 76))
                        .allowsHitTesting(false)
                        .transition(.opacity)
                }
                if showPathsSheet && !dockPaths {
                    pathsSheetContent(r: r, stop: stop, height: { sheetHeight($0, hasStop: stop >= 0) }, wide: wide)
                        .frame(width: wide ? PATH_PANEL : nil)
                        .clipShape(StyShape.lg)
                        .stySurface(in: StyShape.lg, depth: .card, border: Sty.borderStrong)
                        .padding(wide ? EdgeInsets(top: 72, leading: StySize.space4, bottom: StySize.space4, trailing: 0)
                                      : EdgeInsets(top: 0, leading: StySize.space3, bottom: StySize.space3, trailing: StySize.space3))
                        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: wide ? .topLeading : .bottom)
                }

                if showNoteCard && !dockCard {
                    let wideCard = width == .regular
                    let file = local?[m.ids[picked]]
                    NexusCard(m: m, i: picked, file: file, looked: local != nil, focus: focus, onOpen: onOpen,
                              onStartPath: { id in showPaths(true); paths.open(id) },
                              onAddToPath: paths.id != nil && paths.ready && !paths.conflict ? { paths.addNote(m.ids[picked], m.titles[picked], file) } : nil,
                              compact: !wideCard) { picked = -1 }
                    .frame(width: wideCard ? 320 : nil)
                    .frame(maxHeight: wideCard ? 640 : geo.size.height * 0.6, alignment: wideCard ? .top : .bottom) // a max frame grows to its max: keep the card at its edge
                    .padding(StySize.space4)
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: wideCard ? .topTrailing : .bottom)
                }

                // Zoomed in: a way back to the whole map, top right (left of the card docked there on a wide screen).
                if let v = view, let home, v.scale > home.scale * 1.05 {
                    IconBtn("Back to the whole map", ZOOM_OUT) { fly(home) }
                        .background(Sty.surface, in: Circle()).overlay { Circle().strokeBorder(Sty.edge, lineWidth: 1) }
                        .padding(.top, chrome + StySize.space4)
                        .padding(.trailing, width == .regular && picked >= 0 && stop < 0 ? 320 + StySize.space4 * 2 : StySize.space4)
                        .frame(maxWidth: .infinity, alignment: .trailing)
                        .transition(.opacity)
                }
            }
            .preference(key: BottomDockKey.self, value: dockItem(geo: geo, r: r, stop: stop, wide: wide, dockCard: dockCard, dockPaths: dockPaths))
            .onAppear {
                stage = geo.size
                home = NexusMap.fit(m, geo.size.width, geo.size.height, 24)
                if view == nil { view = home }
            }
            .onChange(of: geo.size) { _, s in stage = s; home = NexusMap.fit(m, s.width, s.height, 24) }
        }
        .clipped()
        .onAppear { prep = NexusPrep(m) }
        .onChange(of: shown, initial: true) { _, on in if on { tilt.start() } else { tilt.stop() } }
        // A picked note is said aloud, as the card it opens is not where VoiceOver is.
        .onChange(of: picked) { _, i in if i >= 0 && i < m.size { AccessibilityNotification.Announcement("\(m.titles[i]), picked").post() } }
        .onChange(of: showing) { _, i in if let i, i >= 0, i < m.size { focus(i); showing = nil } }
        // Opening Paths puts its card in place of the picked note's, rather than one over the other.
        .onChange(of: pathsOpen) { _, open in if open { withAnimation(styMotion(.spring(duration: 0.3))) { picked = -1 } } }
        .onDisappear { tilt.stop() }
        .task(id: reveal) {
            revealAt = nil
            guard reveal, !StyA11y.calm else { return }
            let start = Date(), end = 0.6 + Double(m.topicName.count) * REVEAL_GAP + REVEAL_END
            while !Task.isCancelled {
                let t = Date().timeIntervalSince(start)
                if t >= end { break }
                revealAt = t
                try? await Task.sleep(for: .milliseconds(16))
            }
            revealAt = nil
        }
        .onChange(of: paths.opened) { _, n in if n > 0 { fitPath() } }
        .notice($offMap)
    }

    /// The Paths sheet's inner content, shared between the standalone panel/sheet and the bottom pill dock.
    private func pathsSheetContent(r: PathRules.Route?, stop: Int, height: @escaping (Int) -> CGFloat, wide: Bool) -> some View {
        PathsSheet(sheet: $sheet, height: height, active: !wide) { grab in
            VStack(spacing: 0) {
                if let grab {
                    Button { withAnimation(styMotion(.spring(duration: 0.3))) { sheet = (sheet + 1) % 3 } } label: {
                        Capsule().fill(Sty.borderStrong).frame(width: 40, height: 5).frame(maxWidth: .infinity, minHeight: 28)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("Make the paths panel taller or shorter")
                    .sheetGrab(grab, priority: true)
                }
                PathsPanel(ctl: paths, route: r, suggest: settings.settings.pathSuggestions, onFocusStop: focusStop, onOpen: onOpen,
                           stop: stop < 0 ? nil : PathStopInfo(stop: stop, noteId: m.ids[picked], folder: m.folders[picked], file: local?[m.ids[picked]], looked: local != nil),
                           onLeaveStop: { picked = -1 }, grab: grab,
                           onTall: { if !wide { withAnimation(styMotion(.spring(duration: 0.3))) { sheet = 2 } } }) { showPaths(false) }
                    .padding(.horizontal, StySize.space4).padding(.top, wide ? StySize.space3 : 0).padding(.bottom, StySize.space3)
                    .frame(maxHeight: .infinity, alignment: .top)
            }
        }
    }

    /// Hands the note card or Paths sheet to the pill bar (bottom or iPad landscape side bar) so they share one glass surface.
    private func dockItem(geo: GeometryProxy, r: PathRules.Route?, stop: Int, wide: Bool, dockCard: Bool, dockPaths: Bool) -> BottomDockItem? {
        if dockCard {
            let file = local?[m.ids[picked]]
            let isRecording = AudireRecorder.shared.note != nil && !AudireRecorder.shared.expanded
            let maxH = wide
                ? min(geo.size.height * 0.72, 560)
                : min(geo.size.height * (isRecording ? 0.30 : 0.40), isRecording ? 240 : 320)
            return BottomDockItem(id: "nexus-card-\(picked)-\(wide)-\(local != nil)-\(paths.id ?? "")-\(paths.ready)-\(paths.conflict)", slot: "nexus-card", tinted: true) {
                AnyView(
                    NexusCard(m: m, i: picked, file: file, looked: local != nil, focus: focus, onOpen: onOpen,
                              onStartPath: { id in showPaths(true); paths.open(id) },
                              onAddToPath: paths.id != nil && paths.ready && !paths.conflict ? { paths.addNote(m.ids[picked], m.titles[picked], file) } : nil,
                              compact: !wide, docked: true, maxHeight: wide ? nil : maxH) { picked = -1 }
                        .frame(width: wide ? 320 : nil)
                        // A max frame grows to its max, so on the phone the cap lives in the card and applies only
                        // once it is opened: closed, the pill hugs the name and buttons.
                        .frame(maxHeight: wide ? maxH : nil)
                )
            }
        }
        if dockPaths {
            let isRecording = AudireRecorder.shared.note != nil && !AudireRecorder.shared.expanded
            let cap = wide
                ? max(160, geo.size.height - 96)
                : max(136, geo.size.height - (isRecording ? 200 : 140))
            // Keep `sheet` out of the dock id so snapping between 0/1/2 never tears down PathsSheet mid-drag.
            return BottomDockItem(id: "nexus-paths-\(wide)-\(stop >= 0)-\(paths.id ?? "")", slot: "nexus-paths", tinted: true) {
                AnyView(
                    pathsSheetContent(r: r, stop: stop, height: { min(sheetHeight($0, hasStop: stop >= 0), cap) }, wide: wide)
                        .frame(width: wide ? 320 : nil)
                        .frame(maxHeight: wide ? min(geo.size.height * 0.76, 620) : nil)
                )
            }
        }
        return nil
    }

    private func draw(_ g: GraphicsContext, _ size: CGSize, _ route: PathRules.Route?) {
        guard let v = view, let prep else { return }
        let w = size.width, h = size.height
        let dark = self.dark
        let (br, bg, bb) = channels(Sty.bg, dark: dark)
        func mix(_ r: Double, _ gg: Double, _ b: Double, _ t: Double) -> Color {
            Color(.sRGB, red: (br + (r - br) * t).rounded() / 255, green: (bg + (gg - bg) * t).rounded() / 255, blue: (bb + (b - bb) * t).rounded() / 255)
        }
        let paper = dark ? mix(0, 0, 0, 0.25) : mix(214, 196, 160, 0.35) // nexus.js paperOf
        let palette = NexusPalette.ALL[settings.settings.nexusPalette.coerceIn(0, NexusPalette.ALL.count - 1)]
        let topicColour = m.tone.map { argb(NexusPalette.shade(dark ? palette.dark : palette.light, $0)) }
        let ink = Sty.ink, muted = Sty.inkMuted, honey = Sty.honeyText
        let ox = w / 2 + v.x, oy = h / 2 + v.y, s = v.scale
        let mx = ox + Double(tilt.tilt.0), my = oy + Double(tilt.tilt.1) // the chart stays put; the notes on it lean

        // The tour's reveal: the clusters come out one by one, round the map as they lie. In each, the best linked notes
        // flare in first, then the rest; then its links are traced note to note, and its bubble fades up with its name.
        let rv = revealAt
        func turn(_ t: Int) -> Double { 0.6 + (t >= 0 ? prep.revealRank[t] : Double(prep.revealRank.count)) * REVEAL_GAP }
        func born(_ i: Int) -> Double { turn(m.topic[i]) + prep.revealDelay[i] }
        func vis(_ i: Int) -> Double {
            guard let rv else { return 1 }
            return ((rv - born(i)) / 0.35).coerceIn(0, 1)
        }
        func flare(_ v: Double) -> Double { v <= 0 ? 0 : v >= 1 ? 1 : min(1, v * 3) * (1 + 0.8 * sin(.pi * v)) }
        func spot(_ i: Int) -> (x: Double, y: Double) {
            guard rv != nil, m.topic[i] >= 0 else { return (m.x[i], m.y[i]) }
            let c = prep.centres[m.topic[i]], k = 1 + 0.15 * pow(1 - vis(i), 3) // drifts in a little from further out
            return (c.x + (m.x[i] - c.x) * k, c.y + (m.y[i] - c.y) * k)
        }

        // The page's paper, the whole of it: the map is not on a plate any more, it is the clusters' own ground.
        g.fill(Path(CGRect(x: 0, y: 0, width: w, height: h)), with: .color(paper))

        var c = g
        let toScreen = CGAffineTransform(a: s, b: 0, c: 0, d: s, tx: mx, ty: my)
        let hair = 1 / displayScale // a hairline: thousands a frame cost little
        // What is stepped back: a picked path's notes, a picked topic's, or the search's.
        var onPath: [Bool]?
        if let route { var a = Array(repeating: false, count: m.size); for i in route.at where i >= 0 { a[i] = true }; onPath = a }
        if route == nil, let t = onlyTopic { onPath = m.topic.map { $0 == t } }
        if route == nil, onPath == nil, let matched { onPath = matched }
        let offPath = AppSettings.FADES[settings.settings.nexusFade.coerceIn(0, AppSettings.FADES.count - 1)] // notes and links off the picked path
        let fade = onPath != nil ? offPath : 1

        // Each topic's cluster: a wash of its own colour filling around its notes, its name written into it. During the
        // tour's reveal a cluster comes out with its turn, as a constellation does.
        let wash = dark ? 0.16 : 0.20
        for cl in prep.clusters {
            let a = rv == nil ? 1 : ((rv! - turn(cl.topic) - 0.9) / 0.35).coerceIn(0, 1)
            guard a > 0 else { continue }
            let colour = topicColour[cl.topic]
            // a cluster holding one of the notes still on the map keeps its wash; the others step back with their notes
            let lit = onPath != nil && (0..<m.size).contains { m.topic[$0] == cl.topic && onPath![$0] }
            let dim = lit ? 1.0 : fade
            let e = Path(ellipseIn: CGRect(x: mx + (cl.x - cl.rx) * s, y: my + (cl.y - cl.ry) * s,
                                           width: 2 * cl.rx * s, height: 2 * cl.ry * s))
            c.fill(e, with: .color(colour.opacity(wash * a * dim)))
            let rx = cl.rx * s, ry = cl.ry * s
            guard rx * ry > 900, !m.topicName[cl.topic].isEmpty else { continue } // too small a bubble to name
            let name = m.topicName[cl.topic]
            let at = CGPoint(x: mx + (cl.x - cl.rx) * s + 10, y: my + (cl.y - cl.ry) * s + 16)
            c.draw(Text(name).font(.custom("Inter", size: 13, relativeTo: .caption).weight(.semibold)).foregroundColor(colour.opacity(a * min(1, dim + 0.3))),
                   at: at, anchor: .leading)
        }
        if rv != nil {
            var by: [Int: Path] = [:]
            for e in m.ea.indices { // traced from the star that came out first towards the other
                let (from, to) = born(m.ea[e]) <= born(m.eb[e]) ? (m.ea[e], m.eb[e]) : (m.eb[e], m.ea[e])
                let l = ((rv! - born(to) - 0.25) / 0.45).coerceIn(0, 1)
                let k = Int((prep.alpha(m.score[e]) * 20).rounded())
                if l <= 0 || k <= 0 { continue }
                let a = spot(from), b = spot(to)
                by[k, default: Path()].move(to: CGPoint(x: a.x, y: a.y)); by[k]!.addLine(to: CGPoint(x: a.x + (b.x - a.x) * l, y: a.y + (b.y - a.y) * l))
            }
            for (k, path) in by { c.stroke(path.applying(toScreen), with: .color(ink.opacity(Double(k) / 20 * fade)), lineWidth: hair) }
        } else {
            for (alpha, path) in prep.links { c.stroke(path.applying(toScreen), with: .color(ink.opacity(alpha * fade)), lineWidth: hair) }
        }
        if picked >= 0 { // the picked note's links, lit
            var lit = Path()
            for e in m.links[picked] {
                lit.move(to: CGPoint(x: m.x[m.ea[e]], y: m.y[m.ea[e]])); lit.addLine(to: CGPoint(x: m.x[m.eb[e]], y: m.y[m.eb[e]]))
            }
            c.stroke(lit.applying(toScreen), with: .color(honey.opacity(0.85)), lineWidth: hair)
        }

        // The path's route: a honey line from stop to stop, solid where the map links the two notes, dashed where it does not.
        if let route {
            var solid = Path(), dashed = Path()
            for leg in route.legs {
                let a = CGPoint(x: mx + m.x[leg.a] * s, y: my + m.y[leg.a] * s), b = CGPoint(x: mx + m.x[leg.b] * s, y: my + m.y[leg.b] * s)
                if leg.linked { solid.move(to: a); solid.addLine(to: b) } else { dashed.move(to: a); dashed.addLine(to: b) }
            }
            c.stroke(solid, with: .color(honey.opacity(0.9)), style: StrokeStyle(lineWidth: 2.5, lineCap: .round))
            c.stroke(dashed, with: .color(honey.opacity(0.9)), style: StrokeStyle(lineWidth: 2.5, lineCap: .round, dash: [6, 5]))
        }

        // Dots, one path per topic colour.
        let dotScale = prep.dots(s)
        let pickedScale = max(1.8 * dotScale, 1.5)
        var dots: [Int: Path] = [:], faded: [Int: Path] = [:]
        for i in 0..<m.size {
            let p = spot(i)
            let x = mx + p.x * s, y = my + p.y * s
            let r = CGFloat(NexusMap.dot(m.links[i].count)) * (i == picked ? pickedScale : dotScale) * CGFloat(flare(vis(i)))
            if r <= 0 { continue }
            if x < -r || y < -r || x > w + r || y > h + r { continue }
            if let onPath, !onPath[i] { faded[m.topic[i], default: Path()].addPath(shape(x, y, r, m.notebook[i])) }
            else { dots[m.topic[i], default: Path()].addPath(shape(x, y, r, m.notebook[i])) }
        }
        for (t, p) in faded { c.fill(p, with: .color((t >= 0 ? topicColour[t] : ink).opacity(offPath))) }
        for (t, p) in dots { c.fill(p, with: .color(t >= 0 ? topicColour[t] : ink)) }
        // Where this device is on the path: a ring round that stop's note.
        if let onPath, !paths.here.isEmpty, let at = prep.indexOf[paths.here], onPath[at] {
            let r = CGFloat(NexusMap.dot(m.links[at].count)) * dotScale + 6
            c.stroke(Path(ellipseIn: CGRect(x: mx + m.x[at] * s - r, y: my + m.y[at] * s - r, width: 2 * r, height: 2 * r)), with: .color(honey), lineWidth: 2)
        }
        if picked >= 0 {
            let r = CGFloat(NexusMap.dot(m.links[picked].count)) * pickedScale
            c.stroke(shape(mx + m.x[picked] * s, my + m.y[picked] * s, r, m.notebook[picked]), with: .color(honey), lineWidth: 2)
        }

        // Every note is named where its name does not run over another: the best connected first, and a name that does
        // not fit among those already drawn is left out rather than printed over them. The picked note, a path's stops
        // and the search's finds are named whatever they sit on.
        var placed: [CGRect] = []
        var budget = 72 // names past this are scribble: the best connected have said the map already
        var tries = 0 // and resolving a name is work, so no more than this many are even considered a frame
        let order = (0..<m.size).sorted { a, b in
            let (la, lb) = (m.links[a].count, m.links[b].count)
            return la != lb ? la > lb : a < b
        }
        for i in order {
            let stop = route != nil && onPath?[i] == true
            let always = i == picked || stop || (route == nil && onPath?[i] == true)
            if vis(i) < 1 { continue } // the tour: a note is named once it has come out
            if !always {
                if budget <= 0 || tries > 96 { continue }
                tries += 1
            }
            let p = spot(i)
            let x = mx + p.x * s, y = my + p.y * s
            if x < -40 || y < -20 || x > w + 20 || y > h + 20 { continue }
            let title = m.titles[i].count > 22 ? String(m.titles[i].prefix(21)) + "…" : m.titles[i]
            let tx = x + Double(NexusMap.dot(m.links[i].count)) * Double(dotScale) + 4
            let text = c.resolve(Text(title).font(.custom("Inter", size: 12, relativeTo: .caption)).foregroundColor(ink))
            if !always {
                let box = text.measure(in: CGSize(width: CGFloat.infinity, height: .infinity))
                let frame = CGRect(x: tx, y: y - Double(box.height) / 2, width: Double(box.width), height: Double(box.height))
                    .insetBy(dx: -2, dy: -1)
                if placed.contains(where: { $0.intersects(frame) }) { continue }
                placed.append(frame)
                budget -= 1
            }
            c.draw(text, at: CGPoint(x: tx, y: y), anchor: .leading)
            if i == picked && !m.folders[i].isEmpty && m.folders[i] != "." {
                let tw = text.measure(in: CGSize(width: CGFloat.infinity, height: .infinity)).width
                c.draw(Text(m.folders[i]).font(.custom("Inter", size: 12, relativeTo: .caption)).foregroundColor(muted), at: CGPoint(x: tx + tw + 6, y: y), anchor: .leading)
            }
        }
        // Each stop's number above its note, in Roman numerals; a note that is a stop twice shows both.
        if let route {
            var above: [Int: String] = [:]
            for (k, at) in route.at.enumerated() where at >= 0 { above[at] = above[at].map { "\($0), \(PathRules.roman(k + 1))" } ?? PathRules.roman(k + 1) }
            for (at, label) in above {
                let x = mx + m.x[at] * s, y = my + m.y[at] * s
                if x < -40 || y < -20 || x > w + 40 || y > h + 20 { continue }
                c.draw(Text(label).font(.custom("Marcellus", size: 13, relativeTo: .footnote)).foregroundColor(honey),
                       at: CGPoint(x: x, y: y - Double(NexusMap.dot(m.links[at].count)) * Double(dotScale) - 6), anchor: .bottom)
            }
        }
    }

    // A dot: a circle, or a rounded square for a notebook (nexus.js addShape).
    private func shape(_ x: CGFloat, _ y: CGFloat, _ r: CGFloat, _ notebook: Bool) -> Path {
        if !notebook { return Path(ellipseIn: CGRect(x: x - r, y: y - r, width: 2 * r, height: 2 * r)) }
        let s = r * 1.2
        return Path(roundedRect: CGRect(x: x - s, y: y - s, width: 2 * s, height: 2 * s), cornerRadius: s * 0.4)
    }
}

private struct NexusCard: View {
    let m: NexusMap
    let i: Int
    let file: LocalNote?
    let looked: Bool
    let focus: (Int) -> Void
    let onOpen: (LocalNote) -> Void
    let onStartPath: (String) -> Void
    /// Set while a path is picked that this note can join: "Add to this path" in place of "Start a path from here".
    let onAddToPath: (() -> Void)?
    var compact = false // a phone: a small card along the bottom that opens upward on "Show related"
    var docked = false // true when merged into the bottom pill bar (which provides the surface and border)
    var maxHeight: CGFloat? = nil // the phone card's height once opened on "Show related"; closed it is as tall as it needs
    let onClose: () -> Void
    @State private var starting = false
    @State private var expanded = false
    @EnvironmentObject private var core: CoreBridge

    var body: some View {
        Group {
            if compact { small } else {
                // As tall as it needs, and scrolling once it would be taller than the room it is given.
                ViewThatFits(in: .vertical) {
                    content
                    ScrollView { content }
                }
            }
        }
        .background {
            if !docked {
                StyShape.lg.fill(Sty.surface)
                    .overlay { StyShape.lg.strokeBorder(Sty.borderStrong, lineWidth: 1) }
                    .styDepth(.card, in: StyShape.lg)
            }
        }
        .onChange(of: i) { _, _ in expanded = false } // another note starts small again
        .sheet(isPresented: $starting) {
            StartPathDialog(m: m, i: i, file: file, onCancel: { starting = false }) { id in starting = false; onStartPath(id) }
                .presentationDetents([.medium])
        }
    }

    /// The phone's card: the name with an X, then Start a path (or Add to this path) and Show related. Show related opens the
    /// card upward over the rest of the note; a drag down on it closes it again. The toggle keeps the room of its longer
    /// label, so it never changes size.
    private var small: some View {
        VStack(alignment: .leading, spacing: docked ? StySize.space2 : StySize.space3) {
            VStack(alignment: .leading, spacing: docked ? StySize.space2 : StySize.space3) {
                if expanded { Capsule().fill(Sty.borderStrong).frame(width: 40, height: 5).frame(maxWidth: .infinity) }
                HStack(spacing: StySize.space2) {
                    Text(m.titles[i]).font(StyType.heading).foregroundStyle(Sty.ink).lineLimit(1).frame(maxWidth: .infinity, alignment: .leading)
                    IconBtn("Close", "M18 6L6 18M6 6l12 12", action: onClose)
                }
                HStack(spacing: StySize.space2) {
                    if let onAddToPath {
                        Button(action: onAddToPath) { ReservedLabel("Add to this path") }.buttonStyle(StyButtonStyle())
                    } else {
                        Button { starting = true } label: { ReservedLabel("Start a path from here") }.buttonStyle(StyButtonStyle())
                    }
                    Button { withAnimation(styMotion(.spring(duration: 0.3))) { expanded.toggle() } } label: {
                        ReservedLabel(expanded ? "Close related" : "Show related", ["Show related", "Close related"])
                    }
                    .buttonStyle(StyButtonStyle())
                }
            }
            if expanded {
                ScrollView { details.frame(maxWidth: .infinity, alignment: .leading) }
                    .transition(.move(edge: .bottom).combined(with: .opacity))
            }
        }
        // Docked in the pill the card leans close: the pill's own padding is the breathing room (2026-12-16).
        .padding(docked ? StySize.space3 : StySize.space4)
        .fixedSize(horizontal: false, vertical: !expanded)
        .frame(maxHeight: expanded ? maxHeight : nil, alignment: .top)
        // A drag anywhere on the card, not only its top, opens or closes it (2026-12-15); the list scrolls on its own.
        .contentShape(Rectangle())
        .gesture(DragGesture(minimumDistance: 12).onEnded { g in
            if g.translation.height > 40 { withAnimation(styMotion(.spring(duration: 0.3))) { expanded = false } }
            else if g.translation.height < -40 { withAnimation(styMotion(.spring(duration: 0.3))) { expanded = true } }
        })
    }

    /// What the opened phone card shows under its buttons: the folder, the preview, the related notes, the sticky notes
    /// and to-dos, and the way into the note.
    private var details: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            if !m.folders[i].isEmpty && m.folders[i] != "." { Text(m.folders[i]).font(StyType.small).foregroundStyle(Sty.inkMuted) }
            if let file { NotePreview(file: file) }
            related
            NoteCardsSection(store: coreCards(m.ids[i], core.api), key: m.ids[i]).padding(.top, StySize.space1)
            if let file, file.canOpen {
                Button("Go to this note") { onOpen(file) }.buttonStyle(StyButtonStyle(primary: true)).padding(.top, StySize.space1)
            } else if file == nil {
                Text(!looked ? "Finding it on this device…" : "This note is not on this device.").font(StyType.small).foregroundStyle(Sty.inkMuted)
            }
        }
    }

    @ViewBuilder private var related: some View {
        let near = m.near(i)
        if !near.isEmpty {
            Text("Related").font(StyType.caption).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space1)
            ForEach(Array(near.enumerated()), id: \.offset) { _, n in
                VStack(alignment: .leading, spacing: 0) {
                    Button(m.titles[n.0]) { focus(n.0) }.buttonStyle(.plain).font(StyType.body).foregroundStyle(Sty.honeyText).frame(minHeight: 28)
                    if !n.1.isEmpty { Text(n.1.count > 60 ? String(n.1.prefix(60)) + "…" : n.1).font(StyType.small).foregroundStyle(Sty.inkMuted) }
                }
            }
        }
    }

    private var content: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            HStack(alignment: .top) {
                Text(m.titles[i]).font(StyType.heading).foregroundStyle(Sty.ink).frame(maxWidth: .infinity, alignment: .leading)
                Button("Close", action: onClose).buttonStyle(StyTextButtonStyle(color: Sty.inkMuted))
            }
            if !m.folders[i].isEmpty && m.folders[i] != "." { Text(m.folders[i]).font(StyType.small).foregroundStyle(Sty.inkMuted) }
            if let file { NotePreview(file: file) }
            related
            // A note's sticky notes and to-dos belong to the note, so they show here as in the note and on a path's stop.
            NoteCardsSection(store: coreCards(m.ids[i], core.api), key: m.ids[i]).padding(.top, StySize.space1)
            if let file, file.canOpen {
                Button("Go to this note") { onOpen(file) }.buttonStyle(StyButtonStyle(primary: true)).padding(.top, StySize.space1)
            } else if file == nil {
                Text(!looked ? "Finding it on this device…" : "This note is not on this device.").font(StyType.small).foregroundStyle(Sty.inkMuted)
            }
            if let onAddToPath {
                Button("Add to this path", action: onAddToPath).buttonStyle(StyButtonStyle()).padding(.top, StySize.space1)
            } else {
                Button("Start a path from here") { starting = true }.buttonStyle(StyButtonStyle()).padding(.top, StySize.space1)
            }
        }
        .padding(StySize.space4)
    }
}

/// "Start a path from here": a new path named for the note, with the note as its first stop.
private struct StartPathDialog: View {
    let m: NexusMap
    let i: Int
    let file: LocalNote?
    let onCancel: () -> Void
    let onStarted: (String) -> Void
    @EnvironmentObject private var core: CoreBridge
    @State private var name: String
    @State private var busy = false // making a path takes seconds on a large vault: one tap, one path
    @State private var notice: String?

    init(m: NexusMap, i: Int, file: LocalNote?, onCancel: @escaping () -> Void, onStarted: @escaping (String) -> Void) {
        self.m = m; self.i = i; self.file = file; self.onCancel = onCancel; self.onStarted = onStarted
        _name = State(initialValue: m.titles[i])
    }

    var body: some View {
        NavigationStack {
            VStack(alignment: .leading, spacing: StySize.space3) {
                TextField("Name", text: $name).textFieldStyle(.roundedBorder).font(StyType.body)
                if let hint = portableNameHint(name) { Text(hint).font(StyType.caption).foregroundStyle(Sty.danger) }
                Button { start() } label: { ReservedLabel(busy ? "Starting…" : "Start path", ["Starting…", "Start path"]) }
                    .buttonStyle(StyButtonStyle(primary: true))
                    .disabled(name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || portableNameHint(name) != nil || busy)
                Spacer()
            }
            .padding(StySize.space4)
            .navigationTitle("Start a path").navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Cancel", action: onCancel).disabled(busy) } }
        }
        .interactiveDismissDisabled(busy)
        .notice($notice)
    }

    private func start() {
        let title = name.trimmingCharacters(in: .whitespacesAndNewlines)
        let noteId = m.ids[i], noteTitle = m.titles[i], here = file?.rel
        busy = true
        Task { @MainActor in
            defer { busy = false }
            do {
                guard let api = core.api else { throw IOException("The sync core is still starting.") }
                let id = try await offMain { () throws -> String in
                    let made = try api.newPath(title)
                    let doc = try api.openPath(made)
                    // The note's path from the notes folder: its file here, else the atrium's own path, else its title.
                    let rel = try here ?? api.notHere().first { $0.id == noteId }?.path ?? (noteTitle + ".md")
                    _ = try api.savePath(made, doc.title, "", [SyncCore.PathEntry(title: noteTitle, path: pathLink(doc.path, rel), id: noteId, comment: "")], doc.version)
                    return made
                }
                onStarted(id)
            } catch {
                notice = whyText(error, "This path could not be made.")
            }
        }
    }
}

/// A note's cover, as the Tabularium shows it (a notebook's first page, a typed note's first lines), when this device has it
/// (DESIGN.md, Nexus: the preview card). The Nexus card and a path stop's card show it.
/// A button's label that keeps the room of the longest of `all`, so the button never changes size when its text does.
struct ReservedLabel: View {
    let text: String
    let all: [String]

    init(_ text: String, _ all: [String] = []) { self.text = text; self.all = all }

    var body: some View {
        ZStack {
            ForEach(all, id: \.self) { Text($0).hidden() }
            Text(text)
        }
        .lineLimit(1)
    }
}

/// A stop's cover, floating on the map beside its note while the stop is picked: the Tabularium's cover of the note, small.
private struct StopCover: View {
    let file: LocalNote
    @EnvironmentObject private var model: LibraryModel

    var body: some View {
        if let nf = NotePreview.libraryFile(file, model) {
            CoverView(file: nf, width: 72, height: 96, refresh: model.version)
                .padding(StySize.space1)
                .stySurface(in: StyShape.md, depth: .card)
        }
    }
}

struct NotePreview: View {
    let file: LocalNote
    @EnvironmentObject private var model: LibraryModel

    var body: some View {
        if let nf = Self.libraryFile(file, model) {
            CardFace(color: nil, file: nf, width: 120, sub: "", refresh: model.version).padding(.vertical, StySize.space1)
        } else if file.canOpen, let text = Self.firstLines(file.url) {
            Text(text).font(StyType.small).foregroundStyle(Sty.ink).lineLimit(6)
                .padding(StySize.space3).frame(maxWidth: .infinity, alignment: .leading)
                .background(Sty.bg, in: StyShape.md).overlay { StyShape.md.strokeBorder(Sty.edge, lineWidth: 1) }
        }
    }

    /// The Tabularium's file for a note on this device, matched by its path.
    static func libraryFile(_ file: LocalNote, _ model: LibraryModel) -> NoteFile? {
        guard let lib = model.lib else { return nil }
        // Matched by where both are on disk, which holds however the names are spelled; then by the rebuilt path, as before.
        let want = file.url.standardizedFileURL.resolvingSymlinksInPath().path
        return lib.root.allFiles().first(where: { e in
            if let d = LibraryModel.disk(e.1)?.standardizedFileURL.resolvingSymlinksInPath().path, d == want || d == want + "/" { return true }
            return (lib.path(e.0) + [e.1.name + "." + file.url.pathExtension]).joined(separator: "/") == file.rel
        })?.1
    }

    /// The first few hundred characters of a Markdown file, without its front matter or heading marks.
    private static func firstLines(_ url: URL) -> String? {
        guard let h = try? FileHandle(forReadingFrom: url) else { return nil }
        defer { try? h.close() }
        guard let data = try? h.read(upToCount: 1200), var s = String(data: data, encoding: .utf8) ?? String(data: data.dropLast(3), encoding: .utf8) else { return nil }
        s = NoteCards.split(s).0 // the note's sticky notes and to-dos show below the preview, not in it
        if s.hasPrefix("---\n"), let end = s.range(of: "\n---", range: s.index(s.startIndex, offsetBy: 4)..<s.endIndex) { s = String(s[end.upperBound...]) }
        let lines = s.split(separator: "\n").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
            .map { $0.drop { $0 == "#" }.trimmingCharacters(in: .whitespaces) }
        let text = lines.prefix(8).joined(separator: "\n")
        return text.isEmpty ? nil : text
    }

}

/// The Paths sheet on a phone: a view of its own, so a drag redraws the sheet alone and not the map under it (the whole
/// map redrawn on each move is what lost a fast finger). It rests at `sheet` (0 folded, 1 half, 2 tall); a drag anywhere on
/// it moves it, and let go it settles on the nearest size, a flick carrying it a little further. Inactive (a wide screen),
/// it is only its content, with no grab.
private struct PathsSheet<Content: View>: View {
    @Binding var sheet: Int
    let height: (Int) -> CGFloat
    let active: Bool
    @ViewBuilder let content: (SheetGrab?) -> Content
    @State private var drag: CGFloat = 0 // how far the finger has pulled it down (up is negative)

    var body: some View {
        if active {
            let grab = SheetGrab(move: { d in
                var t = Transaction(); t.disablesAnimations = true // the move itself follows the finger exactly
                withTransaction(t) { drag = d }
            }, drop: { predicted in
                let end = height(sheet) - (drag + 0.25 * (predicted - drag))
                let next = (0...2).min { abs(height($0) - end) < abs(height($1) - end) } ?? sheet
                withAnimation(styMotion(.spring(duration: 0.3))) { sheet = next; drag = 0 }
            })
            content(grab)
                .contentShape(Rectangle())
                .frame(height: min(max(height(sheet) - drag, height(0)), height(2)))
        } else {
            content(nil)
        }
    }
}

