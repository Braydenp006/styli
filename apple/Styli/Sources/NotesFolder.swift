import Foundation

// Where the notes folder is, ported from Storage.kt and the folder rules in MainActivity.kt (the folder dialog) and
// Vault.copyTo. What is inside the folder is the vault's business (StyliKit's Vault, TODO once ported).
//
// The default is Documents/Tabularium in the app's own container, which the Files app shows as On My iPad (or iPhone),
// Styli, Tabularium. Unlike Android, iOS deletes it when the app is removed, so the atrium's copy is the safe one.
// The person can choose another folder instead; it is kept as a bookmark in UserDefaults, since the choice cannot live
// inside the folder it names. Cloud drives are refused, as on Android.

/// The notes folder in use, for the screens and the core. Open it with `NotesFolder()`; it holds the picked folder's
/// security scope for as long as it is in use.
final class NotesFolder: ObservableObject {
    /// The folder in use, or nil when the chosen one cannot be reached (`problem` says why). Never silently the default.
    @Published private(set) var url: URL?
    @Published private(set) var problem: String?

    private static let key = "rootBookmark"
    private var scoped: URL? // a picked folder whose security scope this holds

    init() { load() }

    /// Documents/Tabularium in the app's container, made if missing.
    static func defaultFolder() -> URL {
        let docs = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask)[0]
        let dir = docs.appendingPathComponent("Tabularium", isDirectory: true)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }

    var isDefault: Bool { url.map { Self.same($0, Self.defaultFolder()) } ?? false }

    /// A path for people to read: "Tabularium" inside the app's own folder, otherwise the folder's own name.
    var shortName: String {
        guard let u = url else { return "No folder" }
        return isDefault ? "On this device, Styli, Tabularium" : u.lastPathComponent
    }

    private func load() {
        guard let data = UserDefaults.standard.data(forKey: Self.key) else { set(Self.defaultFolder(), scoped: false); return }
        var stale = false
        // On iOS a bookmark made from a picked URL carries its security scope by itself (`.withSecurityScope` is macOS only).
        guard let u = try? URL(resolvingBookmarkData: data, options: [], relativeTo: nil, bookmarkDataIsStale: &stale), u.startAccessingSecurityScopedResource() else {
            url = nil
            problem = "The folder you chose for your notes cannot be reached. Choose it again, or use the default folder."
            return
        }
        if stale, let fresh = try? u.bookmarkData() { UserDefaults.standard.set(fresh, forKey: Self.key) }
        set(u, scoped: true)
    }

    private func set(_ u: URL, scoped isScoped: Bool) {
        scoped?.stopAccessingSecurityScopedResource()
        scoped = isScoped ? u : nil
        url = u
        problem = nil
    }

    /// Uses the default folder from now on (the folder in use before is left as it is).
    func useDefault() {
        UserDefaults.standard.removeObject(forKey: Self.key)
        set(Self.defaultFolder(), scoped: false)
    }

    /// Uses `picked` (a URL from the folder picker) from now on. Call only after `decide` allowed it and the person said yes.
    func use(_ picked: URL) throws {
        let ok = picked.startAccessingSecurityScopedResource()
        do {
            let data = try picked.bookmarkData()
            UserDefaults.standard.set(data, forKey: Self.key)
        } catch {
            if ok { picked.stopAccessingSecurityScopedResource() }
            throw error
        }
        set(picked, scoped: ok)
    }

    // MARK: The rules for a picked folder (MainActivity.kt's folder dialog, Storage.overlaps).

    enum Decision: Equatable {
        case cloud     // refused: a cloud drive
        case same      // that is the folder already in use
        case overlaps  // refused: inside the current folder, or holding it
        case empty     // empty: the notes can be copied there, or it can be used empty
        case hasFiles  // has files: it is just opened, never merged
    }

    /// What picking `dest` would do while `current` is in use. Reads only names and resource values.
    static func decide(_ dest: URL, current: URL?) -> Decision {
        if isCloud(dest) { return .cloud }
        if let c = current {
            if same(dest, c) { return .same }
            if overlaps(dest, c) { return .overlaps }
        }
        let names = (try? FileManager.default.contentsOfDirectory(atPath: dest.path)) ?? []
        return names.isEmpty ? .empty : .hasFiles
    }

    /// What the folder dialog says, in Android's words.
    static func message(_ d: Decision) -> String {
        switch d {
        case .cloud: return "Pick a folder on this device, not a cloud drive."
        case .same: return "That is the folder already in use."
        case .overlaps: return "The new folder cannot be inside the current notes folder, or hold it."
        case .empty: return "It is empty. You can move your notes there (the old folder is kept as it is, so nothing is lost), or just start using the empty folder."
        case .hasFiles: return "It already has files, so your notes are not copied into it. Styli will open what is in it. Your current notes stay where they are."
        }
    }

    /// iCloud Drive is refused, as Android refuses cloud drives.
    /// shortcut: other cloud providers (a Files extension such as Google Drive) look like local folders here; check on a device how to tell them apart.
    static func isCloud(_ u: URL) -> Bool {
        if (try? u.resourceValues(forKeys: [.isUbiquitousItemKey]))?.isUbiquitousItem == true { return true }
        return u.standardizedFileURL.path.contains("/Mobile Documents/")
    }

    static func same(_ a: URL, _ b: URL) -> Bool { canonical(a) == canonical(b) }

    /// True if one folder is the other or inside it (moving notes into themselves would never end).
    static func overlaps(_ a: URL, _ b: URL) -> Bool {
        let x = canonical(a) + "/", y = canonical(b) + "/"
        return x.hasPrefix(y) || y.hasPrefix(x)
    }

    private static func canonical(_ u: URL) -> String {
        var p = u.standardizedFileURL.resolvingSymlinksInPath().path
        while p.count > 1 && p.hasSuffix("/") { p.removeLast() }
        return p
    }

    // MARK: Moving the notes (Vault.copyTo): a copy, never a move; the old folder stays as it was.

    /// Copies everything in `from` into the empty folder `to`. Returns what went wrong, in plain words, or nil.
    static func copy(from: URL, to: URL) -> String? {
        let fm = FileManager.default
        if let names = try? fm.contentsOfDirectory(atPath: to.path), !names.isEmpty { return "That folder is not empty, so nothing was moved" }
        do {
            for name in try fm.contentsOfDirectory(atPath: from.path) {
                try fm.copyItem(at: from.appendingPathComponent(name), to: to.appendingPathComponent(name)) // never overwrites
            }
        } catch {
            return "Could not copy the notes: \(error.localizedDescription)"
        }
        return tally(from) == tally(to) ? nil : "The copy did not match the original, so nothing was moved"
    }

    /// The number of files under `dir` and their total size.
    static func tally(_ dir: URL) -> (Int, Int64) {
        var n = 0, bytes: Int64 = 0
        let keys: [URLResourceKey] = [.isRegularFileKey, .fileSizeKey]
        guard let e = FileManager.default.enumerator(at: dir, includingPropertiesForKeys: keys) else { return (0, 0) }
        for case let f as URL in e {
            guard let v = try? f.resourceValues(forKeys: Set(keys)), v.isRegularFile == true else { continue }
            n += 1; bytes += Int64(v.fileSize ?? 0)
        }
        return (n, bytes)
    }
}

// StorageChoice, cacheLimitText and parseCacheGb (StorageStateSettings.kt) are StyliKit's.
