// Ported from Chart.kt (`object ChartMaths` and what follows it).

import Foundation

/// Kotlin's Double.toInt(): cuts towards zero, NaN is 0, and it clamps to the 32-bit range.
fileprivate func kInt(_ d: Double) -> Int {
    if d.isNaN { return 0 }
    if d >= Double(Int32.max) { return Int(Int32.max) }
    if d <= Double(Int32.min) { return Int(Int32.min) }
    return Int(d)
}

/// Kotlin's Double.toLong(): cuts towards zero, NaN is 0, and it clamps to the 64-bit range.
fileprivate func kLong(_ d: Double) -> Int {
    if d.isNaN { return 0 }
    if d >= 9.223372036854775807e18 { return Int.max }
    if d <= -9.223372036854775808e18 { return Int.min }
    return Int(d)
}

/// Kotlin's Long.toInt(): keeps the low 32 bits.
fileprivate func kLongToInt(_ l: Int) -> Int { Int(Int32(truncatingIfNeeded: l)) }

fileprivate extension Array {
    /// Kotlin's sortedBy / sortedByDescending: a stable sort (equal keys keep their order), which Swift's sort does not promise.
    func stableSorted<K: Comparable>(descending: Bool = false, by key: (Element) -> K) -> [Element] {
        let keyed: [(Int, Element, K)] = enumerated().map { ($0.offset, $0.element, key($0.element)) }
        let sorted = keyed.sorted { (a: (Int, Element, K), b: (Int, Element, K)) -> Bool in
            if a.2 == b.2 { return a.0 < b.0 }
            return descending ? a.2 > b.2 : a.2 < b.2
        }
        return sorted.map { $0.1 }
    }
}

fileprivate extension Array where Element: Hashable {
    /// Kotlin's distinct(): the first of each, in order.
    func distinctInOrder() -> [Element] {
        var seen = Set<Element>()
        return filter { seen.insert($0).inserted }
    }
}

/// Kotlin's groupBy, which keeps the keys in the order they first appear (a Swift Dictionary does not).
fileprivate func groupByInOrder<T, K: Hashable>(_ items: [T], _ key: (T) -> K) -> (keys: [K], groups: [K: [T]]) {
    var keys: [K] = []
    var groups: [K: [T]] = [:]
    for it in items {
        let k = key(it)
        if groups[k] == nil { keys.append(k); groups[k] = [] }
        groups[k]!.append(it)
    }
    return (keys, groups)
}

// ---- days (java.time.LocalDate in the Kotlin code): proleptic Gregorian, day 0 is 1970-01-01 ----

/// The year, month (1 to 12) and day of the month of day number [z] (Howard Hinnant's civil_from_days, as LocalDate.ofEpochDay).
fileprivate func civil(_ z0: Int) -> (year: Int, month: Int, day: Int) {
    let z = z0 + 719468
    let era = (z >= 0 ? z : z - 146096) / 146097
    let doe = z - era * 146097
    let yoe = (doe - doe / 1460 + doe / 36524 - doe / 146096) / 365
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100)
    let mp = (5 * doy + 2) / 153
    let d = doy - (153 * mp + 2) / 5 + 1
    let m = mp < 10 ? mp + 3 : mp - 9
    return (yoe + era * 400 + (m <= 2 ? 1 : 0), m, d)
}

/// The day number of a date (days_from_civil).
fileprivate func epochDay(_ y0: Int, _ m: Int, _ d: Int) -> Int {
    let y = m <= 2 ? y0 - 1 : y0
    let era = (y >= 0 ? y : y - 399) / 400
    let yoe = y - era * 400
    let doy = (153 * (m > 2 ? m - 3 : m + 9) + 2) / 5 + d - 1
    let doe = yoe * 365 + yoe / 4 - yoe / 100 + doy
    return era * 146097 + doe - 719468
}

fileprivate let monthNames = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"]

/// Kotlin's Double.toString() for the numbers ChartMaths.format makes: Java writes 1e7 and up (and below 1e-3) as "1.5E7".
// shortcut: only the "E" form for big and tiny numbers is copied, digits come from Swift's shortest form (the same as JDK 19+), upgrade if older JDK digits matter
fileprivate func javaString(_ v: Double) -> String {
    let a = abs(v)
    if !v.isFinite || a == 0 || (a >= 1e-3 && a < 1e7) {
        let s = "\(v)"
        return s.contains(".") || s.contains("e") || !v.isFinite ? s : s + ".0"
    }
    // the shortest digits and the power of ten, from Swift's own form ("1.2345e-05", "12345678.5" or "1e+16")
    let s = "\(a)"
    let parts = s.split(separator: "e")
    var mant = String(parts[0])
    var exp = parts.count > 1 ? Int(parts[1].replacingOccurrences(of: "+", with: ""))! : 0
    let dot = mant.firstIndex(of: ".").map { mant.distance(from: mant.startIndex, to: $0) } ?? mant.count
    mant = mant.replacingOccurrences(of: ".", with: "")
    let lead = mant.prefix { $0 == "0" }.count
    exp += dot - 1 - lead
    var digits = String(mant.dropFirst(lead))
    while digits.count > 1 && digits.hasSuffix("0") { digits.removeLast() }
    let frac = digits.count > 1 ? String(digits.dropFirst()) : "0"
    return (v < 0 ? "-" : "") + String(digits.first!) + "." + frac + "E" + String(exp)
}

/// The numbers behind drawing a chart: axis scales, where bars, points, slices and the rest go. No Android, so it is tested on the JVM.
public enum ChartMaths {
    /// An axis from [lo] to [hi] in steps of [step].
    public struct Scale: Hashable {
        public let lo: Double
        public let hi: Double
        public let step: Double

        public init(_ lo: Double, _ hi: Double, _ step: Double) { self.lo = lo; self.hi = hi; self.step = step }

        public var ticks: [Double] { stride(from: 0, through: kLongToInt(((hi - lo) / step).roundToLong()), by: 1).map { lo + Double($0) * step } }
        public func fraction(_ v: Double) -> Double { hi == lo ? 0.0 : (v - lo) / (hi - lo) }
    }

    /// The "nice" number at or above [x]: 1, 2, 5 or 10 times a power of ten.
    private static func nice(_ x: Double) -> Double {
        let e = floor(log10(x))
        let f = x / pow(10.0, e)
        return (f <= 1.0 ? 1.0 : f <= 2.0 ? 2.0 : f <= 5.0 ? 5.0 : 10.0) * pow(10.0, e)
    }

    /// A scale that covers [min] to [max] with round steps and about [maxTicks] marks; [zero] makes it include zero (bars do).
    public static func niceScale(_ min: Double, _ max: Double, maxTicks: Int = 6, zero: Bool = true) -> Scale {
        var lo = zero ? Swift.min(min, 0.0) : min
        var hi = zero ? Swift.max(max, 0.0) : max
        if hi - lo < 1e-12 { lo -= 1.0; hi += 1.0 } // all the same number (or none): a scale with room round it
        let step = nice((hi - lo) / Double(Swift.max(1, maxTicks - 1)))
        return Scale(floor(lo / step + 1e-9) * step, ceil(hi / step - 1e-9) * step, step)
    }

    /// Kinds drawn against a value axis (with numbers down one side and category names along the other).
    public static func hasAxes(_ k: ChartKind) -> Bool { k != .pie && k != .donut && k != .radar && k != .polar && k != .funnel && k != .gauge && k != .sparkline && k != .treemap && k != .sankey && k != .sunburst && k != .calendar && k != .map }

    /// The chart as its values are drawn: a 100% stack turns each category's values into shares of 100, and a population
    /// pyramid puts the first series to the left of zero. Everything else is as it was.
    public static func effective(_ c: Chart) -> Chart {
        var e = c
        if c.percent && (c.kind == .bar || c.kind == .area) {
            let n = c.categories.count
            let totals = (0..<n).map { i in c.series.reduce(0.0) { acc, s in acc + (s.at(i).map { abs($0) } ?? 0.0) } }
            e.stacked = true
            e.series = c.series.map { s in
                var t = s
                t.values = (0..<n).map { i in totals[i] == 0.0 ? 0 : ((s.at(i) ?? 0.0) / totals[i] * 100000.0).roundToLong() }
                return t
            }
        }
        if c.pyramid && c.kind == .bar {
            e.horizontal = true
            e.stacked = true
            e.series = e.series.enumerated().map { i, s in
                var t = s
                t.values = i == 0 ? s.values.map { -abs($0) } : s.values.map { abs($0) }
                return t
            }
        }
        return e
    }

    private static func stackable(_ c: Chart, _ s: ChartSeries) -> Bool {
        c.stacked && (c.kindOf(s) == .bar || c.kindOf(s) == .area) &&
            !(c.kind == .combo && c.series.contains { $0.kind == .area } && c.series.contains { $0.kind == .bar })
    }

    /// The running totals of a waterfall: for each category the level before and after it (a total starts at zero and ends at the running level).
    public static func waterfallLevels(_ c: Chart) -> [(Double, Double)] {
        guard let s = c.series.first else { return [] }
        var run = 0.0
        return (0..<c.categories.count).map { i -> (Double, Double) in
            if c.totals.contains(i) { return (0.0, run) }
            let from = run; run += s.at(i) ?? 0.0; return (from, run)
        }
    }

    /// The smallest and largest value the (primary or [secondary]) axis must show. Null if there is no value at all.
    public static func valueRange(_ c0: Chart, secondary: Bool = false) -> (Double, Double)? {
        let c = effective(c0)
        let n = c.categories.count
        if c.kind == .waterfall {
            let lv = waterfallLevels(c)
            return lv.isEmpty ? nil : (min(0.0, lv.map { min($0.0, $0.1) }.min()!), max(0.0, lv.map { max($0.0, $0.1) }.max()!))
        }
        let ser = c.series.filter { c.kind != .combo || $0.secondary == secondary }
        var lo = Double.greatestFiniteMagnitude; var hi = -Double.greatestFiniteMagnitude; var any = false
        for i in 0..<n {
            var pos = 0.0; var neg = 0.0; var stack = false
            for s in ser {
                guard let v = s.at(i) else { continue }
                any = true
                if stackable(c, s) { stack = true; if v >= 0 { pos += v } else { neg += v } } else { let e = s.errAt(i) ?? 0.0; lo = min(lo, v - e); hi = max(hi, v + e) }
            }
            if stack { lo = min(lo, min(neg, 0.0)); hi = max(hi, max(pos, 0.0)) }
        }
        return any ? (lo, hi) : nil
    }

    /// The axis for [c] (bars, areas and waterfalls always include zero, lines need not); a 100% stack runs 0 to 100.
    public static func scaleFor(_ c: Chart, secondary: Bool = false) -> Scale {
        if c.percent && (c.kind == .bar || c.kind == .area) { return niceScale(0.0, 100.0) }
        let (lo, hi) = valueRange(c, secondary: secondary) ?? (0.0, 1.0)
        let zero: Bool
        switch c.kind {
        case .bar, .area, .waterfall: zero = true
        case .combo: zero = true // both axes start at zero, so a line is not made to look bigger than it is
        default: zero = false
        }
        return niceScale(lo, hi, zero: zero)
    }

    /// Where things sit inside the chart's box, in its own frame (origin at the box's top left).
    /// [legendSide] says the legend is a column beside the plot (left or right), not a row; [slant] is the room below
    /// the plot for category names written on a slant, zero when they fit flat.
    public struct Layout {
        public let plot: Box
        public let title: Box?
        public let legend: Box?
        public let xLabel: Box?
        public let yLabel: Box?
        public let legendSide: Bool
        public let slant: Double

        public init(_ plot: Box, _ title: Box?, _ legend: Box?, _ xLabel: Box?, _ yLabel: Box?, _ legendSide: Bool = false, _ slant: Double = 0.0) {
            self.plot = plot; self.title = title; self.legend = legend; self.xLabel = xLabel; self.yLabel = yLabel
            self.legendSide = legendSide; self.slant = slant
        }
    }

    /// The widest a name in a legend row may be so that all of them fit in [room], each also taking [extra] for its
    /// swatch and gaps: the long names are cut to one length and the short ones stay whole. Never below [least] (with
    /// too many names for that, the ones that do not fit are left off). Infinite when they all fit whole.
    public static func legendCap(_ widths: [Double], _ room: Double, _ extra: Double, _ least: Double) -> Double {
        if widths.isEmpty || widths.reduce(0.0, { $0 + $1 + extra }) <= room { return Double.infinity }
        let sorted = widths.sorted()
        var used = 0.0 // the names shorter than the cap, whole
        for (i, w) in sorted.enumerated() {
            let cap = (room - used - Double(sorted.count) * extra) / Double(sorted.count - i)
            if cap <= w { return max(cap, least) }
            used += w
        }
        return max(sorted.last!, least)
    }

    /// Kotlin's codePointCount: the characters of [s] as Unicode counts them (a surrogate pair is one).
    private static func runes(_ s: String) -> Int { s.unicodeScalars.count }

    /// Whether [c] shows a legend: names for the kinds that list them, a colour ramp for a map.
    public static func hasLegend(_ c: Chart) -> Bool { !c.hideLegend && (!legendNames(c).isEmpty || c.kind == .map) }

    /// How wide a legend beside the plot is: enough for the longest name (a guess from its length, the same as the
    /// core's, so both draw it alike), but no more than three tenths of the chart.
    public static func legendWidth(_ c: Chart, w w0: Double? = nil) -> Double {
        let w = w0 ?? Double(c.width)
        let f = Double(c.textSize)
        if c.kind == .map { return min(w * 0.3, f * 5.5) }
        let longest = max(1, legendNames(c).map(runes).max() ?? 1)
        return min(w * 0.3, Double(longest) * f * 0.5 + f * 2.6)
    }

    /// How wide the names down the side of sideways bars, a Gantt chart or a heatmap may be.
    public static func sideRoom(_ c: Chart, w w0: Double? = nil) -> Double {
        let w = w0 ?? Double(c.width)
        let f = Double(c.textSize)
        let longest = max(1, c.categories.map(runes).max() ?? 1)
        return min(w * 0.3, Double(longest) * f * 0.5 + f * 0.6)
    }

    /// Whether the category names go along the bottom, one under each slot (the kinds drawn upright against an axis).
    public static func namesUnder(_ c: Chart) -> Bool {
        switch c.kind {
        case .bar: return !c.horizontal && !c.pyramid
        case .line, .area, .waterfall, .combo, .candlestick: return true
        default: return false
        }
    }

    /// The names the legend lists (empty for the kinds that have none).
    public static func legendNames(_ c: Chart) -> [String] {
        switch c.kind {
        case .pie, .donut, .polar, .funnel: return c.categories
        case .gauge, .waterfall, .candlestick, .sparkline, .histogram, .boxplot, .heatmap, .gantt, .sankey, .sunburst, .timeline, .calendar, .map: return []
        case .treemap: return c.groups.filter { !isBlank($0) }.distinctInOrder()
        default: return c.series.map { $0.name }
        }
    }

    /// Kotlin's isBlank(): empty or only whitespace.
    private static func isBlank(_ s: String) -> Bool { s.allSatisfy { $0.isWhitespace } }

    /// Lays the parts out for a box of [w] by [h]: a title on top, the legend where it was put (underneath unless said
    /// otherwise), the axis labels, numbers down the side and category names underneath (on a slant when they would
    /// not fit flat). The core lays charts out the same way, number for number.
    /// (A nil [w] or [h] is the chart's own width or height, Kotlin's default.)
    public static func layout(_ c: Chart, w w0: Double? = nil, h h0: Double? = nil) -> Layout {
        let w = w0 ?? Double(c.width); let h = h0 ?? Double(c.height)
        let f = Double(c.textSize)
        let pad = f * 0.6
        let d3 = c.threeD ? f * 0.9 : 0.0 // room for the depth drawn up and to the right
        if c.kind == .sparkline { return Layout(Box(pad, pad + d3, max(pad + 1, w - pad - d3), max(pad + 1, h - pad)), nil, nil, nil, nil) }
        var top = pad; var bottom = h - pad; var left = pad; var right = w - pad
        var title: Box? = nil
        if !isBlank(c.title) { title = Box(pad, top, right, top + f * 1.8); top += f * 2.0 }
        var legend: Box? = nil
        var side = false
        var legL = 0.0
        if hasLegend(c) {
            switch c.legendPos {
            case .top: legend = Box(pad, top, right, top + f * 1.6); top += f * 1.9
            case .left: side = true; legL = left; left += legendWidth(c, w: w) + f * 0.6
            case .right: side = true; right -= legendWidth(c, w: w); legL = right; right -= f * 0.6
            case .bottom: legend = Box(pad, bottom - f * 1.6, right, bottom); bottom -= f * 1.9
            }
        }
        let axes = hasAxes(c.kind)
        var xLabel: Box? = nil
        if axes && !isBlank(c.xLabel) { xLabel = Box(left, bottom - f * 1.4, right, bottom); bottom -= f * 1.6 }
        var yLabel: Box? = nil
        if axes && !isBlank(c.yLabel) { yLabel = Box(left, top, left + f * 1.4, bottom); left += f * 1.6 }
        if c.threeD && (axes || c.kind == .radar || c.kind == .funnel || c.kind == .treemap || c.kind == .sankey || c.kind == .calendar || c.kind == .map) { top += d3; right -= d3 }
        var slant = 0.0
        if axes {
            let sideBars = (c.horizontal && c.kind == .bar) || c.kind == .gantt || c.kind == .heatmap
            left += c.kind == .timeline ? 0.0 : sideBars ? sideRoom(c, w: w) : f * 3.6
            if c.kind == .combo && c.series.contains(where: { $0.secondary }) { right -= f * 3.6 }
            var under = f * 1.6 // the category names (or, for sideways bars, the numbers) underneath
            let n = c.categories.count
            if namesUnder(c) && n > 1 {
                // About how wide the longest name is (a guess from its length, so the tablet and the core agree), against its slot.
                let wide = Double(c.categories.map(runes).max() ?? 0) * f * 0.8 * 0.55
                if wide > (right - left) / Double(n) * 0.95 {
                    let room = min(h * 0.3, wide * 0.71 + f * 0.9)
                    if room > under { slant = room; under = room }
                }
            }
            bottom -= under
        }
        let plot = Box(left, top, max(left + 1.0, right), max(top + 1.0, bottom))
        if side { legend = Box(legL, plot.t, legL + legendWidth(c, w: w), plot.b) }
        return Layout(plot, title, legend, xLabel, yLabel, side, slant)
    }

    /// y in the box's frame for the value [v] on [scale], with the plot [p] (higher values are further up).
    public static func yOf(_ p: Box, _ scale: Scale, _ v: Double) -> Double { p.b - scale.fraction(v) * (p.b - p.t) }

    /// x for the value [v] when the value axis runs sideways.
    public static func xOf(_ p: Box, _ scale: Scale, _ v: Double) -> Double { p.l + scale.fraction(v) * (p.r - p.l) }

    /// For each series and category, the bar's box in the chart's frame (null where the series has no value or is not a bar).
    /// Side by side, or stacked from zero (negatives down, or to the left); sideways bars put the first category at the top.
    /// A combo's bars on the second axis use [scale2] (nil is [scale], Kotlin's default).
    public static func bars(_ c0: Chart, _ p: Box, _ scale: Scale, scale2 scale2o: Scale? = nil) -> [[Box?]] {
        let scale2 = scale2o ?? scale
        let c = effective(c0)
        let n = c.categories.count
        let m = c.series.count
        var out = [[Box?]](repeating: [Box?](repeating: nil, count: n), count: m)
        let barIdx = (0..<m).filter { c.kindOf(c.series[$0]) == .bar }
        if n == 0 || barIdx.isEmpty { return out }
        let side = c.horizontal && c.kind == .bar
        let slot = (side ? p.b - p.t : p.r - p.l) / Double(n)
        let inner = slot * 0.8
        let stack = c.stacked && !(c.kind == .combo && c.series.contains { $0.kind == .area })
        func pos(_ sc: Scale, _ v: Double) -> Double { side ? xOf(p, sc, v) : yOf(p, sc, v) }
        func rect(_ a0: Double, _ a1: Double, _ va: Double, _ vb: Double) -> Box {
            side ? Box(min(va, vb), a0, max(va, vb), a1) : Box(a0, min(va, vb), a1, max(va, vb))
        }
        for i in 0..<n {
            let start = (side ? p.t : p.l) + slot * Double(i) + (slot - inner) / 2
            var posSum = 0.0; var negSum = 0.0
            for (k, j) in barIdx.enumerated() {
                let s = c.series[j]
                let sc = s.secondary ? scale2 : scale
                guard let v = s.at(i) else { continue }
                if stack {
                    let from = v >= 0 ? posSum : negSum
                    let to = from + v
                    if v >= 0 { posSum = to } else { negSum = to }
                    out[j][i] = rect(start, start + inner, pos(sc, from), pos(sc, to))
                } else {
                    let w = inner / Double(barIdx.count)
                    out[j][i] = rect(start + w * Double(k), start + w * Double(k + 1), pos(sc, 0.0), pos(sc, v))
                }
            }
        }
        return out
    }

    /// One waterfall bar: its box, and whether it goes up, goes down or is a total.
    public struct StepBar: Hashable {
        public let box: Box
        public let kind: Int
        public let level: Double
        public init(_ box: Box, _ kind: Int, _ level: Double) { self.box = box; self.kind = kind; self.level = level }
        public static let UP = 0
        public static let DOWN = 1
        public static let TOTAL = 2
    }

    /// The waterfall's bars in category order: steps float from the running level, totals stand on zero.
    public static func waterfall(_ c: Chart, _ p: Box, _ scale: Scale) -> [StepBar] {
        let n = c.categories.count
        if n == 0 { return [] }
        let slot = (p.r - p.l) / Double(n)
        let inner = slot * 0.8
        let s = c.series.first
        return waterfallLevels(c).enumerated().map { i, lv in
            let (from, to) = lv
            let left = p.l + slot * Double(i) + (slot - inner) / 2
            let ya = yOf(p, scale, from); let yb = yOf(p, scale, to)
            let kind = c.totals.contains(i) ? StepBar.TOTAL : (s?.at(i) ?? 0.0) >= 0 ? StepBar.UP : StepBar.DOWN
            return StepBar(Box(left, min(ya, yb), left + inner, max(ya, yb)), kind, to)
        }
    }

    /// For each series, its point in every category (the middle of the slot, null where it has no value), in the chart's frame.
    public static func linePoints(_ c0: Chart, _ p: Box, _ scale: Scale, scale2 scale2o: Scale? = nil) -> [[(Double, Double)?]] {
        let scale2 = scale2o ?? scale
        let c = effective(c0)
        let n = c.categories.count
        let slot = n == 0 ? 0.0 : (p.r - p.l) / Double(n)
        return c.series.map { s in
            let sc = s.secondary ? scale2 : scale
            return (0..<n).map { i in s.at(i).map { (p.l + slot * (Double(i) + 0.5), yOf(p, sc, $0)) } }
        }
    }

    /// The shape of an area: its top edge and the edge it sits on, one point per category (null where there is none).
    public struct Band {
        public let top: [(Double, Double)?]
        public let bottom: [(Double, Double)?]
        public init(_ top: [(Double, Double)?], _ bottom: [(Double, Double)?]) { self.top = top; self.bottom = bottom }
    }

    /// For each series drawn as an area, its band: from zero, or stacked on the series below it. Other series get null.
    public static func areas(_ c0: Chart, _ p: Box, _ scale: Scale, scale2 scale2o: Scale? = nil) -> [Band?] {
        let scale2 = scale2o ?? scale
        let c = effective(c0)
        let n = c.categories.count
        let slot = n == 0 ? 0.0 : (p.r - p.l) / Double(n)
        let stack = c.stacked && c.series.filter { c.kindOf($0) == .area }.count > 0 && !(c.kind == .combo)
        var base = [Double](repeating: 0.0, count: n)
        return c.series.map { s -> Band? in
            if c.kindOf(s) != .area { return nil }
            let sc = s.secondary ? scale2 : scale
            var top: [(Double, Double)?] = []; var bottom: [(Double, Double)?] = []
            for i in 0..<n {
                let x = p.l + slot * (Double(i) + 0.5)
                let v = s.at(i)
                if stack {
                    let v0 = v ?? 0.0
                    bottom.append((x, yOf(p, sc, base[i]))); base[i] += v0; top.append((x, yOf(p, sc, base[i])))
                } else {
                    bottom.append(v == nil ? nil : (x, yOf(p, sc, 0.0))); top.append(v.map { (x, yOf(p, sc, $0)) })
                }
            }
            return Band(top, bottom)
        }
    }

    /// A cubic piece of a smooth curve.
    public struct Seg: Hashable {
        public let x0: Double, y0: Double, c1x: Double, c1y: Double, c2x: Double, c2y: Double, x1: Double, y1: Double
        public init(_ x0: Double, _ y0: Double, _ c1x: Double, _ c1y: Double, _ c2x: Double, _ c2y: Double, _ x1: Double, _ y1: Double) {
            self.x0 = x0; self.y0 = y0; self.c1x = c1x; self.c1y = c1y; self.c2x = c2x; self.c2y = c2y; self.x1 = x1; self.y1 = y1
        }
    }

    /// A smooth curve through [pts] (Catmull-Rom, so it passes through every point and does not loop back on itself).
    public static func smooth(_ pts: [(Double, Double)]) -> [Seg] {
        stride(from: 0, to: pts.count - 1, by: 1).map { i in
            let p0 = pts[max(0, i - 1)]; let p1 = pts[i]; let p2 = pts[i + 1]; let p3 = pts[min(pts.count - 1, i + 2)]
            return Seg(p1.0, p1.1, p1.0 + (p2.0 - p0.0) / 6, p1.1 + (p2.1 - p0.1) / 6,
                       p2.0 - (p3.0 - p1.0) / 6, p2.1 - (p3.1 - p1.1) / 6, p2.0, p2.1)
        }
    }

    /// [pts] as a stepped line: across to the next x at the old height, then up or down.
    public static func steps(_ pts: [(Double, Double)]) -> [(Double, Double)] {
        pts.enumerated().flatMap { i, q in i == 0 ? [q] : [(q.0, pts[i - 1].1), q] }
    }

    /// The straight line of best fit through the series' values against the category numbers 0, 1, 2 ...: (slope, intercept). Null with fewer than two values.
    public static func trend(_ s: ChartSeries, _ n: Int) -> (Double, Double)? {
        var xs: [Double] = []; var ys: [Double] = []
        for i in 0..<max(0, n) { if let v = s.at(i) { xs.append(Double(i)); ys.append(v) } }
        if xs.count < 2 { return nil }
        let mx = average(xs); let my = average(ys)
        let sxx = xs.reduce(0.0) { $0 + ($1 - mx) * ($1 - mx) }
        if sxx == 0.0 { return nil }
        let slope = xs.indices.reduce(0.0) { $0 + (xs[$1] - mx) * (ys[$1] - my) } / sxx
        return (slope, my - slope * mx)
    }

    /// Kotlin's average(): the sum in order over the count.
    private static func average(_ v: [Double]) -> Double { v.reduce(0.0, +) / Double(v.count) }

    /// The two ends of the trendline of series [s] across the plot, in the chart's frame.
    public static func trendEnds(_ c: Chart, _ s: ChartSeries, _ p: Box, _ scale: Scale) -> ((Double, Double), (Double, Double))? {
        let n = c.categories.count
        guard let (m, b) = trend(s, n) else { return nil }
        let slot = (p.r - p.l) / Double(n)
        return ((p.l + slot * 0.5, yOf(p, scale, b)), (p.l + slot * (Double(n) - 0.5), yOf(p, scale, b + m * Double(n - 1))))
    }

    /// A candle: where its middle is, the open, close, high and low heights, and whether it closed at or above where it opened.
    public struct Candle: Hashable {
        public let x: Double, open: Double, high: Double, low: Double, close: Double, up: Bool, width: Double
        public init(_ x: Double, _ open: Double, _ high: Double, _ low: Double, _ close: Double, _ up: Bool, _ width: Double) {
            self.x = x; self.open = open; self.high = high; self.low = low; self.close = close; self.up = up; self.width = width
        }
    }

    /// The candles from the series in order open, high, low, close; a category missing any of the four has none.
    public static func candles(_ c: Chart, _ p: Box, _ scale: Scale) -> [Candle?] {
        let n = c.categories.count
        if c.series.count < 4 || n == 0 { return [Candle?](repeating: nil, count: n) }
        let slot = (p.r - p.l) / Double(n)
        return (0..<n).map { i in
            let v = (0...3).map { c.series[$0].at(i) }
            if v.contains(where: { $0 == nil }) { return nil }
            return Candle(p.l + slot * (Double(i) + 0.5), yOf(p, scale, v[0]!), yOf(p, scale, v[1]!), yOf(p, scale, v[2]!), yOf(p, scale, v[3]!), v[3]! >= v[0]!, slot * 0.5)
        }
    }

    /// A pie slice: the category it is, where it starts and how far it sweeps (radians clockwise from the top), and its share of the whole.
    public struct Slice: Hashable {
        public let index: Int, start: Double, sweep: Double, share: Double
        public init(_ index: Int, _ start: Double, _ sweep: Double, _ share: Double) { self.index = index; self.start = start; self.sweep = sweep; self.share = share }
    }

    /// The slices of the first series: only positive values count; blank and negative ones get no slice. Empty if the total is zero.
    public static func pie(_ c: Chart) -> [Slice] {
        guard let s = c.series.first else { return [] }
        let vals = (0..<c.categories.count).map { i -> Double in if let v = s.at(i), v > 0 { return v } else { return 0.0 } }
        let total = vals.reduce(0.0, +)
        if total <= 0.0 { return [] }
        var a = -Double.pi / 2
        return vals.enumerated().compactMap { i, v in
            if v <= 0.0 { return nil }
            let sl = Slice(i, a, v / total * 2 * Double.pi, v / total)
            a += sl.sweep
            return sl
        }
    }

    /// A polar-area wedge: category [index], its start and sweep (every wedge the same), and its radius as a fraction of the biggest.
    public struct Wedge: Hashable {
        public let index: Int, start: Double, sweep: Double, radius: Double
        public init(_ index: Int, _ start: Double, _ sweep: Double, _ radius: Double) { self.index = index; self.start = start; self.sweep = sweep; self.radius = radius }
    }

    public static func polar(_ c: Chart) -> [Wedge] {
        guard let s = c.series.first else { return [] }
        let n = c.categories.count
        if n == 0 { return [] }
        let big = (0..<n).map { s.at($0) ?? 0.0 }.max() ?? 0.0
        if big <= 0.0 { return [] }
        let sweep = 2 * Double.pi / Double(n)
        return (0..<n).map { i in Wedge(i, -Double.pi / 2 + sweep * Double(i), sweep, max(0.0, s.at(i) ?? 0.0) / big) }
    }

    /// A radar's points: for each series, a point on every category's spoke at the value's distance from the middle ([r] is the rim). Missing values sit at the middle.
    public static func radar(_ c: Chart, _ cx: Double, _ cy: Double, _ r: Double) -> (Scale, [[(Double, Double)]]) {
        let n = c.categories.count
        let (lo, hi) = valueRange(c) ?? (0.0, 1.0)
        let scale = niceScale(lo, hi, maxTicks: 5, zero: true)
        let pts = c.series.map { s in
            (0..<n).map { i -> (Double, Double) in
                let a = -Double.pi / 2 + 2 * Double.pi * Double(i) / Double(n)
                let d = r * scale.fraction(s.at(i) ?? scale.lo)
                return (cx + d * cos(a), cy + d * sin(a))
            }
        }
        return (scale, pts)
    }

    /// One funnel stage: its category, the vertical span, and its width at the top and the bottom (the next stage's width).
    public struct Stage: Hashable {
        public let index: Int, top: Double, bottom: Double, topW: Double, bottomW: Double
        public init(_ index: Int, _ top: Double, _ bottom: Double, _ topW: Double, _ bottomW: Double) {
            self.index = index; self.top = top; self.bottom = bottom; self.topW = topW; self.bottomW = bottomW
        }
    }

    public static func funnel(_ c: Chart, _ p: Box) -> [Stage] {
        guard let s = c.series.first else { return [] }
        let n = c.categories.count
        let vals = (0..<n).map { max(0.0, s.at($0) ?? 0.0) }
        let big = vals.max() ?? 0.0
        if n == 0 || big <= 0.0 { return [] }
        let w = p.r - p.l
        let h = (p.b - p.t) / Double(n)
        return vals.enumerated().map { i, v in
            let next = i + 1 < n ? vals[i + 1] : v * 0.7
            return Stage(i, p.t + h * Double(i), p.t + h * Double(i + 1) - h * 0.06, w * v / big, w * next / big)
        }
    }

    /// The gauge: the value, where it sits on the dial (0 to 1), and where the target is (null if there is none).
    public struct Dial: Hashable {
        public let value: Double, fraction: Double, target: Double?
        public init(_ value: Double, _ fraction: Double, _ target: Double?) { self.value = value; self.fraction = fraction; self.target = target }
    }

    public static func gauge(_ c: Chart) -> Dial? {
        guard let s = c.series.first else { return nil }
        guard let v = s.at(0) else { return nil }
        let (lo, hi) = c.gaugeRange
        let f = { (x: Double) in ((x - lo) / (hi - lo)).coerceIn(0.0, 1.0) }
        return Dial(v, f(v), s.at(1).map(f))
    }

    /// A Pareto chart from [c]: the categories sorted biggest first, the first series as bars and a line of the running share (0 to 100%) on the second axis.
    public static func pareto(_ c: Chart) -> Chart {
        guard let s = c.series.first else { return c }
        let n = c.categories.count
        let order = Array(0..<n).stableSorted(descending: true) { s.at($0) ?? 0.0 }
        let sorted = order.map { s.at($0) ?? 0.0 }
        let total = sorted.reduce(0.0, +)
        var run = 0.0
        let cum = sorted.map { v -> Int in run += v; return total == 0.0 ? 0 : (run / total * 100000.0).roundToLong() }
        var bars = s
        bars.values = sorted.map { ($0 * 1000).roundToLong() }; bars.missing = []; bars.kind = .bar; bars.secondary = false
        var out = c
        out.kind = .combo
        out.categories = order.map { c.categories[$0] }
        out.series = [bars, ChartSeries("Running share (%)", Chart.colourFor(1), cum, kind: .line, secondary: true)]
        return out
    }

    // ---- scatter and bubble ----

    /// A point of a scatter or bubble chart in the chart's frame: where it is, how big it is drawn, and which point of its series it is.
    public struct Dot: Hashable {
        public let x: Double, y: Double, r: Double, index: Int
        public init(_ x: Double, _ y: Double, _ r: Double, _ index: Int) { self.x = x; self.y = y; self.r = r; self.index = index }
    }

    /// The scales along the bottom and up the side for the points (neither needs to include zero).
    public static func scatterScales(_ c: Chart) -> (Scale, Scale) {
        var xs: [Double] = []; var ys: [Double] = []
        for s in c.series { for i in s.values.indices { if let x = s.xAt(i), let y = s.at(i) { let e = s.errAt(i) ?? 0.0; xs.append(x); ys.append(y - e); ys.append(y + e) } } }
        if xs.isEmpty { return (niceScale(0.0, 1.0, zero: false), niceScale(0.0, 1.0, zero: false)) }
        // a little room round the points, so none sits on an axis
        func padded(_ v: [Double]) -> Scale { let d = v.max()! - v.min()!; let pad = d > 0 ? d * 0.08 : 1.0; return niceScale(v.min()! - pad, v.max()! + pad, zero: false) }
        return (padded(xs), padded(ys))
    }

    /// For each series, its points (null where one is incomplete). A bubble's radius follows the square root of its size, so the area follows the size.
    public static func dots(_ c: Chart, _ p: Box, _ sx: Scale, _ sy: Scale) -> [[Dot?]] {
        var big: Double? = nil
        if c.kind == .bubble, let m = c.series.flatMap({ s in s.values.indices.compactMap { s.sizeAt($0) } }).max(), m > 0 { big = m }
        let maxR = min(p.r - p.l, p.b - p.t) * 0.09
        return c.series.map { s in
            s.values.indices.map { i -> Dot? in
                guard let x = s.xAt(i), let y = s.at(i) else { return nil }
                let r = big == nil ? 0.0 : maxR * sqrt(max(0.0, s.sizeAt(i) ?? 0.0) / big!)
                return Dot(p.l + sx.fraction(x) * (p.r - p.l), yOf(p, sy, y), r, i)
            }
        }
    }

    /// The line of best fit through a series' points, y = slope * x + intercept, and how well it fits (r squared, 0 to 1). Null with fewer than two points or no spread along x.
    public static func trendXY(_ s: ChartSeries) -> (Double, Double, Double)? {
        let pts = s.values.indices.compactMap { i -> (Double, Double)? in if let x = s.xAt(i), let y = s.at(i) { return (x, y) } else { return nil } }
        if pts.count < 2 { return nil }
        let mx = average(pts.map { $0.0 }); let my = average(pts.map { $0.1 })
        let sxx = pts.reduce(0.0) { $0 + ($1.0 - mx) * ($1.0 - mx) }
        if sxx == 0.0 { return nil }
        let sxy = pts.reduce(0.0) { $0 + ($1.0 - mx) * ($1.1 - my) }
        let syy = pts.reduce(0.0) { $0 + ($1.1 - my) * ($1.1 - my) }
        let slope = sxy / sxx
        return (slope, my - slope * mx, syy == 0.0 ? 1.0 : sxy * sxy / (sxx * syy))
    }

    /// The two ends of a scatter series' trendline across the span of its own points.
    public static func trendXYEnds(_ s: ChartSeries, _ p: Box, _ sx: Scale, _ sy: Scale) -> ((Double, Double), (Double, Double))? {
        guard let (m, b, _) = trendXY(s) else { return nil }
        let xs = s.values.indices.compactMap { i in s.at(i) != nil ? s.xAt(i) : nil }
        let x0 = xs.min()!; let x1 = xs.max()!
        func pt(_ x: Double) -> (Double, Double) { (p.l + sx.fraction(x) * (p.r - p.l), yOf(p, sy, m * x + b)) }
        return (pt(x0), pt(x1))
    }

    // ---- histogram ----

    /// The bin edges (one more than the counts) and how many samples fall in each bin.
    public struct Hist {
        public let edges: [Double]
        public let counts: [Int]
        public init(_ edges: [Double], _ counts: [Int]) { self.edges = edges; self.counts = counts }
    }

    /// The first series' samples counted into equal bins: a set number, a set width, or (neither) about log2(n)+1 bins. The last bin includes the largest sample. Null with no samples.
    public static func histogram(_ c: Chart) -> Hist? {
        guard let s = c.series.first else { return nil }
        let v = s.values.indices.compactMap { s.at($0) }
        if v.isEmpty { return nil }
        let lo = v.min()!; let hi = v.max()!
        if hi == lo { return Hist([lo - 0.5, lo + 0.5], [v.count]) }
        let start: Double; let w: Double; let n: Int
        if c.binWidth > 0 {
            w = Double(c.binWidth) / 1000.0
            start = floor(lo / w) * w
            n = min(200, max(1, kInt(ceil((hi - start) / w - 1e-9))))
        } else if c.bins > 0 { // the number asked for: equal bins from the smallest sample to the largest
            n = c.bins.coerceIn(1, 200)
            start = lo
            w = (hi - lo) / Double(n)
        } else { // about log2(n)+1 bins, on round edges so the axis reads easily
            w = nice((hi - lo) / ceil(log2(Double(v.count)) + 1))
            start = floor(lo / w + 1e-9) * w
            n = min(200, max(1, kInt(ceil((hi - start) / w - 1e-9))))
        }
        var counts = [Int](repeating: 0, count: n)
        for x in v { counts[min(n - 1, kInt(floor((x - start) / w)).coerceAtLeast(0))] += 1 }
        return Hist((0..<(n + 1)).map { start + w * Double($0) }, counts)
    }

    // ---- box plot ----

    /// The numbers a box plot draws for one set of samples.
    public struct BoxStats: Hashable {
        public let n: Int, q1: Double, median: Double, q3: Double, lowWhisker: Double, highWhisker: Double, mean: Double, outliers: [Double]
        public init(_ n: Int, _ q1: Double, _ median: Double, _ q3: Double, _ lowWhisker: Double, _ highWhisker: Double, _ mean: Double, _ outliers: [Double]) {
            self.n = n; self.q1 = q1; self.median = median; self.q3 = q3; self.lowWhisker = lowWhisker; self.highWhisker = highWhisker; self.mean = mean; self.outliers = outliers
        }
    }

    /// The value at fraction [t] (0 to 1) of the way through the sorted samples, interpolating between neighbours.
    private static func quantile(_ sorted: [Double], _ t: Double) -> Double {
        let pos = t * Double(sorted.count - 1)
        let i = kInt(floor(pos))
        return i + 1 >= sorted.count ? sorted.last! : sorted[i] + (pos - Double(i)) * (sorted[i + 1] - sorted[i])
    }

    /// Quartiles by interpolation; whiskers reach the furthest sample within 1.5 box lengths of the box, the rest are outliers. Null with no samples.
    public static func boxStats(_ s: ChartSeries) -> BoxStats? {
        let v = s.values.indices.compactMap { s.at($0) }.sorted()
        if v.isEmpty { return nil }
        let q1 = quantile(v, 0.25); let q3 = quantile(v, 0.75)
        let fence = 1.5 * (q3 - q1)
        let inside = v.filter { $0 >= q1 - fence && $0 <= q3 + fence }
        return BoxStats(v.count, q1, quantile(v, 0.5), q3, inside.min()!, inside.max()!, average(v), v.filter { $0 < q1 - fence || $0 > q3 + fence })
    }

    /// The axis for a box plot: all the samples, outliers too.
    public static func boxScale(_ c: Chart) -> Scale {
        let all = c.series.flatMap { s in s.values.indices.compactMap { s.at($0) } }
        return all.isEmpty ? niceScale(0.0, 1.0, zero: false) : niceScale(all.min()!, all.max()!, zero: false)
    }

    /// One drawn box: its middle and width, and the heights of the whiskers, quartiles, median and mean, and each outlier.
    public struct BoxShape {
        public let x: Double, w: Double, low: Double, q1: Double, median: Double, q3: Double, high: Double, mean: Double, outliers: [Double]
        public init(_ x: Double, _ w: Double, _ low: Double, _ q1: Double, _ median: Double, _ q3: Double, _ high: Double, _ mean: Double, _ outliers: [Double]) {
            self.x = x; self.w = w; self.low = low; self.q1 = q1; self.median = median; self.q3 = q3; self.high = high; self.mean = mean; self.outliers = outliers
        }
    }

    public static func boxes(_ c: Chart, _ p: Box, _ scale: Scale) -> [BoxShape?] {
        let m = c.series.count
        if m == 0 { return [] }
        let slot = (p.r - p.l) / Double(m)
        return c.series.enumerated().map { j, s in
            guard let b = boxStats(s) else { return nil }
            return BoxShape(p.l + slot * (Double(j) + 0.5), slot * 0.4, yOf(p, scale, b.lowWhisker), yOf(p, scale, b.q1), yOf(p, scale, b.median), yOf(p, scale, b.q3),
                            yOf(p, scale, b.highWhisker), yOf(p, scale, b.mean), b.outliers.map { yOf(p, scale, $0) })
        }
    }

    // ---- heatmap ----

    private static let HEAT_LOW: UInt32 = 0xFFE3F2FD
    private static let HEAT_HIGH: UInt32 = 0xFF0D47A1

    /// The colour [t] (0 to 1) of the way from [a] to [b], channel by channel.
    public static func lerp(_ a: UInt32, _ b: UInt32, _ t: Double) -> UInt32 {
        func ch(_ sh: UInt32) -> UInt32 {
            let ca = Double((a >> sh) & 0xFF); let cb = Double((b >> sh) & 0xFF)
            return UInt32(truncatingIfNeeded: (ca + (cb - ca) * t.coerceIn(0.0, 1.0)).roundToLong())
        }
        return (ch(24) << 24) | (ch(16) << 16) | (ch(8) << 8) | ch(0)
    }

    public static func heatColour(_ c: Chart, _ t: Double) -> UInt32 {
        lerp(c.heatLow >> 24 == 0 ? HEAT_LOW : c.heatLow, c.heatHigh >> 24 == 0 ? HEAT_HIGH : c.heatHigh, t)
    }

    /// A heatmap cell: where it is, its value (null if blank) and how far along the colour ramp it is (0 to 1).
    public struct HeatCell {
        public let row: Int, col: Int, box: Box, value: Double?, t: Double
        public init(_ row: Int, _ col: Int, _ box: Box, _ value: Double?, _ t: Double) { self.row = row; self.col = col; self.box = box; self.value = value; self.t = t }
    }

    /// The cells: a row for each category, a column for each series, with the smallest value at one end of the ramp and the largest at the other.
    public static func heatCells(_ c: Chart, _ p: Box) -> [HeatCell] {
        let rows = c.categories.count; let cols = c.series.count
        if rows == 0 || cols == 0 { return [] }
        let all = c.series.flatMap { s in (0..<rows).compactMap { s.at($0) } }
        let lo = all.min() ?? 0.0; let hi = all.max() ?? 0.0
        let cw = (p.r - p.l) / Double(cols); let ch = (p.b - p.t) / Double(rows)
        let gap = min(cw, ch) * 0.04
        return (0..<rows).flatMap { r in (0..<cols).map { k -> HeatCell in
            let v = c.series[k].at(r)
            let box = Box(p.l + cw * Double(k) + gap, p.t + ch * Double(r) + gap, p.l + cw * Double(k + 1) - gap, p.t + ch * Double(r + 1) - gap)
            return HeatCell(r, k, box, v, v == nil || hi == lo ? 0.0 : (v! - lo) / (hi - lo))
        } }
    }

    // ---- treemap ----

    /// One tile: which category it is, where, and which group (index in order of first appearance, or -1 for none).
    public struct Tile {
        public let index: Int, box: Box, group: Int
        public init(_ index: Int, _ box: Box, _ group: Int) { self.index = index; self.box = box; self.group = group }
    }

    /// Squarified layout: [items] (index, size) biggest first into [box], rows laid along the shorter side so the tiles stay close to square. Tile areas are in proportion to the sizes.
    private static func squarify(_ items: [(Int, Double)], _ box: Box) -> [(Int, Box)] {
        let total = items.reduce(0.0) { $0 + $1.1 }
        if items.isEmpty || total <= 0.0 { return [] }
        var out: [(Int, Box)] = []
        var rem = box
        let unit = (box.r - box.l) * (box.b - box.t) / total // area per unit of size
        var k = 0
        func worst(_ row: [(Int, Double)], _ side: Double) -> Double {
            let a = row.reduce(0.0) { $0 + $1.1 } * unit
            return row.map { max(side * side * $0.1 * unit / (a * a), a * a / (side * side * $0.1 * unit)) }.max()!
        }
        while k < items.count {
            let w = rem.r - rem.l; let h = rem.b - rem.t
            let side = min(w, h)
            var row: [(Int, Double)] = []
            while k < items.count && (row.isEmpty || worst(row + [items[k]], side) <= worst(row, side)) { row.append(items[k]); k += 1 }
            let a = row.reduce(0.0) { $0 + $1.1 } * unit
            if w >= h { // a column on the left
                let cw = h > 0 ? a / h : 0.0
                var y = rem.t
                for (i, sz) in row { let rh = a > 0 ? h * sz * unit / a : 0.0; out.append((i, Box(rem.l, y, rem.l + cw, y + rh))); y += rh }
                rem = Box(rem.l + cw, rem.t, rem.r, rem.b)
            } else { // a strip along the top
                let rh = w > 0 ? a / w : 0.0
                var x = rem.l
                for (i, sz) in row { let rw = a > 0 ? w * sz * unit / a : 0.0; out.append((i, Box(x, rem.t, x + rw, rem.t + rh))); x += rw }
                rem = Box(rem.l, rem.t + rh, rem.r, rem.b)
            }
        }
        return out
    }

    /// The tiles of the first series (positive sizes only), grouped if the chart has groups: the groups are squarified first, then the members inside each.
    public static func treemap(_ c: Chart, _ p: Box) -> [Tile] {
        guard let s = c.series.first else { return [] }
        let items = (0..<c.categories.count).compactMap { i -> (Int, Double)? in if let v = s.at(i), v > 0 { return (i, v) } else { return nil } }
        if items.isEmpty { return [] }
        let names = c.groups.filter { !isBlank($0) }.distinctInOrder()
        func groupOf(_ i: Int) -> Int {
            let g = i >= 0 && i < c.groups.count && !isBlank(c.groups[i]) ? c.groups[i] : ""
            return names.firstIndex(of: g) ?? -1
        }
        if names.isEmpty { return squarify(items.stableSorted(descending: true) { $0.1 }, p).map { Tile($0.0, $0.1, -1) } }
        let (keys, byGroup) = groupByInOrder(items) { groupOf($0.0) }
        let groupTiles = squarify(keys.map { g in (g, byGroup[g]!.reduce(0.0) { $0 + $1.1 }) }.stableSorted(descending: true) { $0.1 }, p)
        return groupTiles.flatMap { g, box -> [Tile] in
            let pad = min(box.r - box.l, box.b - box.t) * 0.03
            return squarify(byGroup[g]!.stableSorted(descending: true) { $0.1 }, Box(box.l + pad, box.t + pad, box.r - pad, box.b - pad)).map { Tile($0.0, $0.1, g) }
        }
    }

    // ---- Gantt ----

    /// A task's bar (the whole span), and how much of it is done (0 to 1).
    public struct GanttBar {
        public let index: Int, box: Box, done: Double
        public init(_ index: Int, _ box: Box, _ done: Double) { self.index = index; self.box = box; self.done = done }
    }

    /// The time axis from the earliest start to the latest end.
    public static func ganttScale(_ c: Chart) -> Scale {
        let a = c.series.count > 0 ? c.series[0] : nil; let b = c.series.count > 1 ? c.series[1] : nil
        let all = (0..<c.categories.count).flatMap { i in [a?.at(i), b?.at(i)].compactMap { $0 } } + (c.marker != 0 ? [Double(c.marker) / 1000.0] : [])
        return all.isEmpty ? niceScale(0.0, 1.0, zero: false) : niceScale(all.min()!, all.max()!, zero: false)
    }

    /// The task bars, the first task at the top; a task with no start or no end has none. A bar whose end is before its start is drawn from the end.
    public static func gantt(_ c: Chart, _ p: Box, _ scale: Scale) -> [GanttBar?] {
        let n = c.categories.count
        if n == 0 { return [] }
        let slot = (p.b - p.t) / Double(n)
        func ser(_ k: Int) -> ChartSeries? { k < c.series.count ? c.series[k] : nil }
        return (0..<n).map { i -> GanttBar? in
            guard let s = ser(0)?.at(i), let e = ser(1)?.at(i) else { return nil }
            let a = xOf(p, scale, min(s, e)); let b = xOf(p, scale, max(s, e))
            return GanttBar(i, Box(a, p.t + slot * Double(i) + slot * 0.2, max(b, a + 1.0), p.t + slot * Double(i + 1) - slot * 0.2), ((ser(2)?.at(i) ?? 0.0) / 100.0).coerceIn(0.0, 1.0))
        }
    }

    /// A day number (days since 1970-01-01) as "Dec 1".
    public static func dateLabel(_ days: Double) -> String {
        let d = civil(kLong(floor(days)))
        return "\(monthNames[d.month - 1]) \(d.day)"
    }

    /// "2026-12-01" as a day number, or null if it is not a date.
    /// (As LocalDate.parse: a four-digit year, or a signed one of up to ten digits, then two-digit month and day that must exist.)
    // shortcut: Java's exact rules for a signed year ("+2026" or "-0001") are not copied, only that one is allowed; upgrade if such years matter
    public static func parseDate(_ s: String) -> Double? {
        let t = Array(s.trimmingCharacters(in: .whitespacesAndNewlines).utf8)
        var i = 0
        var neg = false; var signed = false
        if i < t.count && (t[i] == UInt8(ascii: "+") || t[i] == UInt8(ascii: "-")) { neg = t[i] == UInt8(ascii: "-"); signed = true; i += 1 }
        func digits(_ min: Int, _ max: Int) -> Int? {
            var v = 0; var k = 0
            while i < t.count && k < max && t[i] >= UInt8(ascii: "0") && t[i] <= UInt8(ascii: "9") { v = v * 10 + Int(t[i] - UInt8(ascii: "0")); i += 1; k += 1 }
            return k >= min ? v : nil
        }
        func dash() -> Bool { if i < t.count && t[i] == UInt8(ascii: "-") { i += 1; return true }; return false }
        let yStart = i
        guard let y0 = digits(4, 10) else { return nil }
        if !signed && i - yStart > 4 { return nil }
        guard dash(), let m = digits(2, 2), dash(), let d = digits(2, 2), i == t.count else { return nil }
        let y = neg ? -y0 : y0
        if y < -999_999_999 || y > 999_999_999 || m < 1 || m > 12 || d < 1 { return nil }
        let leap = y % 4 == 0 && (y % 100 != 0 || y % 400 == 0)
        let len = [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31][m - 1]
        if d > len { return nil }
        return Double(epochDay(y, m, d))
    }

    /// A day number as "2026-12-01", for typing back in.
    public static func dateText(_ days: Double) -> String {
        let d = civil(kLong(floor(days)))
        let ay = abs(d.year)
        let year = ay < 1000 ? (d.year < 0 ? "-" : "") + String(repeating: "0", count: 4 - String(ay).count) + String(ay)
            : (d.year > 9999 ? "+" : d.year < 0 ? "-" : "") + String(ay)
        func two(_ v: Int) -> String { v < 10 ? "0\(v)" : "\(v)" }
        return "\(year)-\(two(d.month))-\(two(d.day))"
    }

    private static func log2(_ x: Double) -> Double { log(x) / log(2.0) }

    // ---- error bars ----

    /// An error bar drawn on a chart: the middle x, and the y of its top and bottom end.
    public struct ErrSpan {
        public let x: Double, top: Double, bottom: Double
        public init(_ x: Double, _ top: Double, _ bottom: Double) { self.x = x; self.top = top; self.bottom = bottom }
    }

    /// For each series with error bars, a bar for every point that has one, in the chart's frame: on a bar's middle, or a
    /// line's or area's point. Stacked and sideways bars have none. Series without any get an empty list.
    public static func errorBars(_ c0: Chart, _ p: Box, _ scale: Scale, scale2 scale2o: Scale? = nil) -> [[ErrSpan?]] {
        let scale2 = scale2o ?? scale
        let c = effective(c0)
        let n = c.categories.count
        if c.stacked || c.horizontal { return c.series.map { _ in [] } }
        let bars = bars(c, p, scale, scale2: scale2)
        let pts = linePoints(c, p, scale, scale2: scale2)
        return c.series.enumerated().map { j, s -> [ErrSpan?] in
            if !s.errors.contains(where: { $0 > 0 }) { return [] }
            let sc = s.secondary ? scale2 : scale
            return (0..<n).map { i -> ErrSpan? in
                guard let v = s.at(i), let e = s.errAt(i) else { return nil }
                guard let x = bars[j][i].map({ ($0.l + $0.r) / 2 }) ?? pts[j][i]?.0 else { return nil }
                return ErrSpan(x, yOf(p, sc, v + e), yOf(p, sc, v - e))
            }
        }
    }

    // ---- axis ticks for a fixed range ----

    /// Round tick values inside [lo, hi] (multiples of a 1, 2 or 5 step), about [maxTicks] of them.
    public static func axisTicks(_ lo: Double, _ hi: Double, maxTicks: Int = 7) -> [Double] {
        if hi <= lo { return [lo] }
        // the smallest round step (1, 2 or 5 times a power of ten) that leaves no more than maxTicks marks
        let e0 = kInt(floor(log10((hi - lo) / Double(maxTicks)))) - 1
        let steps: [Double] = (e0...(e0 + 4)).flatMap { (e: Int) -> [Double] in [1.0, 2.0, 5.0].map { (m: Double) -> Double in m * pow(10.0, Double(e)) } }
        let step = steps.first { (st: Double) -> Bool in
            let marks: Double = floor(hi / st + 1e-9) - ceil(lo / st - 1e-9) + 1
            return marks <= Double(maxTicks)
        }!
        let first = ceil(lo / step - 1e-9)
        var out: [Double] = []
        var k = first
        while true {
            let v = k * step
            if !(v <= hi + step * 1e-9) { break }
            out.append(abs(v) < step * 1e-9 ? 0.0 : v)
            k += 1
        }
        return out
    }

    // ---- function graphs ----

    /// The x range drawn: the chart's own if it is a real range, otherwise -10 to 10.
    public static func functionX(_ c: Chart) -> (Double, Double) { c.xMax > c.xMin ? (Double(c.xMin) / 1000.0, Double(c.xMax) / 1000.0) : (-10.0, 10.0) }

    /// Each series' formula at [n]+1 evenly spaced x across the range; NaN where it has no value or the formula cannot be read.
    public static func functionSamples(_ c: Chart, n: Int = 400) -> [[(Double, Double)]] {
        let (x0, x1) = functionX(c)
        return c.series.map { s in
            let f = Formula.parse(s.expr)
            return stride(from: 0, through: n, by: 1).map { k -> (Double, Double) in let x = x0 + (x1 - x0) * Double(k) / Double(n); return (x, f?.at(x) ?? Double.nan) }
        }
    }

    /// The y range drawn: the chart's own if it is a real range, otherwise what the curves do between their 2nd and 98th percentile (so a curve shooting off to infinity does not flatten the rest), with a tenth of room.
    public static func functionY(_ c: Chart) -> (Double, Double) {
        if c.yMax > c.yMin { return (Double(c.yMin) / 1000.0, Double(c.yMax) / 1000.0) }
        let all = functionSamples(c, n: 200).flatMap { $0.map { $0.1 } }.filter { $0.isFinite }.sorted()
        if all.isEmpty { return (-1.0, 1.0) }
        let lo = all[kInt(Double(all.count) * 0.02)]; let hi = all[min(all.count - 1, kInt(Double(all.count) * 0.98))]
        if hi - lo < 1e-9 { return (lo - 1, hi + 1) }
        return (lo - (hi - lo) * 0.1, hi + (hi - lo) * 0.1)
    }

    /// Each series' curve as pieces of a polyline in the chart's frame ([p] is the plot): a piece ends where the formula has no value
    /// or the curve jumps from one side of the picture to the other (a tangent's asymptote), so no line is drawn across the gap.
    public static func curves(_ c: Chart, _ p: Box) -> [[[(Double, Double)]]] {
        let (x0, x1) = functionX(c); let (y0, y1) = functionY(c)
        let span = y1 - y0
        return functionSamples(c).map { samples in
            var pieces: [[(Double, Double)]] = []; var cur: [(Double, Double)] = []
            var prev: Double? = nil
            for (x, y) in samples {
                let ok = y.isFinite && y > y0 - span * 5 && y < y1 + span * 5 && (prev == nil || abs(y - prev!) < span * 4)
                if !ok { if cur.count > 1 { pieces.append(cur) }; cur = []; prev = y.isFinite ? y : nil; if !(y.isFinite && y > y0 - span * 5 && y < y1 + span * 5) { continue } }
                cur.append((p.l + (x - x0) / (x1 - x0) * (p.r - p.l), p.b - (y - y0) / span * (p.b - p.t)))
                prev = y
            }
            if cur.count > 1 { pieces.append(cur) }
            return pieces
        }
    }

    // ---- Sankey ----

    /// A node (final class: Kotlin's tests compare nodes by identity).
    public final class SankeyNode {
        public let name: String, level: Int, box: Box, total: Double
        public init(_ name: String, _ level: Int, _ box: Box, _ total: Double) { self.name = name; self.level = level; self.box = box; self.total = total }
    }

    /// A flow: from node [from] to node [to], [value] wide; its ribbon leaves at height [y0] of the source's right edge and arrives at [y1] of the target's left edge, [thickness] tall.
    public struct SankeyLink {
        public let from: Int, to: Int, value: Double, x0: Double, y0: Double, x1: Double, y1: Double, thickness: Double
        public init(_ from: Int, _ to: Int, _ value: Double, _ x0: Double, _ y0: Double, _ x1: Double, _ y1: Double, _ thickness: Double) {
            self.from = from; self.to = to; self.value = value; self.x0 = x0; self.y0 = y0; self.x1 = x1; self.y1 = y1; self.thickness = thickness
        }
    }

    public struct SankeyLayout {
        public let nodes: [SankeyNode]
        public let links: [SankeyLink]
        public init(_ nodes: [SankeyNode], _ links: [SankeyLink]) { self.nodes = nodes; self.links = links }
    }

    /// Nodes in columns (a node sits one column after the furthest column that feeds it; a loop is cut where it closes), each as
    /// tall as its busiest side, stacked top down and ordered to keep the ribbons from crossing as much as it can; ribbons are as
    /// thick as their flow. Rows whose flow is not positive, or that start and end in the same place, are left out.
    public static func sankey(_ c: Chart, _ p: Box) -> SankeyLayout? {
        guard let s = c.series.first else { return nil }
        // Kotlin keys its ribbon heights by the Flow object; here a flow is known by its place in [flows]
        struct Flow { let from: Int; let to: Int; let v: Double; let id: Int }
        var names: [String] = []
        func node(_ n: String) -> Int { if let k = names.firstIndex(of: n) { return k }; names.append(n); return names.count - 1 }
        var flows: [Flow] = []
        for i in 0..<c.categories.count {
            let a = c.categories[i].trimmingCharacters(in: .whitespacesAndNewlines)
            let b = i < c.groups.count ? c.groups[i].trimmingCharacters(in: .whitespacesAndNewlines) : ""
            let v = s.at(i)
            if a.isEmpty || b.isEmpty || a == b || v == nil || v! <= 0.0 { continue }
            flows.append(Flow(from: node(a), to: node(b), v: v!, id: flows.count))
        }
        if flows.isEmpty { return nil }
        let n = names.count
        var level = [Int](repeating: 0, count: n)
        for _ in 0..<n { for f in flows { if level[f.from] + 1 > level[f.to] && level[f.from] + 1 < n { level[f.to] = level[f.from] + 1 } } }
        let used = Array(Set(level)).sorted()
        let col = (0..<n).map { used.firstIndex(of: level[$0])! }
        let cols = used.count
        var inSum = [Double](repeating: 0, count: n); var outSum = [Double](repeating: 0, count: n)
        for f in flows { outSum[f.from] += f.v; inSum[f.to] += f.v }
        let total = (0..<n).map { max(inSum[$0], outSum[$0]) }
        let gap = (p.b - p.t) * 0.04
        var members = (0..<cols).map { k in (0..<n).filter { col[$0] == k } }
        let unit = members.map { m in ((p.b - p.t) - gap * Double(m.count - 1)) / m.reduce(0.0) { $0 + total[$1] } }.min()!
        // order each column by where its feeders are (a few passes, left to right)
        var centre = [Double](repeating: 0, count: n)
        func place() { for m in members { var y = p.t; for i in m { centre[i] = y + total[i] * unit / 2; y += total[i] * unit + gap } } }
        place()
        for _ in 0..<4 {
            for k in stride(from: 1, to: cols, by: 1) {
                members[k] = members[k].stableSorted { i -> Double in
                    let fs = flows.filter { $0.to == i && col[$0.from] < k }
                    return fs.isEmpty ? centre[i] : fs.reduce(0.0) { $0 + centre[$1.from] * $1.v } / fs.reduce(0.0) { $0 + $1.v }
                }
                place()
            }
        }
        let nodeW = max((p.r - p.l) * 0.03, Double(c.textSize) * 0.8)
        let step = cols > 1 ? ((p.r - p.l) - nodeW) / Double(cols - 1) : 0.0
        let boxes = (0..<n).map { i -> Box in
            let top = centre[i] - total[i] * unit / 2
            let x = cols > 1 ? p.l + step * Double(col[i]) : (p.l + p.r - nodeW) / 2
            return Box(x, top, x + nodeW, top + total[i] * unit)
        }
        var links: [SankeyLink] = []
        // each node hands its ribbons out top down in the order of where they land, and takes them in in the order of where they came from
        let outG = groupByInOrder(flows) { $0.from }; let inG = groupByInOrder(flows) { $0.to }
        var y0 = [Double](repeating: 0, count: flows.count); var y1 = [Double](repeating: 0, count: flows.count)
        for i in outG.keys { var y = boxes[i].t; for f in outG.groups[i]!.stableSorted(by: { centre[$0.to] }) { y0[f.id] = y; y += f.v * unit } }
        for i in inG.keys { var y = boxes[i].t; for f in inG.groups[i]!.stableSorted(by: { centre[$0.from] }) { y1[f.id] = y; y += f.v * unit } }
        for f in flows { links.append(SankeyLink(f.from, f.to, f.v, boxes[f.from].r, y0[f.id], boxes[f.to].l, y1[f.id], f.v * unit)) }
        return SankeyLayout(names.indices.map { SankeyNode(names[$0], col[$0], boxes[$0], total[$0]) }, links)
    }

    // ---- sunburst ----

    /// A ring segment: its path from the root, the ring it is in (0 is the inside one), where it starts and how far it sweeps (radians clockwise from the top), its value, and which top-level item it belongs to (for its colour).
    public struct Arc {
        public let path: [String], depth: Int, start: Double, sweep: Double, value: Double, top: Int
        public init(_ path: [String], _ depth: Int, _ start: Double, _ sweep: Double, _ value: Double, _ top: Int) {
            self.path = path; self.depth = depth; self.start = start; self.sweep = sweep; self.value = value; self.top = top
        }
    }

    // a class, as in Kotlin, because the tree is built by changing nodes in place; kids is an array to keep their order
    private final class SunNode {
        let name: String
        var kids: [SunNode] = []
        var own = 0.0
        init(_ name: String) { self.name = name }
        var total: Double { kids.isEmpty ? own : max(own, kids.reduce(0.0) { $0 + $1.total }) }
    }

    /// The rings of the first series: each row's category is a path split at "/" or ">" (blanks skipped), its value the size of that item. A parent's size is the sum of what is inside it (or its own number if that is larger).
    public static func sunburst(_ c: Chart) -> [Arc] {
        guard let s = c.series.first else { return [] }
        let root = SunNode("")
        for i in 0..<c.categories.count {
            guard let v = s.at(i), v > 0 else { continue }
            let parts = c.categories[i].split(omittingEmptySubsequences: false) { $0 == "/" || $0 == ">" }
                .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.isEmpty }
            if parts.isEmpty { continue }
            var n = root
            for part in parts {
                if let k = n.kids.first(where: { $0.name == part }) { n = k } else { let k = SunNode(part); n.kids.append(k); n = k }
            }
            n.own += v
        }
        var out: [Arc] = []
        func walk(_ n: SunNode, _ path: [String], _ depth: Int, _ start: Double, _ sweep: Double, _ top: Int) {
            let total = n.kids.reduce(0.0) { $0 + $1.total }
            if !(total > 0) { return }
            var a = start
            for (k, child) in n.kids.enumerated() {
                let w = sweep * child.total / total
                let t = depth == 0 ? k : top
                out.append(Arc(path + [child.name], depth, a, w, child.total, t))
                walk(child, path + [child.name], depth + 1, a, w, t)
                a += w
            }
        }
        walk(root, [], 0, -Double.pi / 2, 2 * Double.pi, 0)
        return out
    }

    // ---- timeline ----

    /// An event on the line: its x, where it ends (a span) if it does, and which lane of labels it sits in, above the line or below.
    /// (A final class: Kotlin's tests compare events by identity.)
    public final class TimelineEvent {
        public let index: Int, x: Double, x2: Double?, lane: Int, above: Bool
        public init(_ index: Int, _ x: Double, _ x2: Double?, _ lane: Int, _ above: Bool) { self.index = index; self.x = x; self.x2 = x2; self.lane = lane; self.above = above }
    }

    /// The time axis: all the dates (and ends), with room round them.
    public static func timelineScale(_ c: Chart) -> Scale {
        let a = c.series.count > 0 ? c.series[0] : nil; let b = c.series.count > 1 ? c.series[1] : nil
        let all = (0..<c.categories.count).flatMap { i in [a?.at(i), b?.at(i)].compactMap { $0 } } + (c.marker != 0 ? [Double(c.marker) / 1000.0] : [])
        if all.isEmpty { return niceScale(0.0, 1.0, zero: false) }
        let d = all.max()! - all.min()!
        let pad = d > 0 ? d * 0.04 : 1.0
        return niceScale(all.min()! - pad, all.max()! + pad, zero: false)
    }

    /// Places each event with a date along [p]'s width, alternating above and below the line, and puts a label in the first lane
    /// (the row nearest the line) where it does not run into one already there; [labelWidth] says how wide a name is. Events with no date are null.
    public static func timeline(_ c: Chart, _ p: Box, _ scale: Scale, _ labelWidth: (String) -> Double) -> [TimelineEvent?] {
        let n = c.categories.count
        let w = p.r - p.l
        var lanes: [[Double]] = [[], []] // the right end of the last label in each lane, above [0] and below [1]
        var out = [TimelineEvent?](repeating: nil, count: n)
        let first = c.series.first
        let order = (0..<n).filter { first?.at($0) != nil }.stableSorted { c.series[0].at($0)! }
        var turn = 0
        for i in order {
            let x = p.l + scale.fraction(c.series[0].at(i)!) * w
            let x2 = (c.series.count > 1 ? c.series[1].at(i) : nil).map { p.l + scale.fraction($0) * w }
            let half = labelWidth(c.categories[i]) / 2
            let left = x - half; let right = x + half
            // try the side it is this event's turn for, then the other; the lane that keeps it nearest the line wins
            let choices = [turn, 1 - turn].map { side -> (Int, Int) in
                let lane = lanes[side].firstIndex { $0 + half * 0.1 <= left } ?? lanes[side].count
                return (side, lane)
            }
            let (side, lane) = choices.min { $0.1 < $1.1 }!
            if lane < lanes[side].count { lanes[side][lane] = right } else { lanes[side].append(right) }
            out[i] = TimelineEvent(i, x, x2, lane, side == 0)
            turn = 1 - side
        }
        return out
    }

    // ---- calendar heatmap ----

    /// A day on the calendar: its day number, the week column and weekday row (0 is Monday) it sits in, its square, its value (null if the day had none) and how far along the colour ramp it is.
    public struct CalDay {
        public let day: Int, col: Int, row: Int, box: Box, value: Double?, t: Double
        public init(_ day: Int, _ col: Int, _ row: Int, _ box: Box, _ value: Double?, _ t: Double) { self.day = day; self.col = col; self.row = row; self.box = box; self.value = value; self.t = t }
    }

    /// A month's name and the week column its first day is in.
    public struct CalMonth {
        public let col: Int, name: String
        public init(_ col: Int, _ name: String) { self.col = col; self.name = name }
    }

    public struct Calendar {
        public let days: [CalDay], months: [CalMonth], weeks: Int, cell: Double
        public init(_ days: [CalDay], _ months: [CalMonth], _ weeks: Int, _ cell: Double) { self.days = days; self.months = months; self.weeks = weeks; self.cell = cell }
    }

    /// Every day from the Monday on or before the earliest date to the Sunday on or after the latest, as squares in weeks across and
    /// weekdays down, fitted to [p] (with room inside for the weekday and month names); days with a value shade along the ramp.
    /// Rows whose category is not a date (2026-12-01) are skipped. Null if there is none.
    public static func calendar(_ c: Chart, _ p: Box) -> Calendar? {
        guard let s = c.series.first else { return nil }
        var byDay: [Int: Double] = [:]
        for i in 0..<c.categories.count {
            guard let d = parseDate(c.categories[i]) else { continue }
            guard let v = s.at(i) else { continue }
            byDay[Int(d)] = (byDay[Int(d)] ?? 0.0) + v
        }
        if byDay.isEmpty { return nil }
        let first = byDay.keys.min()!; let last = byDay.keys.max()!
        // day 0 (1970-01-01) was a Thursday, so a day's weekday from Monday is (d + 3) mod 7
        func monday(_ d: Int) -> Int { d - (((d + 3) % 7) + 7) % 7 }
        let start = monday(first)
        let weeks = kLongToInt((monday(last) - start) / 7 + 1)
        let f = Double(c.textSize)
        let left = p.l + f * 2.6; let top = p.t + f * 1.6
        let cell = min((p.r - left) / Double(weeks), (p.b - top) / 7)
        let lo = byDay.values.min()!; let hi = byDay.values.max()!
        let gap = cell * 0.08
        let days = (start...(start + weeks * 7 - 1)).map { d -> CalDay in
            let k = d - start
            let col = k / 7; let row = k % 7
            let v = byDay[d]
            let box = Box(left + cell * Double(col) + gap, top + cell * Double(row) + gap, left + cell * Double(col + 1) - gap, top + cell * Double(row + 1) - gap)
            return CalDay(d, col, row, box, v, v == nil || hi == lo ? 0.0 : (v! - lo) / (hi - lo))
        }
        func short(_ day: Int) -> String { monthNames[civil(day).month - 1] }
        // a month is named above the week its first day is in; the first week is named for its first day if no month starts in it
        var seen = Set<Int>()
        var months = days.filter { civil($0.day).day == 1 }.map { CalMonth($0.col, short($0.day)) }.filter { seen.insert($0.col).inserted }
        if !months.contains(where: { $0.col == 0 }) { months.insert(CalMonth(0, short(days[0].day)), at: 0) }
        return Calendar(days, months, weeks, cell)
    }

    /// A number with at most two decimals, for crowded axes.
    public static func formatShort(_ v: Double) -> String { format(Double((v * 100).roundToLong()) / 100.0) }

    /// A number as the axis shows it: no trailing zeros ("12", "12.5"), at most 3 decimals.
    public static func format(_ v: Double) -> String {
        let r = Double((v * 1000).roundToLong()) / 1000.0
        if r == r.rounded(.toNearestOrEven) { return String(kLong(r)) }
        var s = javaString(r)
        while s.hasSuffix("0") { s.removeLast() }
        return s
    }
}
