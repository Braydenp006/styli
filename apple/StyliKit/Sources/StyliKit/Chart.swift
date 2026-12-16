// Ported from Chart.kt (the types before `object ChartMaths`; ChartMaths is in ChartMaths.swift).

import Foundation

/// The kinds of chart. Raw values are Kotlin's ordinals, which the ink format stores.
public enum ChartKind: Int, CaseIterable, Hashable {
    case bar, line, pie, area, donut, radar, polar, funnel, waterfall, combo, gauge, sparkline, candlestick, scatter, bubble, histogram, boxplot, heatmap, treemap, gantt, sankey, sunburst, timeline, calendar, function, map
}

/// Where a chart's legend goes. Bottom is the default. Raw values are Kotlin's ordinals, which the ink format stores.
public enum LegendPos: Int, CaseIterable, Hashable { case bottom, top, left, right }

/// How a line (or the top of an area) joins its points. Raw values are Kotlin's ordinals.
public enum Curve: Int, CaseIterable, Hashable { case straight, smooth, step }

/// One series: a name, a colour (0xAARRGGBB) and one value per category, in thousandths (12.5 is 12500). [missing] are
/// the categories it has no value for. In a combo chart [kind] says how it is drawn (bar, line or area) and [secondary]
/// puts it on the second axis; [trendline] draws a straight line of best fit through it.
public struct ChartSeries: Hashable {
    // var so a copy can change one field, as Kotlin's copy() does; the struct is still a value
    public var name: String
    public var color: UInt32
    public var values: [Int]
    public var missing: Set<Int>
    public var kind: ChartKind
    public var secondary: Bool
    public var trendline: Bool
    public var xs: [Int]
    public var sizes: [Int]
    public var errors: [Int]
    public var expr: String

    public init(
        _ name: String, _ color: UInt32, _ values: [Int], missing: Set<Int> = [],
        kind: ChartKind = .bar, secondary: Bool = false, trendline: Bool = false,
        xs: [Int] = [], sizes: [Int] = [],
        errors: [Int] = [], expr: String = ""
    ) {
        self.name = name; self.color = color; self.values = values; self.missing = missing
        self.kind = kind; self.secondary = secondary; self.trendline = trendline
        self.xs = xs; self.sizes = sizes; self.errors = errors; self.expr = expr
    }

    /// Error bars: how far value [i] could be out either way, or null for none.
    public func errAt(_ i: Int) -> Double? {
        if missing.contains(i) || !errors.indices.contains(i) { return nil }
        let v = Double(errors[i]) / 1000.0
        return v > 0.0 ? v : nil
    }

    /// Scatter and bubble: where point [i] is along the bottom, or null if it has none (or no value).
    public func xAt(_ i: Int) -> Double? { missing.contains(i) || !xs.indices.contains(i) ? nil : Double(xs[i]) / 1000.0 }

    /// Bubble: the size of point [i], or null.
    public func sizeAt(_ i: Int) -> Double? { missing.contains(i) || !sizes.indices.contains(i) ? nil : Double(sizes[i]) / 1000.0 }

    /// The value in category [i] as a number, or null if it has none.
    public func at(_ i: Int) -> Double? { missing.contains(i) || !values.indices.contains(i) ? nil : Double(values[i]) / 1000.0 }
}

/// Where a chart's data came from, if it follows a table (see the format): a block of the table's cells.
public struct ChartSource: Hashable {
    public var table: String
    public var row: Int
    public var col: Int
    public var rows: Int
    public var cols: Int
    public var seriesInRows: Bool

    public init(_ table: String, _ row: Int, _ col: Int, _ rows: Int, _ cols: Int, _ seriesInRows: Bool) {
        self.table = table; self.row = row; self.col = col; self.rows = rows; self.cols = cols; self.seriesInRows = seriesInRows
    }

    /// Kotlin's data-class `copy`: a new source with the fields given changed.
    public func copy(table: String? = nil, row: Int? = nil, col: Int? = nil, rows: Int? = nil, cols: Int? = nil, seriesInRows: Bool? = nil) -> ChartSource {
        ChartSource(table ?? self.table, row ?? self.row, col ?? self.col, rows ?? self.rows, cols ?? self.cols, seriesInRows ?? self.seriesInRows)
    }
}

/// A chart on a page, drawn from its data. Like a shape it is one whole object (box, angle, data, look) that never
/// changes once made; an edit makes a copy. The box is in page units, turned by [angle] radians about its top left
/// corner. A [fontSize] of zero means "a size that suits the box" (see [textSize]). The options that only some kinds
/// use ([horizontal], [percent], [curve], [hideMarkers], [hole], [filled], [threeD], [totals], [showValues], the gauge
/// range, [pyramid]) are ignored by the others.
public struct Chart: Hashable {
    // var so a copy can change one field, as Kotlin's copy() does; the struct is still a value
    public var id: String
    public var kind: ChartKind
    public var x: Float
    public var y: Float
    public var width: Float
    public var height: Float
    public var title: String
    public var categories: [String]
    public var series: [ChartSeries]
    public var xLabel: String
    public var yLabel: String
    public var angle: Float
    public var hideLegend: Bool
    public var hideGrid: Bool
    public var stacked: Bool
    public var textColor: UInt32
    public var fontSize: Float
    public var source: ChartSource?
    public var horizontal: Bool
    public var percent: Bool
    public var curve: Curve
    public var hideMarkers: Bool
    public var hole: Int
    public var filled: Bool
    public var threeD: Bool
    public var totals: Set<Int>
    public var showValues: Bool
    public var gaugeMin: Int
    public var gaugeMax: Int
    public var pyramid: Bool
    public var dateAxis: Bool
    public var groups: [String]
    public var bins: Int
    public var binWidth: Int
    public var hideOutliers: Bool
    public var showMean: Bool
    public var marker: Int
    public var heatLow: UInt32
    public var heatHigh: UInt32
    public var xMin: Int
    public var xMax: Int
    public var yMin: Int
    public var yMax: Int
    public var legendPos: LegendPos
    /// Map charts: which map ("world", "canada" or "usa"; empty means the world).
    public var map: String

    public init(
        _ id: String,
        _ kind: ChartKind,
        _ x: Float,
        _ y: Float,
        _ width: Float,
        _ height: Float,
        title: String = "",
        categories: [String] = [],
        series: [ChartSeries] = [],
        xLabel: String = "",
        yLabel: String = "",
        angle: Float = 0,
        hideLegend: Bool = false,
        hideGrid: Bool = false,
        stacked: Bool = false,
        textColor: UInt32 = 0,
        fontSize: Float = 0,
        source: ChartSource? = nil,
        horizontal: Bool = false,
        percent: Bool = false,
        curve: Curve = .straight,
        hideMarkers: Bool = false,
        hole: Int = 0,
        filled: Bool = false,
        threeD: Bool = false,
        totals: Set<Int> = [],
        showValues: Bool = false,
        gaugeMin: Int = 0,
        gaugeMax: Int = 0,
        pyramid: Bool = false,
        dateAxis: Bool = false,
        groups: [String] = [],
        bins: Int = 0,
        binWidth: Int = 0,
        hideOutliers: Bool = false,
        showMean: Bool = false,
        marker: Int = 0,
        heatLow: UInt32 = 0,
        heatHigh: UInt32 = 0,
        xMin: Int = 0,
        xMax: Int = 0,
        yMin: Int = 0,
        yMax: Int = 0,
        legendPos: LegendPos = .bottom,
        map: String = ""
    ) {
        self.id = id; self.kind = kind; self.x = x; self.y = y; self.width = width; self.height = height
        self.title = title; self.categories = categories; self.series = series; self.xLabel = xLabel; self.yLabel = yLabel
        self.angle = angle; self.hideLegend = hideLegend; self.hideGrid = hideGrid; self.stacked = stacked
        self.textColor = textColor; self.fontSize = fontSize; self.source = source; self.horizontal = horizontal
        self.percent = percent; self.curve = curve; self.hideMarkers = hideMarkers; self.hole = hole; self.filled = filled
        self.threeD = threeD; self.totals = totals; self.showValues = showValues; self.gaugeMin = gaugeMin
        self.gaugeMax = gaugeMax; self.pyramid = pyramid; self.dateAxis = dateAxis; self.groups = groups; self.bins = bins
        self.binWidth = binWidth; self.hideOutliers = hideOutliers; self.showMean = showMean; self.marker = marker
        self.heatLow = heatLow; self.heatHigh = heatHigh; self.xMin = xMin; self.xMax = xMax; self.yMin = yMin; self.yMax = yMax
        self.legendPos = legendPos; self.map = map
    }

    /// The base text size: [fontSize], or a twenty-fourth of the box's height.
    public var textSize: Float { fontSize > 0 ? fontSize : height / 24 }

    /// The donut's hole as a fraction of the radius.
    public var holeFraction: Double { Double((1...90).contains(hole) ? hole : 55) / 100.0 }

    /// The gauge's dial range (0 to 100 unless set sensibly).
    public var gaugeRange: (Double, Double) { gaugeMax > gaugeMin ? (Double(gaugeMin) / 1000.0, Double(gaugeMax) / 1000.0) : (0.0, 100.0) }

    // Kotlin's cos(Float) works in Double and rounds once, so the same is done here (cosf can differ in the last bit)
    public func toPage(_ lx: Float, _ ly: Float) -> (Float, Float) {
        let c = Float(cos(Double(angle))); let s = Float(sin(Double(angle)))
        return (x + lx * c - ly * s, y + lx * s + ly * c)
    }

    public func toLocal(_ px: Float, _ py: Float) -> (Float, Float) {
        let c = Float(cos(Double(angle))); let s = Float(sin(Double(angle)))
        let dx = px - x; let dy = py - y
        return (dx * c + dy * s, -dx * s + dy * c)
    }

    public func contains(_ px: Float, _ py: Float) -> Bool {
        let (lx, ly) = toLocal(px, py)
        return lx >= 0 && lx <= width && ly >= 0 && ly <= height
    }

    public func corners() -> [(Float, Float)] { [toPage(0, 0), toPage(width, 0), toPage(width, height), toPage(0, height)] }

    /// The chart after a move, resize or turn by [map] (a move, a uniform scale and a turn, as the lasso makes); its text grows with it.
    public func moved(_ map: Affine) -> Chart {
        let scale = Float(sqrt(abs(map.a * map.d - map.b * map.c)))
        let turn = Float(atan2(map.b, map.a))
        var m = self
        m.x = map.x(x, y); m.y = map.y(x, y); m.width = width * scale; m.height = height * scale; m.angle = angle + turn; m.fontSize = fontSize * scale
        return m
    }

    /// The chart stretched by dragging its corner [corner] (0 top left, 1 top right, 2 bottom left, 3 bottom right) to
    /// the page point [px], [py]; the opposite corner stays put. Unlike [moved] the width and height change on their
    /// own and the text keeps its size, so a chart can be made wider without its words growing. No smaller than
    /// [minW] by [minH].
    public func stretched(_ corner: Int, _ px: Float, _ py: Float, _ minW: Float, _ minH: Float) -> Chart {
        let left = corner == 0 || corner == 2; let top = corner == 0 || corner == 1
        let ax: Float = left ? width : 0; let ay: Float = top ? height : 0 // the corner that stays put, in the chart's frame
        let (lx, ly) = toLocal(px, py)
        let w = max(minW, left ? ax - lx : lx - ax)
        let h = max(minH, top ? ay - ly : ly - ay)
        let nl: Float = left ? ax - w : 0; let nt: Float = top ? ay - h : 0 // the new top left, in the old frame
        let (nx, ny) = toPage(nl, nt)
        var m = self
        m.x = nx; m.y = ny; m.width = w; m.height = h; m.fontSize = fontSize > 0 ? fontSize : textSize
        return m
    }

    /// How series [s] is drawn: its own kind in a combo, otherwise what the chart is.
    public func kindOf(_ s: ChartSeries) -> ChartKind { kind == .combo ? s.kind : kind }

    /// Series palette, mirrored from chart-1..8 (light) in design/tokens.json.
    public static let PALETTE: [UInt32] = [0xFFC88A1E, 0xFF2F638E, 0xFFB34B3A, 0xFF3F7A52, 0xFF6F4A84, 0xFF2D7C7B, 0xFF9A5B2C, 0xFF6E6558]

    /// The colour for series (or pie slice) number [i] when none was chosen.
    public static func colourFor(_ i: Int) -> UInt32 { PALETTE[i % PALETTE.count] }

    /// Rising and falling (waterfall steps, candles), and totals (chart-4, chart-3, chart-2).
    public static let UP: UInt32 = 0xFF3F7A52
    public static let DOWN: UInt32 = 0xFFB34B3A
    public static let TOTAL: UInt32 = 0xFF2F638E
}
