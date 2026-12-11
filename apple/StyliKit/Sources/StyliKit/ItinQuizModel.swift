import Foundation

// A path's ending and its quizzes, the parts with no screen (see DESIGN.md, Itinerarium, and itinquiz.js on the web).
// The ending is a few lines the atrium's reader writes from every stop, kept in the path's file. A quiz is a few
// questions the reader writes on the stops up to the one you are at; only its last score is kept, on this tablet.

/// A path's ending as opened. [made] tags the text it was written from; [skip] are the stops it left out (locked or
/// empty); [extra] are marker settings a newer version wrote, sent back as they came. [stale]: the stops changed since.
public struct PathEnding: Equatable, Hashable {
    public var text: String
    public var made: String
    public var skip: [String]
    public var extra: String
    public var stale: Bool

    public init(_ text: String, _ made: String = "", _ skip: [String] = [], _ extra: String = "", _ stale: Bool = false) {
        self.text = text; self.made = made; self.skip = skip; self.extra = extra; self.stale = stale
    }
}

/// One question: [answer] is the index of the right one of the four [choices]; [note] is the stop it comes from, or "".
public struct QuizQuestion: Equatable, Hashable {
    public var question: String
    public var choices: [String]
    public var answer: Int
    public var why: String
    public var note: String

    public init(_ question: String, _ choices: [String], _ answer: Int, _ why: String, _ note: String) {
        self.question = question; self.choices = choices; self.answer = answer; self.why = why; self.note = note
    }
}

/// A score: [right] of [of], at [at] (epoch milliseconds).
public struct QuizScore: Equatable, Hashable {
    public var right: Int
    public var of: Int
    public var at: Int

    public init(_ right: Int, _ of: Int, _ at: Int) { self.right = right; self.of = of; self.at = at }
}

/// Kotlin's `(v as? Number)?.toLong()` on what MiniJson reads: a whole number as it is, a decimal cut towards zero.
private func long(_ v: Any?) -> Int? {
    if let n = v as? Int { return n }
    if let d = v as? Decimal {
        var whole = Decimal(); var x = d
        NSDecimalRound(&whole, &x, 0, d < 0 ? .up : .down)
        return Int((whole as NSDecimalNumber).int64Value)
    }
    return nil
}

/// Kotlin's `(v as? Number)?.toInt()`: as [long], wrapped to 32 bits.
private func int(_ v: Any?) -> Int? { long(v).map { Int(Int32(truncatingIfNeeded: $0)) } }

public enum ItinQuiz {
    /// Keep in step with aiqueue.MaxPathNotes: the most stops an ending or a quiz is written from.
    public static let MAX_PATH_NOTES = 60
    /// The ending's place among the scores, and the quiz on the whole path.
    public static let END = "end"

    private static func readable(_ e: SyncCore.PathEntry) -> Bool { !e.id.isEmpty && e.state != "missing" && e.state != "trash" }

    /// The stops an ending covers: every stop with a note ID, in order.
    public static func endingNotes(_ entries: [SyncCore.PathEntry]) -> [String] { entries.filter(readable).map { $0.id } }

    /// The stops a quiz at stop [index] is on, and its focus: that stop and the ones before it, the nearest
    /// [MAX_PATH_NOTES]. A null [index] is the ending: the whole path, no focus. The focus is "" when the stop can't be read.
    public static func quizNotes(_ entries: [SyncCore.PathEntry], _ index: Int?) -> ([String], String) {
        let upTo = index == nil || index! >= entries.count ? entries : Array(entries.prefix(index! + 1))
        let notes = Array(upTo.filter(readable).map { $0.id }.suffix(MAX_PATH_NOTES))
        let focus = index.flatMap { entries.indices.contains($0) ? entries[$0].id : nil } ?? ""
        return (notes, notes.contains(focus) ? focus : "")
    }

    /// The titles of the stops in [skip], in path order.
    public static func skippedTitles(_ entries: [SyncCore.PathEntry], _ skip: [String]) -> [String] {
        entries.filter { skip.contains($0.id) }.map { $0.title }
    }

    /// "Last quiz: 4 of 5".
    public static func scoreText(_ s: QuizScore) -> String { "Last quiz: \(s.right) of \(s.of)" }

    /// The core's quiz answer, {"questions":[...],"skip":[...]}, as questions and the stops left out.
    public static func parse(_ json: String) throws -> ([QuizQuestion], [String]) {
        let o = try MiniJson.parse(json)
        let qs = ((o["questions"] as? [Any?]) ?? []).compactMap { e -> QuizQuestion? in
            guard let m = e as? JsonMap else { return nil }
            var choices: [String] = []
            for c in (m["choices"] as? [Any?]) ?? [] { guard let s = c as? String else { return nil }; choices.append(s) }
            guard let answer = int(m["answer"]) else { return nil }
            if choices.count < 2 || !choices.indices.contains(answer) { return nil }
            guard let question = m["question"] as? String else { return nil }
            return QuizQuestion(question, choices, answer, m["why"] as? String ?? "", m["note"] as? String ?? "")
        }
        let skip = ((o["skip"] as? [Any?]) ?? []).compactMap { $0 as? String }
        return (qs, skip)
    }
}

/// The last quiz score at each stop of a path, on this tablet only, as "You are here" is ([ItinHere]): kept in the app's
/// settings, never in the path's file, so two devices never clash over them. The settings value is JSON,
/// {"quiz":[{"path","scores":{stop:{"right","of","at"}}}]}, newest path first; the oldest of more than [KEEP] is dropped.
public enum ItinScores {
    private static let KEEP = 50

    /// Each path's scores by stop, in the order they were written (an array: Kotlin's map keeps that order, Swift's does not).
    private static func read(_ json: String?) -> [(String, [(String, QuizScore)])] {
        guard let json, let o = try? MiniJson.parse(json) else { return [] } // Kotlin catches the IllegalArgumentException
        return ((o["quiz"] as? [Any?]) ?? []).compactMap { e in
            guard let m = e as? JsonMap, let p = m["path"] as? String else { return nil }
            let s = ((m["scores"] as? JsonMap) ?? JsonMap()).compactMap { (stop, v) -> (String, QuizScore)? in
                guard let x = v as? JsonMap, let right = int(x["right"]), let of = int(x["of"]) else { return nil }
                return (stop, QuizScore(right, of, long(x["at"]) ?? 0))
            }
            return (p, s)
        }
    }

    /// The last score at [stop] (a note ID, or [ItinQuiz.END]) of path [pathId], or null.
    public static func last(_ json: String?, _ pathId: String, _ stop: String) -> QuizScore? {
        read(json).first { $0.0 == pathId }?.1.first { $0.0 == stop }?.1
    }

    /// [json] with the score [right] of [of] at [stop] of path [pathId].
    public static func set(_ json: String?, _ pathId: String, _ stop: String, _ right: Int, _ of: Int,
                           _ at: Int = Int(Date().timeIntervalSince1970 * 1000)) -> String {
        let all = read(json)
        var mine = all.first { $0.0 == pathId }?.1 ?? []
        let score = QuizScore(right, of, at)
        // Kotlin's map + pair: a stop already there keeps its place with the new score.
        if let i = mine.firstIndex(where: { $0.0 == stop }) { mine[i].1 = score } else { mine.append((stop, score)) }
        let list = ([(pathId, mine)] + all.filter { $0.0 != pathId }).prefix(KEEP)
        return MiniJson.write(["quiz": list.map { (p, s) -> Any? in
            ["path": p, "scores": JsonMap(s.map { (k, q) -> (String, Any?) in (k, ["right": q.right, "of": q.of, "at": q.at] as JsonMap) })] as JsonMap
        } as [Any?]])
    }
}
