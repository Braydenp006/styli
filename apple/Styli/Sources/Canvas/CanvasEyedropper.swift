// Untested: written on Linux from InkCanvasView.kt (the eyedropper); not compiled until it is built on a Mac.
import StyliKit
import UIKit

/// The eyedropper: who gets the colour, where the finger is, the colour under it, and whether the page is being drawn
/// just to read one pixel.
final class DropState {
    var take: ((UInt32) -> Void)?
    var x: CGFloat = -1
    var y: CGFloat = -1
    var color: UInt32 = 0
    var sampling = false
}

extension InkCanvasView {
    // ---- Eyedropper: asked for by a colour picker. Touch anywhere (a loupe above the touch shows the colour as you go),
    // lift to take it: the colour of what is drawn at that point, as it looks on the screen. ----

    /// Turns the eyedropper on: the next touch picks a colour and gives it (opaque) to `onPicked`.
    func startEyedropper(_ onPicked: @escaping (UInt32) -> Void) {
        finishText()
        drop.take = onPicked
        drop.x = -1
        invalidate()
    }

    func cancelEyedropper() {
        drop.take = nil
        invalidate()
    }

    var eyedropperOn: Bool { drop.take != nil }

    /// The colour drawn at the screen point, with the page drawn alone (no selection frames or other overlays).
    func colourAt(_ sx: CGFloat, _ sy: CGFloat) -> UInt32 {
        let fmt = UIGraphicsImageRendererFormat.default()
        fmt.scale = 1
        fmt.opaque = true
        drop.sampling = true
        defer { drop.sampling = false }
        let image = UIGraphicsImageRenderer(size: CGSize(width: 1, height: 1), format: fmt).image { r in
            let c = r.cgContext
            c.translateBy(x: -sx, y: -sy)
            drawPageLayer(c)
        }
        guard let cg = image.cgImage else { return 0xFF00_0000 }
        var px: [UInt8] = [0, 0, 0, 0]
        px.withUnsafeMutableBytes { buf in
            guard let c = CGContext(data: buf.baseAddress, width: 1, height: 1, bitsPerComponent: 8, bytesPerRow: 4,
                                    space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue) else { return }
            c.draw(cg, in: CGRect(x: 0, y: 0, width: 1, height: 1))
        }
        return 0xFF00_0000 | UInt32(px[0]) << 16 | UInt32(px[1]) << 8 | UInt32(px[2])
    }

    func eyedropperTouch(_ phase: UITouch.Phase, _ p: CGPoint) {
        switch phase {
        case .began, .moved:
            drop.x = p.x
            drop.y = p.y
            drop.color = colourAt(p.x, p.y)
            invalidate()
        case .ended:
            let take = drop.take
            drop.take = nil
            if let take { take(colourAt(p.x, p.y)) }
            invalidate()
        case .cancelled:
            drop.take = nil
            invalidate()
        default:
            break
        }
    }

    func drawDropper(_ ctx: CGContext) {
        guard drop.take != nil else { return }
        let w = bounds.width, h = bounds.height
        if drop.x >= 0 {
            let r: CGFloat = 36
            let cx = min(max(drop.x, r), max(r, w - r))
            let cy = min(max(drop.y - 72, r), max(r, h - r)) // above the finger, so it does not hide the colour
            let ring = CGRect(x: cx - r, y: cy - r, width: r * 2, height: r * 2)
            ctx.setFillColor(cgColor(drop.color))
            ctx.fillEllipse(in: ring)
            ctx.setStrokeColor(UIColor.black.cgColor)
            ctx.setLineWidth(3)
            ctx.strokeEllipse(in: ring)
            ctx.setStrokeColor(UIColor.white.cgColor)
            ctx.setLineWidth(1.5)
            ctx.strokeEllipse(in: ring)
            let s = 10 * InkCanvasView.PX
            let at = CGRect(x: drop.x - s, y: drop.y - s, width: s * 2, height: s * 2)
            ctx.setStrokeColor(UIColor.black.cgColor)
            ctx.setLineWidth(3)
            ctx.strokeEllipse(in: at)
            ctx.setStrokeColor(UIColor.white.cgColor)
            ctx.setLineWidth(1.5)
            ctx.strokeEllipse(in: at)
        }
        let text = NSAttributedString(string: "Touch a colour, then lift to pick it",
                                      attributes: [.font: UIFont.systemFont(ofSize: 17, weight: .medium), .foregroundColor: UIColor.white])
        let size = text.size()
        let pw = size.width + 56, ph: CGFloat = 40
        let cx: CGFloat = bounds.midX
        let cy: CGFloat = safeAreaInsets.top + 100 + ph / 2
        let box = CGRect(x: cx - pw / 2, y: cy - ph / 2, width: pw, height: ph)
        ctx.setFillColor(UIColor(red: 0x32 / 255.0, green: 0x2B / 255.0, blue: 0x3A / 255.0, alpha: 0xE6 / 255.0).cgColor)
        ctx.addPath(UIBezierPath(roundedRect: box, cornerRadius: ph / 2).cgPath)
        ctx.fillPath()
        UIGraphicsPushContext(ctx)
        text.draw(at: CGPoint(x: cx - size.width / 2, y: cy - size.height / 2))
        UIGraphicsPopContext()
    }
}
