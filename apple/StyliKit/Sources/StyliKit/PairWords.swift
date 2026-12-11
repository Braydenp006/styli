// Ported from PairWords.kt.

import Foundation

/// How the magic words being typed read so far, from the core's `Mobile.readWords` (the same reading the desktop app's
/// join screen uses): each word as it reads ("" where it fits no word or several), whether all four read so Pair can be
/// pressed, what is wrong with the words finished so far, and the words the one being typed could become.
public struct WordReading: Equatable {
    public let words: [String]
    public let ready: Bool
    public let problem: String
    public let suggest: [String]

    public init(_ words: [String], _ ready: Bool, _ problem: String, _ suggest: [String]) {
        self.words = words; self.ready = ready; self.problem = problem; self.suggest = suggest
    }

    /// "Reads as: amber anchor anvil apple" when some words were typed by their beginnings, otherwise "".
    public func readsAs(_ typed: String) -> String {
        if !ready { return "" }
        let whole = words.joined(separator: " ")
        return whole == splitTyped(typed).joined(separator: " ") ? "" : "Reads as: \(whole)"
    }

    public static let EMPTY = WordReading([], false, "", [])

    /// Throws on JSON that does not parse, as Kotlin's MiniJson does (the caller falls back to [EMPTY]).
    public static func parse(_ json: String) throws -> WordReading {
        let m = try MiniJson.parse(json)
        func strings(_ k: String) -> [String] { (m[k] as? [Any?])?.map { $0 as? String ?? "" } ?? [] }
        return WordReading(strings("words"), m["ready"] as? Bool == true, m["problem"] as? String ?? "", strings("suggest"))
    }
}

/// Kotlin's `[\s,.\-]+`: \s is ASCII whitespace there (space, tab, newline, vertical tab, form feed, return).
private func isSeparator(_ c: Character) -> Bool { " \t\n\u{0B}\u{0C}\r,.-".contains(c) }

private func splitTyped(_ typed: String) -> [String] { typed.lowercased().split(whereSeparator: isSeparator).map(String.init) }

/// The words field after a suggested word is tapped: the word being typed (the last one) becomes [word], then a space.
public func completeLastWord(_ typed: String, _ word: String) -> String {
    // Kotlin's isWhitespace() is Unicode's, as Character.isWhitespace is
    let cut = typed.lastIndex(where: { $0.isWhitespace || $0 == "," || $0 == "." || $0 == "-" }).map { typed.index(after: $0) } ?? typed.startIndex
    return String(typed[..<cut]) + word + " "
}

/// The atrium to fill in by itself: the only one found on the network, while the address field is still empty.
public func loneAtrium(_ found: [(String, String)], _ addr: String) -> String? { addr.isEmpty && found.count == 1 ? found[0].1 : nil }
