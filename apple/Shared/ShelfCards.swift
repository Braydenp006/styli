// The Tabularium's shelf, drawn once: a folder's bound portfolio, a note's card, and the page a card shows. Both the app
// and the Messages extension compile this (apple/Styli/project.yml), so the two can never drift apart.
import StyliKit
import SwiftUI
import UIKit

/// A card's inner margin: less on a narrow card, so its cover keeps most of the width.
func cardInset(_ width: CGFloat) -> CGFloat { width < 100 ? StySize.space2 : StySize.space3 }

/// The time now in Kotlin's milliseconds.
func nowMs() -> Int { Int(Date().timeIntervalSince1970 * 1000) }

extension Color {
    /// A colour from StyliKit's ARGB (Kotlin's Int colours), alpha included.
    init(argb c: UInt32) {
        self.init(.sRGB, red: Double((c >> 16) & 0xFF) / 255, green: Double((c >> 8) & 0xFF) / 255, blue: Double(c & 0xFF) / 255, opacity: Double((c >> 24) & 0xFF) / 255)
    }
}

/// A filled folder in `color`: a back with a tab, and a lighter front.
struct FolderIcon: View {
    let color: Color

    var body: some View {
        // A bound portfolio (2026-12-15, option F): the cover in the folder's colour, a darker spine, and at tile size the
        // pages showing at the top and a tie. Drawn on a 100 by 76 grid.
        Canvas { ctx, sz in
            let sx = sz.width / 100, sy = sz.height / 76
            func box(_ x: CGFloat, _ y: CGFloat, _ w: CGFloat, _ h: CGFloat, _ r: CGFloat) -> Path {
                Path(roundedRect: CGRect(x: x * sx, y: y * sy, width: w * sx, height: h * sy), cornerSize: CGSize(width: r * sx, height: r * sx))
            }
            // The spine is the colour a little over a quarter of the way to black: the colour, then black over it.
            func dark(_ p: Path) { ctx.fill(p, with: .color(color)); ctx.fill(p, with: .color(.black.opacity(0.28))) }
            if sz.width < 40 { // row size: the cover and its spine
                ctx.fill(box(4, 6, 92, 68, 8), with: .color(color))
                dark(box(4, 6, 20, 68, 8))
                return
            }
            let pages = box(10, 2, 84, 66, 5)
            ctx.fill(pages, with: .color(Sty.raise)); ctx.stroke(pages, with: .color(Sty.borderStrong), lineWidth: 1.5 * sx)
            ctx.fill(box(4, 8, 88, 66, 6), with: .color(color))
            dark(box(4, 8, 14, 66, 6))
            dark(Path(roundedRect: CGRect(x: 80 * sx, y: 38.5 * sy, width: 12 * sx, height: 5 * sy), cornerSize: CGSize(width: 2.5 * sx, height: 2.5 * sy))) // the tie
            ctx.fill(Path(ellipseIn: CGRect(x: 76 * sx, y: 41 * sy - 4 * sx, width: 8 * sx, height: 8 * sx)), with: .color(Sty.surface))
        }
        .accessibilityHidden(true)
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

/// A folder as the shelf shows it: its portfolio, its name, and how many files are inside. `picked` is nil outside select
/// mode.
struct ShelfFolderTile: View {
    let name: String
    /// The folder's own colour (ARGB), or nil for the theme's neutral ink.
    let color: UInt32?
    let total: Int
    var pinned = false
    let width: CGFloat
    var picked: Bool? = nil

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
        .contentShape(StyShape.lg)
    }
}

/// A note's card: the folder's colour across the top, the note's page, its name, and a line under it. `page` is that page
/// (a `ShelfPage`) with whatever marks the note needs over it. `picked` is nil outside select mode.
struct ShelfCard<Page: View>: View {
    let title: String
    let sub: String
    let width: CGFloat
    /// The folder's colour (ARGB) as a bar across the card's top, or nil for a note at the library's root.
    var color: UInt32? = nil
    var picked: Bool? = nil
    @ViewBuilder var page: () -> Page

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if let c = color { Capsule().fill(Color(argb: c)).frame(height: 4) }
            page().padding(.top, StySize.space2)
            Text(title).font(StyType.body).foregroundStyle(Sty.ink).lineLimit(1).padding(.top, StySize.space2)
            Text(sub).font(StyType.small).foregroundStyle(Sty.inkMuted).lineLimit(3)
        }
        .padding(cardInset(width))
        .frame(width: width, alignment: .leading)
        .background(Sty.surface, in: StyShape.lg)
        .overlay { StyShape.lg.strokeBorder(picked == true ? Sty.honeyText : Sty.edge, lineWidth: picked == true ? 2 : 1) }
        .styDepth(.raised, in: StyShape.lg)
        .contentShape(StyShape.lg)
    }
}

/// The page a card shows on the shelf: the note's own picture (an ink page or a PDF page), its first words of prose for
/// Markdown, or the paper's ruling while there is nothing to show yet.
struct ShelfPage: View {
    /// What the page shows.
    enum Content {
        /// A page already drawn into a picture, at the picture's own shape.
        case picture(UIImage)
        /// The note's first words of prose, on a page of white.
        case text(String)
        /// The paper's ruling, `template` nil for grey bars (a PDF with no pages yet), `aspect` wide to tall.
        case ruling(Template?, aspect: CGFloat)
    }

    let content: Content
    let width: CGFloat
    let height: CGFloat
    /// The paper's colour: white, or the page's own tint.
    var paper: Color = .white

    var body: some View {
        switch content {
        case .text(let text): prose(text)
        case .picture(let image): sheet(image.size.width / max(1, image.size.height)) {
            Image(uiImage: image).resizable().interpolation(.medium)
        }
        case .ruling(let template, let aspect): sheet(aspect) {
            PaperLines(template: template, placeholder: template == nil)
        }
        }
    }

    /// A page's picture on the paper, fitted to the card and centred in it.
    private func sheet<Drawn: View>(_ aspect: CGFloat, @ViewBuilder _ drawn: () -> Drawn) -> some View {
        let h = min(height, width / max(0.01, aspect)), w = h * aspect
        return ZStack {
            Rectangle().fill(paper)
            drawn()
        }
        .frame(width: w, height: h)
        .overlay { Rectangle().strokeBorder(Sty.border, lineWidth: 1) }
        .frame(width: width, height: height)
    }

    /// A Markdown file's page: a white sheet with the first lines of its text.
    private func prose(_ text: String) -> some View {
        let h = min(height, width / 0.75)
        return Text(text)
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
    }
}

/// What a page shows while it has no picture: the paper's ruling (the paper is white in both themes, so its lines are too).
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
