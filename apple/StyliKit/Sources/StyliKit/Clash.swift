import Foundation

/// One page (or the cover) kept in two versions, as the core lists it (core/mobile/clash.go): [copy] is a device's log, [page] the atrium's.
public struct Clash: Equatable, Hashable {
    public var copy: String
    public var copyVersion: String
    public var page: String
    public var pageVersion: String
    public var deleted: Bool
    public var cover: Bool
    public var canMerge: Bool

    public init(copy: String, copyVersion: String, page: String, pageVersion: String, deleted: Bool, cover: Bool, canMerge: Bool) {
        self.copy = copy; self.copyVersion = copyVersion; self.page = page; self.pageVersion = pageVersion
        self.deleted = deleted; self.cover = cover; self.canMerge = canMerge
    }

    /// The page the copy is of is in the note (it can have been deleted since).
    public var hasPage: Bool { !pageVersion.isEmpty }

    /// The choices this one has: what the core calls it, and what the button says.
    public func choices() -> [(String, String)] {
        if deleted && hasPage { return [("keep", "Keep the page"), ("delete", "Delete the page everywhere")] }
        if deleted { return [("delete", "Delete the page everywhere")] }
        if !hasPage { return [("device", "Keep this version"), ("atrium", "Do not keep it")] }
        if cover { return [("atrium", "Keep the atrium's"), ("device", "Keep the device's")] }
        return [("atrium", "Keep the atrium's"), ("device", "Keep the device's"), ("both", "Keep both as two pages")] +
            (canMerge ? [("merge", "Merge together")] : [])
    }

    /// What happened, in a sentence. [number] is the page's place in the note, if it is known.
    public func what(_ number: Int?) -> String {
        let it = cover ? "The cover" : (number != nil ? "Page \(number!)" : "A page")
        if deleted && hasPage { return "\(it) was deleted on one device and changed on another." }
        if deleted { return "\(it) was deleted on one device and changed on another, and is not in the note any more." }
        if !hasPage { return "\(it) was changed on two devices at once. The atrium's version is not in the note any more." }
        return "\(it) was changed on two devices at once."
    }
}

/// What is left to settle in a notebook. [flagged] with no [list] is a picture or PDF that was kept twice.
public struct Clashes {
    public let id: String
    public let flagged: Bool
    public let list: [Clash]

    public init(id: String, flagged: Bool, list: [Clash]) { self.id = id; self.flagged = flagged; self.list = list }

    /// Throws where Kotlin's casts would (a missing or mistyped field).
    public static func parse(_ json: String) throws -> Clashes {
        let o = try MiniJson.parse(json)
        let bad = MiniJson.BadJson(message: "not the core's list of clashes")
        guard let raw = o["clashes"] as? [Any?] else { throw bad }
        let list = try raw.map { x -> Clash in
            guard let x = x as? JsonMap else { throw bad }
            func s(_ k: String) throws -> String { guard let v = x[k] as? String else { throw bad }; return v }
            return Clash(copy: try s("copy"), copyVersion: try s("copy_version"), page: try s("page"), pageVersion: try s("page_version"),
                         deleted: x["deleted"] as? Bool == true, cover: x["cover"] as? Bool == true, canMerge: x["can_merge"] as? Bool == true)
        }
        guard let id = o["id"] as? String else { throw bad }
        return Clashes(id: id, flagged: o["flagged"] as? Bool == true, list: list)
    }
}
