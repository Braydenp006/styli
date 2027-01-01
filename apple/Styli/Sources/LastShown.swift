import Foundation

/// What a page last read from the core, so the page shows it at once the next time and the fresh answer takes its place
/// when it comes: at a cold start the core is still opening, and a sync or an atrium out of reach can hold an answer up
/// for seconds. In the caches folder, never the notes folder, and only ever used for the notes folder it was read for.
enum LastShown: String {
    case audire, nexus, notHere

    private var file: URL? {
        FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first?.appendingPathComponent("last-\(rawValue).txt")
    }

    func read(_ root: URL?) -> String? {
        guard let root, let file, let s = try? String(contentsOf: file, encoding: .utf8), let end = s.firstIndex(of: "\n"),
              s[..<end] == root.path else { return nil }
        return String(s[s.index(after: end)...])
    }

    func keep(_ json: String, _ root: URL?) {
        guard let root, let file else { return }
        Task.detached(priority: .utility) { try? "\(root.path)\n\(json)".write(to: file, atomically: true, encoding: .utf8) }
    }
}
