// Untested: written on Linux from MainActivity.kt's selection bar; not compiled or run until it is built on a Mac.
import StyliKit
import SwiftUI

/// The bar that floats under what the lasso has selected (above it when there is no room below): delete, and a panel for
/// each kind of thing selected (layers, text, shape, connector, table), opening under its own button. It can be dragged aside.
struct SelectionBar: View {
    @ObservedObject var rail: RailState
    @ObservedObject var controller: CanvasController
    @State private var panel: String?
    @State private var moved: CGSize = .zero // how far it was dragged aside
    @State private var size: CGSize = .zero
    @State private var sLine = 1
    @State private var sDashed = false
    @State private var tLine = 1

    private static let weights = ["Thin", "Normal", "Thick", "Bold"]
    private static let widths: [Float] = [20, 40, 80, 160]

    var body: some View {
        GeometryReader { geo in
            if let info = controller.selection, rail.open == nil {
                content(info)
                    .fixedSize()
                    .onGeometryChange(for: CGSize.self) { $0.size } action: { size = $0 }
                    .offset(place(info.rect, geo.size))
                    .offset(moved)
            }
        }
        .onChange(of: controller.selection == nil) { _, none in if none { panel = nil; moved = .zero } }
    }

    /// Centred under the selection, kept on the screen; above it when there is no room below.
    private func place(_ r: CGRect, _ room: CGSize) -> CGSize {
        let pad: CGFloat = 8, gap: CGFloat = 14
        let x = min(max(r.midX - size.width / 2, pad), max(pad, room.width - size.width - pad))
        var y = r.maxY + gap
        if y + size.height > room.height - pad { y = r.minY - gap - size.height }
        return CGSize(width: x, height: min(max(y, pad), max(pad, room.height - size.height - pad)))
    }

    private var grip: some View {
        Capsule().fill(Sty.inkMuted.opacity(0.5)).frame(width: 36, height: 4).frame(maxWidth: .infinity).padding(.vertical, 6)
            .contentShape(Rectangle())
            .gesture(DragGesture().onChanged { g in moved = CGSize(width: base.width + g.translation.width, height: base.height + g.translation.height) }
                .onEnded { _ in base = moved })
            .accessibilityLabel("Drag the bar aside")
    }
    @State private var base: CGSize = .zero

    private func content(_ info: InkCanvasView.SelectionInfo) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            VStack(spacing: 0) {
                grip
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 2) {
                        OptionChip(label: "Delete", icon: MoreIcons.delete, chosen: false) { controller.with { $0.deleteSelection() } }
                        if !info.onlyHighlights {
                            OptionChip(label: "Duplicate", icon: "M4 4h11v11H4zM9 9h11v11H9z", chosen: false) { controller.with { _ = $0.duplicateSelection() } }
                            OptionChip(label: "Copy", icon: "M8 8h13v13H8zM3 16V3h13", chosen: false) { controller.with { _ = $0.copySelection() } }
                            OptionChip(label: "Cut", icon: "M6 2l12 12M18 2L6 14M4 18a2 2 0 104 0 2 2 0 10-4 0M16 18a2 2 0 104 0 2 2 0 10-4 0", chosen: false) { controller.with { _ = $0.cutSelection() } }
                        }
                        if info.highlight { OptionChip(label: "Colour", icon: Icons24.HIGHLIGHTER, chosen: false) { rail.picking = 10 } }
                        if !info.onlyHighlights { chip("layers", "Layers", MoreIcons.layers) }
                        if info.text { chip("text", "Text", Icons24.TEXT) }
                        if info.shape { chip("shape", "Shape", Icons24.SHAPE) }
                        if info.connector { chip("connector", "Connector", Icons24.CONNECTOR) }
                        if info.table { chip("table", "Table", Icons24.TABLE) }
                        if info.table { OptionChip(label: "Table data", icon: Icons24.TABLE, chosen: false) { controller.with { $0.editTableData() } } }
                        if info.chart { OptionChip(label: "Edit chart", icon: Icons24.CHART, chosen: false) { controller.with { _ = $0.editChart() } } }
                        if !info.onlyHighlights { OptionChip(label: "Save clip", icon: Icons24.CLIPBOARD, chosen: false) { rail.saveClip() } }
                        if info.picture { OptionChip(label: "Crop", icon: "M6 2v14a2 2 0 002 2h14M2 6h14a2 2 0 012 2v14", chosen: false) { controller.with { _ = $0.toggleCrop() } } }
                        if info.cropped { OptionChip(label: "Reset crop", icon: "M3 12a9 9 0 109-9 9 9 0 00-6.7 3L3 8M3 3v5h5", chosen: false) { controller.with { _ = $0.resetCrop() } } }
                    }
                    .padding(6)
                }
            }
            .stySurface(in: StyShape.lg, depth: .card)
            if let p = panel {
                ScrollView {
                    VStack(alignment: .leading, spacing: 0) { panelBody(p, info) }.padding(.bottom, 6)
                }
                .frame(width: p == "layers" ? 148 : 250)
                .frame(maxHeight: 380)
                .fixedSize(horizontal: false, vertical: true)
                .stySurface(in: StyShape.lg, depth: .card)
            }
        }
        .frame(maxWidth: 560, alignment: .leading)
    }

    private func chip(_ key: String, _ label: String, _ icon: String) -> some View {
        OptionChip(label: label, icon: icon, chosen: panel == key) { panel = panel == key ? nil : key }
    }

    @ViewBuilder private func panelBody(_ p: String, _ info: InkCanvasView.SelectionInfo) -> some View {
        switch p {
        case "layers":
            // Two by two: forward and to front above, backward and to back below.
            HStack(spacing: 2) {
                OptionChip(label: "To front", icon: MoreIcons.toFront, chosen: false) { controller.with { $0.arrange(.front) } }
                OptionChip(label: "Forward", icon: MoreIcons.forward, chosen: false) { controller.with { $0.arrange(.forward) } }
            }
            .padding(.horizontal, 8).padding(.top, 8)
            HStack(spacing: 2) {
                OptionChip(label: "Backward", icon: MoreIcons.backward, chosen: false) { controller.with { $0.arrange(.backward) } }
                OptionChip(label: "To back", icon: MoreIcons.toBack, chosen: false) { controller.with { $0.arrange(.back) } }
            }
            .padding(.horizontal, 8)
        case "text":
            PopHeading("Text")
            PopRow(text: "Text colour") { rail.picking = 1 }
            PopRow(text: "Highlight") { rail.picking = 2 }
        case "shape":
            PopHeading("Shape")
            PopRow(text: "Line weight: \(Self.weights[sLine])") {
                sLine = (sLine + 1) % 4
                let w = Self.widths[sLine]
                controller.with { $0.setShapeStyle(nil, nil, w, nil) }
            }
            PopRow(text: "Line style: \(sDashed ? "Dashed" : "Solid")") {
                sDashed.toggle()
                let d = sDashed
                controller.with { $0.setShapeStyle(nil, nil, nil, d) }
            }
            PopRow(text: "Outline colour") { rail.picking = 5 } // the fill is the paint bucket's job
        case "connector":
            PopHeading("Connector")
            cycle("Line route", Route.allCases, info.route ?? .straight, routeLabel, routeIcon) { r in controller.with { $0.routeSelected(r) } }
            cycle("Start of the line", Arrowhead.allCases, info.fromHead ?? .none, headLabel, headIcon) { h in controller.with { $0.setConnectorHeads(h, nil) } }
            cycle("End of the line", Arrowhead.allCases, info.toHead ?? .filled, headLabel, headIcon) { h in controller.with { $0.setConnectorHeads(nil, h) } }
            if info.route != nil { // one connector on its own: its bend points
                PopHeading("Bend points")
                PopRow(text: "Add a bend point (then tap the line)") { controller.with { $0.addBendPoint() } }
                if info.hasVia { PopRow(text: "Remove the last bend point") { controller.with { $0.removeBendPoint() } } }
            }
        case "table":
            PopHeading("Rows and columns (tap a cell first)")
            HStack(spacing: 2) {
                OptionChip(label: "Row above", icon: MoreIcons.up, chosen: false) { controller.with { $0.insertRow(false) } }
                OptionChip(label: "Row below", icon: MoreIcons.down, chosen: false) { controller.with { $0.insertRow(true) } }
            }
            .padding(.horizontal, 8)
            HStack(spacing: 2) {
                OptionChip(label: "Column left", icon: MoreIcons.back, chosen: false) { controller.with { $0.insertColumn(false) } }
                OptionChip(label: "Column right", icon: MoreIcons.next, chosen: false) { controller.with { $0.insertColumn(true) } }
            }
            .padding(.horizontal, 8)
            HStack(spacing: 2) {
                OptionChip(label: "Delete row", icon: MoreIcons.delete, chosen: false, enabled: info.cell) { controller.with { $0.deleteRow() } }
                OptionChip(label: "Delete column", icon: MoreIcons.delete, chosen: false, enabled: info.cell) { controller.with { $0.deleteColumn() } }
            }
            .padding(.horizontal, 8)
            if !info.cell {
                Text("Tap a cell with the pen to choose which row and column to delete.").font(StyType.caption).foregroundStyle(Sty.inkMuted).padding(.horizontal, 16)
            }
            PopRow(text: "Line weight: \(Self.weights[tLine])") {
                tLine = (tLine + 1) % 4
                let w = Self.widths[tLine]
                controller.with { $0.setTableStyle(nil, nil, w) }
            }
            PopRow(text: "Lines colour") { rail.picking = 3 }
            PopRow(text: "Fill colour (whole table)") { rail.picking = 4 }
        default: EmptyView()
        }
    }

    /// A row that steps through the choices on each tap (MainActivity.kt's CycleRow), showing the current one's icon.
    private func cycle<T: Equatable>(_ label: String, _ all: [T], _ now: T, _ name: (T) -> String, _ icon: (T) -> String, _ pick: @escaping (T) -> Void) -> some View {
        let next = all[((all.firstIndex(of: now) ?? 0) + 1) % all.count]
        return Button { pick(next) } label: {
            HStack(spacing: 12) {
                SvgIcon(d: icon(now), size: 22)
                VStack(alignment: .leading, spacing: 0) {
                    Text(label).font(StyType.caption).foregroundStyle(Sty.inkMuted)
                    Text(name(now)).font(StyType.ui).foregroundStyle(Sty.ink)
                }
                Spacer(minLength: 0)
            }
            .frame(minHeight: 44).padding(.horizontal, 12).contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .padding(.horizontal, 4)
        .accessibilityLabel("\(label): \(name(now))")
    }
}

func routeLabel(_ r: Route) -> String {
    switch r { case .straight: return "Straight"; case .elbow: return "Right angles"; case .curve: return "Rounded" }
}

func routeIcon(_ r: Route) -> String {
    switch r { case .straight: return MoreIcons.routeStraight; case .elbow: return MoreIcons.routeElbow; case .curve: return MoreIcons.routeCurve }
}

func headLabel(_ h: Arrowhead) -> String {
    switch h { case .none: return "None"; case .open: return "Open"; case .filled: return "Filled"; case .dot: return "Dot" }
}

func headIcon(_ h: Arrowhead) -> String {
    switch h { case .none: return MoreIcons.headNone; case .open: return MoreIcons.headOpen; case .filled: return MoreIcons.headFilled; case .dot: return MoreIcons.headDot }
}
