import Foundation

// "Bring in a folder": what the core finds on the disk, and what it says after taking a copy.
// The core answers two JSON shapes; here they are decoded, and read back as sentences.

/// A note folder the core found, and whether it can take it in.
public struct FoundFolder: Decodable, Identifiable, Equatable, Sendable {
    public let path: String
    public let name: String
    public let app: String
    public let notes: Int
    public let bytes: Int64
    public let canImport: Bool
    public let why: String?

    public var id: String { path + "|" + app }

    enum CodingKeys: String, CodingKey {
        case path, name, app, notes, bytes
        case canImport = "can_import"
        case why
    }
}

/// What the core did with a folder it took in.
public struct FolderReport: Decodable, Equatable, Sendable {
    public let folder: String
    public let mdNotes: Int
    public let notebooks: Int
    public let files: Int
    public let linksKept: Int
    public let renamed: Int
    public let skipped: [String]

    enum CodingKeys: String, CodingKey {
        case folder
        case mdNotes = "md_notes"
        case notebooks, files
        case linksKept = "links_kept"
        case renamed, skipped
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        folder = try c.decode(String.self, forKey: .folder)
        mdNotes = try c.decode(Int.self, forKey: .mdNotes)
        notebooks = try c.decode(Int.self, forKey: .notebooks)
        files = try c.decode(Int.self, forKey: .files)
        linksKept = try c.decode(Int.self, forKey: .linksKept)
        renamed = try c.decode(Int.self, forKey: .renamed)
        skipped = try c.decodeIfPresent([String].self, forKey: .skipped) ?? []
    }
}

public enum FolderImport {
    /// The core's `find` answer, or nothing when the JSON is not one.
    public static func parseFound(_ json: String) -> [FoundFolder] {
        struct Found: Decodable { let found: [FoundFolder] }
        guard let data = json.data(using: .utf8),
              let got = try? JSONDecoder().decode(Found.self, from: data) else { return [] }
        return got.found
    }

    public static func parseReport(_ json: String) -> FolderReport? {
        guard let data = json.data(using: .utf8) else { return nil }
        return try? JSONDecoder().decode(FolderReport.self, from: data)
    }

    /// The app's name as a person reads it.
    public static func appLabel(_ app: String) -> String {
        switch app {
        case "obsidian": return "Obsidian vault"
        case "logseq": return "Logseq graph"
        case "joplin": return "Joplin export"
        case "markdown": return "Markdown folder"
        case "notability": return "Notability notes"
        case "samsung": return "Samsung Notes"
        case "goodnotes": return "GoodNotes notebooks"
        case "collanote": return "CollaNote notes"
        case "evernote": return "Evernote exports"
        case "notion": return "Notion export"
        default: return app
        }
    }

    public static func plural(_ n: Int, _ one: String) -> String {
        "\(n) \(one)\(n == 1 ? "" : "s")"
    }

    public static func sizeText(_ bytes: Int64) -> String {
        if bytes < 1_000_000 { return "under 1 MB" }
        if bytes < 1_000_000_000 { return "\(Int((Double(bytes) / 1e6).rounded())) MB" }
        return String(format: "%.1f GB", Double(bytes) / 1e9)
    }

    /// One line per folder on the list of what was found.
    public static func foundLine(_ f: FoundFolder) -> String {
        "\(f.name): \(appLabel(f.app)), \(plural(f.notes, "note")), \(sizeText(f.bytes))"
    }

    /// What came in, what was adjusted, what was left out.
    public static func summary(_ r: FolderReport) -> String {
        var parts: [String] = []
        if r.mdNotes > 0 { parts.append(plural(r.mdNotes, "note")) }
        if r.notebooks > 0 { parts.append(plural(r.notebooks, "notebook")) }
        if r.files > 0 { parts.append(plural(r.files, "other file")) }
        var text = "Brought in \(r.folder): " + (parts.isEmpty ? "nothing" : parts.joined(separator: ", ")) + "."
        if r.linksKept > 0 {
            text += " \(plural(r.linksKept, "link")) named notes that weren't in the folder, so they stay as written."
        }
        if r.renamed > 0 {
            text += " \(plural(r.renamed, "name")) changed so every device can hold them."
        }
        if !r.skipped.isEmpty {
            text += " Left out: \(r.skipped.joined(separator: ", "))."
        }
        return text
    }
}
