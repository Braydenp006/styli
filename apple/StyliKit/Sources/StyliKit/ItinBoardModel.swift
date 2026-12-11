import Foundation

// The board of a path (its Arrange view), as data: the same rules as the web's itinlogic.js, so a board moved on one
// reads the same on the other. Nothing here draws; ItinBoard.kt does. The file format is in DESIGN.md (Itinerarium).

/// One to-do item.
public struct BoardItem: Equatable, Hashable {
    public var done: Bool
    public var text: String
    public init(done: Bool, text: String) { self.done = done; self.text = text }
}

/// A note on a card. [state] is "here", "not_here", "trash" or "missing"; it is only shown, never saved. A piece's
/// [part] says which part it shows ("heading:Krebs cycle" or "page:page-0002.stylog"), and [area] a box on that page.
public struct BoardNote: Equatable, Hashable {
    public var title: String
    public var path: String
    public var id: String
    public var state: String
    public var part: String
    public var area: String
    public init(title: String, path: String, id: String, state: String = "", part: String = "", area: String = "") {
        self.title = title; self.path = path; self.id = id; self.state = state; self.part = part; self.area = area
    }
}

/// A card. [kind] is sticky, todo, group, piece or overview; a kind this version does not know is kept as it came.
/// [on] is the note ID of the stop it is tied to ("" untied) and [x], [y] its offset from that stop, or its board place
/// when untied. [made] is an overview's tag of the text it was written from, [stale] true once those notes changed
/// (shown, never saved). [extra] is settings a newer Styli wrote, sent back as they came.
public struct BoardCard: Equatable, Hashable {
    public var id: String
    public var kind: String
    public var on: String
    public var x: Int
    public var y: Int
    public var text: String
    public var items: [BoardItem]
    public var notes: [BoardNote]
    public var made: String
    public var extra: String
    public var stale: Bool

    public init(id: String, kind: String, on: String = "", x: Int = 0, y: Int = 0, text: String = "",
                items: [BoardItem] = [], notes: [BoardNote] = [], made: String = "", extra: String = "", stale: Bool = false) {
        self.id = id; self.kind = kind; self.on = on; self.x = x; self.y = y; self.text = text
        self.items = items; self.notes = notes; self.made = made; self.extra = extra; self.stale = stale
    }
}

public enum ItinBoard {
    public static let STOP_STEP = 280 // from one stop to the next, in board units (dp here, CSS pixels on the web)
    public static let MAX_PLACE = 1_000_000 // the core refuses anything further out
    public static let MAX_OVERVIEW_NOTES = 12 // keep in step with aiqueue.MaxOverviewNotes
    /// Kotlin's linkedMapOf, in its order: the kind's name and what the menu calls it.
    public static let KINDS: [(String, String)] = [
        ("sticky", "Sticky note"), ("todo", "To-do list"), ("group", "Group of notes"), ("piece", "Piece of a note"), ("overview", "Overview"),
    ]

    public struct Place: Equatable, Hashable {
        public var x: Int
        public var y: Int
        public init(_ x: Int, _ y: Int) { self.x = x; self.y = y }
    }

    public static func stopPlace(_ i: Int) -> Place { Place(i * STOP_STEP, 0) }

    private static let romanMarks: [(Int, String)] = [
        (1000, "M"), (900, "CM"), (500, "D"), (400, "CD"), (100, "C"), (90, "XC"),
        (50, "L"), (40, "XL"), (10, "X"), (9, "IX"), (5, "V"), (4, "IV"), (1, "I"),
    ]

    /// A stop's number on the wax board, in Roman numerals as the web's roman(); digits outside 1 to 3999.
    public static func roman(_ n: Int) -> String {
        if !(1...3999).contains(n) { return String(n) }
        var left = n
        var out = ""
        for (value, mark) in romanMarks { while left >= value { out += mark; left -= value } }
        return out
    }

    /// Where [card] is on the board. A card tied to a stop that has left the path is shown at its offset.
    public static func cardPlace(_ card: BoardCard, _ stopIds: [String]) -> Place {
        let i = card.on.isEmpty ? -1 : (stopIds.firstIndex(of: card.on) ?? -1)
        if i < 0 { return Place(card.x, card.y) }
        let s = stopPlace(i)
        return Place(s.x + card.x, s.y + card.y)
    }

    /// [card] moved to the board place [at]: a copy with its saved offset. A card whose stop has left the path is untied.
    public static func placeCard(_ card: BoardCard, _ at: Place, _ stopIds: [String]) -> BoardCard {
        let clamp = { (v: Int) in v.coerceIn(-MAX_PLACE, MAX_PLACE) }
        let i = card.on.isEmpty ? -1 : (stopIds.firstIndex(of: card.on) ?? -1)
        var c = card
        if i < 0 { c.on = ""; c.x = clamp(at.x); c.y = clamp(at.y); return c }
        let s = stopPlace(i)
        c.x = clamp(at.x - s.x); c.y = clamp(at.y - s.y)
        return c
    }

    /// [card] tied to stop [on] ("" to untie), staying where it is on the board.
    public static func retie(_ card: BoardCard, _ on: String, _ stopIds: [String]) -> BoardCard {
        let at = cardPlace(card, stopIds)
        var c = card
        c.on = on
        return placeCard(c, at, stopIds)
    }

    /// A new card ID: "c" and 8 letters and digits, as the web makes them.
    public static func newCardId() -> String {
        var g = SystemRandomNumberGenerator()
        return newCardId(random: &g)
    }

    public static func newCardId<R: RandomNumberGenerator>(random: inout R) -> String {
        let abc = Array("abcdefghijklmnopqrstuvwxyz0123456789")
        var out = "c"
        for _ in 0..<8 { out.append(abc[Int.random(in: 0..<abc.count, using: &random)]) }
        return out
    }

    nonisolated(unsafe) private static let markupLines: [Regex<AnyRegexOutput>] = [
        "^<!--", "<!--\\s*styli:", "^-\\s+\\[( |x|X)\\]\\s", "^-\\s+\\[.*\\]\\(.*\\)", "^\\d+\\.\\s+\\[.*\\]\\(.*\\)",
    ].map { javaRegex($0) }

    /// Kotlin's Regex: `\d` and `\s` are ASCII only, `.` stops at a line end.
    static func javaRegex(_ p: String) -> Regex<AnyRegexOutput> { try! Regex(p).asciiOnlyDigits().asciiOnlyWhitespace() }

    /// Kotlin's String.lines(): split at \r\n, \n or \r.
    static func lines(_ s: String) -> [String] {
        s.split(omittingEmptySubsequences: false) { $0 == "\n" || $0 == "\r\n" || $0 == "\r" }.map(String.init)
    }

    /// True when a line would be read back as a to-do item or a note's link instead of plain text (the web's textReadsAsMarkup).
    public static func readsAsMarkup(_ text: String) -> Bool {
        lines(text).contains { l in
            let t = l.trimmingCharacters(in: .whitespacesAndNewlines)
            return markupLines.contains { t.contains($0) }
        }
    }

    /// What a piece shows: ("heading" or "page" or "", the heading's text or the page's file name).
    public static func piecePart(_ part: String) -> (String, String) {
        guard let at = part.firstIndex(of: ":") else { return ("", "") }
        let kind = String(part[..<at])
        return kind == "heading" || kind == "page" ? (kind, String(part[part.index(after: at)...])) : ("", "")
    }

    /// A box on a page: left, top, width and height as parts of the page's width and height, each from 0 to 1.
    public struct Area: Equatable, Hashable {
        public var x: Float, y: Float, w: Float, h: Float
        public init(_ x: Float, _ y: Float, _ w: Float, _ h: Float) { self.x = x; self.y = y; self.w = w; self.h = h }
    }

    /// "0.1,0.2,0.5,0.3" as an [Area], or null when it is not a box on the page.
    public static func parseArea(_ text: String) -> Area? {
        var n: [Float] = []
        for part in text.split(separator: ",", omittingEmptySubsequences: false) {
            guard let v = Float(part.trimmingCharacters(in: .whitespacesAndNewlines)) else { return nil }
            n.append(v)
        }
        if n.count != 4 { return nil }
        let (x, y, w, h) = (n[0], n[1], n[2], n[3])
        if x < 0 || y < 0 || w <= 0 || h <= 0 || x + w > 1.0001 || y + h > 1.0001 { return nil }
        return Area(x, y, w, h)
    }

    /// The box between two corners a drag picked (each from 0 to 1 across and down the page, in any order), as the file
    /// keeps it: three decimals, inside the page. Edges are rounded before the size, so the box never ends past the page.
    /// A box too thin to read is null.
    public static func areaText(_ ax: Float, _ ay: Float, _ bx: Float, _ by: Float) -> String? {
        func r(_ v: Float) -> Int { Double(v.coerceIn(0, 1) * 1000).roundToLong() } // Kotlin's Float.roundToLong rounds the Double
        let x = r(min(ax, bx)); let y = r(min(ay, by))
        let w = r(max(ax, bx)) - x; let h = r(max(ay, by)) - y
        if w < 20 || h < 20 { return nil }
        // Kotlin: (v / 1000.0).toBigDecimal().stripTrailingZeros().toPlainString(), for v from 0 to 1000.
        func d(_ v: Int) -> String {
            var frac = String(v % 1000)
            frac = String(repeating: "0", count: 3 - frac.count) + frac
            while frac.hasSuffix("0") { frac.removeLast() }
            return frac.isEmpty ? String(v / 1000) : "\(v / 1000).\(frac)"
        }
        return [x, y, w, h].map { d($0) }.joined(separator: ",")
    }

    /// A line of a piece's text as the tablet shows it. [kind] is "heading", "bullet", "code" or "text".
    public struct PieceLine: Equatable, Hashable {
        public var kind: String
        public var text: String
        public init(_ kind: String, _ text: String) { self.kind = kind; self.text = text }
    }

    nonisolated(unsafe) private static let mdLink = javaRegex("!?\\[([^\\]]*)\\]\\([^)]*\\)")
    nonisolated(unsafe) private static let comment = javaRegex("<!--.*?-->")
    nonisolated(unsafe) private static let listMark = javaRegex("^([-*+]|\\d+[.)])\\s+")
    nonisolated(unsafe) private static let listMarkAndBox = javaRegex("^([-*+]|\\d+[.)])\\s+(\\[[ xX]\\]\\s+)?")

    /// Kotlin's isBlank, trim and trimEnd: Unicode whitespace.
    private static func isBlank(_ s: String) -> Bool { s.allSatisfy { $0.isWhitespace } }
    private static func trimEnd(_ s: String) -> String {
        var t = Substring(s)
        while let c = t.last, c.isWhitespace { t.removeLast() }
        return String(t)
    }
    private static func trim(_ s: String) -> String {
        var t = Substring(s)
        while let c = t.first, c.isWhitespace { t.removeFirst() }
        while let c = t.last, c.isWhitespace { t.removeLast() }
        return String(t)
    }

    /// The Markdown under a heading as plain lines for a small card: headings, list items and code kept apart, links as
    /// their words, emphasis marks and comments dropped, runs of blank lines as one. Math stays as its TeX, unrendered.
    public static func pieceLines(_ md: String) -> [PieceLine] {
        var out: [PieceLine] = []
        var code = false
        for raw in lines(md) {
            if !code && !isBlank(raw) && isBlank(raw.replacing(comment, with: "")) { continue } // a line that is only a comment
            let t = trimEnd(code ? raw : raw.replacing(comment, with: ""))
            if String(t.drop { $0.isWhitespace }).hasPrefix("```") { code = !code; continue }
            if code { out.append(PieceLine("code", t)); continue }
            let inline = { (x: String) -> String in
                x.replacing(mdLink) { m in m.output[0].substring!.hasPrefix("!") ? "" : String(m.output[1].substring ?? "") }
                    .replacingOccurrences(of: "**", with: "").replacingOccurrences(of: "__", with: "").replacingOccurrences(of: "`", with: "")
            }
            let s = trim(t)
            if s.isEmpty {
                if let last = out.last, !last.text.isEmpty { out.append(PieceLine("text", "")) }
            } else if s.hasPrefix("#") {
                out.append(PieceLine("heading", inline(trim(String(s.drop { $0 == "#" })))))
            } else if s.contains(listMark) {
                out.append(PieceLine("bullet", inline(s.replacing(listMarkAndBox, with: ""))))
            } else {
                out.append(PieceLine("text", inline(trim(s.hasPrefix(">") ? String(s.dropFirst()) : s))))
            }
        }
        while let last = out.last, last.text.isEmpty, last.kind == "text" { out.removeLast() }
        return out
    }

    /// Where an overview stands: "empty" before it is written, "stale" once one of its notes changed since, else "ready".
    public static func overviewState(_ card: BoardCard) -> String {
        if card.made.isEmpty || card.text.isEmpty { return "empty" }
        if card.stale { return "stale" }
        return "ready"
    }

    // ---- JSON, as the core reads and writes it (core/mobile: ItinerariumJSON and SaveItinerarium) ----

    /// Kotlin's `(v as? Number)?.toInt()`: whole numbers wrap to 32 bits, others are cut towards zero first.
    private static func number(_ v: Any?) -> Int? {
        if let n = v as? Int { return Int(Int32(truncatingIfNeeded: n)) }
        if let d = v as? Decimal {
            var whole = Decimal(); var x = d
            NSDecimalRound(&whole, &x, 0, d < 0 ? .up : .down)
            return Int(Int32(truncatingIfNeeded: (whole as NSDecimalNumber).int64Value))
        }
        return nil
    }

    /// The board in an opened path: null when the path has none (the core then keeps the file's board as it is).
    public static func fromJson(_ list: [Any?]?) -> [BoardCard]? {
        guard let list else { return nil }
        return list.compactMap { c -> BoardCard? in
            guard let o = c as? JsonMap else { return nil }
            func s(_ m: JsonMap, _ k: String) -> String { m[k] as? String ?? "" }
            func i(_ k: String) -> Int { number(o[k]) ?? 0 }
            return BoardCard(
                id: s(o, "id"), kind: s(o, "kind"), on: s(o, "on"), x: i("x"), y: i("y"), text: s(o, "text"),
                items: ((o["items"] as? [Any?]) ?? []).compactMap { $0 as? JsonMap }.map { BoardItem(done: $0["done"] as? Bool == true, text: s($0, "text")) },
                notes: ((o["notes"] as? [Any?]) ?? []).compactMap { $0 as? JsonMap }.map {
                    BoardNote(title: s($0, "title"), path: s($0, "path"), id: s($0, "id"), state: s($0, "state"), part: s($0, "part"), area: s($0, "area"))
                },
                made: s(o, "made"), extra: s(o, "extra"), stale: o["stale"] as? Bool == true
            )
        }
    }

    /// One card as the core takes it: what the screen added (a note's state, an overview's staleness) is left out.
    public static func toJson(_ c: BoardCard) -> JsonMap {
        var m: JsonMap = [
            "id": c.id, "kind": c.kind, "on": c.on, "x": c.x, "y": c.y, "text": c.text,
            "items": c.items.map { (["done": $0.done, "text": $0.text] as JsonMap) } as [Any?],
            "notes": c.notes.map { n -> Any? in
                var nm: JsonMap = ["title": n.title, "path": n.path, "id": n.id]
                if !n.part.isEmpty { nm.put("part", n.part) }
                if !n.area.isEmpty { nm.put("area", n.area) }
                return nm
            },
        ]
        if !c.made.isEmpty { m.put("made", c.made) }
        if !c.extra.isEmpty { m.put("extra", c.extra) }
        return m
    }
}

/// "You are here" on a path: the stop whose note was opened last from the path, on this tablet only. It is kept in the
/// app's settings, never in the path's file, so two devices can be at different stops without a sync conflict. The
/// settings value is JSON, {"here":[{"path","note"}]}, newest first; the oldest of more than [KEEP] paths is dropped.
public enum ItinHere {
    private static let KEEP = 50

    private static func read(_ json: String?) -> [(String, String)] {
        guard let json, let o = try? MiniJson.parse(json) else { return [] }
        return ((o["here"] as? [Any?]) ?? []).compactMap { e in
            guard let m = e as? JsonMap, let p = m["path"] as? String, let n = m["note"] as? String else { return nil }
            return (p, n)
        }
    }

    /// The note ID of the stop this tablet is at on path [pathId], or "".
    public static func at(_ json: String?, _ pathId: String) -> String { read(json).first { $0.0 == pathId }?.1 ?? "" }

    /// [json] with this tablet at stop [noteId] of path [pathId].
    public static func set(_ json: String?, _ pathId: String, _ noteId: String) -> String {
        let list = ([(pathId, noteId)] + read(json).filter { $0.0 != pathId }).prefix(KEEP)
        return MiniJson.write(["here": list.map { (["path": $0.0, "note": $0.1] as JsonMap) } as [Any?]])
    }
}
