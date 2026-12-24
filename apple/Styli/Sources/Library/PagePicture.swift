// Untested: written on Linux from Covers.kt (the pictures) and ClashScreen.kt (picture); not compiled until it is built on a Mac.
import StyliKit
import SwiftUI
import UIKit

/// Pictures of single pages, drawn by an off-screen InkCanvasView (a notebook of just that page, so nothing of the note's own
/// view is touched), for the Tabularium's covers and the conflict screen. Main thread only: it is a UIView.
/// shortcut: pictures placed on the page and a PDF behind it are not drawn (the off-screen notebook has neither); bring
/// them in with the note's picture store and PdfSources once those are wired in the app.
@MainActor
enum PagePicture {
    /// An off-screen canvas showing `page` alone, about `width` points wide, and the page's box on it (an infinite canvas: the square it shows).
    static func stage(_ page: PageModel, width: CGFloat) -> (InkCanvasView, CGRect)? {
        let p = page.page
        guard width >= 1, p.width > 0 || p.infinite else { return nil }
        let aspect = p.infinite || p.height == 0 ? 1 : CGFloat(p.width) / CGFloat(p.height)
        let v = InkCanvasView(notebook: Notebook(page))
        v.frame = CGRect(x: 0, y: 0, width: width * 1.2, height: width * 1.2 / aspect) // a little room for the canvas's own margins
        v.layoutIfNeeded() // fits the page to the width
        v.activate(page)
        let x0 = v.sx(0), y0 = v.sy(0), x1 = v.sx(Double(p.width)), y1 = v.sy(Double(p.height))
        let rect = p.infinite ? v.bounds : CGRect(x: x0, y: y0, width: x1 - x0, height: y1 - y0)
        guard rect.width >= 1, rect.height >= 1 else { return nil }
        return (v, rect)
    }

    /// `page` alone, `width` points wide (the page's own shape; an infinite canvas square).
    static func make(_ page: PageModel, width: CGFloat) -> UIImage? {
        guard case let (v, rect)? = stage(page, width: width) else { return nil }
        let scale = width / rect.width
        let format = UIGraphicsImageRendererFormat.preferred()
        format.opaque = true
        return UIGraphicsImageRenderer(size: CGSize(width: width, height: rect.height * scale), format: format).image { r in
            let ctx = r.cgContext
            ctx.scaleBy(x: scale, y: scale)
            ctx.translateBy(x: -rect.minX, y: -rect.minY)
            v.drawPage(ctx)
        }
    }

    // The covers, made once and kept until the page changes (Covers.version says when), one per note and size bucket.
    private static let made: NSCache<NSString, UIImage> = { let c = NSCache<NSString, UIImage>(); c.totalCostLimit = 24 * 1024 * 1024; return c }()

    private static var drawing = false

    /// The cover picture of `file` for a card `px` points wide, or nil for a blank first page (the card draws its paper itself).
    /// New ones are drawn one a frame, and not at all for a card that is gone by its turn, so a row of them does not hold up a scroll.
    static func cover(_ file: NoteFile, px: CGFloat) async -> UIImage? {
        let version = Covers.version(file)
        guard version != 0, let page = Covers.shown(file) else { return nil }
        let bucket = Covers.bucket(Int(px.rounded(.up)))
        let key = "\(ObjectIdentifier(file).hashValue)-\(version)-\(bucket)" as NSString
        while true {
            if let hit = made.object(forKey: key) { return hit }
            if !drawing { break }
            try? await Task.sleep(for: .milliseconds(8))
            if Task.isCancelled { return nil }
        }
        drawing = true
        Task { try? await Task.sleep(for: .milliseconds(8)); drawing = false }
        guard let img = make(page, width: CGFloat(bucket)) else { return nil }
        made.setObject(img, forKey: key, cost: Int(img.size.width * img.size.height * img.scale * img.scale * 4))
        return img
    }
}
