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
private let HUB_LINKS = 5
private let HUB_ZOOM = 1.5

/// The Nexus: the atrium's map of how notes link, drawn on the engraved star chart. Drag to pan, pinch to zoom, tap a note for
/// its card; the atrium arranges the map, this only draws it. The core keeps the last map, so while the atrium can't be
/// reached the kept one shows, with a line saying how old it is; with no kept map it says the atrium is needed. Everything is drawn in points, so the web's sizes carry over unchanged.
struct NexusView: View {
    @EnvironmentObject private var core: CoreBridge
    @EnvironmentObject private var folder: NotesFolder
    @State private var load = NexusLoad.loading
    @State private var local: [String: LocalNote]? // the notes on this device, by the atrium's id
    @State private var asList = false // the map or the list of it; the map stays, so the camera and picked note survive a switch
    @State private var opening: LocalNote?
    @State private var started: StartedPath?
    @State private var loads = 0 // each map read is a new chart, so nothing of an older map is kept
    @State private var openGroups: Set<Int> = []
    @State private var showing: Int? // a note picked in the list, for the map to show with its card


    private struct StartedPath: Identifiable { let id: String }

    var body: some View {
        Group {
            switch load {
            case .loading: message("Nexus", "Asking the atrium for the map…")
            case .off(let why): message("Needs the atrium", why)
            case .ready(let m):
                if m.size == 0 { message("Nexus", "No notes on the map yet.") } else {
                    ZStack(alignment: .topLeading) {
                        NexusChart(m: m, local: local, shown: !asList, showing: $showing, onOpen: { opening = $0 }, onStartPath: { started = StartedPath(id: $0) })
                            .id(loads).opacity(asList ? 0 : 1).allowsHitTesting(!asList)
                        if asList {
                            NexusListView(m: m, onPick: { asList = false; showing = $0 }, open: $openGroups).background(Sty.bg)
                        }
                        VStack(alignment: .leading, spacing: StySize.space2) {
                            Button(asList ? "Map" : "List") { asList.toggle() }
                                .font(StyType.ui).foregroundStyle(Sty.ink)
                                .padding(.horizontal, StySize.space4).frame(minHeight: StySize.touch)
                                .background(Sty.surface, in: Capsule()).overlay { Capsule().strokeBorder(Sty.border, lineWidth: 1) }
                            // A map kept on this device while the atrium can't be reached says so, and how old it is.
                            if let line = m.savedLine {
                                Text(line).font(StyType.small).foregroundStyle(Sty.inkMuted)
                                    .padding(.horizontal, StySize.space3).padding(.vertical, StySize.space2)
                                    .background(Sty.surface, in: RoundedRectangle(cornerRadius: StySize.radiusMd))
                                    .overlay { RoundedRectangle(cornerRadius: StySize.radiusMd).strokeBorder(Sty.border, lineWidth: 1) }
                                    .frame(maxWidth: 360, alignment: .leading)
                            }
                        }
                        .padding(StySize.space4)
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(Sty.bg.ignoresSafeArea())
        .task(id: core.api != nil) { await read() }
        .opensNote($opening, root: folder.url, core: core)
        .fullScreenCover(item: $started) { p in
            ItinPathView(id: p.id) { started = nil }.environmentObject(core).environmentObject(folder)
        }
    }

    private func read() async {
        let pair = "Pair this device with an atrium in Settings, and the Nexus shows how your notes link."
        guard let api = core.api, (try? await offMain { api.paired() }) == true else { load = .off(pair); return }
        do {
            load = .ready(try await offMain { try NexusMap.parse(try api.nexus()) })
            loads += 1; openGroups = []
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

/// What a map needs drawn every frame, worked out once: each topic's ring and the links grouped by strength.
private struct NexusPrep {
    /// Each topic of two or more notes: its centre and reach, for its dotted ring.
    let rings: [(topic: Int, x: Double, y: Double, reach: Double)]
    /// Links of one rounded strength go in one path: a handful of strokes a frame, not one per link.
    let links: [(alpha: Double, path: Path)]
    let dotScale: CGFloat

    /// Dots shrink with the map when zoomed out (to a third of their size at most), so notes do not run together into a
    /// smudge; zoomed in they stay their size (DESIGN.md, iPhone layout).
    func dots(_ scale: Double) -> CGFloat { dotScale * CGFloat(scale.squareRoot().coerceIn(0.33, 1)) }

    init(_ m: NexusMap) {
        var members = Array(repeating: [Int](), count: m.tone.count)
        for i in 0..<m.size where m.topic[i] >= 0 { members[m.topic[i]].append(i) }
        rings = members.enumerated().compactMap { t, list in
            if list.count < 2 { return nil }
            let cx = list.map { m.x[$0] }.reduce(0, +) / Double(list.count), cy = list.map { m.y[$0] }.reduce(0, +) / Double(list.count)
            return (t, cx, cy, list.map { hypot(m.x[$0] - cx, m.y[$0] - cy) }.max() ?? 0)
        }
        // A dense map: smaller dots and fainter links, so the links weave together instead of turning into a blot (nexus.js).
        let many = (Double(m.size - 150) / 850).coerceIn(0, 1)
        dotScale = CGFloat(1 - 0.55 * many)
        var by: [Int: Path] = [:]
        for e in m.ea.indices {
            let k = Int(((0.12 + 0.68 * m.score[e]) * (1 - 0.6 * many) * 20).rounded())
            by[k, default: Path()].move(to: CGPoint(x: m.x[m.ea[e]], y: m.y[m.ea[e]]))
            by[k]!.addLine(to: CGPoint(x: m.x[m.eb[e]], y: m.y[m.eb[e]]))
        }
        links = by.map { (Double($0.key) / 20, $0.value) }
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
        guard !UIAccessibility.isReduceMotionEnabled, motion.isDeviceMotionAvailable, !motion.isDeviceMotionActive else { return }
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
    let onOpen: (LocalNote) -> Void
    let onStartPath: (String) -> Void
    @Environment(\.colorScheme) private var scheme
    @Environment(\.displayScale) private var displayScale
    @Environment(\.horizontalSizeClass) private var width
    @ObservedObject private var settings = AppSettingsStore.shared
    @StateObject private var tilt = TiltReader()
    @State private var prep: NexusPrep?
    @State private var stage = CGSize.zero
    @State private var view: NexusCam?
    @State private var picked = -1
    @State private var flight: Task<Void, Never>?
    // A pinch or drag under way: the view it started from, and how far it has gone.
    @State private var base: NexusCam?
    @State private var zoom: CGFloat = 1
    @State private var anchor = CGPoint.zero
    @State private var pan = CGSize.zero
    private static let specks = NexusSky.speckField(7, 260, 1500.0)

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

    private func focus(_ i: Int) {
        picked = i
        guard let v = view else { return }
        // The card docks on the right of a wide screen; on a narrow one it sits at the bottom, so the note stays in the middle.
        fly(NexusCamera.focusView(m.x[i], m.y[i], v.scale.coerceIn(1.6, 3.0), width == .regular ? CARD_DOCK : 0))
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
            MagnifyGesture().onChanged { v in begin(); zoom = v.magnification; anchor = v.startLocation; applyGesture() },
            DragGesture().onChanged { v in begin(); pan = v.translation; applyGesture() }
        )
        .onEnded { _ in base = nil; zoom = 1; pan = .zero }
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
        if best >= 0 { focus(best) } else { picked = -1 }
    }

    var body: some View {
        GeometryReader { geo in
            ZStack(alignment: .top) {
                Canvas { g, size in draw(g, size) }
                    .contentShape(Rectangle())
                    .gesture(gestures)
                    .simultaneousGesture(SpatialTapGesture().onEnded { tap($0.location) })
                    .accessibilityLabel("Nexus map")

                // The picked note's topic, named at the top.
                let name = picked >= 0 && m.topic[picked] >= 0 ? m.topicName[m.topic[picked]] : ""
                if !name.isEmpty {
                    Text(name).font(StyType.ui).foregroundStyle(Sty.ink)
                        .padding(.horizontal, StySize.space3).padding(.vertical, StySize.space1)
                        .background(Sty.surface.opacity(0.82), in: Capsule()).overlay { Capsule().strokeBorder(Sty.border, lineWidth: 1) }
                        .padding(.top, StySize.space5)
                        .padding(.trailing, width == .regular ? CARD_DOCK * 2 : 0)
                        .transition(.opacity.animation(.easeInOut(duration: Double(NexusCamera.LABEL_MS) / 1000)))
                }

                if picked >= 0 {
                    let wide = width == .regular
                    NexusCard(m: m, i: picked, file: local?[m.ids[picked]], looked: local != nil, focus: focus, onOpen: onOpen, onStartPath: onStartPath) { picked = -1 }
                        .frame(width: wide ? 320 : nil)
                        .frame(maxHeight: wide ? 640 : geo.size.height * 0.4)
                        .padding(StySize.space4)
                        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: wide ? .topTrailing : .bottom)
                }
            }
            .onAppear { stage = geo.size; if view == nil { view = NexusMap.fit(m, geo.size.width, geo.size.height, 24) } }
            .onChange(of: geo.size) { _, s in stage = s }
        }
        .clipped()
        .onAppear { prep = NexusPrep(m) }
        .onChange(of: shown, initial: true) { _, on in if on { tilt.start() } else { tilt.stop() } }
        .onChange(of: showing) { _, i in if let i, i >= 0, i < m.size { focus(i); showing = nil } }
        .onDisappear { tilt.stop() }
    }

    private func draw(_ g: GraphicsContext, _ size: CGSize) {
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

        // Past a dozen topics the rings pile up into clutter: then only the ring of the picked note's topic.
        let only = picked >= 0 ? m.topic[picked] : -1
        let rings = prep.rings.filter { prep.rings.count <= 12 || $0.topic == only }
            .map { NexusSkyDraw.Ring(x: ox + $0.x * s, y: oy + $0.y * s, r: ($0.reach + 28) * s, color: topicColour[$0.topic]) }
        NexusSkyDraw.drawChart(g, w: w, h: h, paper: paper, line: ink, dark: dark, cx: ox, cy: oy, scale: s, specks: Self.specks, rings: rings)

        var c = g
        c.clip(to: Path(CGRect(x: 6, y: 6, width: w - 12, height: h - 12))) // the map stays inside the chart's frame
        let toScreen = CGAffineTransform(a: s, b: 0, c: 0, d: s, tx: mx, ty: my)
        let hair = 1 / displayScale // a hairline: thousands a frame cost little
        for (alpha, path) in prep.links { c.stroke(path.applying(toScreen), with: .color(ink.opacity(alpha)), lineWidth: hair) }
        if picked >= 0 { // the picked note's links, lit
            var lit = Path()
            for e in m.links[picked] {
                lit.move(to: CGPoint(x: m.x[m.ea[e]], y: m.y[m.ea[e]])); lit.addLine(to: CGPoint(x: m.x[m.eb[e]], y: m.y[m.eb[e]]))
            }
            c.stroke(lit.applying(toScreen), with: .color(honey.opacity(0.85)), lineWidth: hair)
        }

        // Dots, one path per topic colour.
        let dotScale = prep.dots(s)
        let pickedScale = max(1.8 * dotScale, 1.5)
        var dots: [Int: Path] = [:]
        for i in 0..<m.size {
            let x = mx + m.x[i] * s, y = my + m.y[i] * s
            let r = CGFloat(NexusMap.dot(m.links[i].count)) * (i == picked ? pickedScale : dotScale)
            if x < -r || y < -r || x > w + r || y > h + r { continue }
            dots[m.topic[i], default: Path()].addPath(shape(x, y, r, m.notebook[i]))
        }
        for (t, p) in dots { c.fill(p, with: .color(t >= 0 ? topicColour[t] : ink)) }
        if picked >= 0 {
            let r = CGFloat(NexusMap.dot(m.links[picked].count)) * pickedScale
            c.stroke(shape(mx + m.x[picked] * s, my + m.y[picked] * s, r, m.notebook[picked]), with: .color(honey), lineWidth: 2)
        }

        // Titles only for the picked note (its folder beside it, muted) and for hubs once zoomed in.
        for i in 0..<m.size {
            if i != picked && !(v.scale > HUB_ZOOM && m.links[i].count >= HUB_LINKS) { continue }
            let x = mx + m.x[i] * s, y = my + m.y[i] * s
            if x < -40 || y < -20 || x > w + 20 || y > h + 20 { continue }
            let title = m.titles[i].count > 22 ? String(m.titles[i].prefix(21)) + "…" : m.titles[i]
            let tx = x + Double(NexusMap.dot(m.links[i].count)) * Double(dotScale) + 4
            let text = c.resolve(Text(title).font(.system(size: 12)).foregroundColor(ink))
            c.draw(text, at: CGPoint(x: tx, y: y), anchor: .leading)
            if i == picked && !m.folders[i].isEmpty && m.folders[i] != "." {
                let tw = text.measure(in: CGSize(width: CGFloat.infinity, height: .infinity)).width
                c.draw(Text(m.folders[i]).font(.system(size: 12)).foregroundColor(muted), at: CGPoint(x: tx + tw + 6, y: y), anchor: .leading)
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
    let onClose: () -> Void
    @State private var starting = false
    @EnvironmentObject private var model: LibraryModel

    var body: some View {
        // As tall as it needs, and scrolling once it would be taller than the room it is given.
        ViewThatFits(in: .vertical) {
            content
            ScrollView { content }
        }
        .background(Sty.surface, in: StyShape.lg)
        .overlay { StyShape.lg.strokeBorder(Sty.borderStrong, lineWidth: 1) }
        .sheet(isPresented: $starting) {
            StartPathDialog(m: m, i: i, file: file, onCancel: { starting = false }) { id in starting = false; onStartPath(id) }
                .presentationDetents([.medium])
        }
    }

    /// The note's cover, as the Tabularium shows it (a notebook's first page, a typed note's first lines), when this
    /// device has it (DESIGN.md, Nexus: the preview card).
    @ViewBuilder private var preview: some View {
        if let file, let lib = model.lib,
           let nf = lib.root.allFiles().first(where: { (lib.path($0.0) + [$0.1.name + "." + file.url.pathExtension]).joined(separator: "/") == file.rel })?.1 {
            CardFace(color: nil, file: nf, width: 120, sub: "", refresh: model.version).padding(.vertical, StySize.space1)
        } else if let file, file.canOpen, let text = Self.firstLines(file.url) {
            Text(text).font(StyType.small).foregroundStyle(Sty.ink).lineLimit(6)
                .padding(StySize.space3).frame(maxWidth: .infinity, alignment: .leading)
                .background(Sty.bg, in: StyShape.md).overlay { StyShape.md.strokeBorder(Sty.border, lineWidth: 1) }
        }
    }

    /// The first few hundred characters of a Markdown file, without its front matter or heading marks.
    private static func firstLines(_ url: URL) -> String? {
        guard let h = try? FileHandle(forReadingFrom: url) else { return nil }
        defer { try? h.close() }
        guard let data = try? h.read(upToCount: 1200), var s = String(data: data, encoding: .utf8) ?? String(data: data.dropLast(3), encoding: .utf8) else { return nil }
        if s.hasPrefix("---\n"), let end = s.range(of: "\n---", range: s.index(s.startIndex, offsetBy: 4)..<s.endIndex) { s = String(s[end.upperBound...]) }
        let lines = s.split(separator: "\n").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
            .map { $0.drop { $0 == "#" }.trimmingCharacters(in: .whitespaces) }
        let text = lines.prefix(8).joined(separator: "\n")
        return text.isEmpty ? nil : text
    }

    private var content: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            HStack(alignment: .top) {
                Text(m.titles[i]).font(StyType.heading).foregroundStyle(Sty.ink).frame(maxWidth: .infinity, alignment: .leading)
                Button("Close", action: onClose).buttonStyle(StyTextButtonStyle(color: Sty.inkMuted))
            }
            if !m.folders[i].isEmpty && m.folders[i] != "." { Text(m.folders[i]).font(StyType.small).foregroundStyle(Sty.inkMuted) }
            preview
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
            if let file, file.canOpen {
                Button("Go to this note") { onOpen(file) }.buttonStyle(StyButtonStyle(primary: true)).padding(.top, StySize.space1)
            } else if file == nil {
                Text(!looked ? "Finding it on this device…" : "This note is not on this device.").font(StyType.small).foregroundStyle(Sty.inkMuted)
            }
            Button("Start a path from here") { starting = true }.buttonStyle(StyButtonStyle()).padding(.top, StySize.space1)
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
                Button(busy ? "Starting…" : "Start path") { start() }
                    .buttonStyle(StyButtonStyle(primary: true))
                    .disabled(name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || busy)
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
                    _ = try api.savePath(made, doc.title, "", [SyncCore.PathEntry(title: noteTitle, path: itinLink(doc.path, rel), id: noteId, comment: "")], doc.version, nil, nil)
                    return made
                }
                onStarted(id)
            } catch {
                notice = whyText(error, "This path could not be made.")
            }
        }
    }
}
