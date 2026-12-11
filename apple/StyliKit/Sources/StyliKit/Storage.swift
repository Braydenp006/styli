import Foundation

// From Storage.kt. Left out, being Android only: saved and save (the app's SharedPreferences), default (Vault.rootDir),
// fromTree (Android's folder picker) and shortName (Android's storage paths). importOffered keeps its flag in UserDefaults
// (SharedPreferences in Kotlin).

/// Where the notes folder is. What is in the folder is [Vault]'s business.
public enum Storage {
    private static let IMPORT_OFFERED = "importOffered"

    /// True once the offer to import notes from another app has been shown (it shows once, after the folder is chosen).
    public static func importOffered(_ defaults: UserDefaults = .standard) -> Bool { defaults.bool(forKey: IMPORT_OFFERED) }

    public static func markImportOffered(_ defaults: UserDefaults = .standard) { defaults.set(true, forKey: IMPORT_OFFERED) }

    /// "primary:Documents/Notes" is Documents/Notes on the phone's storage; "1A2B-3C4D:Notes" is Notes on that card. Anything else (a cloud drive) is null.
    public static func treeIdToFile(_ docId: String, _ primary: URL, volumes: URL = URL(fileURLWithPath: "/storage", isDirectory: false)) -> URL? {
        guard let colon = docId.firstIndex(of: ":"), colon != docId.startIndex else { return nil }
        let volume = String(docId[..<colon]); let path = String(docId[docId.index(after: colon)...])
        if path.split(separator: "/", omittingEmptySubsequences: false).contains("..") { return nil }
        let base: URL
        if volume == "primary" { base = primary } else {
            // Kotlin's Regex("[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}")
            let s = Array(volume.unicodeScalars)
            let hex: (Unicode.Scalar) -> Bool = { ("0"..."9").contains($0) || ("a"..."f").contains($0) || ("A"..."F").contains($0) }
            guard s.count == 9, s[4] == "-", s[0..<4].allSatisfy(hex), s[5...].allSatisfy(hex) else { return nil }
            base = volumes.child(volume)
        }
        return path.isEmpty ? base : base.child(path)
    }

    /// True if one folder is the other or inside it (moving notes into themselves would never end).
    public static func overlaps(_ a: URL, _ b: URL) -> Bool {
        let x = a.resolvingSymlinksInPath().standardizedFileURL.path + "/", y = b.resolvingSymlinksInPath().standardizedFileURL.path + "/"
        return x.hasPrefix(y) || y.hasPrefix(x)
    }
}
