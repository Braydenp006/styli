// Ported from ChartDialog.kt's ChartDraft and TableDialog.kt's TableDraft: the chart and table being edited, as text the
// person can type. The SwiftUI windows (ChartDialog.swift, TableDialog.swift) hold one of these in @State.

import Foundation

/// How the series of a bar or area chart sit together.
public enum ChartStack: Hashable { case grouped, stacked, percent }

/// The chart being edited, as text the person can type: numbers stay strings until Done, so half-typed ones are not lost.
public struct ChartDraft {
    /// The kinds whose series can carry error bars.
    public static let ERRORS: Set<ChartKind> = [.bar, .line, .area, .combo, .scatter, .bubble]

    public var kind: ChartKind
    public var linked: Bool // its numbers come from a table's cells
    public var title: String
    public var xLabel: String
    public var yLabel: String
    public var legend: Bool
    public var legendPos: LegendPos
    public var mapName: String
    public var grid: Bool
    public var stack: ChartStack
    public var horizontal: Bool
    public var pyramid: Bool
    public var curve: Curve
    public var markers: Bool
    public var hole: String
    public var filled: Bool
    public var threeD: Bool
    public var showValues: Bool
    public var dateAxis: Bool
    public var bins: String
    public var binWidth: String
    public var hideOutliers: Bool
    public var showMean: Bool
    public var marker: String
    public var xMin: String
    public var xMax: String
    public var yMin: String
    public var yMax: String
    public var gaugeMin: String
    public var gaugeMax: String
    public var cats: [String] = []
    public var totals: [Bool] = []
    public var names: [String] = []
    public var colours: [UInt32] = []
    public var kinds: [ChartKind] = []
    public var second: [Bool] = []
    public var trend: [Bool] = []
    /// cells[series][category]: the numbers (y), and for scatter and bubble the x and the size of each point; groups[category] for a treemap
    public var cells: [[String]] = []
    public var xcells: [[String]] = []
    public var scells: [[String]] = []
    public var groups: [String] = []
    public var ecells: [[String]] = []
    public var exprs: [String] = []

    public init(_ c: Chart) {
        kind = c.kind
        linked = c.source != nil
        title = c.title; xLabel = c.xLabel; yLabel = c.yLabel
        legend = !c.hideLegend; legendPos = c.legendPos
        mapName = c.map.isEmpty ? "world" : c.map
        grid = !c.hideGrid
        stack = c.percent ? .percent : c.stacked ? .stacked : .grouped
        horizontal = c.horizontal; pyramid = c.pyramid; curve = c.curve; markers = !c.hideMarkers
        hole = c.hole > 0 ? String(c.hole) : "55"
        filled = c.filled; threeD = c.threeD; showValues = c.showValues; dateAxis = c.dateAxis
        bins = c.bins > 0 ? String(c.bins) : ""
        binWidth = c.binWidth > 0 ? ChartMaths.format(Double(c.binWidth) / 1000.0) : ""
        hideOutliers = c.hideOutliers; showMean = c.showMean
        marker = c.marker != 0 ? (c.dateAxis ? ChartMaths.dateText(Double(c.marker) / 1000.0) : ChartMaths.format(Double(c.marker) / 1000.0)) : ""
        xMin = c.xMax > c.xMin ? ChartMaths.format(Double(c.xMin) / 1000.0) : ""
        xMax = c.xMax > c.xMin ? ChartMaths.format(Double(c.xMax) / 1000.0) : ""
        yMin = c.yMax > c.yMin ? ChartMaths.format(Double(c.yMin) / 1000.0) : ""
        yMax = c.yMax > c.yMin ? ChartMaths.format(Double(c.yMax) / 1000.0) : ""
        gaugeMin = ChartMaths.format(c.gaugeRange.0)
        gaugeMax = ChartMaths.format(c.gaugeRange.1)
        load(c)
    }

    /// Fills the lists from `c` (the first time, and after a Pareto rearranges the data).
    public mutating func load(_ c: Chart) {
        cats = c.categories
        totals = c.categories.indices.map { c.totals.contains($0) }
        names = c.series.map(\.name)
        colours = c.series.map(\.color)
        kinds = c.series.map { $0.kind == .area || $0.kind == .line ? $0.kind : .bar }
        second = c.series.map(\.secondary)
        trend = c.series.map(\.trendline)
        let rows = max(c.categories.count, c.series.map { $0.values.count }.max() ?? 0)
        func date(_ si: Int) -> Bool { (c.kind == .gantt || c.kind == .timeline) && c.dateAxis && si < 2 }
        func shown(_ v: Double?, _ si: Int) -> String { v.map { date(si) ? ChartMaths.dateText($0) : ChartMaths.format($0) } ?? "" }
        cells = c.series.enumerated().map { si, s in (0..<rows).map { shown(s.at($0), si) } }
        xcells = c.series.map { s in (0..<rows).map { s.xAt($0).map(ChartMaths.format) ?? "" } }
        scells = c.series.map { s in (0..<rows).map { s.sizeAt($0).map(ChartMaths.format) ?? "" } }
        groups = (0..<rows).map { $0 < c.groups.count ? c.groups[$0] : "" }
        ecells = c.series.map { s in (0..<rows).map { s.errAt($0).map(ChartMaths.format) ?? "" } }
        exprs = c.series.map(\.expr)
        while cats.count < rows { cats.append(""); totals.append(false) }
    }

    /// Takes a linked chart's data again from `c`, the chart as it is now (its table changed while the window was open).
    /// The look chosen here stays: each series keeps its colour, kind, axis and trendline by its number.
    public mutating func refresh(_ c: Chart) {
        let col = colours, kin = kinds, sec = second, tr = trend, tot = totals
        load(c)
        for i in colours.indices where i < col.count { colours[i] = col[i] }
        for i in kinds.indices where i < kin.count { kinds[i] = kin[i] }
        for i in second.indices where i < sec.count { second[i] = sec[i] }
        for i in trend.indices where i < tr.count { trend[i] = tr[i] }
        for i in totals.indices where i < tot.count { totals[i] = tot[i] }
    }

    /// A typed number, or nil if blank or not a number.
    public func parse(_ s: String) -> Double? {
        let t = s.trimmingCharacters(in: .whitespaces).replacingOccurrences(of: ",", with: ".")
        return t.isEmpty ? nil : Double(t)
    }

    private func int(_ s: String) -> Int? { Int(s.trimmingCharacters(in: .whitespaces)) }

    public var valid: Bool { !names.isEmpty && (kind == .function || !cats.isEmpty) }

    /// Chooses the kind. Becoming a combo from a plain chart makes the other series lines on a second axis, so there is something to see.
    public mutating func pickKind(_ k: ChartKind) {
        if k == .combo && kind != .combo && kinds.allSatisfy({ $0 == .bar }) {
            for i in kinds.indices.dropFirst() { kinds[i] = .line; second[i] = true }
        }
        let need = k == .heatmap || k == .gantt ? 2 : 1
        if k == .function && exprs.allSatisfy({ $0.trimmingCharacters(in: .whitespaces).isEmpty }) && !exprs.isEmpty { exprs[0] = "sin(x)" }
        if k == .timeline { for (i, n) in ["When", "End"].enumerated() where i < names.count { names[i] = n } }
        while names.count < need { addSeries() }
        if k == .gantt { for (i, n) in ["Start", "End", "Done %"].enumerated() where i < names.count { names[i] = n } }
        if k == .candlestick {
            while names.count < 4 { addSeries() }
            for (i, n) in ["Open", "High", "Low", "Close"].enumerated() { names[i] = n }
        }
        kind = k
    }

    public mutating func addCategory() {
        cats.append(kind == .histogram || kind == .boxplot ? "" : "Row \(cats.count + 1)")
        totals.append(false); groups.append("")
        for i in cells.indices { cells[i].append("") }
        for i in xcells.indices { xcells[i].append("") }
        for i in scells.indices { scells[i].append("") }
        for i in ecells.indices { ecells[i].append("") }
    }

    public mutating func removeCategory() {
        guard cats.count > 1 else { return }
        cats.removeLast(); totals.removeLast(); if !groups.isEmpty { groups.removeLast() }
        for i in cells.indices { cells[i].removeLast() }
        for i in xcells.indices { xcells[i].removeLast() }
        for i in scells.indices { scells[i].removeLast() }
        for i in ecells.indices { ecells[i].removeLast() }
    }

    public mutating func addSeries() {
        names.append("Series \(names.count + 1)")
        colours.append(Chart.colourFor(names.count - 1))
        kinds.append(.line); second.append(false); trend.append(false)
        let blank = cats.map { _ in "" }
        cells.append(blank); xcells.append(blank); scells.append(blank); ecells.append(blank)
        exprs.append("")
    }

    public mutating func removeSeries() {
        guard names.count > 1 else { return }
        names.removeLast(); colours.removeLast(); kinds.removeLast(); second.removeLast(); trend.removeLast()
        cells.removeLast(); xcells.removeLast(); scells.removeLast(); ecells.removeLast(); exprs.removeLast()
    }

    /// Function charts: a new formula, "x", named f2(x) and so on.
    public mutating func addFormula() {
        addSeries()
        exprs[exprs.count - 1] = "x"
        names[names.count - 1] = "f\(names.count)(x)"
    }

    /// The next colour of the palette for series `s` (its colour dot is tapped).
    public mutating func nextColour(_ s: Int) {
        let i = Chart.PALETTE.firstIndex(of: colours[s]) ?? -1
        colours[s] = Chart.PALETTE[(i + 1) % Chart.PALETTE.count]
    }

    /// Combo charts: series `s` drawn as bar, then line, then area.
    public mutating func nextSeriesKind(_ s: Int) {
        kinds[s] = kinds[s] == .bar ? .line : kinds[s] == .line ? .area : .bar
    }

    /// Bar and combo charts: sorts the data biggest first and adds the running share, as a combo.
    public mutating func makePareto(_ base: Chart) {
        load(ChartMaths.pareto(toChart(base)))
        kind = .combo
    }

    private var datesTyped: Bool { (kind == .gantt || kind == .timeline) && dateAxis }

    /// A typed cell as a number: a date (for a Gantt chart's dates) or an ordinary number.
    public func value(_ s: String, _ si: Int) -> Double? {
        datesTyped && si < 2 ? ChartMaths.parseDate(s) ?? parse(s) : parse(s)
    }

    private static func milli(_ v: Double?) -> Int { v.map { ($0 * 1000).roundToLong() } ?? 0 }

    public func toChart(_ base: Chart) -> Chart {
        var c = base
        c.source = linked ? base.source : nil
        c.kind = kind
        c.title = title.trimmingCharacters(in: .whitespaces)
        c.xLabel = xLabel.trimmingCharacters(in: .whitespaces)
        c.yLabel = yLabel.trimmingCharacters(in: .whitespaces)
        c.hideLegend = !legend
        c.legendPos = legendPos
        c.map = kind == .map && mapName != "world" ? mapName : ""
        c.hideGrid = !grid
        c.stacked = stack != .grouped
        c.percent = stack == .percent
        c.horizontal = horizontal || pyramid
        c.pyramid = pyramid
        c.curve = curve
        c.hideMarkers = !markers
        c.hole = int(hole).map { min(max($0, 10), 90) } ?? 0
        c.filled = filled; c.threeD = threeD; c.showValues = showValues
        c.gaugeMin = ((parse(gaugeMin) ?? 0) * 1000).roundToLong()
        c.gaugeMax = ((parse(gaugeMax) ?? 100) * 1000).roundToLong()
        c.totals = Set(totals.indices.filter { totals[$0] })
        c.dateAxis = datesTyped
        c.bins = int(bins).map { min(max($0, 1), 200) } ?? 0
        c.binWidth = Self.milli(parse(binWidth).flatMap { $0 > 0 ? $0 : nil })
        c.hideOutliers = hideOutliers; c.showMean = showMean
        c.marker = Self.milli((datesTyped ? ChartMaths.parseDate(marker) : nil) ?? parse(marker))
        c.groups = (kind == .treemap || kind == .sankey) && groups.contains(where: { !$0.trimmingCharacters(in: .whitespaces).isEmpty }) ? groups : []
        c.xMin = Self.milli(parse(xMin)); c.xMax = Self.milli(parse(xMax))
        c.yMin = Self.milli(parse(yMin)); c.yMax = Self.milli(parse(yMax))
        c.categories = cats
        let xy = kind == .scatter || kind == .bubble
        c.series = names.indices.map { s in
            let vals = cells[s].map { value($0, s) }
            let xv = xcells[s].map { parse($0) }
            let sv = scells[s].map { parse($0) }
            let gone = Set(vals.indices.filter { vals[$0] == nil || (xy && xv[$0] == nil) || (kind == .bubble && sv[$0] == nil) })
            var errors: [Int] = []
            if Self.ERRORS.contains(kind) {
                let e = ecells[s].map { t in parse(t).map { (abs($0) * 1000).roundToLong() } ?? 0 }
                if e.contains(where: { $0 > 0 }) { errors = e }
            }
            return ChartSeries(
                names[s], colours[s], vals.map { Self.milli($0) }, missing: gone,
                kind: kind == .combo ? kinds[s] : .bar, secondary: kind == .combo && second[s], trendline: trend[s],
                xs: xy ? xv.map { Self.milli($0) } : [], sizes: kind == .bubble ? sv.map { Self.milli($0) } : [],
                errors: errors, expr: kind == .function ? exprs[s].trimmingCharacters(in: .whitespaces) : ""
            )
        }
        return c
    }

    /// What the grid's rows and columns mean for each kind, shown under the kind choice.
    public static func hint(_ k: ChartKind) -> String {
        switch k {
        case .pie, .donut, .polar, .funnel: return "Uses the first column only, one row per slice, wedge or stage."
        case .waterfall: return "The first column holds the steps (changes); tick Total on a row to show the running total there."
        case .gauge: return "The first row is the value, the second row (optional) the target. Set the ends of the dial below."
        case .sparkline: return "Draws the first column as a small line, with no axes."
        case .candlestick: return "Four columns, in this order: open, high, low, close. One row per day."
        case .radar: return "One row per spoke, one column per shape."
        case .scatter: return "Each column group is one set of points: type each point's X and Y on a row (the row name is an optional label)."
        case .bubble: return "Each column group is one set of points: X, Y and Size on a row (the row name is an optional label)."
        case .histogram: return "Type the samples down the first column, one per row; they are counted into bins."
        case .boxplot: return "One column per box, the samples down it, one per row (blanks are skipped)."
        case .heatmap: return "A row for each row of the map, a column for each column; the biggest number is the darkest."
        case .treemap: return "The first column holds the sizes. Give rows the same Group to nest them."
        case .gantt: return "One row per task: Start, End and (optional) Done %. Tick Dates to type them as 2026-12-01."
        case .sankey: return "One row per flow: where it starts, where it ends (To) and how much."
        case .sunburst: return "Name each row with its path, such as Food/Fruit/Apple, and give its size. A parent's size is what is inside it."
        case .timeline: return "One row per event: its name, when (and, optional, when it ends). Tick Dates to type them as 2026-12-01."
        case .calendar: return "One row per day: the date as 2026-12-01 and its value. Days you leave out stay empty."
        case .map: return "One row per region: its name or code (Ontario or ON, France or FRA) and its value. Names not on the map are red and left out."
        case .function: return "Type formulas in x, such as sin(x)/x or 2x^2 - 3 (also sqrt, abs, ln, log, exp, pi, e). Leave the Y range empty to fit the curves."
        default: return ""
        }
    }

    /// Each kind's name in the kind choice.
    public static func kindName(_ k: ChartKind) -> String {
        switch k {
        case .sankey: return "sankey"
        case .sunburst: return "sunburst"
        case .timeline: return "timeline"
        case .calendar: return "calendar"
        case .function: return "function"
        case .scatter: return "scatter"
        case .bubble: return "bubble"
        case .histogram: return "histogram"
        case .boxplot: return "box plot"
        case .heatmap: return "heatmap"
        case .treemap: return "treemap"
        case .gantt: return "gantt"
        case .bar: return "bar"
        case .line: return "line"
        case .area: return "area"
        case .pie: return "pie"
        case .donut: return "donut"
        case .radar: return "radar"
        case .polar: return "polar area"
        case .funnel: return "funnel"
        case .waterfall: return "waterfall"
        case .combo: return "combo"
        case .gauge: return "gauge"
        case .sparkline: return "sparkline"
        case .candlestick: return "candlestick"
        case .map: return "map"
        }
    }

    public static let LEGEND_PLACES: [(LegendPos, String)] = [(.bottom, "below"), (.top, "above"), (.left, "left"), (.right, "right")]

    // ---- What the grid shows for the kind chosen (ChartDialog.kt's locals) ----

    public var xy: Bool { kind == .scatter || kind == .bubble }
    public var hasErrors: Bool { Self.ERRORS.contains(kind) }
    /// Cells per series in a row: X, Y (and Size), then ± error.
    public var perSeries: Int { (kind == .bubble ? 3 : xy ? 2 : 1) + (hasErrors ? 1 : 0) }
    public var rowNames: Bool { kind != .histogram && kind != .boxplot }
    /// How many series columns the grid shows.
    public var shownSeries: Int {
        switch kind {
        case .histogram, .sankey, .sunburst, .calendar, .map: return min(1, names.count)
        case .gantt: return min(3, names.count)
        case .timeline: return min(2, names.count)
        default: return names.count
        }
    }
    public var groupColumn: Bool { kind == .treemap || kind == .sankey }
    /// Kinds whose columns are set by the kind, so none are added or taken away.
    public var fixedColumns: Bool { [.map, .histogram, .gantt, .sankey, .sunburst, .calendar, .timeline].contains(kind) }
    public var trendable: Bool {
        ![.pie, .donut, .gauge, .candlestick, .funnel, .polar, .waterfall, .sparkline, .radar, .histogram, .boxplot, .heatmap,
          .treemap, .gantt, .sankey, .sunburst, .timeline, .calendar, .function, .map].contains(kind)
    }
    /// The column titles under a series' name (empty when it has only its values).
    public var columnTitles: [String] {
        guard xy || hasErrors else { return [] }
        let base = xy ? Array(["X", "Y", "Size"].prefix(kind == .bubble ? 3 : 2)) : ["Value"]
        return base + (hasErrors ? ["\u{00B1} error"] : [])
    }
}

/// The table being edited as text: the whole grid, the header row and each column's alignment.
public struct TableDraft {
    public var header: Bool
    public var align: [Int]
    public var cells: [[String]]
    public var fromRow = "1", toRow: String
    public var fromCol = "1", toCol: String
    public var inRows = false

    public init(_ t: Table) {
        header = t.headerRow
        align = (0..<t.cols).map { t.alignOf($0) }
        cells = (0..<t.rows).map { r in (0..<t.cols).map { t.cellTextAt(r, $0) } }
        toRow = String(t.rows); toCol = String(t.cols)
    }

    public var rows: Int { cells.count }
    public var cols: Int { align.count }

    public mutating func addRow() { if rows < Table.MAX_LINES { cells.append(Array(repeating: "", count: cols)) } }
    public mutating func addCol() { if cols < Table.MAX_LINES { align.append(0); for i in cells.indices { cells[i].append("") } } }

    /// Puts `block` (rows of text from a spreadsheet) in at the top left, growing the grid to hold it.
    public mutating func paste(_ block: [[String]]) {
        while rows < min(block.count, Table.MAX_LINES) { addRow() }
        while cols < min(block.map(\.count).max() ?? 0, Table.MAX_LINES) { addCol() }
        for (r, line) in block.prefix(Table.MAX_LINES).enumerated() {
            for (c, v) in line.prefix(Table.MAX_LINES).enumerated() { cells[r][c] = v }
        }
    }

    /// The grid as tab-separated text, for a spreadsheet.
    public var text: String {
        cells.map { r in r.map { $0.replacingOccurrences(of: "\t", with: " ").replacingOccurrences(of: "\n", with: " ") }.joined(separator: "\t") }
            .joined(separator: "\n")
    }

    /// The block of cells named by the four numbers (counted from 1) as (row, col, rows, cols) from 0, or nil if they are not a block of at least 2 by 2.
    public func block() -> (row: Int, col: Int, rows: Int, cols: Int)? {
        func n(_ s: String) -> Int? { Int(s.trimmingCharacters(in: .whitespaces)) }
        guard let r0 = n(fromRow), let r1 = n(toRow), let c0 = n(fromCol), let c1 = n(toCol) else { return nil }
        if r0 < 1 || c0 < 1 || r1 > rows || c1 > cols || r1 - r0 < 1 || c1 - c0 < 1 { return nil }
        return (r0 - 1, c0 - 1, r1 - r0 + 1, c1 - c0 + 1)
    }
}
