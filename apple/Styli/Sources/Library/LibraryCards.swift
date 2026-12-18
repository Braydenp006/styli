// Untested: written on Linux from LibraryScreen.kt (CardFace, FolderFace, Cover, MarkdownCover, SelectHex, PinBadge); not
// compiled until it is built on a Mac.
import StyliKit
import SwiftUI

/// Small covers on a phone: four to a row, filling the width (the library's side margins and the small gap between them).
private var phoneSmall: CGFloat? {
    guard UIDevice.current.userInterfaceIdiom == .phone else { return nil }
    let w = min(UIScreen.main.bounds.width, UIScreen.main.bounds.height) // the narrow side: a phone's library is upright
    guard w < 500 else { return nil } // iPhone Duo unfolded (669pt+) uses regular tablet card sizing
    return ((w - 2 * StySize.space3 - 3 * gridGap(.small)) / 4).rounded(.down)
}

func noteWidth(_ s: Size3) -> CGFloat { switch s { case .small: return phoneSmall ?? 92; case .medium: return 124; case .large: return 172 } }
func folderWidth(_ s: Size3) -> CGFloat { switch s { case .small: return phoneSmall ?? 84; case .medium: return 112; case .large: return 160 } }

/// The gap between cards and tiles: tight at small, so more fit.
func gridGap(_ s: Size3) -> CGFloat { s == .small ? StySize.space2 : StySize.space3 }

/// A card's inner margin: less on a narrow card, so its cover keeps most of the width.
func cardInset(_ width: CGFloat) -> CGFloat { width < 100 ? StySize.space2 : StySize.space3 }

/// What a card says under its name: when it was opened, or its kind for a file with no pages.
func cardSub(_ file: NoteFile, _ now: Int) -> String { file.hasPages ? agoText(now, file.opened) : kindLabel(file.kind) }

/// The time now in Kotlin's milliseconds.
func nowMs() -> Int { Int(Date().timeIntervalSince1970 * 1000) }

/// A file as a card: cover, name, and a line under it. `picked` is nil outside select mode.
struct CardFace: View {
    let color: UInt32?
    let file: NoteFile
    let width: CGFloat
    let sub: String
    var picked: Bool? = nil
    var onConflict: (() -> Void)? = nil
    var refresh = 0

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if let c = color { Capsule().fill(Color(argb: c)).frame(height: 4) }
            ZStack {
                CoverView(file: file, width: width - cardInset(width) * 2, height: width * 1.1 - StySize.space2, refresh: refresh)
                    .padding(.top, StySize.space2)
                if file.pinned { PinBadge().frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottomLeading).padding(StySize.space1) } // clear of the selection mark, top right
                if let label = file.missing ? "Missing" : file.contested ? "Conflict" : nil {
                    let settle = onConflict != nil && file.contested && !file.missing
                    Text(label).font(StyType.caption).foregroundStyle(Sty.danger)
                        .padding(.horizontal, StySize.space3).padding(.vertical, StySize.space1)
                        .frame(minHeight: settle ? StySize.touch : nil)
                        .background(Sty.surface.opacity(0.9), in: StyShape.md)
                        .overlay { StyShape.md.strokeBorder(Sty.danger, lineWidth: 1) }
                        .onTapGesture { if settle { onConflict?() } }
                        .accessibilityAddTraits(settle ? .isButton : [])
                        .accessibilityHint(settle ? "Settle the conflict" : "")
                }
            }
            Text(file.name).font(StyType.body).foregroundStyle(Sty.ink).lineLimit(1).padding(.top, StySize.space2)
            Text(sub).font(StyType.small).foregroundStyle(Sty.inkMuted).lineLimit(3)
        }
        .padding(cardInset(width))
        .frame(width: width, alignment: .leading)
        .background(Sty.surface, in: StyShape.lg)
        .overlay { StyShape.lg.strokeBorder(picked == true ? Sty.honeyText : Sty.edge, lineWidth: picked == true ? 2 : 1) }
        .styDepth(.raised, in: StyShape.lg)
        .overlay(alignment: .topTrailing) { if let p = picked { SelectHex(picked: p).padding(StySize.space2) } }
        .contentShape(StyShape.lg)
    }
}

/// A folder tile: coloured icon, name, file count.
struct FolderFace: View {
    let width: CGFloat
    var picked: Bool? = nil
    // Copies, not the folder: it is changed in place, so SwiftUI would see the same folder and never redraw a new colour.
    private let color: UInt32?
    private let pinned: Bool
    private let name: String
    private let total: Int

    init(folder: Folder, width: CGFloat, picked: Bool? = nil) {
        self.width = width; self.picked = picked
        color = folder.color; pinned = folder.pinned; name = folder.name; total = folder.allFiles().count
    }

    var body: some View {
        VStack(spacing: 0) {
            ZStack(alignment: .bottomLeading) {
                FolderIcon(color: color.map { Color(argb: $0) } ?? Sty.borderStrong).frame(width: width * 0.73, height: width * 0.59)
                if pinned { PinBadge().offset(x: -4, y: 4) }
            }
            Text(name).font(StyType.body).foregroundStyle(Sty.ink).lineLimit(1).padding(.top, StySize.space2)
            Text(total == 1 ? "1 file" : "\(total) files").font(StyType.small).foregroundStyle(Sty.inkMuted)
        }
        .padding(.horizontal, cardInset(width)).padding(.bottom, cardInset(width)).padding(.top, cardInset(width))
        .frame(width: width)
        .background(picked == true ? Sty.honeyTint : picked == false ? Sty.surface : Color.clear, in: StyShape.lg)
        .overlay { if let p = picked { StyShape.lg.strokeBorder(p ? Sty.honeyText : Sty.edge, lineWidth: p ? 2 : 1) } }
        .overlay(alignment: .topTrailing) { if let p = picked { SelectHex(picked: p).padding(StySize.space2) } }
        .contentShape(StyShape.lg)
    }
}

/// The pin mark: a small wax seal, pressed on the lower-left corner of a card (the selection mark has the top right) and
/// after the name in a list. Honey-text wax, a honey ring, and a carved S when there is room for it (2026-12-15).
struct PinBadge: View {
    var size: CGFloat = 30

    var body: some View {
        ZStack {
            SealEdge().fill(Sty.honeyText)
            Circle().strokeBorder(Sty.honey, lineWidth: max(1, size / 26)).padding(size * 0.2)
            if size >= 22 { Text("S").font(.custom("Marcellus", size: size * 0.4)).foregroundStyle(Sty.bg).offset(y: size * 0.02) }
        }
        .frame(width: size, height: size)
        .accessibilityElement()
        .accessibilityLabel("Pinned")
    }
}

/// A wax seal's edge: a disc with a soft, wavy rim.
struct SealEdge: SwiftUI.Shape {
    func path(in rect: CGRect) -> Path {
        let c = CGPoint(x: rect.midX, y: rect.midY), r = min(rect.width, rect.height) / 2
        return Path { p in
            for k in 0...96 {
                let a = Double(k) / 96 * 2 * .pi
                let rr = r * (0.92 + 0.08 * cos(a * 13))
                let pt = CGPoint(x: c.x + rr * sin(a), y: c.y - rr * cos(a))
                if k == 0 { p.move(to: pt) } else { p.addLine(to: pt) }
            }
            p.closeSubpath()
        }
    }
}

/// A honeycomb hexagon, point up, filling `rect` (DESIGN-SYSTEM.md, selection): the selection mark's shape, also drawn on
/// the canvas for pages being chosen.
func hexagonPath(in rect: CGRect) -> Path {
    Path { p in
        let c = CGPoint(x: rect.midX, y: rect.midY), r = min(rect.width / 0.866, rect.height) / 2
        let v = (0..<6).map { i -> CGPoint in
            let a = (-90.0 + 60.0 * Double(i)) * .pi / 180
            return CGPoint(x: c.x + r * cos(a), y: c.y + r * sin(a))
        }
        // Slightly rounded corners (2026-12-15): each corner is cut a fifth of the way along both sides and bent round.
        func toward(_ a: CGPoint, _ b: CGPoint) -> CGPoint { CGPoint(x: a.x + (b.x - a.x) * 0.2, y: a.y + (b.y - a.y) * 0.2) }
        p.move(to: toward(v[0], v[5]))
        for i in 0..<6 {
            p.addQuadCurve(to: toward(v[i], v[(i + 1) % 6]), control: v[i])
            p.addLine(to: toward(v[(i + 1) % 6], v[i]))
        }
        p.closeSubpath()
    }
}

/// The tick inside a picked hexagon, centred on `c` and sized by its radius `r`.
func hexTickPath(_ c: CGPoint, _ r: CGFloat) -> Path {
    Path { p in
        p.move(to: CGPoint(x: c.x - r * 0.42, y: c.y + r * 0.02))
        p.addLine(to: CGPoint(x: c.x - r * 0.1, y: c.y + r * 0.34))
        p.addLine(to: CGPoint(x: c.x + r * 0.45, y: c.y - r * 0.3))
    }
}

/// The selection mark in the top-right corner of a card in select mode: an empty hexagon, or a honey one with a tick once
/// picked (honeycomb, in place of a round checkbox).
struct SelectHex: View {
    let picked: Bool

    var body: some View {
        Canvas { ctx, size in
            let rect = CGRect(origin: .zero, size: size).insetBy(dx: 1, dy: 1)
            let hex = hexagonPath(in: rect)
            ctx.fill(hex, with: .color(picked ? Sty.honey : Sty.surface))
            ctx.stroke(hex, with: .color(picked ? Sty.honeyText : Sty.borderStrong), style: StrokeStyle(lineWidth: 1.5, lineJoin: .round))
            if picked {
                ctx.stroke(hexTickPath(CGPoint(x: rect.midX, y: rect.midY), rect.height / 2), with: .color(Sty.onHoney),
                           style: StrokeStyle(lineWidth: 2.5, lineCap: .round, lineJoin: .round))
            }
        }
        .frame(width: 26, height: 28)
        .accessibilityLabel(picked ? "Selected" : "Not selected")
    }
}

/// A tiny picture of the file: its cover or first page for ink, text lines for Markdown, a page with bars for a PDF placeholder.
struct CoverView: View {
    let file: NoteFile
    let width: CGFloat
    let height: CGFloat
    var refresh = 0
    @State private var picture: UIImage?

    var body: some View {
        if file.kind == .markdown { MarkdownCover(file: file, width: width, height: height, refresh: refresh) } else { ink }
    }

    private var ink: some View {
        let p = Covers.shown(file)?.page
        let aspect: CGFloat = p == nil ? 0.75 : p!.infinite ? 1 : CGFloat(p!.width) / CGFloat(max(1, p!.height))
        let h = min(height, width / aspect), w = h * aspect
        let paper: Color = p.map { $0.color != 0 ? Color(argb: $0.color) : .white } ?? .white
        return ZStack {
            Rectangle().fill(paper)
            if let pic = picture {
                Image(uiImage: pic).resizable().interpolation(.medium)
            } else {
                PaperLines(template: p?.template, placeholder: p == nil)
            }
        }
        .frame(width: w, height: h)
        .overlay { Rectangle().strokeBorder(Sty.border, lineWidth: 1) }
        .frame(width: width, height: height)
        .task(id: "\(Covers.version(file))-\(Covers.bucket(Int(w)))-\(refresh)") { picture = PagePicture.cover(file, px: w) }
    }
}

/// What a cover shows while it has no picture: the paper's ruling (the paper is white in both themes, so its lines are too).
private struct PaperLines: View {
    let template: Template?
    let placeholder: Bool

    var body: some View {
        Canvas { ctx, size in
            let w = size.width, h = size.height, step = h / 14
            let ruling = Color(argb: 0xFFC9_D3E6)
            var path = Path()
            if placeholder { // a PDF with no pages yet: grey bars like a page of text
                var y = step * 2, i = 0
                while y < h - step { path.move(to: CGPoint(x: step, y: y)); path.addLine(to: CGPoint(x: w - step * (i % 3 == 2 ? 4 : 1), y: y)); y += step; i += 1 }
                ctx.stroke(path, with: .color(Color(argb: 0xFFB8_B8B8)), lineWidth: 1.5)
                return
            }
            guard let t = template, t != .blank else { return }
            if [.lined, .linedNarrow, .linedWide].contains(t) {
                var y = step * 2
                while y < h { path.move(to: CGPoint(x: 0, y: y)); path.addLine(to: CGPoint(x: w, y: y)); y += step }
            } else { // every other style looks like a grid at this size
                var y = step; while y < h { path.move(to: CGPoint(x: 0, y: y)); path.addLine(to: CGPoint(x: w, y: y)); y += step }
                var x = step; while x < w { path.move(to: CGPoint(x: x, y: 0)); path.addLine(to: CGPoint(x: x, y: h)); x += step }
            }
            ctx.stroke(path, with: .color(ruling), lineWidth: 0.5)
        }
    }
}

/// A Markdown file's cover: a white page with the first lines of its text, read again whenever the file changes.
private struct MarkdownCover: View {
    let file: NoteFile
    let width: CGFloat
    let height: CGFloat
    let refresh: Int
    @State private var text = ""

    var body: some View {
        let h = min(height, width / 0.75)
        Text(text)
            .font(.system(size: h * 0.065))
            .lineSpacing(h * 0.02)
            .foregroundStyle(Color(argb: 0xFF3A_3630))
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            .padding(h * 0.07)
            .frame(width: h * 0.75, height: h)
            .clipped()
            .background(Color.white)
            .overlay { Rectangle().strokeBorder(Sty.border, lineWidth: 1) }
            .frame(width: width, height: height)
            .task(id: "\(file.modified)-\(refresh)") {
                let f = file
                text = await Task.detached { markdownCoverText(f) }.value
            }
    }
}

/// Compose's FlowRow: children left to right, wrapping onto new rows, so every one is in view.
struct FlowLayout: Layout {
    var spacing: CGFloat = StySize.space2
    var lineSpacing: CGFloat = StySize.space2

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let rows = arrange(proposal.width ?? .infinity, subviews)
        let w = rows.map { $0.width }.max() ?? 0
        let h = rows.map { $0.height }.reduce(0, +) + lineSpacing * CGFloat(max(0, rows.count - 1))
        return CGSize(width: proposal.width.map { min($0, w) } ?? w, height: h)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        var y = bounds.minY
        for row in arrange(bounds.width, subviews) {
            var x = bounds.minX
            for i in row.items {
                let s = subviews[i].sizeThatFits(.unspecified)
                subviews[i].place(at: CGPoint(x: x, y: y), proposal: ProposedViewSize(s))
                x += s.width + spacing
            }
            y += row.height + lineSpacing
        }
    }

    private struct Row { var items: [Int] = []; var width: CGFloat = 0; var height: CGFloat = 0 }

    private func arrange(_ maxWidth: CGFloat, _ subviews: Subviews) -> [Row] {
        var rows: [Row] = [], row = Row()
        for i in subviews.indices {
            let s = subviews[i].sizeThatFits(.unspecified)
            if !row.items.isEmpty && row.width + spacing + s.width > maxWidth { rows.append(row); row = Row() }
            row.width += (row.items.isEmpty ? 0 : spacing) + s.width
            row.height = max(row.height, s.height)
            row.items.append(i)
        }
        if !row.items.isEmpty { rows.append(row) }
        return rows
    }
}

/// Chips: a label and a row of choices that wraps (LibraryScreen.kt's Chips). `special` picks in solid honey.
struct Chips: View {
    let label: String
    let options: [String]
    let chosen: Int
    var special = false
    let onPick: (Int) -> Void
    @Environment(\.horizontalSizeClass) private var width

    var body: some View {
        if width == .compact { dropdown } else { chips }
    }

    /// A phone (DESIGN.md, iPhone layout): one row, the label and the choice, which opens a dropdown of the others.
    private var dropdown: some View {
        HStack(spacing: StySize.space3) {
            Text(label).font(StyType.body).foregroundStyle(Sty.ink).frame(maxWidth: .infinity, alignment: .leading)
            Menu {
                ForEach(options.indices, id: \.self) { i in
                    Button { onPick(i) } label: {
                        if i == chosen { Label(options[i], systemImage: "checkmark") } else { Text(options[i]) }
                    }
                }
            } label: {
                HStack(spacing: StySize.space1) {
                    Text(options.indices.contains(chosen) ? options[chosen] : "Choose").font(StyType.ui)
                        .foregroundStyle(special ? Sty.honeyText : Sty.inkMuted).multilineTextAlignment(.trailing)
                    Image(systemName: "chevron.up.chevron.down").font(.caption).foregroundStyle(Sty.inkMuted)
                }
                .padding(.horizontal, StySize.space3)
                .frame(minHeight: StySize.touch - 8)
                .stySoft(in: StyShape.md)
                .frame(minHeight: StySize.touch)
            }
            .accessibilityLabel(label)
        }
    }

    private var chips: some View {
        VStack(alignment: .leading, spacing: StySize.space1) {
            Text(label).font(StyType.caption).foregroundStyle(Sty.inkMuted)
            FlowLayout(spacing: StySize.space2, lineSpacing: StySize.space1) {
                ForEach(options.indices, id: \.self) { i in
                    FilterChip(text: options[i], on: i == chosen, special: special) { onPick(i) }
                }
            }
        }
    }
}

/// One choice chip: tinted when chosen (solid honey when `special`).
struct FilterChip: View {
    let text: String
    let on: Bool
    var special = false
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(text).font(StyType.ui)
                .foregroundStyle(on && special ? Sty.onHoney : Sty.ink)
                .padding(.horizontal, StySize.space3)
                .frame(minHeight: StySize.touch)
                // An option stands up softly off the page; the chosen one is sunk in, with a honey edge.
                .stySoft(in: StyShape.md, fill: on && special ? Sty.honey : Sty.raise, edge: on && special ? Sty.honeyText : Sty.borderStrong, sunk: on)
                .overlay { if on && !special { StyShape.md.strokeBorder(Sty.honey.opacity(0.6), lineWidth: 1) } }
                .contentShape(StyShape.md)
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(on ? .isSelected : [])
    }
}
