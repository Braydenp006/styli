// Untested: written on Linux from InkCanvasView.kt and MainActivity.kt (clips); not compiled until it is built on a Mac.
import StyliKit
import UIKit

/// The clip waiting for a tap to say where it goes. Its own class so it can be held in a `let` on the canvas and
/// changed without the view being read as a different one.
final class ClipPlacing {
    var clip: Clip?
}

extension InkCanvasView {
    /// The last selection copied or cut: what Paste puts down. One for the app, so a copy made in one file can be pasted
    /// in another.
    static var copiedClip: Clip?

    /// The selection as a clip, with its pictures' files put in the shelf so it can be put down in any file; nil if
    /// nothing is selected.
    func clipOfSelection() -> Clip? {
        guard let c = Clip.of("", model, selection, { self.boxOf($0) }) else { return nil }
        for p in c.pictures {
            if let bytes = notebook.pictureFiles.get(p.sha) { _ = shelf.pictures.put(bytes) }
        }
        return c
    }

    /// Saves the selection as a clip; nil if nothing is selected. The pictures' files go with the clip, so it can be
    /// put down in any file.
    func saveSelection() -> Clip? {
        clipOfSelection().map { shelf.add($0) }
    }

    /// Gets ready to put [clip] down: the next pen tap, on any page, is where its middle goes.
    func placeClip(_ clip: Clip?) {
        tool = .lasso // a selection only lives while the lasso is the tool; this also cancels an earlier wait
        clipPlacing.clip = clip
    }

    /// Puts the waiting clip on the working page with its middle at the tapped point (kept on the sheet), selected so it
    /// can be moved at once. One undo step.
    func placeAt(_ px: Float, _ py: Float) {
        guard let clip = clipPlacing.clip else { return }
        placeClip(nil)
        let g = geometry
        var x = px - clip.width / 2
        var y = py - clip.height / 2
        if !g.infinite {
            x = min(max(x, 0), max(0, Float(g.pageW) - clip.width))
            y = min(max(y, 0), max(0, Float(g.pageH) - clip.height))
        }
        for p in clip.pictures where notebook.pictureFiles.get(p.sha) == nil {
            if let bytes = shelf.pictures.get(p.sha) { _ = notebook.pictureFiles.put(bytes) }
        }
        let ids = model.paste(clip, x, y)
        selection.formUnion(ids)
        changed(!ids.isEmpty)
    }

    /// Remembers the selection as the clip Paste puts down; false if nothing is selected.
    @discardableResult
    func copySelection() -> Bool {
        guard let c = clipOfSelection() else { return false }
        InkCanvasView.copiedClip = c
        return true
    }

    /// Copies the selection, then takes it off the page. One undo step; false if nothing is selected.
    @discardableResult
    func cutSelection() -> Bool {
        guard copySelection() else { return false }
        if model.delete(selection) {
            selection.removeAll()
            changed(true)
        }
        return true
    }

    /// Puts a copy of the selection a little below and to the right of it on the same page, selected so it can be moved
    /// at once. One undo step; false if nothing is selected.
    @discardableResult
    func duplicateSelection() -> Bool {
        guard let clip = Clip.of("", model, selection, { self.boxOf($0) }) else { return false }
        var x = Double.greatestFiniteMagnitude, y = x
        var found = false
        for id in selection {
            guard let b = boxOf(id) else { continue }
            x = min(x, b.l); y = min(y, b.t); found = true
        }
        guard found else { return false }
        let ids = model.paste(clip, Float(x) + 280, Float(y) + 280)
        selection.formUnion(ids)
        changed(!ids.isEmpty)
        return !ids.isEmpty
    }

    /// Puts the copied clip on the working page with its middle at the page point, or in the middle of the screen,
    /// selected so it can be moved at once. Switches to the lasso. One undo step.
    @discardableResult
    func pasteClipboard(at at: (Float, Float)? = nil) -> Bool {
        guard let clip = InkCanvasView.copiedClip else { return false }
        let g = geometry
        var x = (at?.0 ?? Float(g.toPageX(Double(bounds.width) / 2))) - clip.width / 2
        var y = (at?.1 ?? Float(g.toPageY(Double(bounds.height) / 2))) - clip.height / 2
        if !g.infinite {
            x = min(max(x, 0), max(0, Float(g.pageW) - clip.width))
            y = min(max(y, 0), max(0, Float(g.pageH) - clip.height))
        }
        for p in clip.pictures where notebook.pictureFiles.get(p.sha) == nil {
            if let bytes = shelf.pictures.get(p.sha) { _ = notebook.pictureFiles.put(bytes) }
        }
        tool = .lasso // a selection only lives while the lasso is the tool; this also clears the old one
        let ids = model.paste(clip, x, y)
        selection.formUnion(ids)
        changed(!ids.isEmpty)
        return !ids.isEmpty
    }

    /// The drawable picture for a file, for a clip's thumbnail.
    func pictureThumb(_ sha: String) -> UIImage? { pictureImage(sha) }
}
