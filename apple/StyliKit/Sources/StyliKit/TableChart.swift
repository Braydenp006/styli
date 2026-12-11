import Foundation

// Ported from TableChart.kt.

/// Kotlin's Char.isWhitespace (Java's isWhitespace or isSpaceChar): space, line and paragraph separators, \t to \r and \u001C to \u001F.
fileprivate func isKtWhitespace(_ u: Unicode.Scalar) -> Bool {
    switch u.properties.generalCategory {
    case .spaceSeparator, .lineSeparator, .paragraphSeparator: return true
    default: return (0x09...0x0D).contains(u.value) || (0x1C...0x1F).contains(u.value)
    }
}

/// Kotlin's String.trim(): Kotlin whitespace off both ends.
fileprivate func ktTrim<S: Collection>(_ s: S) -> String where S.Element == Unicode.Scalar {
    let u = Array(s)
    var a = 0, b = u.count
    while a < b && isKtWhitespace(u[a]) { a += 1 }
    while b > a && isKtWhitespace(u[b - 1]) { b -= 1 }
    return fromScalars(u[a..<b])
}

fileprivate func fromScalars<S: Sequence>(_ s: S) -> String where S.Element == Unicode.Scalar {
    var out = String.UnicodeScalarView(); out.append(contentsOf: s); return String(out)
}

/// Kotlin's String.toDoubleOrNull(): Java's Double.valueOf grammar (a trailing f or d, hex with a p exponent, NaN, Infinity), else null.
fileprivate func ktToDoubleOrNull(_ s: String) -> Double? {
    let digits = "[0-9]+", hex = "[0-9A-Fa-f]+", exp = "[eE][+-]?[0-9]+"
    let hexString = "(0[xX]\(hex)(\\.)?)|(0[xX](\(hex))?(\\.)\(hex))"
    let number = "(\(digits)(\\.)?(\(digits))?(\(exp))?)|(\\.(\(digits))(\(exp))?)|((\(hexString))[pP][+-]?\(digits))"
    let fp = "\\A[\\x00-\\x20]*[+-]?(NaN|Infinity|((\(number))[fFdD]?))[\\x00-\\x20]*\\z"
    if s.range(of: fp, options: .regularExpression) == nil { return nil }
    var t = s.unicodeScalars.filter { $0.value > 0x20 }
    if t.last == "N" { return .nan } // only NaN ends in N
    if t.last == "y" { return t.first == "-" ? -.infinity : .infinity } // only Infinity ends in y
    if let last = t.last, "fFdD".unicodeScalars.contains(last) { t.removeLast() }
    return Double(fromScalars(t))
}

/// Numbers and charts from the text typed in a table's cells, and text to and from a spreadsheet.
public enum TableChart {
    /// A cell's text as a number, or null if it is not one. Spaces, currency signs and a percent sign are ignored, brackets
    /// mean negative ("(12)"), and both "1,234.5" and "1.234,5" (and a lone "12,5") are understood.
    public static func number(_ text: String) -> Double? {
        // Kotlin works on UTF-16 chars; every mark here is one scalar, so working on scalars gives the same text
        let skip = "\u{00A3}$\u{20AC}\u{00A5}%".unicodeScalars
        var s: [Unicode.Scalar] = ktTrim(text.unicodeScalars).unicodeScalars.map { $0 == "\u{2212}" ? "-" : $0 }.filter { !isKtWhitespace($0) && !skip.contains($0) }
        if s.isEmpty { return nil }
        var negative = false
        // Kotlin's substring throws on a lone "(" (its start is past its end); here a lone "(" is simply not a number
        if s.first == "(" && s.last == ")" && s.count >= 2 { negative = true; s = Array(s[1..<(s.count - 1)]) }
        let comma = s.lastIndex(of: ","), dot = s.lastIndex(of: ".")
        if let comma = comma, let dot = dot {
            s = comma > dot ? s.filter { $0 != "." }.map { $0 == "," ? "." : $0 } : s.filter { $0 != "," } // the later mark is the decimal point
        } else if comma != nil {
            // 1,234 is a thousand and more, 12,5 twelve and a half
            s = fromScalars(s).range(of: "\\A[+-]?[0-9]{1,3}(,[0-9]{3})+\\z", options: .regularExpression) != nil ? s.filter { $0 != "," } : s.map { $0 == "," ? "." : $0 }
        }
        guard let v = ktToDoubleOrNull(fromScalars(s)), v.isFinite else { return nil }
        return negative ? -v : v
    }

    /// Rows of cells from text copied out of a spreadsheet or a file: tabs, or else semicolons or commas (whichever the first
    /// line has more of) between cells, a new line between rows, and "quoted" cells that may hold the separator or a new line.
    /// A blank last line is dropped; short rows stay short.
    public static func parseDelimited(_ text: String) -> [[String]] {
        // Kotlin walks UTF-16 chars; every mark it looks for is one scalar, so walking scalars finds the same ones.
        // "\r\n" becomes "\n", then any other "\r" does too.
        let raw = Array(text.unicodeScalars)
        var src: [Unicode.Scalar] = []
        for (k, ch) in raw.enumerated() {
            if ch == "\r" { if k + 1 < raw.count && raw[k + 1] == "\n" { continue }; src.append("\n") } else { src.append(ch) }
        }
        if src.isEmpty { return [] }
        // the separator is the one most used outside quotes on the first row
        var tabs = 0, semis = 0, commas = 0, inQ = false
        for ch in src { if ch == "\"" { inQ = !inQ } else if !inQ { if ch == "\n" { break }; if ch == "\t" { tabs += 1 } else if ch == ";" { semis += 1 } else if ch == "," { commas += 1 } } }
        let sep: Unicode.Scalar = tabs > 0 ? "\t" : semis > commas ? ";" : commas > 0 ? "," : "\u{0000}"
        var rows: [[String]] = [], row: [String] = [], cell: [Unicode.Scalar] = []
        var i = 0, quoted = false, wasQuoted = false
        func endCell() { row.append(wasQuoted ? fromScalars(cell) : ktTrim(cell)); cell.removeAll(); wasQuoted = false }
        while i < src.count {
            let ch = src[i]
            if quoted {
                if ch == "\"" { if i + 1 < src.count && src[i + 1] == "\"" { cell.append("\""); i += 1 } else { quoted = false } } else { cell.append(ch) }
            } else if ch == "\"" && cell.allSatisfy(isKtWhitespace) { quoted = true; wasQuoted = true; cell.removeAll() }
            else if ch == sep { endCell() }
            else if ch == "\n" { endCell(); rows.append(row); row = [] }
            else { cell.append(ch) }
            i += 1
        }
        if !cell.isEmpty || !row.isEmpty || wasQuoted { endCell(); rows.append(row) }
        while let last = rows.last, last.allSatisfy({ $0.isEmpty }) { rows.removeLast() }
        return rows
    }

    /// The table's typed text as tab-separated rows, to paste into a spreadsheet.
    public static func toText(_ t: Table) -> String {
        t.textGrid().map { r in r.map { fromScalars($0.unicodeScalars.map { $0 == "\t" || $0 == "\n" ? " " : $0 }) }.joined(separator: "\t") }.joined(separator: "\n")
    }

    /// [base] with its categories and series read from the block of [t] that [src] names, the first row and column being the
    /// labels: with `seriesInRows` false each column after the first is a series (its header the name, the first column the
    /// categories), otherwise each row after the first. Cells that are not numbers become blanks. Each series keeps the look it
    /// had (colour, kind, second axis, trendline) by its number. A block under 2 by 2 once cut to the table leaves [base] as it is.
    public static func fill(_ base: Chart, _ t: Table, _ src: ChartSource) -> Chart {
        let r0 = src.row.coerceIn(0, t.rows - 1); let c0 = src.col.coerceIn(0, t.cols - 1)
        let rows = min(src.rows, t.rows - r0); let cols = min(src.cols, t.cols - c0)
        if rows < 2 || cols < 2 { return base }
        func text(_ r: Int, _ c: Int) -> String { ktTrim(t.cellTextAt(r0 + r, c0 + c).unicodeScalars) }
        let cats: [String]; let names: [String]; let grid: [[Double?]] // grid[series][category]
        if !src.seriesInRows {
            cats = (1..<rows).map { text($0, 0) }
            names = (1..<cols).map { text(0, $0) }
            grid = (1..<cols).map { c in (1..<rows).map { r in number(text(r, c)) } }
        } else {
            cats = (1..<cols).map { text(0, $0) }
            names = (1..<rows).map { text($0, 0) }
            grid = (1..<rows).map { r in (1..<cols).map { c in number(text(r, c)) } }
        }
        let series: [ChartSeries] = grid.enumerated().map { (i, vals) in
            let old = i < base.series.count ? base.series[i] : nil
            return ChartSeries(names[i].isEmpty ? "Series \(i + 1)" : names[i], old?.color ?? Chart.colourFor(i),
                               vals.map { v in v == nil ? 0 : (v! * 1000).roundToLong() },
                               missing: Set(vals.indices.filter { vals[$0] == nil }), kind: old?.kind ?? .bar,
                               secondary: old?.secondary ?? false, trendline: old?.trendline ?? false)
        }
        var out = base
        out.categories = cats; out.series = series; out.source = src.copy(row: r0, col: c0, rows: rows, cols: cols)
        return out
    }
}
