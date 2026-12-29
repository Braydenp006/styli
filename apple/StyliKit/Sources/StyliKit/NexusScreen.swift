import Foundation

// From NexusScreen.kt: only the map. NexusScreen, its chart and its cards are a screen and stay with the app.

/// The atrium's Nexus map, as GET /sync/v1/nexus sends it (core/internal/syncsrv/nexus.go). Indices tie it together.
public struct NexusMap {
    public let ids: [String]
    public let titles: [String]
    public let folders: [String]
    public let notebook: [Bool]
    public let x: [Double]
    public let y: [Double]
    public let topic: [Int]
    public let ea: [Int]
    public let eb: [Int]
    public let score: [Double]
    public let reason: [String]
    public let topicName: [String]
    public let tone: [Double]
    public let topicIcon: [String] // each topic's icon as SVG path data on the 24 grid, "" for none (an older atrium)
    public let links: [[Int]] // edge indices per note
    /// When the atrium sent this map (RFC 3339), on a map kept on this device while the atrium can't be reached; "" for a live map.
    public let saved: String
    /// The atrium couldn't be reached: this is the kept map (`saved`) or, with nothing kept yet, an empty one.
    public let away: Bool
    /// When this device last synced (RFC 3339), on an empty map while the atrium is away; "" if not since it started.
    public let synced: String
    /// The map was made on this device by the on-device linking model, not sent by the atrium.
    public let here: Bool
    /// Made here with no linking model yet: the notes as they are, with no links between them.
    public let plain: Bool

    public init(_ ids: [String], _ titles: [String], _ folders: [String], _ notebook: [Bool],
                _ x: [Double], _ y: [Double], _ topic: [Int],
                _ ea: [Int], _ eb: [Int], _ score: [Double], _ reason: [String],
                _ topicName: [String], _ tone: [Double], _ topicIcon: [String] = [], _ saved: String = "",
                _ away: Bool = false, _ synced: String = "", _ here: Bool = false, _ plain: Bool = false) {
        self.ids = ids; self.titles = titles; self.folders = folders; self.notebook = notebook
        self.x = x; self.y = y; self.topic = topic; self.ea = ea; self.eb = eb; self.score = score; self.reason = reason
        self.topicName = topicName; self.tone = tone; self.saved = saved
        self.away = away; self.synced = synced; self.here = here; self.plain = plain
        self.topicIcon = topicIcon.count == topicName.count ? topicIcon : Array(repeating: "", count: topicName.count)
        var links = Array(repeating: [Int](), count: ids.count)
        for e in ea.indices { links[ea[e]].append(e); links[eb[e]].append(e) }
        self.links = links
    }

    public var size: Int { ids.count }

    /// What the Nexus has to show: the skeleton while the core starts or the map loads, the map itself, or why it can't.
    public enum Readiness: Equatable {
        case loading
        case fetch
        case off(String, offer: Bool)
    }

    public static let needsSource = "Run the Nexus on your atrium, or get the on-device linking model to link your notes on this device."

    /// The skeleton stands in while the core opens and while the map loads; the prompt only once there is nothing to wait
    /// for. An open core always has a map: the atrium's, one linked here, or the notes as they are.
    public static func readiness(hasCore: Bool, openError: String?, hasFolder: Bool, folderProblem: String?) -> Readiness {
        guard hasCore else {
            if let openError { return .off(openError, offer: false) }
            if !hasFolder { return .off(folderProblem ?? needsSource, offer: folderProblem == nil) }
            return .loading
        }
        return .fetch
    }

    /// The line a map shows while the atrium is away ("Saved map from 3 h ago. …", or why it is empty), or nil for a live map.
    public var savedLine: String? {
        if plain { return size == 0 ? nil : "These are your notes as they are. To link related ones, get the on-device linking model in Settings, On-device AI, or pair with an atrium." }
        if here { return "Linked on this device with the on-device linking model." }
        if !saved.isEmpty { return "Saved map from \(relativeTimeText(saved)). The atrium can't be reached. New links show once it's back, or get the on-device linking model in Settings, On-device AI." }
        if away && !synced.isEmpty { return "Last synced with the atrium \(relativeTimeText(synced)). The atrium can't be reached. Get the on-device linking model in Settings, On-device AI to link your notes here." }
        if away { return "No map from the atrium yet. It can't be reached. Get the on-device linking model in Settings, On-device AI to link your notes here." }
        return nil
    }

    /// The notes linked to [i], strongest first, each with the AI's reason.
    public func near(_ i: Int) -> [(Int, String)] {
        // Kotlin's sortedByDescending is stable: equal scores keep their order.
        links[i].enumerated().sorted { a, b in score[a.element] != score[b.element] ? score[a.element] > score[b.element] : a.offset < b.offset }
            .map { e in (ea[e.element] == i ? eb[e.element] : ea[e.element], reason[e.element]) }
    }

    /// Reads the atrium's JSON; throws where org.json would (a missing field, a link to a note the map does not have).
    public static func parse(_ json: String) throws -> NexusMap {
        let o = try CoreJson.object(json)
        func arr(_ k: String) throws -> [[String: Any]] {
            guard let a = CoreJson.array(o[k]) else { throw CoreJson.Bad(message: "JSONObject[\"\(k)\"] is not a JSONArray.") }
            return try a.map { guard let x = $0 as? [String: Any] else { throw CoreJson.Bad(message: "not a JSONObject") }; return x }
        }
        let n = try arr("nodes"); let e = try arr("edges"); let t = try arr("topics")
        let count = n.count
        let ea = try e.map { try CoreJson.requireInt($0, "a") }; let eb = try e.map { try CoreJson.requireInt($0, "b") }
        guard ea.allSatisfy({ (0..<count).contains($0) }) && eb.allSatisfy({ (0..<count).contains($0) }) else {
            throw CoreJson.Bad(message: "a link to a note the map does not have")
        }
        return NexusMap(
            try n.map { try CoreJson.requireString($0, "id") }, n.map { CoreJson.string($0["title"]) }, n.map { CoreJson.string($0["folder"]) },
            n.map { CoreJson.string($0["kind"]) == "notebook" },
            try n.map { try CoreJson.requireDouble($0, "x") }, try n.map { try CoreJson.requireDouble($0, "y") },
            n.map { let k = CoreJson.int($0["topic"], -1); return k < t.count ? k : -1 },
            ea, eb, e.map { CoreJson.double($0["score"], 0.0) }, e.map { CoreJson.string($0["reason"]) },
            t.map { CoreJson.string($0["name"]) }, t.map { CoreJson.double($0["tone"], 0.0) }, t.map { CoreJson.string($0["icon"]) },
            CoreJson.string(o["saved"]), CoreJson.bool(o["away"]), CoreJson.string(o["synced"]), CoreJson.bool(o["here"]), CoreJson.bool(o["plain"])
        )
    }

    /// The view that fits the map's notes into w by h (dp) with [pad] round it (nexuslayout.js fitView).
    public static func fit(_ m: NexusMap, _ w: Double, _ h: Double, _ pad: Double) -> NexusView {
        if m.size == 0 || w <= 0 || h <= 0 { return NexusView(1.0, 0.0, 0.0) }
        let x0 = m.x.min()!, x1 = m.x.max()!, y0 = m.y.min()!, y1 = m.y.max()!
        let s = (0.85 * Swift.min(Swift.max(w - 2 * pad, 1.0) / Swift.max(x1 - x0, 1.0), Swift.max(h - 2 * pad, 1.0) / Swift.max(y1 - y0, 1.0))).coerceIn(0.15, 6.0)
        return NexusView(s, -(x0 + x1) / 2 * s, -(y0 + y1) / 2 * s)
    }

    /// The list's groups: each topic with its notes, biggest first (ties by topic order), then the notes with no topic
    /// as topic -1, each group's notes in map order (DESIGN.md, Nexus list).
    public func groups() -> [(topic: Int, notes: [Int])] {
        var by = Array(repeating: [Int](), count: topicName.count)
        var loose: [Int] = []
        for i in 0..<size { if topic[i] >= 0 { by[topic[i]].append(i) } else { loose.append(i) } }
        var out = by.enumerated().filter { !$0.element.isEmpty }.map { (topic: $0.offset, notes: $0.element) }
            .sorted { $0.notes.count != $1.notes.count ? $0.notes.count > $1.notes.count : $0.topic < $1.topic }
        if !loose.isEmpty { out.append((topic: -1, notes: loose)) }
        return out
    }

    public static func dot(_ links: Int) -> Float { 6 + Float(Swift.min(links, 12)) * 0.5 } // 6 to 12 dp by how connected a note is (nexus.js DOT)
}
