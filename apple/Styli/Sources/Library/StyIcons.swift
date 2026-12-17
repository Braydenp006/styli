// Untested: written on Linux from StyIcons.kt and ToolRail.kt (SvgIcon, IconBtn); not compiled until it is built on a Mac.
import StyliKit
import SwiftUI

/// One of the Icons24 path strings (StyliKit's, or the few the app adds below) as a SwiftUI shape on the 24 grid.
struct SvgShape: SwiftUI.Shape {
    let d: String

    private static var cache: [String: [SvgPath.Op]] = [:] // the paths are read once each; the rail draws the same few many times

    func path(in rect: CGRect) -> Path {
        let ops: [SvgPath.Op]
        if let c = Self.cache[d] { ops = c } else { ops = SvgPath.parse(d); Self.cache[d] = ops }
        let k = min(rect.width, rect.height) / 24
        func p(_ x: Double, _ y: Double) -> CGPoint { CGPoint(x: rect.minX + CGFloat(x) * k, y: rect.minY + CGFloat(y) * k) }
        var path = Path()
        for op in ops {
            switch op {
            case let .move(x, y): path.move(to: p(x, y))
            case let .line(x, y): path.addLine(to: p(x, y))
            case let .cubic(a, b, c, e, x, y): path.addCurve(to: p(x, y), control1: p(a, b), control2: p(c, e))
            case let .quad(a, b, x, y): path.addQuadCurve(to: p(x, y), control: p(a, b))
            case .close: path.closeSubpath()
            }
        }
        return path
    }
}

/// SvgIcon: a line icon, 1.5 stroke on the 24 grid with round caps and joins.
struct SvgIcon: View {
    let d: String
    var color: Color = Sty.ink
    var size: CGFloat = 20

    var body: some View {
        SvgShape(d: d)
            .stroke(color, style: StrokeStyle(lineWidth: 1.5 * size / 24, lineCap: .round, lineJoin: .round))
            .frame(width: size, height: size)
    }
}

/// The paths ToolRail.kt's Icons24 has that StyliKit's copy leaves out (only the ones the rail and popouts use).
enum MoreIcons {
    static let back = "M15 18l-6-6 6-6"
    static let next = "M9 18l6-6-6-6"
    static let down = "M6 9l6 6 6-6"
    static let plus = "M12 5v14M5 12h14"
    static let dottedPen = "M12 20h.01M15 20h.01M18 20h.01M21 20h.01M16.5 3.5a2.1 2.1 0 013 3L7 19l-4 1 1-4z"
    static let dottedLine = "M4 20h.01M8 16h.01M12 12h.01M16 8h.01M20 4h.01"
    static let lineHighlighter = "M5 19L19 5M3 15L15 3M9 21L21 9"
    static let eraserWhole = "M7 21l-4.3-4.3a1 1 0 010-1.4l10-10a1 1 0 011.4 0l5.6 5.6a1 1 0 010 1.4L11 21M22 21H7"
    static let check = "M20 6L9 17l-5-5"
    static let more = "M12 5h.01M12 12h.01M12 19h.01"
    // The selection bar's icons (ToolRail.kt's Icons24, values copied exactly).
    static let up = "M6 15l6-6 6 6"
    static let delete = "M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6"
    static let layers = "M12 3l9 5-9 5-9-5zM3 13l9 5 9-5M3 17.5l9 5 9-5"
    static let toFront = "M12 17V5M6 11l6-6 6 6M5 21h14"
    static let toBack = "M12 7v12M6 13l6 6 6-6M5 3h14"
    static let forward = "M12 19V5M5 12l7-7 7 7"
    static let backward = "M12 5v14M19 12l-7 7-7-7"
    static let routeStraight = "M4 20L20 4"
    static let routeElbow = "M4 20h8V4h8"
    static let routeCurve = "M4 20C4 6 20 18 20 4"
    static let headNone = "M4 12h16"
    static let headOpen = "M4 12h16M14 6l6 6-6 6"
    static let headFilled = "M4 12h9M12 6l8 6-8 6z"
    static let headDot = "M4 12h10M14 12a3 3 0 106 0 3 3 0 10-6 0"
}

/// IconBtn: a 44 pt button; the chosen one has the honey tint behind it (the icon stays ink).
struct IconBtn<Content: View>: View {
    let label: String
    var chosen = false
    var enabled = true
    let action: () -> Void
    @ViewBuilder let content: () -> Content

    var body: some View {
        Button(action: action) {
            content()
                .frame(width: StySize.touch, height: StySize.touch)
                .background(chosen ? Sty.honeyTint : Color.clear, in: StyShape.md)
                .contentShape(StyShape.md)
        }
        .buttonStyle(.plain)
        .disabled(!enabled)
        .opacity(enabled ? 1 : 0.4)
        .accessibilityLabel(label)
        .accessibilityAddTraits(chosen ? .isSelected : [])
    }
}

extension IconBtn where Content == SvgIcon {
    init(_ label: String, _ d: String, chosen: Bool = false, enabled: Bool = true, action: @escaping () -> Void) {
        self.init(label: label, chosen: chosen, enabled: enabled, action: action) { SvgIcon(d: d) }
    }
}

/// Line icons on a 24 grid, 1.5 stroke, rounded caps and joins (StyIcons.kt's Ic).
enum Ic {
    case library, nexus, route, stylus, trash, settings, plus, pin, chevron, grip, lines, audire

    /// The logo's bone stylus as a 24-grid outline (StyIcons.kt's STYLUS): a new notebook.
    static let stylusPath = "M3.00 21.00L4.31 17.50L11.94 9.86C12.65 9.16 12.58 8.23 12.71 7.68C12.38 6.79 12.77 5.79 13.61 5.35C14.46 4.91 15.50 5.16 16.05 5.94C16.19 6.65 18.06 7.10 18.76 7.25C19.54 7.79 19.80 8.83 19.36 9.68C18.92 10.53 17.92 10.91 17.02 10.59C15.77 11.42 14.84 11.35 14.14 12.06L6.50 19.69Z"
}

struct StyIcon: View {
    let ic: Ic
    var color: Color = Sty.ink
    var size: CGFloat = 24

    var body: some View {
        Canvas { ctx, sz in
            let k = sz.width / 24
            func p(_ x: CGFloat, _ y: CGFloat) -> CGPoint { CGPoint(x: x * k, y: y * k) }
            var path = Path()
            func line(_ a: CGPoint, _ b: CGPoint) { path.move(to: a); path.addLine(to: b) }
            func circle(_ c: CGPoint, _ r: CGFloat) { path.addEllipse(in: CGRect(x: c.x - r * k, y: c.y - r * k, width: 2 * r * k, height: 2 * r * k)) }
            func round(_ x: CGFloat, _ y: CGFloat, _ w: CGFloat, _ h: CGFloat, _ r: CGFloat) {
                path.addRoundedRect(in: CGRect(x: x * k, y: y * k, width: w * k, height: h * k), cornerSize: CGSize(width: r * k, height: r * k))
            }
            switch ic {
            case .pin: round(8, 3, 8, 8, 2); line(p(6, 11), p(18, 11)); line(p(12, 11), p(12, 21))
            case .chevron: line(p(9, 6), p(15, 12)); line(p(15, 12), p(9, 18)) // points right
            case .plus: line(p(12, 5), p(12, 19)); line(p(5, 12), p(19, 12))
            case .library: round(5, 4, 14, 16, 2); line(p(9, 4), p(9, 20)); line(p(12, 8), p(16, 8))
            case .nexus:
                line(p(7, 16), p(12, 7)); line(p(12, 7), p(17, 16)); line(p(7, 16), p(17, 16))
                for c in [p(12, 6), p(6, 17), p(18, 17)] { circle(c, 2.5) }
            case .route: // a path through notes
                path.move(to: p(7, 18)); path.addCurve(to: p(17, 6), control1: p(18, 18), control2: p(6, 11))
                circle(p(6, 18), 2); circle(p(18, 6), 2)
            case .stylus: path.addPath(SvgShape(d: Ic.stylusPath).path(in: CGRect(origin: .zero, size: sz)))
            case .trash:
                line(p(4, 7), p(20, 7)); path.move(to: p(9, 7)); path.addLine(to: p(9, 4)); path.addLine(to: p(15, 4)); path.addLine(to: p(15, 7))
                path.move(to: p(6, 7)); path.addLine(to: p(7, 20)); path.addLine(to: p(17, 20)); path.addLine(to: p(18, 7))
            case .lines: line(p(4, 7), p(20, 7)); line(p(4, 12), p(16.5, 12)); line(p(4, 17), p(12, 17)) // the logo's written lines: a Markdown note
            case .grip: line(p(5, 8), p(19, 8)); line(p(5, 12), p(19, 12)); line(p(5, 16), p(19, 16))
            case .audire: // the Audire preview's hand-drawn sound waves (draw_waveform_bridge)
                func bar(_ x0: CGFloat, _ y0: CGFloat, _ cx: CGFloat, _ x1: CGFloat, _ y1: CGFloat) {
                    path.move(to: p(x0, y0)); path.addQuadCurve(to: p(x1, y1), control: p(cx, 12))
                }
                bar(3.9, 9.5, 3.6, 4, 14.5); bar(6.5, 6.5, 6.9, 6.4, 17.5); bar(9.5, 8.2, 9.2, 9.6, 15.8)
                bar(12, 4, 12.4, 11.9, 20); bar(14.9, 6.8, 14.5, 15, 17.2)
                bar(17.5, 8.5, 17.9, 17.4, 15.5); bar(20.3, 9.8, 20, 20.4, 14.2)
                path.move(to: p(2, 12.2))
                path.addCurve(to: p(12, 12), control1: p(5.5, 10.6), control2: p(8.5, 13.6))
                path.addCurve(to: p(22, 11.8), control1: p(15.5, 10.4), control2: p(18.5, 13.4))
            case .settings:
                for (y, x) in [(CGFloat(6), CGFloat(9)), (12, 15), (18, 8)] { line(p(4, y), p(20, y)); circle(p(x, y), 2.5) }
            }
            ctx.stroke(path, with: .color(color), style: StrokeStyle(lineWidth: 1.5 * k, lineCap: .round, lineJoin: .round))
        }
        .frame(width: size, height: size)
        .accessibilityHidden(true)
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

/// The two-line menu icon; when `open` the lines swing across each other into an X.
struct MenuIcon: View {
    let open: Bool
    var color: Color = Sty.ink
    var size: CGFloat = 24

    var body: some View {
        let t: CGFloat = open ? 1 : 0
        ZStack {
            ForEach([-1.0, 1.0], id: \.self) { sign in
                Capsule().fill(color)
                    .frame(width: 16 * size / 24, height: 1.5 * size / 24)
                    .rotationEffect(.degrees(sign * -45 * t))
                    .offset(y: sign * 3 * (1 - t) * size / 24)
            }
        }
        .frame(width: size, height: size)
        .animation(styMotion(.spring(duration: 0.3)), value: open)
        .accessibilityHidden(true)
    }
}

extension Color {
    /// A colour from StyliKit's ARGB (Kotlin's Int colours), alpha included.
    init(argb c: UInt32) {
        self.init(.sRGB, red: Double((c >> 16) & 0xFF) / 255, green: Double((c >> 8) & 0xFF) / 255, blue: Double(c & 0xFF) / 255, opacity: Double((c >> 24) & 0xFF) / 255)
    }
}
