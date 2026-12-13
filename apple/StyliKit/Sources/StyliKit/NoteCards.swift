import Foundation

// From NoteCards.kt: the model and the rules. NoteCardsSection and FolderCards are a screen and a file writer that need
// the Go core's own functions, so they stay with the app.
//
// A note's sticky notes and to-dos (DESIGN.md, Nexus paths): cards that belong to the note and show wherever it is. A typed
// note keeps them at the end of its Markdown, after a marker; a notebook in a file of its own, styli-cards.md. The core
// reads and writes them (core/mobile/cards.go).

/// One line of a to-do list.
public struct CardItem: Equatable, Hashable {
    public var done: Bool, text: String
    public init(_ done: Bool, _ text: String) { self.done = done; self.text = text }
}

/// A card: [kind] "sticky" (its [text] is a few lines) or "todo" ([text] an optional title, and [items]). A kind this version
/// does not know is kept as it came. [extra] is header settings a newer Styli wrote, sent back as they came.
public struct NoteCard: Equatable, Hashable, Identifiable {
    public var id: String, kind: String, text: String, items: [CardItem], extra: String
    public init(_ id: String, _ kind: String, _ text: String = "", _ items: [CardItem] = [], _ extra: String = "") {
        self.id = id; self.kind = kind; self.text = text; self.items = items; self.extra = extra
    }
}

/// A note's cards as read. [readonly]: the note is marked as a conflict, settled in the editor first. [open] counts the
/// to-do items not ticked.
public struct NoteCardsLoaded: Equatable {
    public var cards: [NoteCard], version: String, readonly: Bool, open: Int
    public init(_ cards: [NoteCard], _ version: String = "", _ readonly: Bool = false, _ open: Int = 0) {
        self.cards = cards; self.version = version; self.readonly = readonly; self.open = open
    }
}

public enum NoteCards {
    public static let STICKY = "sticky"
    public static let TODO = "todo"
    /// The hidden line a typed note's cards block starts with (notecards.Marker in the core).
    public static let MARKER = "<!-- styli:cards -->"

    /// The core's JSON, {"cards":[{"id","kind","text","items":[{"done","text"}],"extra"}],"version","readonly","open"}.
    public static func parse(_ json: String) throws -> NoteCardsLoaded {
        let o = try MiniJson.parse(json)
        func s(_ m: JsonMap, _ k: String) -> String { m[k] as? String ?? "" }
        let cards = ((o["cards"] as? [Any?]) ?? []).compactMap { $0 as? JsonMap }.map { c in
            NoteCard(s(c, "id"), s(c, "kind"), s(c, "text"),
                     ((c["items"] as? [Any?]) ?? []).compactMap { $0 as? JsonMap }.map { CardItem(($0["done"] as? Bool) == true, s($0, "text")) },
                     s(c, "extra"))
        }
        let open: Int
        if let n = o["open"] as? Int { open = n } else if let d = o["open"] as? Decimal { open = NSDecimalNumber(decimal: d).intValue } else { open = openCount(cards) }
        return NoteCardsLoaded(cards, s(o, "version"), (o["readonly"] as? Bool) == true, open)
    }

    /// One card as the core takes it.
    public static func toJson(_ c: NoteCard) -> String {
        var m: JsonMap = ["id": c.id, "kind": c.kind, "text": c.text]
        m.put("items", c.items.map { (["done": $0.done, "text": $0.text] as JsonMap) as Any? })
        if !c.extra.isEmpty { m.put("extra", c.extra) }
        return MiniJson.write(m)
    }

    /// How many to-do items are not ticked yet.
    public static func openCount(_ cards: [NoteCard]) -> Int {
        cards.filter { $0.kind == TODO }.reduce(0) { n, c in n + c.items.filter { !$0.done }.count }
    }

    /// "2 to-dos" for a cover or a card; "" for none.
    public static func openText(_ n: Int) -> String { n <= 0 ? "" : "\(n) \(n == 1 ? "to-do" : "to-dos")" }

    /// The opening of a fenced code block: up to three spaces, then three or more backticks or tildes.
    private static func fenceMark(_ line: String) -> String? {
        var rest = Substring(line)
        var spaces = 0
        while rest.first == " " && spaces < 4 { rest = rest.dropFirst(); spaces += 1 }
        if spaces > 3 { return nil }
        guard let c = rest.first, c == "`" || c == "~" else { return nil }
        let run = rest.prefix { $0 == c }
        return run.count >= 3 ? String(run) : nil
    }

    /// Kotlin's trimEnd(' ', '\t', '\r', '\n').
    static func trimLineEnds(_ s: String) -> String {
        var u = Substring(s)
        while let c = u.unicodeScalars.last, c == " " || c == "\t" || c == "\r" || c == "\n" { u = Substring(u.unicodeScalars.dropLast()) }
        return String(u)
    }

    /// Kotlin's trimEnd(): every whitespace character off the end.
    static func trimEnd(_ s: String) -> String {
        var u = Substring(s)
        while let c = u.unicodeScalars.last, c.properties.isWhitespace { u = Substring(u.unicodeScalars.dropLast()) }
        return String(u)
    }

    /// A note's Markdown as (its own text, its cards block), as the core's notecards.Split: the block is the marker line and
    /// everything after it, trimmed, or "" when there is none. A marker inside a code block is only text.
    public static func split(_ md: String) -> (String, String) {
        let lines = md.split(separator: "\n", omittingEmptySubsequences: false).map(String.init)
        var open = ""
        for (i, line) in lines.enumerated() {
            if let mark = fenceMark(line) {
                if open.isEmpty { open = String(mark.prefix(1)) } else if mark.hasPrefix(open) { open = "" }
                continue
            }
            if open.isEmpty && line.trimmingCharacters(in: .whitespacesAndNewlines) == MARKER {
                return (lines[0..<i].joined(separator: "\n"), trimLineEnds(lines[i...].joined(separator: "\n")))
            }
        }
        return (md, "")
    }

    /// The text and the block back together, as the core's notecards.Join.
    public static func join(_ body: String, _ block: String) -> String {
        if block.allSatisfy({ $0.isWhitespace }) { return body }
        let b = trimLineEnds(body)
        return b.isEmpty ? block + "\n" : b + "\n\n" + block + "\n"
    }
}

/// Where a note's cards are read and written: through the core, or, for the notebook open in this app, in its own folder.
public protocol CardStore: AnyObject {
    func load() throws -> NoteCardsLoaded
    func put(_ card: NoteCard, at: Int) throws -> NoteCardsLoaded
    func remove(_ id: String) throws -> NoteCardsLoaded
}

/// The cards of the note [noteId], through the core. The core refuses a notebook that is open in the app.
public final class CoreCards: CardStore {
    private let core: () throws -> CoreAPI
    private let noteId: String
    public init(_ noteId: String, core: @escaping () throws -> CoreAPI) { self.noteId = noteId; self.core = core }
    public func load() throws -> NoteCardsLoaded { try core().cards(noteId) }
    public func put(_ card: NoteCard, at: Int) throws -> NoteCardsLoaded { try core().putCard(noteId, card, at) }
    public func remove(_ id: String) throws -> NoteCardsLoaded { try core().removeCard(noteId, id) }
}

/// A new card's id: eight characters from a-z and 0-9, as the web's and the Kotlin's.
public func newCardId() -> String {
    var g = SystemRandomNumberGenerator()
    return newCardId(random: &g)
}

public func newCardId<R: RandomNumberGenerator>(random: inout R) -> String {
    let abc = Array("abcdefghijklmnopqrstuvwxyz0123456789")
    return String((0..<8).map { _ in abc[Int.random(in: 0..<abc.count, using: &random)] })
}
