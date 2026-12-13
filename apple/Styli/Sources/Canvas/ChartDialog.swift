// Untested: written on Linux; not compiled until it is built on a Mac.
// Ported from ChartDialog.kt. The draft (what is typed) is StyliKit's ChartDraft, tested there.
import StyliKit
import SwiftUI

/// The window where a chart's data is typed: the kind and its options, the title and labels, and a grid with a column per
/// series and a row per category. A blank cell is a blank value. `onDone` gets the chart as typed; `onCancel` leaves
/// everything as it was. `live` is the chart as it is on the page now, when that may have changed since the window opened:
/// a chart that follows a table shows its table's numbers again, and Done keeps where the chart has been moved to.
struct ChartDialog: View {
    let chart: Chart
    let live: Chart?
    let onDone: (Chart) -> Void
    let onCancel: () -> Void
    @State private var d: ChartDraft

    private let cellW: CGFloat = 120

    init(chart: Chart, live: Chart?, onDone: @escaping (Chart) -> Void, onCancel: @escaping () -> Void) {
        self.chart = chart
        self.live = live
        self.onDone = onDone
        self.onCancel = onCancel
        _d = State(initialValue: ChartDraft(chart))
    }

    var body: some View {
        let k = d.kind
        VStack(spacing: 0) {
            DataWindowHeader(title: "Chart data", canFinish: d.valid, onCancel: onCancel) { onDone(d.toChart(live ?? chart)) }
            ScrollView {
                VStack(alignment: .leading, spacing: StySize.space3) {
                    FlowLayout(spacing: 6, lineSpacing: 6) {
                        ForEach(ChartKind.allCases, id: \.self) { kk in DataChip(label: ChartDraft.kindName(kk), on: k == kk) { d.pickKind(kk) } }
                    }
                    if d.linked {
                        HStack {
                            Text("This chart follows a table: its numbers come from the table's cells and change when you type there.")
                                .font(StyType.small).foregroundStyle(Sty.inkMuted)
                            Spacer()
                            Button("Unlink, keep these numbers") { d.linked = false }.buttonStyle(StyButtonStyle())
                        }
                    }
                    let hint = ChartDraft.hint(k)
                    if !hint.isEmpty { Text(hint).font(StyType.small).foregroundStyle(Sty.inkMuted) }
                    DataField(label: "Title", text: $d.title)
                    if ChartMaths.hasAxes(k) {
                        HStack(spacing: StySize.space2) {
                            DataField(label: "Bottom axis label", text: $d.xLabel)
                            DataField(label: "Side axis label", text: $d.yLabel)
                        }
                    }
                    options(k)
                    if k == .function { functionForm } else { grid(k) }
                    addRemove(k)
                }
                .padding(StySize.space4)
            }
        }
        .background(Sty.surface.ignoresSafeArea())
        .onChange(of: live) { if let live, live != chart, d.linked, live.source != nil { d.refresh(live) } }
    }

    // ---- The options for the kind chosen ----

    @ViewBuilder private func options(_ k: ChartKind) -> some View {
        let legendable = canHaveLegend(k)
        FlowLayout(spacing: 6, lineSpacing: 6) {
            if legendable { DataChip(label: "Legend", on: d.legend, tick: true) { d.legend.toggle() } }
            if legendable && d.legend {
                ForEach(Array(ChartDraft.LEGEND_PLACES.indices), id: \.self) { j in
                    let (pos, name) = ChartDraft.LEGEND_PLACES[j]
                    DataChip(label: "Legend \(name)", on: d.legendPos == pos) { d.legendPos = pos }
                }
            }
            if ChartMaths.hasAxes(k) { DataChip(label: "Gridlines", on: d.grid, tick: true) { d.grid.toggle() } }
            if k != .gauge && k != .sparkline && k != .gantt && k != .function { DataChip(label: "Values", on: d.showValues, tick: true) { d.showValues.toggle() } }
            DataChip(label: "3D", on: d.threeD, tick: true) { d.threeD.toggle() }
            if k == .bar {
                DataChip(label: "Sideways", on: d.horizontal, tick: true) { d.horizontal.toggle() }
                DataChip(label: "Pyramid", on: d.pyramid, tick: true) { d.pyramid.toggle() }
            }
            if [.line, .radar, .combo, .sparkline, .area].contains(k) { DataChip(label: "Dots", on: d.markers, tick: true) { d.markers.toggle() } }
            if k == .radar { DataChip(label: "Filled", on: d.filled, tick: true) { d.filled.toggle() } }
            if k == .boxplot {
                DataChip(label: "Outliers", on: !d.hideOutliers, tick: true) { d.hideOutliers.toggle() }
                DataChip(label: "Mean", on: d.showMean, tick: true) { d.showMean.toggle() }
            }
            if k == .gantt || k == .timeline { DataChip(label: "Dates", on: d.dateAxis, tick: true) { d.dateAxis.toggle() } }
        }
        if k == .histogram {
            HStack(spacing: StySize.space2) {
                DataField(label: "Number of bins", text: $d.bins, width: 150, number: true)
                DataField(label: "or bin width", text: $d.binWidth, width: 150, number: true)
            }
        }
        if k == .gantt || k == .timeline {
            DataField(label: d.dateAxis ? "Mark a date (2026-12-01)" : "Mark a value (e.g. today)", text: $d.marker, width: 220, number: true)
        }
        if k == .bar || k == .area {
            choiceRow(k == .bar ? "Bars:" : "Areas:", [(ChartStack.grouped, k == .bar ? "side by side" : "overlapping"), (.stacked, "stacked"), (.percent, "100% stacked")], $d.stack)
        }
        if [.line, .area, .combo, .sparkline].contains(k) {
            choiceRow("Lines:", [(Curve.straight, "straight"), (.smooth, "smooth"), (.step, "stepped")], $d.curve)
        }
        if k == .map { choiceRow("Map:", ChartMaps.NAMES.map { ($0, ChartMaps.label($0)) }, $d.mapName) }
        if k == .donut { DataField(label: "Hole size (10 to 90%)", text: $d.hole, width: 180, number: true) }
        if k == .gauge {
            HStack(spacing: StySize.space2) {
                DataField(label: "Dial starts at", text: $d.gaugeMin, width: 140, number: true)
                DataField(label: "Dial ends at", text: $d.gaugeMax, width: 140, number: true)
            }
        }
        if k == .bar || k == .combo {
            Button("Make a Pareto chart (sort, add running share)") { d.makePareto(chart) }.buttonStyle(StyButtonStyle())
        }
    }

    /// Whether a chart of kind `k` can show a legend at all (with a series and a row to name).
    private func canHaveLegend(_ k: ChartKind) -> Bool {
        var probe = chart
        probe.kind = k; probe.hideLegend = false
        probe.series = [ChartSeries("a", 0, [])]; probe.categories = ["a"]; probe.groups = ["a"]
        return ChartMaths.hasLegend(probe)
    }

    private func choiceRow<T: Hashable>(_ label: String, _ choices: [(T, String)], _ value: Binding<T>) -> some View {
        FlowLayout(spacing: 6, lineSpacing: 6) {
            Text(label).font(StyType.ui).foregroundStyle(Sty.ink).frame(minHeight: 36)
            ForEach(Array(choices.indices), id: \.self) { j in
                DataChip(label: choices[j].1, on: value.wrappedValue == choices[j].0) { value.wrappedValue = choices[j].0 }
            }
        }
    }

    // ---- The grid: a header row (colour, kind, name of each series), then one row per category, so rows always line up ----

    private func grid(_ k: ChartKind) -> some View {
        let shown = d.shownSeries
        let per = CGFloat(d.perSeries)
        let geo: ChartMaps.GeoMap? = k == .map ? ChartMaps.named(d.mapName) : nil
        return ScrollView(.horizontal) {
            VStack(alignment: .leading, spacing: 4) {
                HStack(alignment: .top, spacing: 6) {
                    if d.rowNames { Color.clear.frame(width: cellW, height: 1) }
                    ForEach(Array(0..<shown), id: \.self) { s in
                        VStack(alignment: .leading, spacing: 4) {
                            HStack(spacing: 6) {
                                Circle().fill(Color(argb: at(d.colours, s, 0xFF61_6161))).frame(width: 22, height: 22)
                                    .onTapGesture { if s < d.colours.count { d.nextColour(s) } }
                                if d.trendable { DataChip(label: "Trend", on: at(d.trend, s, false), tick: true) { set(\.trend, s, !at(d.trend, s, false)) } }
                            }
                            if k == .combo {
                                DataChip(label: "drawn as: " + ChartDraft.kindName(at(d.kinds, s, .bar)), on: false) { if s < d.kinds.count { d.nextSeriesKind(s) } }
                                DataChip(label: "2nd axis", on: at(d.second, s, false), tick: true) { set(\.second, s, !at(d.second, s, false)) }
                            }
                            DataField(label: nil, text: item(\.names, s), width: cellW, enabled: !d.linked)
                            if !d.columnTitles.isEmpty {
                                HStack(spacing: 6) {
                                    ForEach(d.columnTitles, id: \.self) { t in Text(t).font(StyType.caption).foregroundStyle(Sty.inkMuted).frame(width: cellW, alignment: .leading) }
                                }
                            }
                        }
                        .frame(width: per * cellW + (per - 1) * 6, alignment: .leading)
                    }
                    if d.groupColumn {
                        Text(k == .sankey ? "To" : "Group").font(StyType.caption).foregroundStyle(Sty.inkMuted).frame(width: cellW, alignment: .leading).padding(.top, 40)
                    }
                }
                ForEach(Array(d.cats.indices), id: \.self) { i in
                    HStack(spacing: 6) {
                        if d.rowNames {
                            let name = at(d.cats, i, "")
                            DataField(label: nil, text: item(\.cats, i), width: cellW, enabled: !d.linked,
                                  bad: geo.map { !name.trimmingCharacters(in: .whitespaces).isEmpty && $0.find(name) < 0 } ?? false)
                        }
                        ForEach(Array(0..<shown), id: \.self) { s in
                            if d.xy { numberCell(\.xcells, s, i) { d.parse($0) } }
                            numberCell(\.cells, s, i, enabled: !d.linked) { d.value($0, s) }
                            if k == .bubble { numberCell(\.scells, s, i) { d.parse($0) } }
                            if d.hasErrors { numberCell(\.ecells, s, i) { d.parse($0) } }
                        }
                        if d.groupColumn { DataField(label: nil, text: item(\.groups, i), width: cellW) }
                        if k == .waterfall { DataChip(label: "Total", on: at(d.totals, i, false), tick: true) { set(\.totals, i, !at(d.totals, i, false)) } }
                    }
                }
            }
            .padding(.vertical, StySize.space2)
        }
    }

    private func numberCell(_ kp: WritableKeyPath<ChartDraft, [[String]]>, _ s: Int, _ i: Int, enabled: Bool = true, read: (String) -> Double?) -> some View {
        let b = cell(kp, s, i)
        let t = b.wrappedValue
        return DataField(label: nil, text: b, width: cellW, number: true, enabled: enabled,
                     bad: !t.trimmingCharacters(in: .whitespaces).isEmpty && read(t) == nil)
    }

    @ViewBuilder private func addRemove(_ k: ChartKind) -> some View {
        FlowLayout(spacing: 6, lineSpacing: 6) {
            if d.linked {
                // the rows and columns belong to the table
            } else if k != .function {
                Button("Add row") { d.addCategory() }.buttonStyle(StyButtonStyle())
                Button("Remove last row") { d.removeCategory() }.buttonStyle(StyButtonStyle()).disabled(d.cats.count <= 1)
            } else {
                Button("Add a formula") { d.addFormula() }.buttonStyle(StyButtonStyle())
                Button("Remove last formula") { d.removeSeries() }.buttonStyle(StyButtonStyle()).disabled(d.names.count <= 1)
            }
            if !d.linked && !d.fixedColumns && k != .function {
                Button(d.xy ? "Add a set of points" : "Add column") { d.addSeries() }.buttonStyle(StyButtonStyle())
                Button(d.xy ? "Remove last set" : "Remove last column") { d.removeSeries() }.buttonStyle(StyButtonStyle()).disabled(d.names.count <= 1)
            }
        }
    }

    /// The window for a function chart: a formula for each curve, and the range drawn.
    private var functionForm: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            ForEach(Array(d.names.indices), id: \.self) { s in
                HStack(spacing: StySize.space2) {
                    Circle().fill(Color(argb: at(d.colours, s, 0xFF61_6161))).frame(width: 26, height: 26)
                        .onTapGesture { if s < d.colours.count { d.nextColour(s) } }
                    DataField(label: "Name", text: item(\.names, s), width: 150)
                    let e = at(d.exprs, s, "")
                    DataField(label: "y =", text: item(\.exprs, s), bad: !e.trimmingCharacters(in: .whitespaces).isEmpty && Formula.parse(e) == nil)
                }
            }
            HStack(spacing: StySize.space2) {
                DataField(label: "x from", text: $d.xMin, width: 110, number: true)
                DataField(label: "x to", text: $d.xMax, width: 110, number: true)
                DataField(label: "y from", text: $d.yMin, width: 110, number: true)
                DataField(label: "y to", text: $d.yMax, width: 110, number: true)
            }
            Text("Leave x empty for -10 to 10, y empty to fit the curves.").font(StyType.small).foregroundStyle(Sty.inkMuted)
        }
    }

    // ---- Bindings that stay safe while rows and columns come and go (SwiftUI may read a row that was just removed) ----

    private func at<T>(_ a: [T], _ i: Int, _ none: T) -> T { a.indices.contains(i) ? a[i] : none }

    private func set<T>(_ kp: WritableKeyPath<ChartDraft, [T]>, _ i: Int, _ v: T) {
        if d[keyPath: kp].indices.contains(i) { d[keyPath: kp][i] = v }
    }

    private func item(_ kp: WritableKeyPath<ChartDraft, [String]>, _ i: Int) -> Binding<String> {
        Binding(get: { at(d[keyPath: kp], i, "") }, set: { set(kp, i, $0) })
    }

    private func cell(_ kp: WritableKeyPath<ChartDraft, [[String]]>, _ s: Int, _ i: Int) -> Binding<String> {
        Binding(
            get: { at(at(d[keyPath: kp], s, []), i, "") },
            set: { v in if d[keyPath: kp].indices.contains(s) && d[keyPath: kp][s].indices.contains(i) { d[keyPath: kp][s][i] = v } }
        )
    }
}

/// The top of a data window: Cancel, the title, Done.
struct DataWindowHeader: View {
    let title: String
    var canFinish = true
    let onCancel: () -> Void
    let onDone: () -> Void

    var body: some View {
        HStack {
            Button("Cancel", action: onCancel).buttonStyle(StyButtonStyle())
            Spacer()
            Text(title).font(StyType.heading).foregroundStyle(Sty.ink)
            Spacer()
            Button("Done", action: onDone).buttonStyle(StyButtonStyle(primary: true)).disabled(!canFinish)
        }
        .padding(.horizontal, StySize.space4).padding(.vertical, StySize.space3)
        .overlay(alignment: .bottom) { Rectangle().fill(Sty.border).frame(height: 1) }
    }
}

/// A choice or a tick in a data window: honey when chosen (a tick also shows a check mark).
struct DataChip: View {
    let label: String
    let on: Bool
    var tick = false
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 4) {
                if tick { Image(systemName: on ? "checkmark.square.fill" : "square").font(.system(size: 14)) }
                Text(label).font(StyType.ui)
            }
            .foregroundStyle(on && !tick ? Sty.onHoney : Sty.ink)
            .padding(.horizontal, 12)
            .frame(minHeight: 36)
            .background(on && !tick ? Sty.honey : Sty.surface, in: Capsule())
            .overlay { if !(on && !tick) { Capsule().strokeBorder(Sty.border, lineWidth: 1) } }
            .contentShape(Capsule())
        }
        .buttonStyle(.plain)
    }
}

/// A text field in a data window: its label above when it has one, red edged when what is typed cannot be read.
struct DataField: View {
    let label: String?
    @Binding var text: String
    var width: CGFloat? = nil
    var number = false
    var enabled = true
    var bad = false

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            if let label { Text(label).font(StyType.caption).foregroundStyle(Sty.inkMuted) }
            TextField("", text: $text)
                .textFieldStyle(.plain)
                .font(StyType.body)
                .foregroundStyle(Sty.ink)
                .keyboardType(number ? .numbersAndPunctuation : .default)
                .autocorrectionDisabled(number)
                .textInputAutocapitalization(number ? .never : .sentences)
                .padding(.horizontal, 8)
                .frame(height: 36)
                .background(Sty.bg, in: StyShape.md)
                .overlay { StyShape.md.strokeBorder(bad ? Sty.danger : Sty.border, lineWidth: bad ? 2 : 1) }
                .disabled(!enabled)
                .opacity(enabled ? 1 : 0.6)
        }
        .frame(width: width)
        .frame(maxWidth: width == nil ? .infinity : nil, alignment: .leading)
    }
}
