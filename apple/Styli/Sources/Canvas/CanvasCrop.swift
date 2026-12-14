// Untested: written on Linux from InkCanvasView.kt (cropping); not compiled until it is built on a Mac.
import UIKit
import StyliKit

/// The crop that is on: which picture, which handle is being dragged, and that picture as it was when the drag began
/// and as it would be now.
final class CropState {
    var id: String? // the picture being cropped, while crop is on and it is the lone selection
    var handle = 0
    var base: Picture? // as it was when the drag began
    var preview: Picture? // as it would be now
}

extension InkCanvasView {
    // ---- Cropping: with one picture selected, Crop shows the whole file faintly round the part that shows, with a
    // handle on each corner and side; dragging one moves that edge. Each drag is one undo step. ----

    /// The picture being cropped, while crop is on and it is the one thing selected.
    func cropTarget() -> Picture? {
        guard let id = crop.id, selection.count == 1, selection.contains(id) else { return nil }
        return model.pictureOf(id)
    }

    /// Turns crop on for the one selected picture, or off. False if no picture alone is selected.
    func toggleCrop() -> Bool {
        if cropTarget() != nil { crop.id = nil; invalidate(); return true }
        guard selection.count == 1, let id = selection.first, let pic = model.pictureOf(id) else { return false }
        crop.id = pic.id
        invalidate()
        return true
    }

    /// Shows the whole file again in the one selected picture, with what showed kept where it was. One undo step.
    func resetCrop() -> Bool {
        guard selection.count == 1, let id = selection.first, let pic = model.pictureOf(id), pic.isCropped else { return false }
        _ = model.setPicture(pic.uncropped())
        changed(true)
        return true
    }

    /// The eight handles on the part that shows: the corners from the top left clockwise, then the top, right, bottom
    /// and left middles (page points).
    func cropHandles(_ p: Picture) -> [(Float, Float)] {
        [p.toPage(0, 0), p.toPage(p.width, 0), p.toPage(p.width, p.height), p.toPage(0, p.height),
         p.toPage(p.width / 2, 0), p.toPage(p.width, p.height / 2), p.toPage(p.width / 2, p.height), p.toPage(0, p.height / 2)]
    }

    /// The crop's overlay: the whole file faintly round the part that shows, both frames dashed, and a handle on each
    /// corner and side of the part that shows.
    func drawCropOverlay(_ ctx: CGContext) {
        guard let pic = crop.preview ?? cropTarget() else { return }
        func spt(_ p: (Float, Float)) -> CGPoint { CGPoint(x: sx(Double(p.0)), y: sy(Double(p.1))) }
        func outline(_ c: [(Float, Float)]) {
            for (k, p) in c.enumerated() { if k == 0 { ctx.move(to: spt(p)) } else { ctx.addLine(to: spt(p)) } }
            ctx.closePath()
        }
        let full = pic.uncropped()
        if let img = pictureImage(pic.sha) { // the hidden part, faintly, round the part that shows
            ctx.saveGState()
            outline(full.corners())
            outline(pic.corners())
            ctx.clip(using: .evenOdd) // inside the whole file and outside the part that shows
            ctx.concatenate(toScreen())
            ctx.translateBy(x: CGFloat(full.x), y: CGFloat(full.y))
            ctx.rotate(by: CGFloat(full.angle))
            ctx.setAlpha(80.0 / 255) // Android's cropGhost alpha
            ctx.interpolationQuality = .high
            img.draw(in: CGRect(x: 0, y: 0, width: CGFloat(full.width), height: CGFloat(full.height)))
            ctx.restoreGState()
        }
        ctx.saveGState()
        defer { ctx.restoreGState() }
        ctx.setStrokeColor(cgColor(Self.handleColor))
        ctx.setFillColor(cgColor(Self.handleColor))
        ctx.setLineWidth(2 * Self.PX)
        setDash(ctx, 14, 10)
        outline(full.corners())
        ctx.strokePath()
        outline(pic.corners())
        ctx.strokePath()
        ctx.setLineDash(phase: 0, lengths: [])
        let r = 12 * Self.PX
        for h in cropHandles(pic) {
            let c = spt(h)
            ctx.fillEllipse(in: CGRect(x: c.x - r, y: c.y - r, width: 2 * r, height: 2 * r))
        }
    }
}
