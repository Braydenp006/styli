import Foundation

// The App Group the widgets and the iMessage app read: today's note, the nexus map and the note index, shared as JSON.

/// The App Group the tablet app, the widgets and the iMessage app share.
public enum AppGroup {
    public static let id = "group.app.styli.ink"

    /// The group's shared folder, nil when the app has no group (a test, or a build without one).
    public static var containerURL: URL? {
        #if canImport(Darwin)
        FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: id)
        #else
        nil
        #endif
    }
}

/// Today's note as a widget shows it: the tasks still open, how many are done, and its first lines.
public struct DailySnapshot: Codable, Equatable, Sendable {
    public let dateTitle: String
    public let exists: Bool
    public let isInk: Bool
    public let previewLines: [String]
    public let openTasks: [String]
    public let doneTasksCount: Int

    public init(dateTitle: String, exists: Bool, isInk: Bool, previewLines: [String], openTasks: [String], doneTasksCount: Int) {
        self.dateTitle = dateTitle
        self.exists = exists
        self.isInk = isInk
        self.previewLines = previewLines
        self.openTasks = openTasks
        self.doneTasksCount = doneTasksCount
    }

    /// [text] read as Markdown: up to 6 open tasks, the done tasks counted, and up to 5 preview lines.
    /// HTML comments are skipped, and a leading "# " comes off a preview line.
    public static func fromMarkdown(dateTitle: String, text: String) -> DailySnapshot {
        var open: [String] = []
        var done = 0
        var preview: [String] = []
        for raw in text.components(separatedBy: .newlines) {
            var line = raw.trimmingCharacters(in: .whitespaces)
            if line.isEmpty || line.hasPrefix("<!--") || line.hasPrefix("-->") { continue }
            if let cut = line.range(of: "<!--") {
                line = String(line[line.startIndex..<cut.lowerBound]).trimmingCharacters(in: .whitespaces)
                if line.isEmpty { continue }
            }
            if let task = taskParts(line) {
                if task.done {
                    done += 1
                } else if !task.text.isEmpty && open.count < 6 {
                    open.append(task.text)
                }
                continue
            }
            var plain = line
            while plain.hasPrefix("#") { plain.removeFirst() }
            plain = plain.trimmingCharacters(in: .whitespaces)
            if !plain.isEmpty && preview.count < 5 { preview.append(plain) }
        }
        return DailySnapshot(dateTitle: dateTitle, exists: true, isInk: false, previewLines: preview,
                             openTasks: open, doneTasksCount: done)
    }
}

/// A checkbox line: whether it is ticked, and its text.
private func taskParts(_ line: String) -> (done: Bool, text: String)? {
    for marker in ["- ", "* "] where line.hasPrefix(marker) {
        let rest = String(line.dropFirst(marker.count))
        guard rest.hasPrefix("[ ]") || rest.hasPrefix("[x]") || rest.hasPrefix("[X]") else { return nil }
        let done = rest.hasPrefix("[x]") || rest.hasPrefix("[X]")
        return (done, String(rest.dropFirst(3)).trimmingCharacters(in: .whitespaces))
    }
    return nil
}

/// [xs] at [i], or [fallback] when the list is shorter than the map's ids.
private func value<T>(_ xs: [T], _ i: Int, _ fallback: T) -> T {
    xs.indices.contains(i) ? xs[i] : fallback
}

/// A note on the shared nexus map, its place normalized into the widget's square.
public struct NexusNodeSnapshot: Codable, Equatable, Sendable {
    public let title: String
    public let x: Double
    public let y: Double
    public let degree: Int
    public let topicIndex: Int
    /// True for a notebook: the Nexus draws those as rounded squares rather than dots.
    public let notebook: Bool

    public init(title: String, x: Double, y: Double, degree: Int, topicIndex: Int, notebook: Bool = false) {
        self.title = title
        self.x = x
        self.y = y
        self.degree = degree
        self.topicIndex = topicIndex
        self.notebook = notebook
    }

    private enum CodingKeys: String, CodingKey { case title, x, y, degree, topicIndex, notebook }

    /// A snapshot written before notebooks were drawn square reads them as dots.
    public init(from decoder: any Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        title = try c.decode(String.self, forKey: .title)
        x = try c.decode(Double.self, forKey: .x)
        y = try c.decode(Double.self, forKey: .y)
        degree = try c.decode(Int.self, forKey: .degree)
        topicIndex = try c.decode(Int.self, forKey: .topicIndex)
        notebook = try c.decodeIfPresent(Bool.self, forKey: .notebook) ?? false
    }
}

/// The nexus map as a widget or the iMessage app draws it: the best connected notes, and the links between them.
public struct NexusSnapshot: Codable, Equatable, Sendable {
    public let noteCount: Int
    public let linkCount: Int
    public let nodes: [NexusNodeSnapshot]
    public let edges: [[Int]]
    /// Each link's strength (0 to 1, as the atrium scores it), one per edge: it is how dark the map draws the link.
    public let edgeStrengths: [Double]
    /// Each topic's tone (0 to 1): where along the palette's five stops its colour is taken from.
    public let topicTones: [Double]

    public init(noteCount: Int, linkCount: Int, nodes: [NexusNodeSnapshot], edges: [[Int]],
                edgeStrengths: [Double] = [], topicTones: [Double] = []) {
        self.noteCount = noteCount
        self.linkCount = linkCount
        self.nodes = nodes
        self.edges = edges
        self.edgeStrengths = edgeStrengths
        self.topicTones = topicTones
    }

    private enum CodingKeys: String, CodingKey { case noteCount, linkCount, nodes, edges, edgeStrengths, topicTones }

    /// A snapshot written before links carried their strength reads every link the same, and every topic at the middle.
    public init(from decoder: any Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        noteCount = try c.decode(Int.self, forKey: .noteCount)
        linkCount = try c.decode(Int.self, forKey: .linkCount)
        nodes = try c.decode([NexusNodeSnapshot].self, forKey: .nodes)
        edges = try c.decode([[Int]].self, forKey: .edges)
        edgeStrengths = try c.decodeIfPresent([Double].self, forKey: .edgeStrengths) ?? []
        topicTones = try c.decodeIfPresent([Double].self, forKey: .topicTones) ?? []
    }

    /// [map] cut to its [maxNodes] best connected notes, their x and y into 0.08 to 0.92, and the links
    /// between the kept notes as pairs of their new indices.
    public static func fromMap(_ map: NexusMap, maxNodes: Int = 48) -> NexusSnapshot {
        var order = Array(0..<map.size)
        func degree(_ i: Int) -> Int { value(map.links, i, [Int]()).count }
        order.sort { a, b in
            let da = degree(a), db = degree(b)
            return da != db ? da > db : a < b
        }
        let kept = Array(order.prefix(Swift.max(maxNodes, 0)))
        let xs = kept.map { value(map.x, $0, 0.0) }
        let ys = kept.map { value(map.y, $0, 0.0) }
        let x0 = xs.min() ?? 0.0, x1 = xs.max() ?? 0.0
        let y0 = ys.min() ?? 0.0, y1 = ys.max() ?? 0.0
        func norm(_ v: Double, _ lo: Double, _ hi: Double) -> Double {
            hi > lo ? 0.08 + (v - lo) / (hi - lo) * 0.84 : 0.5
        }
        let nodes = kept.enumerated().map { k, i in
            NexusNodeSnapshot(title: value(map.titles, i, ""), x: norm(xs[k], x0, x1), y: norm(ys[k], y0, y1),
                              degree: degree(i), topicIndex: value(map.topic, i, -1),
                              notebook: value(map.notebook, i, false))
        }
        var at = [Int: Int]()
        for (k, i) in kept.enumerated() { at[i] = k }
        var edges: [[Int]] = []
        var strengths: [Double] = []
        for e in map.ea.indices {
            let a = at[map.ea[e]], b = at[value(map.eb, e, -1)]
            guard let a = a, let b = b else { continue }
            edges.append([a, b])
            strengths.append(value(map.score, e, 0.5))
        }
        return NexusSnapshot(noteCount: map.size, linkCount: map.ea.count, nodes: nodes, edges: edges,
                             edgeStrengths: strengths, topicTones: map.tone)
    }
}

/// Everything a widget reads at once.
public struct WidgetSnapshot: Codable, Equatable, Sendable {
    public let updatedAt: Date
    public let daily: DailySnapshot?
    public let nexus: NexusSnapshot?

    public init(updatedAt: Date, daily: DailySnapshot?, nexus: NexusSnapshot?) {
        self.updatedAt = updatedAt
        self.daily = daily
        self.nexus = nexus
    }
}

/// A note in the index the iMessage app picks from.
public struct SharedNoteEntry: Codable, Equatable, Identifiable, Sendable {
    public let id: String
    public let title: String
    public let folder: String
    public let relPath: String
    /// "markdown", "ink" or "pdf".
    public let kind: String
    public let snippet: String
    public let updatedMs: Int64

    public init(id: String, title: String, folder: String, relPath: String, kind: String, snippet: String, updatedMs: Int64) {
        self.id = id
        self.title = title
        self.folder = folder
        self.relPath = relPath
        self.kind = kind
        self.snippet = snippet
        self.updatedMs = updatedMs
    }
}

/// A folder in the index the iMessage app shelves: its path from the library root, its colour, and how many notes it
/// holds (its own and those in the folders below it), so the picker can draw the portfolio the Tabularium draws.
public struct SharedFolderEntry: Codable, Equatable, Identifiable, Sendable {
    public let id: String
    public let name: String
    /// The folder's own colour (ARGB), or nil for one left in the theme's neutral ink.
    public let color: UInt32?
    public let count: Int
    public let pinned: Bool

    public init(id: String, name: String, color: UInt32?, count: Int, pinned: Bool) {
        self.id = id
        self.name = name
        self.color = color
        self.count = count
        self.pinned = pinned
    }
}

/// The note index the iMessage app searches.
public struct SharedNotesIndex: Codable, Equatable, Sendable {
    public let updatedAt: Date
    public let notes: [SharedNoteEntry]
    public let folders: [SharedFolderEntry]

    public init(updatedAt: Date, notes: [SharedNoteEntry], folders: [SharedFolderEntry] = []) {
        self.updatedAt = updatedAt
        self.notes = notes
        self.folders = folders
    }

    /// An index written before folders were shelved reads with none of them, rather than failing to load.
    public init(from decoder: any Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        updatedAt = try c.decode(Date.self, forKey: .updatedAt)
        notes = try c.decode([SharedNoteEntry].self, forKey: .notes)
        folders = try c.decodeIfPresent([SharedFolderEntry].self, forKey: .folders) ?? []
    }
}

/// Reading and writing the App Group's JSON files.
public enum AppGroupStore {
    public static let widgetFile = "widget-snapshot.json"
    public static let notesIndexFile = "shared-notes.json"
    public static let clipsIndexFile = "shared-clips.json"

    /// [value] written to [filename] in [dir], replaced in one step.
    public static func save<T: Encodable>(_ value: T, filename: String, in dir: URL? = AppGroup.containerURL) throws {
        guard let dir else { throw CocoaError(.fileNoSuchFile) }
        let data = try JSONEncoder().encode(value)
        try data.write(to: dir.appendingPathComponent(filename), options: .atomic)
    }

    /// [filename] in [dir] read as [type], or nil when there is no group, no file, or it cannot be read.
    public static func load<T: Decodable>(_ type: T.Type, filename: String, in dir: URL? = AppGroup.containerURL) -> T? {
        guard let dir else { return nil }
        guard let data = try? Data(contentsOf: dir.appendingPathComponent(filename)) else { return nil }
        return try? JSONDecoder().decode(type, from: data)
    }
}

/// One Audire recording the app copied into the app group as an .m4a (in "shared-audio"), for the iMessage app to send
/// together with its note.
public struct SharedClipEntry: Codable, Equatable, Identifiable, Sendable {
    public let id: String
    public let title: String
    /// The note's path from the library root, as SharedNoteEntry.relPath has it (its copy may be in "shared-files").
    public let notePath: String
    /// The .m4a's name in "shared-audio".
    public let file: String
    public let lengthMs: Int64
    public let madeMs: Int64

    public init(id: String, title: String, notePath: String, file: String, lengthMs: Int64, madeMs: Int64) {
        self.id = id
        self.title = title
        self.notePath = notePath
        self.file = file
        self.lengthMs = lengthMs
        self.madeMs = madeMs
    }
}

/// The recordings the iMessage app offers, newest first.
public struct SharedClipsIndex: Codable, Equatable, Sendable {
    public let clips: [SharedClipEntry]
    public init(clips: [SharedClipEntry]) { self.clips = clips }
}
