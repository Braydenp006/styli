import Foundation

/// A note's own cover: one extra page drawn in the page editor, kept in the note's folder as `cover.stylog` (a whole-state log of one page,
/// the same format as a page). Without it the Tabularium shows the note's first page. Pictures are not allowed on a cover, so the file
/// stands alone. Covers are always 3:4 portrait so every template fits every note.
public enum CoverPage {
    public static let WIDTH = 15000 // 150 mm
    public static let HEIGHT = 20000 // 200 mm

    public static func blank() -> PageModel {
        var p = PageSet()
        p.width = UInt32(WIDTH); p.height = UInt32(HEIGHT); p.template = .blank
        return PageModel(p)
    }

    /// Everything on [p], as events that rebuild it from nothing, back to front.
    public static func wholeEvents(_ p: PageModel) -> [Ev] {
        var out: [Ev] = [.pageChanged(p.page)]
        p.items.forEach { out.append(.added($0)) }; p.texts.forEach { out.append(.textSet($0)) }; p.tables.forEach { out.append(.tableSet($0)) }
        p.shapes.forEach { out.append(.shapeSet($0)) }; p.connectors.forEach { out.append(.connectorSet($0)) }; p.fills.forEach { out.append(.fillSet($0)) }
        p.pictures.forEach { out.append(.pictureSet($0)) }; p.charts.forEach { out.append(.chartSet($0)) }; p.highlights.forEach { out.append(.highlightSet($0)) }
        for (i, id) in p.order.enumerated() { out.append(.zMoved(id: id, above: i == 0 ? nil : p.order[i - 1])) }
        return out
    }

    public static func encode(_ p: PageModel, _ w: InkLogWriter) -> Data { w.header() + w.encode(wholeEvents(p)) }

    public static func decode(_ bytes: Data) throws -> PageModel { try InkLogReader.read(bytes).page }

    /// A separate page with the same content (a cover taken from a template must not be the template).
    public static func copy(_ p: PageModel) -> PageModel { try! decode(encode(p, InkLogWriter("cover"))) } // what was just written always reads
}

/// A cover design the person saved to use again.
public final class CoverTemplate {
    public let name: String
    public let page: PageModel
    public init(_ name: String, _ page: PageModel) { self.name = name; self.page = page }
}

/// The saved cover designs of this device, kept in `.styli/covers/` (see [Vault.saveCovers]); [version] goes up on every change so it is saved again.
public final class CoverShelf {
    public private(set) var templates: [CoverTemplate]
    public private(set) var version = 0

    public init(_ templates: [CoverTemplate] = []) { self.templates = templates }

    /// Keeps a copy of [page] as a new design called [name] (or "Cover 1", "Cover 2" ... when blank).
    @discardableResult
    public func add(_ name: String, _ page: PageModel) -> CoverTemplate {
        let n = name.trimmingCharacters(in: .whitespacesAndNewlines)
        let t = CoverTemplate(n.isEmpty ? "Cover \(templates.count + 1)" : n, CoverPage.copy(page))
        templates = templates + [t]; version += 1
        return t
    }

    public func rename(_ t: CoverTemplate, _ name: String) {
        if name.allSatisfy({ $0.isWhitespace }) { return }
        templates = templates.map { $0 === t ? CoverTemplate(name.trimmingCharacters(in: .whitespacesAndNewlines), $0.page) : $0 }; version += 1
    }

    public func remove(_ t: CoverTemplate) { templates = templates.filter { $0 !== t }; version += 1 }
}

/// The cover editor is open on [note]'s cover.
public final class CoverEdit {
    public let note: NoteFile
    public let controls: CoverControls
    public init(_ note: NoteFile, _ controls: CoverControls) { self.note = note; self.controls = controls }
}

/// What the Tabularium needs to change covers: the saved designs, and a way to open the cover editor on a note.
public final class CoverControls {
    public let shelf: CoverShelf
    public let vault: Vault
    public let edit: (NoteFile) -> Void
    public init(_ shelf: CoverShelf, _ vault: Vault, _ edit: @escaping (NoteFile) -> Void) { self.shelf = shelf; self.vault = vault; self.edit = edit }
}
