// Untested: written on Linux from InkCanvasView.kt and MainActivity.kt (clips); not compiled until it is built on a Mac.
import StyliKit
import UIKit

/// The clip waiting for a tap to say where it goes. Its own class so it can be held in a `let` on the canvas and
/// changed without the view being read as a different one.
final class ClipPlacing {
    var clip: Clip?
}

extension InkCanvasView {
    /// Saves the selection as a clip; nil if nothing is selected. The pictures' files go with the clip, so it can be
    /// put down in any file.
    func saveSelection() -> Clip? {
        guard let c = Clip.of("", model, selection, { self.boxOf($0) }) else { return nil }
        for p in c.pictures {
            if let bytes = notebook.pictureFiles.get(p.sha) { _ = shelf.pictures.put(bytes) }
        }
        return shelf.add(c)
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

    /// The drawable picture for a file, for a clip's thumbnail.
    func pictureThumb(_ sha: String) -> UIImage? { pictureImage(sha) }
}
