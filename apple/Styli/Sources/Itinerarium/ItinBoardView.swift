// Untested: written on Linux from ItinBoardScreen.kt; not compiled until it is built on a Mac.
import SwiftUI
import StyliKit

// The board of a path (its Arrange view), drawn as the web draws it (views/itinboard.js): the stops on a track, in path
// order, and the cards placed around them. Every change edits the model's board and saves the whole path through the core.
// The rules (places, ties, parts of notes) are StyliKit's ItinBoard.

private let PAD: CGFloat = 48 // room around everything, in points
private let STOP_W: CGFloat = 200 // keep in step with the web's STOP_W
private let STOP_H: CGFloat = 72 // where a tie meets a stop: the middle of its title bar
private let CARD_W: CGFloat = 240 // keep in step with the web's CARD_W
// A phone draws the board as a Roman road running down the screen (DESIGN.md, the board on a phone): the same board turned
// a quarter, so what is below a stop elsewhere is beside its milestone here, and the path file never changes for it.
private let ROAD_K: CGFloat = 84 // how far right a card moves on the road, so one tied just below a stop clears its milestone
private let ROAD_HALF: CGFloat = 36 // half the road's width
private let MILESTONE = UnevenRoundedRectangle(topLeadingRadius: 48, bottomLeadingRadius: 6, bottomTrailingRadius: 6, topTrailingRadius: 48, style: .continuous)

/// Everything a card needs from the path it is on.
@MainActor private struct BoardCtx {
    let m: ItinPathModel
    let onOpen: (LocalNote) -> Void
    var pathFile: String { m.path }
    var stops: [SyncCore.PathEntry] { m.entries }
    var stopIds: [String] { m.entries.map(\.id) }
    var locked: Bool { m.conflict }
    var local: [String: LocalNote] { m.local }

    /// The note on this device that `n` links to, or nil.
    func fileOf(_ n: BoardNote) -> LocalNote? { n.state != "here" ? nil : m.fileOf(n.path) }

    @MainActor func update(_ id: String, _ change: (BoardCard) -> BoardCard) {
        guard let i = m.board.firstIndex(where: { $0.id == id }) else { return }
        m.board[i] = change(m.board[i]); m.save()
    }
}

private struct Dragging: Equatable { let id: String; var by: CGSize }
private struct Deleted { let at: Int; let card: BoardCard }

/// Lets the board know how far it is scrolled, so a new card goes by the stop in the middle of the screen.
private struct ScrollXKey: PreferenceKey {
    static var defaultValue: CGPoint = .zero
    static func reduce(value: inout CGPoint, nextValue: () -> CGPoint) { value = nextValue() }
}

struct ItinBoardView: View {
    @ObservedObject var m: ItinPathModel
    let onOpenStop: (SyncCore.PathEntry, LocalNote) -> Void
    let onOpen: (LocalNote) -> Void
    // The ending and the quizzes: onQuiz(i) quizzes at stop i, or on the whole path with nil; onShowEnding goes to Read.
    let onQuiz: (Int?) -> Void
    let onShowEnding: () -> Void
    @State private var drag: Dragging?
    @State private var deleted: Deleted?
    @State private var scrolled = CGPoint.zero
    @State private var viewSize = CGSize.zero
    @Environment(\.horizontalSizeClass) private var width

    private var ctx: BoardCtx { BoardCtx(m: m, onOpen: onOpen) }
    private var road: Bool { width == .compact }

    /// A board place on screen, and back: turned a quarter on the road.
    private func show(_ x: CGFloat, _ y: CGFloat) -> CGPoint { road ? CGPoint(x: y + ROAD_K, y: x) : CGPoint(x: x, y: y) }
    private func unshow(_ p: CGPoint) -> CGPoint { road ? CGPoint(x: p.y, y: p.x - ROAD_K) : p }
    /// Where stop i is drawn: along the top, or down the road.
    private func stopAt(_ i: Int) -> CGPoint { let s = ItinBoard.stopPlace(i); return road ? CGPoint(x: 0, y: CGFloat(s.x)) : CGPoint(x: CGFloat(s.x), y: CGFloat(s.y)) }

    /// Each card's place on screen, with the drag in progress.
    private func places() -> [CGPoint] {
        let ids = ctx.stopIds
        return m.board.map { c in
            let p = ItinBoard.cardPlace(c, ids)
            let d = drag?.id == c.id ? drag!.by : .zero
            let s = show(CGFloat(p.x), CGFloat(p.y))
            return CGPoint(x: s.x + d.width, y: s.y + d.height)
        }
    }

    private func add(_ kind: String, shiftX: CGFloat) {
        // Tied to the stop nearest the middle of what is on screen, under it, as on the web.
        let stops = m.entries
        let mid = road ? scrolled.y + viewSize.height / 2 - shiftX - STOP_H / 2 : scrolled.x + viewSize.width / 2 - shiftX - STOP_W / 2
        let s = stops.isEmpty ? -1 : (Float(mid) / Float(ItinBoard.STOP_STEP)).roundToInt().coerceIn(0, stops.count - 1)
        let on = s >= 0 ? stops[s].id : ""
        let below = m.board.filter { $0.on == on }.count
        let card = !on.isEmpty
            ? BoardCard(id: ItinBoard.newCardId(), kind: kind, on: on, x: 0, y: 140 + below * 32)
            : BoardCard(id: ItinBoard.newCardId(), kind: kind, on: "", x: Float(mid).roundToInt(), y: 140 + below * 32)
        m.board.append(card); m.save()
    }

    var body: some View {
        let stops = m.entries
        let pl = places()
        // Board places can be negative (a card left of or above the first stop), so everything is shifted onto the canvas.
        let shift = CGPoint(x: PAD - min(0, pl.map(\.x).min() ?? 0), y: PAD - min(0, pl.map(\.y).min() ?? 0))
        let finis = stopAt(stops.count) // Finis sits after the last stop
        let w = shift.x + max(finis.x + STOP_W, pl.map { $0.x + CARD_W }.max() ?? 0) + (road ? 120 : 600)
        let ht = shift.y + max(finis.y + STOP_H * 3, pl.map { $0.y + 320 }.max() ?? 0) + (road ? 200 : 400)
        return VStack(alignment: .leading, spacing: 0) {
            if !m.conflict {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: StySize.space2) {
                        ForEach(ItinBoard.KINDS, id: \.0) { k in
                            Button(addLabel(k.1)) { add(k.0, shiftX: road ? shift.y : shift.x) }.buttonStyle(StyButtonStyle())
                        }
                        if let d = deleted {
                            Text("Card deleted.").font(StyType.body).foregroundStyle(Sty.inkMuted).padding(.leading, StySize.space3)
                            Button("Undo") { m.board.insert(d.card, at: min(d.at, m.board.count)); m.save(); deleted = nil }.buttonStyle(StyTextButtonStyle())
                        }
                    }
                    .padding(.vertical, StySize.space2)
                }
            }
            if stops.isEmpty {
                Text("Add notes to the path in Read to put stops on the board.").font(StyType.body).foregroundStyle(Sty.inkMuted).padding(.vertical, StySize.space2)
            }
            // The board is honey wax in a wooden frame, like the logo's tablet (decided 2026-12-11), as the web's .itin-board;
            // on a phone it is a Roman road with the cards off to its sides (decided 2026-12-12).
            ScrollView([.horizontal, .vertical]) {
                ZStack(alignment: .topLeading) {
                    Group { if road { roadway(stops, pl, shift) } else { grooves(stops, pl, shift) } }.frame(width: w, height: ht)
                    ForEach(Array(stops.enumerated()), id: \.offset) { i, e in
                        let at = stopAt(i)
                        let canQuiz = !ItinQuiz.quizNotes(stops, i).1.isEmpty
                        StopBox(entry: e, index: i, road: road, file: m.openable(e), here: e.id == m.hereNote,
                                onQuiz: canQuiz ? { onQuiz(i) } : nil, last: canQuiz ? m.lastScore(e.id) : nil) { f in onOpenStop(e, f) }
                            .offset(x: shift.x + CGFloat(at.x), y: shift.y + CGFloat(at.y))
                    }
                    if !stops.isEmpty {
                        let at = finis
                        FinisBox(road: road, ending: m.ending, canQuiz: !ItinQuiz.endingNotes(stops).isEmpty, last: m.lastScore(ItinQuiz.END),
                                 onQuiz: { onQuiz(nil) }, onShowEnding: onShowEnding)
                            .offset(x: shift.x + CGFloat(at.x), y: shift.y + CGFloat(at.y))
                    }
                    ForEach(Array(m.board.enumerated()), id: \.element.id) { i, c in
                        CardBox(card: c, ctx: ctx, onDrag: { drag = Dragging(id: c.id, by: $0) }, onDragEnd: { endDrag(c.id, pl.indices.contains(i) ? pl[i] : .zero) }, onDelete: {
                            if let now = m.board.firstIndex(where: { $0.id == c.id }) { deleted = Deleted(at: now, card: m.board.remove(at: now)); m.save() }
                        })
                        .offset(x: shift.x + pl[i].x, y: shift.y + pl[i].y)
                        .zIndex(drag?.id == c.id ? 1 : 0)
                    }
                }
                .frame(width: w, height: ht, alignment: .topLeading)
                .background(GeometryReader { g in
                    let f = g.frame(in: .named("board"))
                    Color.clear.preference(key: ScrollXKey.self, value: CGPoint(x: -f.minX, y: -f.minY))
                })
            }
            .coordinateSpace(name: "board")
            .onPreferenceChange(ScrollXKey.self) { scrolled = $0 }
            .background(GeometryReader { g in Color.clear.onAppear { viewSize = g.size }.onChange(of: g.size) { _, v in viewSize = v } })
            .boardFrame(road)
        }
        .task(id: deleted?.card.id) {
            guard deleted != nil else { return }
            try? await Task.sleep(for: .seconds(8))
            if !Task.isCancelled { deleted = nil }
        }
    }

    private func endDrag(_ id: String, _ screen: CGPoint) {
        drag = nil
        guard let now = m.board.firstIndex(where: { $0.id == id }) else { return }
        let p = unshow(screen)
        m.board[now] = ItinBoard.placeCard(m.board[now], ItinBoard.Place(Float(p.x).roundToInt(), Float(p.y).roundToInt()), ctx.stopIds)
        m.save()
    }

    /// The track scored into the wax behind the stops (a shaded groove with a light lower edge), and a dashed groove from each
    /// tied card to its stop.
    private func grooves(_ stops: [SyncCore.PathEntry], _ pl: [CGPoint], _ shift: CGPoint) -> some View {
        let ids = stops.map(\.id)
        let cards = m.board
        return Canvas { g, _ in
            if !stops.isEmpty { // on to Finis
                let y = shift.y + STOP_H / 2
                let x0 = shift.x + STOP_W / 2
                let x1 = shift.x + CGFloat(ItinBoard.stopPlace(stops.count).x) + STOP_W / 2
                var light = Path(); light.move(to: CGPoint(x: x0, y: y + 1.5)); light.addLine(to: CGPoint(x: x1, y: y + 1.5))
                g.stroke(light, with: .color(Sty.boardGrooveLight), style: StrokeStyle(lineWidth: 2, lineCap: .round))
                var track = Path(); track.move(to: CGPoint(x: x0, y: y)); track.addLine(to: CGPoint(x: x1, y: y))
                g.stroke(track, with: .color(Sty.boardGroove), style: StrokeStyle(lineWidth: 3, lineCap: .round))
            }
            for (i, c) in cards.enumerated() where pl.indices.contains(i) {
                guard !c.on.isEmpty, let s = ids.firstIndex(of: c.on) else { continue }
                var tie = Path()
                tie.move(to: CGPoint(x: shift.x + stopAt(s).x + STOP_W / 2, y: shift.y + STOP_H / 2))
                tie.addLine(to: CGPoint(x: shift.x + pl[i].x + CARD_W / 2, y: shift.y + pl[i].y))
                g.stroke(tie, with: .color(Sty.boardGroove), style: StrokeStyle(lineWidth: 1.5, dash: [4, 4]))
            }
        }
    }
}

extension ItinBoardView {
    /// The Roman road (a phone): dusty ground, a paved road from the first milestone on to Finis with kerbs along it and its
    /// stones laid in staggered rows, and a narrower paved path from each tied card to its milestone.
    fileprivate func roadway(_ stops: [SyncCore.PathEntry], _ pl: [CGPoint], _ shift: CGPoint) -> some View {
        let ids = stops.map(\.id)
        let cards = m.board
        let ends = stops.isEmpty ? nil : (shift.y - PAD / 2, shift.y + stopAt(stops.count).y + STOP_H * 2)
        return Canvas { g, size in
            g.fill(Path(CGRect(origin: .zero, size: size)), with: .color(Sty.roadGround))
            let cx = shift.x + STOP_W / 2
            // The side paths first, so the road and the milestones lie over their ends.
            for (i, c) in cards.enumerated() where pl.indices.contains(i) {
                guard !c.on.isEmpty, let s = ids.firstIndex(of: c.on) else { continue }
                let from = CGPoint(x: cx, y: shift.y + stopAt(s).y + STOP_H / 2)
                let right = pl[i].x + CARD_W / 2 >= STOP_W / 2
                let to = CGPoint(x: shift.x + pl[i].x + (right ? 0 : CARD_W), y: shift.y + pl[i].y + 24)
                var p = Path(); p.move(to: from); p.addLine(to: CGPoint(x: (from.x + to.x) / 2, y: from.y))
                p.addLine(to: CGPoint(x: (from.x + to.x) / 2, y: to.y)); p.addLine(to: to)
                g.stroke(p, with: .color(Sty.roadKerb), style: StrokeStyle(lineWidth: 14, lineCap: .round, lineJoin: .round))
                g.stroke(p, with: .color(Sty.roadStone), style: StrokeStyle(lineWidth: 10, lineCap: .round, lineJoin: .round))
            }
            guard let ends else { return }
            let (y0, y1) = ends
            let band = CGRect(x: cx - ROAD_HALF, y: y0, width: ROAD_HALF * 2, height: y1 - y0)
            g.fill(Path(band), with: .color(Sty.roadStone))
            var joints = Path()
            let row: CGFloat = 18, stone: CGFloat = 24
            var y = y0, odd = false
            while y < y1 {
                joints.move(to: CGPoint(x: band.minX, y: y)); joints.addLine(to: CGPoint(x: band.maxX, y: y))
                var x = band.minX + (odd ? stone / 2 : stone)
                while x < band.maxX { joints.move(to: CGPoint(x: x, y: y)); joints.addLine(to: CGPoint(x: x, y: min(y + row, y1))); x += stone }
                y += row; odd.toggle()
            }
            g.stroke(joints, with: .color(Sty.roadJoint), lineWidth: 1)
            for x in [band.minX, band.maxX] {
                var kerb = Path(); kerb.move(to: CGPoint(x: x, y: y0)); kerb.addLine(to: CGPoint(x: x, y: y1))
                g.stroke(kerb, with: .color(Sty.roadKerb), lineWidth: 4)
            }
        }
    }
}

/// "Add a sticky note", "Add an overview".
func addLabel(_ label: String) -> String {
    let word = label.prefix(1).lowercased() + label.dropFirst()
    return ("aeiou".contains(word.first ?? " ") ? "Add an " : "Add a ") + word
}

/// What a note's state says, as the web's stateText; nil for a note that is here.
private func stateText(_ state: String) -> String? {
    switch state {
    case "not_here": return "Not on this device"
    case "trash": return "In the trash"
    case "missing": return "Not found"
    default: return nil
    }
}

private extension View {
    /// Around the whole board: the wax in its wooden frame, or (the road) just the ground, rounded.
    @ViewBuilder func boardFrame(_ road: Bool) -> some View {
        if road { clipShape(StyShape.lg) } else { waxGroove(10).padding(10).background(Sty.boardFrame, in: StyShape.lg).clipShape(StyShape.lg) }
    }

    /// Behind a stop: pressed into the wax, or (the road) a milestone, a stone with a rounded top.
    @ViewBuilder func stopGround(_ road: Bool) -> some View {
        if road { background(Sty.roadStone, in: MILESTONE).overlay { MILESTONE.strokeBorder(Sty.roadKerb, lineWidth: 2) } } else { waxGroove(4).clipShape(StyShape.lg) }
    }

    /// On a milestone, a stop's words sit on a paper plaque, as board-link and ink-muted need paper behind them.
    @ViewBuilder func plaque(_ road: Bool) -> some View {
        if road { padding(StySize.space2).frame(maxWidth: .infinity).background(Sty.surface, in: StyShape.md) } else { self }
    }

    /// Wax with a groove's shade along its top, fading over `depth`, and a light line along its bottom: pressed in.
    func waxGroove(_ depth: CGFloat) -> some View {
        background {
            Sty.boardWax
                .overlay(alignment: .top) { LinearGradient(colors: [Sty.boardGroove, .clear], startPoint: .top, endPoint: .bottom).frame(height: depth) }
                .overlay(alignment: .bottom) { Sty.boardGrooveLight.frame(height: 1) }
        }
    }
}

/// A stop pressed into the wax: its number in Roman numerals and its title, which opens the note when it is here, and where
/// this device is.
private struct StopBox: View {
    let entry: SyncCore.PathEntry
    let index: Int
    let road: Bool
    let file: LocalNote?
    let here: Bool
    var onQuiz: (() -> Void)?
    var last: QuizScore?
    let open: (LocalNote) -> Void

    var body: some View {
        VStack(spacing: StySize.space2) {
            // A screen reader hears "Stop 3", not "I I I".
            Text(ItinBoard.roman(index + 1)).font(.custom("Georgia", size: 24, relativeTo: .title2)).foregroundStyle(Sty.ink)
                .accessibilityLabel("Stop \(index + 1)")
                .padding(.top, road ? StySize.space2 : 0)
            VStack(spacing: StySize.space2) {
                Group {
                    if let file {
                        Button(entry.title) { open(file) }.buttonStyle(.plain).foregroundStyle(Sty.boardLink)
                    } else {
                        Text(entry.title).foregroundStyle(Sty.ink)
                    }
                }
                .font(StyType.bodyStrong).lineLimit(2).multilineTextAlignment(.center)
                if here { Chip(text: "You are here", color: Sty.boardLink, background: Sty.surface) }
                if let s = stateText(entry.state) { Chip(text: s, color: entry.state == "missing" ? Sty.danger : Sty.inkMuted, background: Sty.surface) }
                if let onQuiz { Button("Quiz me", action: onQuiz).buttonStyle(StyTextButtonStyle(color: Sty.boardLink)) }
                if let last { Text(ItinQuiz.scoreText(last)).font(StyType.small).foregroundStyle(Sty.inkMuted) }
            }
            .plaque(road)
        }
        .padding(StySize.space3)
        .frame(width: STOP_W)
        .stopGround(road)
        .overlay {
            if here { if road { MILESTONE.strokeBorder(Sty.boardLink, lineWidth: 2) } else { StyShape.lg.strokeBorder(Sty.boardLink, lineWidth: 2) } }
        }
    }
}

/// Finis, the path's end, after the last stop: the start of the ending, if there is one, and a quiz on the whole path.
private struct FinisBox: View {
    let road: Bool
    let ending: PathEnding?
    let canQuiz: Bool
    let last: QuizScore?
    let onQuiz: () -> Void
    let onShowEnding: () -> Void

    var body: some View {
        let first = ending?.text.components(separatedBy: .newlines).first { !$0.trimmingCharacters(in: .whitespaces).isEmpty } ?? ""
        VStack(spacing: StySize.space2) {
            Text("Finis").font(.custom("Georgia", size: 20, relativeTo: .title3)).foregroundStyle(Sty.ink)
                .padding(.top, road ? StySize.space2 : 0)
            VStack(spacing: StySize.space2) {
                Text(first.isEmpty ? "No ending yet" : first).font(StyType.small).foregroundStyle(Sty.inkMuted).lineLimit(3).multilineTextAlignment(.center)
                Button(first.isEmpty ? "Write the ending" : "Read the ending", action: onShowEnding).buttonStyle(StyTextButtonStyle(color: Sty.boardLink))
                if canQuiz { Button("Quiz me", action: onQuiz).buttonStyle(StyTextButtonStyle(color: Sty.boardLink)) }
                if let last { Text(ItinQuiz.scoreText(last)).font(StyType.small).foregroundStyle(Sty.inkMuted) }
            }
            .plaque(road)
        }
        .padding(StySize.space3)
        .frame(width: STOP_W)
        .stopGround(road)
    }
}

/// An icon button that only shows a symbol, with its words for a screen reader.
private struct SymbolBtn: View {
    let label: String
    var symbol = "xmark"
    let action: () -> Void
    var body: some View {
        Button(action: action) { Image(systemName: symbol).foregroundStyle(Sty.inkMuted).frame(width: 32, height: 32).contentShape(Rectangle()) }
            .buttonStyle(.plain).accessibilityLabel(label)
    }
}

/// One card: a handle to move it, its kind, the stop it is tied to, its body and a delete button.
private struct CardBox: View {
    let card: BoardCard
    let ctx: BoardCtx
    let onDrag: (CGSize) -> Void
    let onDragEnd: () -> Void
    let onDelete: () -> Void

    var body: some View {
        let label = ItinBoard.KINDS.first { $0.0 == card.kind }?.1 ?? "Card"
        VStack(alignment: .leading, spacing: StySize.space2) {
            HStack(spacing: 0) {
                Image(systemName: "line.3.horizontal").foregroundStyle(Sty.inkMuted).frame(width: 32, height: 32).contentShape(Rectangle())
                    .accessibilityLabel("Move this \(label.lowercased())")
                    .gesture(DragGesture(minimumDistance: 1, coordinateSpace: .global)
                        .onChanged { onDrag($0.translation) }.onEnded { _ in onDragEnd() }, including: ctx.locked ? .none : .all)
                Text(label).font(StyType.ui).foregroundStyle(Sty.inkMuted).frame(maxWidth: .infinity, alignment: .leading)
                if !ctx.locked { SymbolBtn(label: "Delete this \(label.lowercased())", action: onDelete) }
            }
            TieChoice(card: card, ctx: ctx)
            switch card.kind {
            case "sticky": StickyBody(card: card, ctx: ctx)
            case "todo": TodoBody(card: card, ctx: ctx)
            case "group": GroupBody(card: card, ctx: ctx)
            case "piece": PieceBody(card: card, ctx: ctx)
            case "overview": OverviewBody(card: card, ctx: ctx)
            default: Text("A newer version of Styli made this card. It is kept as it is.").font(StyType.small).foregroundStyle(Sty.inkMuted)
            }
        }
        .padding(StySize.space3)
        .frame(width: CARD_W, alignment: .leading)
        .background { ZStack { Sty.surface; if card.kind == "sticky" { Sty.honeyTint } } }
        .clipShape(StyShape.lg)
        .overlay { StyShape.lg.strokeBorder(Sty.border, lineWidth: 1) }
        .styDepth(.raised, in: StyShape.lg)
    }
}

private struct TieChoice: View {
    let card: BoardCard
    let ctx: BoardCtx

    var body: some View {
        let stops = ctx.stops
        let s = card.on.isEmpty ? -1 : (ctx.stopIds.firstIndex(of: card.on) ?? -1)
        Menu {
            Button("Not tied to a stop") { ctx.update(card.id) { ItinBoard.retie($0, "", ctx.stopIds) } }
            ForEach(Array(stops.enumerated()), id: \.offset) { i, e in
                Button("Tied to \(i + 1). \(e.title)") { ctx.update(card.id) { ItinBoard.retie($0, e.id, ctx.stopIds) } }
            }
        } label: {
            Text(s < 0 ? "Not tied to a stop" : "Tied to \(s + 1). \(stops[s].title)").font(StyType.ui).foregroundStyle(Sty.honeyText).lineLimit(1)
                .frame(minHeight: StySize.touch)
        }
        .disabled(ctx.locked)
    }
}

/// A text box saved when it loses focus; text that would read back as a link or a to-do is refused with `problem`.
private struct CardText: View {
    let value: String
    let placeholder: String
    let ctx: BoardCtx
    let problem: String
    var singleLine = true
    var minLines = 1
    let save: (String) -> Void
    @State private var text = ""
    @State private var wrong = false
    @FocusState private var focused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space1) {
            Group {
                if singleLine { TextField(placeholder, text: $text) } else { TextField(placeholder, text: $text, axis: .vertical).lineLimit(minLines...) }
            }
            .font(StyType.body).foregroundStyle(Sty.ink).disabled(ctx.locked).focused($focused)
            .padding(StySize.space2).overlay { StyShape.md.strokeBorder(wrong ? Sty.danger : Sty.border, lineWidth: 1) }
            if wrong { Text(problem).font(StyType.small).foregroundStyle(Sty.danger) }
        }
        .onAppear { text = value }
        .onChange(of: value) { _, v in text = v }
        .onChange(of: text) { wrong = false }
        .onChange(of: focused) { _, now in
            if now || text == value { return }
            if ItinBoard.readsAsMarkup(text) { wrong = true; return }
            save(singleLine ? text.trimmingCharacters(in: .whitespacesAndNewlines) : text)
        }
    }
}

private struct StickyBody: View {
    let card: BoardCard
    let ctx: BoardCtx
    var body: some View {
        CardText(value: card.text, placeholder: "Sticky note", ctx: ctx, problem: "A line here reads like a link or a to-do item. Reword it, or use a to-do list.", singleLine: false, minLines: 3) { t in
            ctx.update(card.id) { var c = $0; c.text = t; return c }
        }
    }
}

private struct TodoBody: View {
    let card: BoardCard
    let ctx: BoardCtx
    @State private var add = ""

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space1) {
            CardText(value: card.text, placeholder: "Title", ctx: ctx, problem: "This title reads like a link or a to-do item. Reword it.") { t in
                ctx.update(card.id) { var c = $0; c.text = t; return c }
            }
            ForEach(Array(card.items.enumerated()), id: \.offset) { n, item in
                HStack(spacing: StySize.space2) {
                    Button { ctx.update(card.id) { var c = $0; c.items[n].done.toggle(); return c } } label: {
                        Image(systemName: item.done ? "checkmark.square.fill" : "square").foregroundStyle(item.done ? Sty.honeyText : Sty.inkMuted)
                            .frame(width: 32, height: 32)
                    }
                    .buttonStyle(.plain).disabled(ctx.locked).accessibilityLabel(item.text).accessibilityAddTraits(item.done ? .isSelected : [])
                    Text(item.text).font(StyType.body).foregroundStyle(item.done ? Sty.inkMuted : Sty.ink).frame(maxWidth: .infinity, alignment: .leading)
                    if !ctx.locked { SymbolBtn(label: "Remove \(item.text)") { ctx.update(card.id) { var c = $0; c.items.remove(at: n); return c } } }
                }
            }
            if !ctx.locked {
                TextField("Add an item", text: $add).font(StyType.body).submitLabel(.done)
                    .padding(StySize.space2).overlay { StyShape.md.strokeBorder(Sty.border, lineWidth: 1) }
                    .onSubmit {
                        let t = add.trimmingCharacters(in: .whitespacesAndNewlines)
                        if !t.isEmpty && !ItinBoard.readsAsMarkup(t) { ctx.update(card.id) { var c = $0; c.items.append(BoardItem(done: false, text: t)); return c }; add = "" }
                    }
            }
        }
    }
}

/// A note's line on a card: its title, which opens the note when it is here, and a remove button.
private struct NoteLine: View {
    let note: BoardNote
    let ctx: BoardCtx
    let onRemove: (() -> Void)?

    var body: some View {
        let file = ctx.fileOf(note).flatMap { $0.canOpen ? $0 : nil }
        HStack(spacing: 0) {
            VStack(alignment: .leading, spacing: 0) {
                Group {
                    if let file { Button(note.title) { ctx.onOpen(file) }.buttonStyle(.plain).foregroundStyle(Sty.honeyText) } else { Text(note.title).foregroundStyle(Sty.ink) }
                }
                .font(StyType.body).lineLimit(1)
                if let s = stateText(note.state) { Text(s).font(StyType.small).foregroundStyle(Sty.inkMuted) }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            if let onRemove, !ctx.locked { SymbolBtn(label: "Take \(note.title) off this card", action: onRemove) }
        }
    }
}

/// "Add a note": search this device and the atrium, as the path's own Add does, and give back the note as a card's note.
private struct AddNote: View {
    let ctx: BoardCtx
    let label: String
    let taken: (String) -> Bool
    let onPick: (BoardNote) -> Void
    @EnvironmentObject private var core: CoreBridge
    @State private var picking = false
    @State private var problem: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Button(label) { picking = true }.buttonStyle(StyTextButtonStyle())
            if let problem { Text(problem).font(StyType.small).foregroundStyle(Sty.danger) }
        }
        .sheet(isPresented: $picking) {
            ItinAddDialog(local: ctx.local.mapValues(\.name), path: ctx.pathFile, onDismiss: { picking = false }) { e in
                picking = false
                pick(e)
            }
        }
    }

    private func pick(_ e: SyncCore.PathEntry) {
        let rel = itinTarget(ctx.pathFile, e.path)
        let here = rel.map { ctx.local[$0] != nil } ?? false
        let api = core.api
        Task { @MainActor in
            // A note found on this device carries no ID yet; the core has it from its records.
            var id = e.id
            if id.isEmpty, let rel { id = (try? await offMain { try api?.noteId(rel) }) ?? "" }
            if id.isEmpty { problem = "That note hasn't been seen by sync yet. Try again in a moment." }
            else if taken(id) { problem = "That note is already on this card." }
            else { problem = nil; onPick(BoardNote(title: e.title, path: e.path, id: id, state: here ? "here" : "not_here")) }
        }
    }
}

private struct GroupBody: View {
    let card: BoardCard
    let ctx: BoardCtx

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space1) {
            CardText(value: card.text, placeholder: "Name", ctx: ctx, problem: "This name reads like a link or a to-do item. Reword it.") { t in
                ctx.update(card.id) { var c = $0; c.text = t; return c }
            }
            ForEach(Array(card.notes.enumerated()), id: \.offset) { k, n in
                NoteLine(note: n, ctx: ctx) { ctx.update(card.id) { var c = $0; c.notes.remove(at: k); return c } }
            }
            if !ctx.locked {
                AddNote(ctx: ctx, label: "Add a note", taken: { id in card.notes.contains { $0.id == id } }) { n in
                    ctx.update(card.id) { var c = $0; c.notes.append(n); return c }
                }
            }
        }
    }
}

// ---- a piece: one part of one note, live ----

private struct PieceBody: View {
    let card: BoardCard
    let ctx: BoardCtx

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            if let note = card.notes.first {
                NoteLine(note: note, ctx: ctx) { ctx.update(card.id) { var c = $0; c.notes = []; return c } }
                if let file = ctx.fileOf(note) {
                    if file.canOpen {
                        HeadingPiece(note: note, file: file, ctx: ctx) { patch in ctx.update(card.id) { var c = $0; c.notes = [patch(c.notes[0])]; return c } }
                    }
                    // shortcut: a notebook's page (PagePiece) needs the notebook's pages drawn off screen, which iOS cannot do yet; the part chosen is kept.
                } else {
                    Text("This part shows once the note is on this device.").font(StyType.small).foregroundStyle(Sty.inkMuted)
                }
            } else {
                Text("Pick a note, then the part of it to show here.").font(StyType.small).foregroundStyle(Sty.inkMuted)
                if !ctx.locked { AddNote(ctx: ctx, label: "Pick a note", taken: { _ in false }) { n in ctx.update(card.id) { var c = $0; c.notes = [n]; return c } } }
            }
        }
    }
}

private struct HeadingPiece: View {
    let note: BoardNote
    let file: LocalNote
    let ctx: BoardCtx
    let set: ((BoardNote) -> BoardNote) -> Void
    @EnvironmentObject private var core: CoreBridge
    @State private var headings: [(Int, String)]?
    @State private var section: Result<String?, Error>?

    /// The headings, each text once (any case), as the Kotlin's distinctBy.
    private static func distinct(_ list: [(Int, String)]) -> [(Int, String)] {
        var seen = Set<String>()
        return list.filter { seen.insert($0.1.lowercased()).inserted }
    }

    private var heading: String {
        let (kind, chosen) = ItinBoard.piecePart(note.part)
        return kind == "heading" ? chosen : ""
    }

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            if let list = headings {
                if list.isEmpty {
                    Text("This note has no headings yet. Add one to show a part of it.").font(StyType.small).foregroundStyle(Sty.inkMuted)
                } else {
                    let gone = !heading.isEmpty && !list.contains { $0.1.lowercased() == heading.lowercased() }
                    let options = Self.distinct(list)
                    Menu {
                        ForEach(Array(options.enumerated()), id: \.offset) { _, h in
                            Button(String(repeating: " ", count: max(0, h.0 - 1)) + h.1) { set { var n = $0; n.part = "heading:\(h.1)"; n.area = ""; return n } }
                        }
                    } label: {
                        Text(heading.isEmpty ? "Pick a heading" : heading + (gone ? " (gone)" : "")).lineLimit(1)
                    }
                    .menuStyle(.button).buttonStyle(StyButtonStyle()).disabled(ctx.locked)
                    if !heading.isEmpty, let r = section {
                        switch r {
                        case .success(let text):
                            if let text {
                                if text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                                    Text("Nothing is written under this heading yet.").font(StyType.small).foregroundStyle(Sty.inkMuted)
                                } else {
                                    PieceText(md: text)
                                }
                            } else {
                                Text("The heading \"\(heading)\" isn't in this note anymore. Pick another.").font(StyType.small).foregroundStyle(Sty.inkMuted)
                            }
                        case .failure(let e):
                            Text(whyText(e, "This part could not be read.")).font(StyType.small).foregroundStyle(Sty.danger)
                        }
                    }
                }
            }
        }
        .task(id: "\(note.id)\u{0}\(file.modified.timeIntervalSince1970)") {
            let api = core.api, id = note.id
            headings = (try? await offMain { try api?.noteHeadings(id) }) ?? []
        }
        .task(id: "\(note.id)\u{0}\(heading)\u{0}\(file.modified.timeIntervalSince1970)") {
            guard !heading.isEmpty else { return }
            let api = core.api, id = note.id, h = heading
            do { section = .success(try await offMain { try api?.noteSection(id, h) }) } catch { section = .failure(error) }
        }
    }
}

/// The part of a typed note, as plain lines, scrolling inside the card so a long section never makes a tall card.
private struct PieceText: View {
    let md: String

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 2) {
                ForEach(Array(ItinBoard.pieceLines(md).enumerated()), id: \.offset) { _, l in
                    switch l.kind {
                    case "heading": Text(l.text).font(StyType.bodyStrong).foregroundStyle(Sty.ink)
                    case "bullet": Text("• " + l.text).font(StyType.body).foregroundStyle(Sty.ink)
                    case "code": Text(l.text).font(StyType.code).foregroundStyle(Sty.ink)
                    default: Text(l.text).font(StyType.body).foregroundStyle(Sty.ink)
                    }
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, StySize.space3).padding(.vertical, StySize.space2)
        }
        .frame(maxHeight: 280)
        .fixedSize(horizontal: false, vertical: true)
        .background(Sty.bg, in: StyShape.md)
        .overlay { StyShape.md.strokeBorder(Sty.border, lineWidth: 1) }
    }
}

// ---- an overview: a few lines the reader wrote from the notes it lists ----

private struct OverviewBody: View {
    let card: BoardCard
    let ctx: BoardCtx
    @EnvironmentObject private var core: CoreBridge
    @State private var busy = false
    @State private var problem: String?

    var body: some View {
        let state = ItinBoard.overviewState(card)
        VStack(alignment: .leading, spacing: StySize.space2) {
            if state != "empty" {
                VStack(alignment: .leading, spacing: StySize.space1) {
                    ForEach(Array(card.text.components(separatedBy: .newlines).filter { !$0.trimmingCharacters(in: .whitespaces).isEmpty }.enumerated()), id: \.offset) { _, l in
                        Text(l).font(StyType.body).foregroundStyle(Sty.ink)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.horizontal, StySize.space3).padding(.vertical, StySize.space2)
                .background(Sty.bg, in: StyShape.md)
            }
            if state == "stale" { Chip(text: "Notes changed since this was written") }
            Text(card.notes.isEmpty ? "Add the notes to sum up." : "Written from").font(StyType.caption).foregroundStyle(Sty.inkMuted)
            ForEach(Array(card.notes.enumerated()), id: \.offset) { k, n in
                // The text no longer fits a changed list of notes.
                NoteLine(note: n, ctx: ctx) { ctx.update(card.id) { var c = $0; c.notes.remove(at: k); c.stale = !c.made.isEmpty; return c } }
            }
            if !ctx.locked {
                if card.notes.count < ItinBoard.MAX_OVERVIEW_NOTES {
                    AddNote(ctx: ctx, label: "Add a note", taken: { id in card.notes.contains { $0.id == id } }) { n in
                        ctx.update(card.id) { var c = $0; c.notes.append(n); c.stale = !c.made.isEmpty; return c }
                    }
                } else {
                    Text("An overview takes up to \(ItinBoard.MAX_OVERVIEW_NOTES) notes.").font(StyType.small).foregroundStyle(Sty.inkMuted)
                }
                if !card.notes.isEmpty {
                    Button(busy ? "Writing…" : state == "empty" ? "Write an overview" : "Write it again") { write() }
                        .buttonStyle(StyButtonStyle()).disabled(busy)
                }
            }
            if let problem { Text(problem).font(StyType.small).foregroundStyle(Sty.danger) }
        }
    }

    private func write() {
        busy = true; problem = nil
        let ids = card.notes.map(\.id), id = card.id
        Task { @MainActor in
            defer { busy = false }
            do {
                guard let api = core.api else { throw IOException("Sync is still starting. Try again in a moment.") }
                let (text, made) = try await offMain { try api.overview(ids) }
                ctx.update(id) { var c = $0; c.text = text; c.made = made; c.stale = false; return c }
            } catch {
                let why = whyText(error, "The overview could not be written.")
                problem = why.prefix(1).uppercased() + why.dropFirst() + "."
            }
        }
    }
}
