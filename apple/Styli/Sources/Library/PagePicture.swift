// Untested: written on Linux from Covers.kt (the pictures) and ClashScreen.kt (picture); not compiled until it is built on a Mac.
import StyliKit
import SwiftUI
import UIKit

/// Pictures of single pages, drawn by an off-screen InkCanvasView (a notebook of just that page, so nothing of the note's own
/// view is touched), for the Tabularium's covers and the conflict screen. Main thread only: it is a UIView.
@MainActor
enum PagePicture {
    /// An off-screen canvas showing `page` alone, about `width` points wide, and the page's box on it (an infinite canvas: the square it shows).
    /// `pictures` are the note's own, so the pictures placed on the page are drawn; `pdfDir` the note's folder, so a PDF behind the page is too.
    static func stage(_ page: PageModel, width: CGFloat, pictures: PictureStore? = nil, pdfDir: URL? = nil) -> (InkCanvasView, CGRect)? {
        let p = page.page
        guard width >= 1, p.width > 0 || p.infinite else { return nil }
        let aspect = p.infinite || p.height == 0 ? 1 : CGFloat(p.width) / CGFloat(p.height)
        let nb = Notebook(page, pictureFiles: pictures ?? PictureStore())
        if let pdfDir { NotePdfs.remember(nb, pdfDir) }
        let v = InkCanvasView(notebook: nb)
        v.frame = CGRect(x: 0, y: 0, width: width * 1.2, height: width * 1.2 / aspect) // a little room for the canvas's own margins
        v.layoutIfNeeded() // fits the page to the width
        v.activate(page)
        let x0 = v.sx(0), y0 = v.sy(0), x1 = v.sx(Double(p.width)), y1 = v.sy(Double(p.height))
        let rect = p.infinite ? v.bounds : CGRect(x: x0, y: y0, width: x1 - x0, height: y1 - y0)
        guard rect.width >= 1, rect.height >= 1 else {
            NotePdfs.forget(nb) // the canvas is not handed back, so nothing may keep the notebook's PDF folder
            return nil
        }
        return (v, rect)
    }

    /// Draws `page` with `draw`, once its off-screen canvas is ready, and forgets where its PDFs were afterwards (the notebook goes with the canvas).
    static func withStage<T>(_ page: PageModel, width: CGFloat, pictures: PictureStore? = nil, pdfDir: URL? = nil, _ draw: (InkCanvasView, CGRect) throws -> T) rethrows -> T? {
        guard let (v, rect) = stage(page, width: width, pictures: pictures, pdfDir: pdfDir) else { return nil }
        defer { NotePdfs.forget(v.notebook) }
        return try draw(v, rect)
    }

    /// `page` alone, `width` points wide (the page's own shape; an infinite canvas square).
    static func make(_ page: PageModel, width: CGFloat, pictures: PictureStore? = nil, pdfDir: URL? = nil) -> UIImage? {
        withStage(page, width: width, pictures: pictures, pdfDir: pdfDir) { v, rect in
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
    }

    // The covers, made once and kept until the page changes (Covers.version says when), one per note and size bucket.
    private static let made: NSCache<NSString, UIImage> = { let c = NSCache<NSString, UIImage>(); c.totalCostLimit = 24 * 1024 * 1024; return c }()

    private static func key(_ file: NoteFile, _ px: CGFloat) -> NSString {
        "\(ObjectIdentifier(file).hashValue)-\(Covers.version(file))-\(Covers.bucket(Int(px.rounded(.up))))" as NSString
    }

    /// The cover [cover] made earlier, if it is still here: shown from a card's first frame, so a page come back to is not blank first.
    static func kept(_ file: NoteFile, px: CGFloat) -> UIImage? { made.object(forKey: key(file, px)) }

    private static var drawing = false

    /// The cover picture of `file` for a card `px` points wide, or nil for a blank first page (the card draws its paper itself).
    /// New ones are drawn one a frame, and not at all for a card that is gone by its turn, so a row of them does not hold up a scroll.
    static func cover(_ file: NoteFile, px: CGFloat) async -> UIImage? {
        guard Covers.version(file) != 0, let page = Covers.shown(file) else { return nil }
        let bucket = Covers.bucket(Int(px.rounded(.up)))
        let key = key(file, px)
        while true {
            if let hit = made.object(forKey: key) { return hit }
            if !drawing { break }
            try? await Task.sleep(for: .milliseconds(8))
            if Task.isCancelled { return nil }
        }
        drawing = true
        Task { try? await Task.sleep(for: .milliseconds(8)); drawing = false }
        // A note that shows its own `cover` picture draws nothing of the note: no picture store, no PDF folder.
        guard let img = make(page, width: CGFloat(bucket),
                             pictures: file.cover == nil ? file.notebook?.pictureFiles : nil,
                             pdfDir: file.cover == nil ? LibraryModel.disk(file) : nil) else { return nil }
        made.setObject(img, forKey: key, cost: Int(img.size.width * img.size.height * img.scale * img.scale * 4))
        return img
    }
}
