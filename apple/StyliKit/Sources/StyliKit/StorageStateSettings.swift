import Foundation

// From StorageStateSettings.kt: only the rules. SyncStorageSettings is a screen and stays with the app.
// Settings, Storage, once paired: what this tablet keeps of notes from other devices, the room for notes opened while
// not kept here, and the maid on this tablet. See "Storage states in phase 5" in DESIGN.md.

/// The three storage choices, as the kinds of note each keeps on the atrium only.
public enum StorageChoice: CaseIterable {
    case `default`, keepText, full

    public var label: String {
        switch self {
        case .default: return "Default"
        case .keepText: return "Keep text on this device"
        case .full: return "Full sync"
        }
    }

    public var kinds: Set<String> {
        switch self {
        case .default: return ["markdown", "ink", "pdf"]
        case .keepText: return ["ink", "pdf"]
        case .full: return []
        }
    }

    public var help: String {
        switch self {
        case .default: return "Keeps the notes you make here. Other notes stay on the atrium until you open or download them."
        case .keepText: return "Also keeps every Markdown note, so they can be read and searched offline. Notebooks and PDFs stay on the atrium until you open them."
        case .full: return "Keeps every note on this device. Choosing it downloads every note that is not here yet."
        }
    }
}

public func storageChoiceOf(_ kinds: Set<String>) -> StorageChoice? { StorageChoice.allCases.first { $0.kinds == kinds } }

public func cacheLimitText(_ mb: Int) -> String {
    if mb == 0 { return "No limit" }
    let gb = Double(mb) / 1024.0
    if gb == gb.rounded(.down) { return "\(Int(gb)) GB" }
    // Java's "%.1f" rounds half up (away from zero); C's printf would round 1.25 down to 1.2.
    let tenths = Int((abs(gb) * 10 + 0.5).rounded(.down))
    return "\(gb < 0 ? "-" : "")\(tenths / 10).\(tenths % 10) GB"
}

/// A limit typed in GB as MB: empty or 0 is no limit (0); null if it is not a number from 0 to 100000.
public func parseCacheGb(_ text: String) -> Int? {
    let t = text.trimmingCharacters(in: .whitespacesAndNewlines)
    if t.isEmpty { return 0 }
    guard let gb = Double(t) else { return nil }
    if gb < 0 || gb > 100_000 || gb.isNaN { return nil }
    return Int(Int32(truncatingIfNeeded: (gb * 1024).roundToLong())) // Math.round(...).toInt()
}

/// The pairing setup step's choices applied to the core's storage settings (its StorageJSON), as StorageStateSettings.kt's
/// setupStorage: the JSON to give SetStorage, or nil when nothing differs from what a newly paired device starts on. Full
/// sync keeps every note, so its room is 0 whatever was typed. Every other field is kept as it is, since SetStorage
/// replaces them all. Throws if `json` is not an object.
public func setupStorage(_ json: String, _ choice: StorageChoice, _ roomMb: Int) throws -> String? {
    guard var o = try JSONSerialization.jsonObject(with: Data(json.utf8)) as? [String: Any] else {
        throw NSError(domain: "StyliKit", code: 1, userInfo: [NSLocalizedDescriptionKey: "the storage settings could not be read"])
    }
    let mb = choice == .full ? 0 : roomMb
    let kinds = Set((o["online_only"] as? [String]) ?? [])
    if kinds == choice.kinds && (o["cache_limit_mb"] as? Int ?? 0) == mb { return nil }
    o["online_only"] = choice.kinds.sorted()
    o["cache_limit_mb"] = mb
    return String(decoding: try JSONSerialization.data(withJSONObject: o, options: [.sortedKeys]), as: UTF8.self)
}
