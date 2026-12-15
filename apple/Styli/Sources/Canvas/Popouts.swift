// Untested: written on Linux from Popouts.kt; not compiled until it is built on a Mac.
import StyliKit
import SwiftUI
import UIKit

// The pieces the tool rail's popouts are made of. Colours are ARGB UInt32, as everywhere in StyliKit.

/// A small labelled choice with an icon (a pen type, an eraser kind).
struct OptionChip: View {
    let label: String
    let icon: String?
    let chosen: Bool
    var enabled = true
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            VStack(spacing: 2) {
                if let icon { SvgIcon(d: icon, size: 24) }
                Text(label).font(.system(size: 11)).foregroundStyle(chosen ? Sty.ink : Sty.inkMuted).lineLimit(1)
            }
            .frame(width: 64).padding(.vertical, 6).padding(.horizontal, 4)
            .background(chosen ? Sty.honeyTint : .clear, in: StyShape.md).contentShape(StyShape.md)
        }
        .buttonStyle(.plain).disabled(!enabled).opacity(enabled ? 1 : 0.4)
        .accessibilityLabel(label).accessibilityAddTraits(chosen ? .isSelected : [])
    }
}

/// A row with a tick box, for filters where several can be on at once.
struct CheckRow: View {
    let label: String
    let checked: Bool
    let toggle: () -> Void

    var body: some View {
        Button(action: toggle) {
            HStack(spacing: 12) {
                RoundedRectangle(cornerRadius: StySize.radiusSm).fill(checked ? Sty.honey : .clear).frame(width: 22, height: 22)
                    .overlay { RoundedRectangle(cornerRadius: StySize.radiusSm).strokeBorder(checked ? Sty.honeyText : Sty.borderStrong, lineWidth: 1.5) }
                    .overlay { if checked { SvgIcon(d: "M20 6L9 17l-5-5", color: Sty.onHoney, size: 16) } }
                Text(label).font(.system(size: 14)).foregroundStyle(Sty.ink)
                Spacer(minLength: 0)
            }
            .padding(.horizontal, 12).frame(minHeight: 44).contentShape(StyShape.md)
        }
        .buttonStyle(.plain).padding(.horizontal, 8)
        .accessibilityAddTraits(checked ? .isSelected : [])
    }
}

/// The title of a block inside a popout.
struct PopHeading: View {
    let text: String
    init(_ text: String) { self.text = text }
    var body: some View {
        Text(text).font(.system(size: 12, weight: .medium)).foregroundStyle(Sty.inkMuted)
            .padding(.horizontal, 16).padding(.top, 12).padding(.bottom, 4).accessibilityAddTraits(.isHeader)
    }
}

/// A menu row (Kotlin's Item and Choice): a line of text, tinted when it is the one in use.
struct PopRow: View {
    let text: String
    var chosen = false
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(text).font(.system(size: 14)).foregroundStyle(Sty.ink).frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                .padding(.horizontal, 12).background(chosen ? Sty.honeyTint : .clear, in: StyShape.md).contentShape(StyShape.md)
        }
        .buttonStyle(.plain).padding(.horizontal, 8)
        .accessibilityAddTraits(chosen ? .isSelected : [])
    }
}

/// A colour dot.
struct Dot: View {
    let color: UInt32
    let chosen: Bool
    var size: CGFloat = 32

    var body: some View {
        Circle().fill(Color(argb: color | 0xFF00_0000)).frame(width: size, height: size)
            .overlay { Circle().strokeBorder(chosen ? Sty.honeyText : Sty.borderStrong, lineWidth: chosen ? 3 : 1) }
    }
}

// MARK: Colours as hue, saturation and value

func hsvColour(_ h: Double, _ s: Double, _ v: Double) -> UInt32 {
    var r: CGFloat = 0, g: CGFloat = 0, b: CGFloat = 0, a: CGFloat = 0
    UIColor(hue: h / 360, saturation: s, brightness: v, alpha: 1).getRed(&r, green: &g, blue: &b, alpha: &a)
    func byte(_ x: CGFloat) -> UInt32 { UInt32((min(max(x, 0), 1) * 255).rounded()) }
    return 0xFF00_0000 | byte(r) << 16 | byte(g) << 8 | byte(b)
}

func hsvOf(_ c: UInt32) -> (Double, Double, Double) {
    let ui = UIColor(red: CGFloat((c >> 16) & 0xFF) / 255, green: CGFloat((c >> 8) & 0xFF) / 255, blue: CGFloat(c & 0xFF) / 255, alpha: 1)
    var h: CGFloat = 0, s: CGFloat = 0, v: CGFloat = 0, a: CGFloat = 0
    ui.getHue(&h, saturation: &s, brightness: &v, alpha: &a)
    return (Double(h) * 360, Double(s), Double(v))
}

/// A colour picker: a square for how strong and how light, a bar for the hue, the colour so far, and an eyedropper
/// (when `onEyedropper` is set). `onChange` gets an opaque colour.
struct InkColorPicker: View {
    let color: UInt32
    let onChange: (UInt32) -> Void
    @State private var h = 0.0
    @State private var s = 0.0
    @State private var v = 0.0
    var onEyedropper: (() -> Void)? = nil

    var body: some View {
        let hue = Color(hue: h / 360, saturation: 1, brightness: 1)
        VStack(spacing: 10) {
            GeometryReader { g in
                ZStack {
                    LinearGradient(colors: [.white, hue], startPoint: .leading, endPoint: .trailing)
                    LinearGradient(colors: [.clear, .black], startPoint: .top, endPoint: .bottom)
                    let c = CGPoint(x: s * g.size.width, y: (1 - v) * g.size.height)
                    Circle().stroke(Color.white, lineWidth: 3).frame(width: 18, height: 18).position(c)
                    Circle().stroke(Color.black, lineWidth: 1).frame(width: 21, height: 21).position(c)
                }
                .contentShape(Rectangle())
                .gesture(DragGesture(minimumDistance: 0).onChanged { d in
                    s = min(max(d.location.x / g.size.width, 0), 1); v = 1 - min(max(d.location.y / g.size.height, 0), 1); onChange(hsvColour(h, s, v))
                })
            }
            .frame(height: 110).clipShape(StyShape.md)
            .accessibilityLabel("Colour strength and lightness")
            GeometryReader { g in
                ZStack(alignment: .leading) {
                    LinearGradient(colors: (0...6).map { Color(hue: Double($0) / 6, saturation: 1, brightness: 1) }, startPoint: .leading, endPoint: .trailing)
                    Circle().stroke(Color.white, lineWidth: 4).frame(width: g.size.height, height: g.size.height)
                        .position(x: h / 360 * g.size.width, y: g.size.height / 2)
                }
                .contentShape(Rectangle())
                .gesture(DragGesture(minimumDistance: 0).onChanged { d in h = min(max(d.location.x / g.size.width, 0), 1) * 360; onChange(hsvColour(h, s, v)) })
            }
            .frame(height: 22).clipShape(Capsule())
            .accessibilityLabel("Hue")
            HStack(spacing: 8) {
                Dot(color: color, chosen: false, size: 28)
                Text(String(format: "#%06X", color & 0xFF_FFFF)).font(.system(size: 12)).foregroundStyle(Sty.inkMuted)
                Spacer(minLength: 0)
                if let onEyedropper { OptionChip(label: "Eyedropper", icon: Icons24.LASER, chosen: false) { onEyedropper() } }
            }
        }
        .padding(.horizontal, 16)
        .onAppear { follow(color) }
        .onChange(of: color) { _, c in follow(c) }
    }

    /// Follows a colour set from outside (a saved colour), but not our own drags (they lose the hue near black and white).
    private func follow(_ c: UInt32) {
        if hsvColour(h, s, v) != c | 0xFF00_0000 { (h, s, v) = hsvOf(c) }
    }
}

/// The colours the user has kept (one list for the pen, one for the highlighter). Tap to use, hold to remove, plus to keep the current one.
struct SavedColours: View {
    @Binding var saved: [UInt32]
    let current: UInt32
    let onPick: (UInt32) -> Void

    var body: some View {
        let cur = current | 0xFF00_0000
        let plus = saved.count < MAX_SAVED && !saved.contains { $0 | 0xFF00_0000 == cur }
        let cells: [UInt32?] = saved.map { Optional($0) } + (plus ? [nil] : [])
        VStack(alignment: .leading, spacing: 6) {
            if saved.isEmpty { Text("Tap + to keep this colour here. Hold a saved colour to remove it.").font(.system(size: 12)).foregroundStyle(Sty.inkMuted) }
            ForEach(Array(stride(from: 0, to: cells.count, by: 7)), id: \.self) { start in
                HStack(spacing: 6) {
                    ForEach(start..<min(start + 7, cells.count), id: \.self) { i in
                        if let c = cells[i] {
                            Dot(color: c, chosen: c | 0xFF00_0000 == cur)
                                .onTapGesture { onPick(c) }
                                .onLongPressGesture { saved.removeAll { $0 == c } }
                                .accessibilityLabel(String(format: "Saved colour #%06X", c & 0xFF_FFFF))
                                .accessibilityAddTraits(.isButton)
                                .accessibilityAction(named: "Remove") { saved.removeAll { $0 == c } }
                        } else {
                            Button { saved.append(cur) } label: {
                                Circle().strokeBorder(Sty.borderStrong, lineWidth: 1).frame(width: 32, height: 32).overlay { SvgIcon(d: MoreIcons.plus, size: 16) }
                            }
                            .buttonStyle(.plain).accessibilityLabel("Keep this colour")
                        }
                    }
                }
            }
        }
        .padding(.horizontal, 16)
    }
}

/// A line drawn at `units` (hundredths of a millimetre) as it is on paper.
struct StrokeSample: View {
    let units: Int
    let color: UInt32

    var body: some View {
        Canvas { ctx, size in
            let w = min(max(CGFloat(units) / 100 * 72 / 25.4, 1), size.height) // points are 1/72 inch here
            var p = Path(); p.move(to: CGPoint(x: w / 2, y: size.height / 2)); p.addLine(to: CGPoint(x: size.width - w / 2, y: size.height / 2))
            let a = max(Double(color >> 24) / 255, 0.35)
            ctx.stroke(p, with: .color(Color(argb: color | 0xFF00_0000).opacity(a)), style: StrokeStyle(lineWidth: w, lineCap: .round))
        }
    }
}

/// Widths as real samples: a few presets, and a slider with a sample line that follows it.
struct WidthPicker: View {
    let width: Int
    let presets: [Int]
    let max: Int
    let color: UInt32
    let onChange: (Int) -> Void

    var body: some View {
        VStack(spacing: 6) {
            ForEach(presets, id: \.self) { w in
                Button { onChange(w) } label: {
                    HStack(spacing: 12) {
                        StrokeSample(units: w, color: color).frame(height: 40)
                        Text(String(format: "%.2g mm", Double(w) / 100)).font(.system(size: 12)).foregroundStyle(Sty.inkMuted).frame(width: 52, alignment: .leading)
                    }
                    .padding(.horizontal, 12).frame(minHeight: 44)
                    .background(w == width ? Sty.honeyTint : .clear, in: StyShape.md).contentShape(StyShape.md)
                }
                .buttonStyle(.plain).accessibilityAddTraits(w == width ? .isSelected : [])
            }
            Slider(value: Binding(get: { Double(width) }, set: { onChange(Swift.max(5, Int($0))) }), in: 5...Double(max))
                .tint(Sty.honey).accessibilityLabel("Width")
        }
        .padding(.horizontal, 16)
    }
}

/// A premade shape drawn small, with its name, for the shape menu.
struct ShapeTile: View {
    let preset: ShapePreset
    let chosen: Bool
    let action: () -> Void

    var body: some View {
        let name = String(describing: preset)
        Button(action: action) {
            VStack(spacing: 2) {
                Canvas { ctx, size in
                    let w = size.width * 0.86, h = preset.locked ? w : size.height * 0.64
                    let ox = (size.width - w) / 2, oy = (size.height - h) / 2
                    var p = Path()
                    switch preset.kind {
                    case .rect: p.addRoundedRect(in: CGRect(x: ox, y: oy, width: w, height: h), cornerSize: CGSize(width: preset.rounded ? h * 0.28 : 0, height: preset.rounded ? h * 0.28 : 0))
                    case .ellipse: p.addEllipse(in: CGRect(x: ox, y: oy, width: w, height: h))
                    case .polygon:
                        let box = !preset.vertices.isEmpty && ([.triangle, .diamond, .pentagon, .hexagon, .star] as [ShapePreset]).contains(preset) ? size.height * 0.86 : h
                        let by = (size.height - box) / 2
                        for (k, v) in preset.vertices.enumerated() {
                            let pt = CGPoint(x: ox + CGFloat(v.0) * w, y: by + CGFloat(v.1) * box)
                            if k == 0 { p.move(to: pt) } else { p.addLine(to: pt) }
                        }
                        p.closeSubpath()
                    }
                    ctx.stroke(p, with: .color(Sty.ink), style: StrokeStyle(lineWidth: 1.5, lineCap: .round, lineJoin: .round))
                }
                .frame(width: 32, height: 32)
                Text(name.prefix(1).uppercased() + name.dropFirst()).font(.system(size: 11)).foregroundStyle(chosen ? Sty.ink : Sty.inkMuted).lineLimit(1)
            }
            .frame(width: 72).padding(.vertical, 6)
            .background(chosen ? Sty.honeyTint : .clear, in: StyShape.md).contentShape(StyShape.md)
        }
        .buttonStyle(.plain).accessibilityAddTraits(chosen ? .isSelected : [])
    }
}

/// The pen or highlighter popout: type, colour, saved colours and width.
struct InkPopout<Extra: View>: View {
    let types: [InkCanvasView.Tool]
    let tool: InkCanvasView.Tool
    let onTool: (InkCanvasView.Tool) -> Void
    let color: UInt32
    let onColor: (UInt32) -> Void
    @Binding var saved: [UInt32]
    let width: Int
    let presets: [Int]
    let maxWidth: Int
    let onWidth: (Int) -> Void
    var onEyedropper: (() -> Void)? = nil // the colour picker's Eyedropper chip
    @ViewBuilder var extra: () -> Extra

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            PopHeading("Type")
            HStack(spacing: 2) { ForEach(types, id: \.self) { t in OptionChip(label: toolLabel(t), icon: toolIcon(t), chosen: t == tool) { onTool(t) } } }
                .padding(.horizontal, 12)
            extra()
            PopHeading("Colour")
            InkColorPicker(color: color, onChange: onColor, onEyedropper: onEyedropper)
            PopHeading("Saved colours")
            SavedColours(saved: $saved, current: color, onPick: onColor)
            PopHeading("Width")
            WidthPicker(width: width, presets: presets, max: maxWidth, color: color, onChange: onWidth)
        }
        .frame(width: 312).padding(.vertical, 8)
    }
}

/// The text tool's swatches (MainActivity.kt's throwaway palettes until the real picker comes). Zero alpha is the default.
let TEXT_COLOURS: [UInt32] = [0, 0xFF00_0000, 0xFF61_6161, 0xFFC6_2828, 0xFFEF_6C00, 0xFFF9_A825, 0xFF2E_7D32, 0xFF00_838F, 0xFF15_65C0, 0xFF45_27A0, 0xFF7B_1FA2, 0xFFAD_1457]
let HIGHLIGHTS: [UInt32] = [0, 0x99FF_EB3B, 0x9966_BB6A, 0x99F0_6292, 0x994F_C3F7, 0x99FF_B74D, 0x99BA_68C8, 0x994D_B6AC, 0x99EF_5350, 0x99BD_BDBD]
/// Colours for fills: none, the see-through highlights, then some solid soft ones.
let FILLS: [UInt32] = [0, 0x99FF_EB3B, 0x9966_BB6A, 0x99F0_6292, 0x994F_C3F7, 0x99FF_B74D,
                       0xFFFF_F59D, 0xFFA5_D6A7, 0xFFF8_BBD0, 0xFF81_D4FA, 0xFFFF_CC80, 0xFFE1_BEE7, 0xFFFF_FFFF, 0xFFBD_BDBD, 0xFF61_6161]

/// A palette of round swatches, as MainActivity.kt's picking dialog: tap one to use it. `text` marks the default "A" (else "none").
struct PaletteSheet: View {
    let title: String
    let palette: [UInt32]
    let chosen: UInt32
    let text: Bool
    let onPick: (UInt32) -> Void
    let onClose: () -> Void

    var body: some View {
        DialogCard(title: title, onDismiss: onClose) {
            ForEach(Array(stride(from: 0, to: palette.count, by: 5)), id: \.self) { start in
                HStack(spacing: 8) {
                    ForEach(start..<min(start + 5, palette.count), id: \.self) { i in
                        let c = palette[i]
                        Button { onPick(c) } label: {
                            Circle().fill(c >> 24 == 0 ? Color.white : Color(argb: c)).frame(width: 44, height: 44)
                                .overlay { Circle().strokeBorder(c == chosen ? Color.black : Color.gray, lineWidth: c == chosen ? 3 : 1) }
                                .overlay { if c >> 24 == 0 { Text(text ? "A" : "none").font(.system(size: 12)).foregroundStyle(Color.black).fixedSize() } }
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(c >> 24 == 0 ? (text ? "Default" : "None") : String(format: "#%06X", c & 0xFF_FFFF))
                    }
                }
            }
        } buttons: {
            Button("Close", action: onClose).buttonStyle(StyButtonStyle())
        }
    }
}

/// How many rows and columns a new table has, picked before it is drawn (MainActivity.kt's table dialog).
/// shortcut: a SwiftUI wheel stands for NumberWheel, so the middle number cannot be tapped to type one.
struct TableSizeSheet: View {
    @Binding var rows: Int
    @Binding var cols: Int
    let onDone: () -> Void

    var body: some View {
        DialogCard(title: "Table", onDismiss: onDone) {
            Text("Pick how many, then drag on the page to draw it.").font(.system(size: 13)).foregroundStyle(Sty.inkMuted)
            HStack(spacing: 24) {
                wheel("Rows", $rows)
                wheel("Columns", $cols)
            }
            .frame(maxWidth: .infinity).padding(.vertical, 12)
        } buttons: {
            Button("Done", action: onDone).buttonStyle(StyButtonStyle(primary: true))
        }
    }

    private func wheel(_ label: String, _ value: Binding<Int>) -> some View {
        VStack(spacing: 4) {
            Text(label).font(.system(size: 12, weight: .medium)).foregroundStyle(Sty.inkMuted)
            Picker(label, selection: value) { ForEach(1...Table.MAX_LINES, id: \.self) { Text("\($0)").tag($0) } }
                .pickerStyle(.wheel).frame(width: 96, height: 132).clipped()
        }
    }
}
