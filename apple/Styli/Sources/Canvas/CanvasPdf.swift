// Untested: written on Linux from PdfPages.kt (sizes, drawing behind the ink); not compiled until it is built on a Mac.
import PDFKit
import StyliKit
import UIKit

/// The PDFs behind PDF notes on the iPhone and iPad: each page's size for a new note, and the page drawn under the ink.
/// Android draws pictures of the pages with PdfRenderer; here Core Graphics draws the page itself, so it stays sharp at any zoom.
@MainActor
enum NotePdfs {
    /// Where each open notebook's PDFs are kept (its note's folder on disk), so the canvas, which has only the notebook, finds them.
    private static var dirs: [ObjectIdentifier: URL] = [:]
    /// The PDFs opened so far, by path; a handful at most.
    private static var docs: [String: CGPDFDocument] = [:]

    static func remember(_ nb: Notebook, _ dir: URL) { dirs[ObjectIdentifier(nb)] = dir }

    /// Forgets where a notebook's PDFs are, for a notebook made to draw one page and then thrown away.
    static func forget(_ nb: Notebook) { dirs.removeValue(forKey: ObjectIdentifier(nb)) }

    /// PDF `source` of the note that `nb` belongs to, or nil if it has none or it will not open.
    static func doc(_ nb: Notebook, _ source: Int) -> CGPDFDocument? {
        guard let dir = dirs[ObjectIdentifier(nb)] else { return nil }
        let url = dir.appendingPathComponent(PdfSources.name(source))
        if let d = docs[url.path] { return d }
        guard let d = CGPDFDocument(url as CFURL) else { return nil }
        if docs.count >= 6 { docs.removeAll() }
        docs[url.path] = d
        return d
    }

    /// Each page's size in the ink format's page units (PdfPages.sizes on Android), turned as the PDF says; nil if the file is
    /// not a PDF, is damaged or needs a password. Safe off the main thread.
    nonisolated static func sizes(_ url: URL) -> [(Int, Int)]? {
        guard let d = CGPDFDocument(url as CFURL), d.isUnlocked, d.numberOfPages > 0 else { return nil }
        var out: [(Int, Int)] = []
        for i in 1...d.numberOfPages {
            guard let p = d.page(at: i) else { return nil }
            let s = shown(p)
            out.append((PdfPages.unitsOf(Int(s.width.rounded())), PdfPages.unitsOf(Int(s.height.rounded()))))
        }
        return out
    }

    /// A page's size in points as it is seen: its crop box, turned a quarter if the page says so.
    nonisolated static func shown(_ p: CGPDFPage) -> CGSize {
        let b = p.getBoxRect(.cropBox)
        let r = ((p.rotationAngle % 360) + 360) % 360
        return r == 90 || r == 270 ? CGSize(width: b.height, height: b.width) : b.size
    }

    /// Draws page `number` (from 1) of `doc` filling `sheet`, a rectangle in UIKit's coordinates (y down).
    static func draw(_ ctx: CGContext, _ doc: CGPDFDocument, _ number: Int, in sheet: CGRect) {
        guard let p = doc.page(at: number) else { return }
        let size = shown(p)
        guard size.width > 0, size.height > 0 else { return }
        ctx.saveGState()
        ctx.clip(to: sheet)
        ctx.setFillColor(UIColor.white.cgColor) // a PDF page has no background of its own: white, not the dark paper (PdfPages.kt)
        ctx.fill(sheet)
        // A PDF's y goes up: start at the sheet's bottom left, flip, and scale the page's points to the sheet.
        ctx.translateBy(x: sheet.minX, y: sheet.maxY)
        ctx.scaleBy(x: sheet.width / size.width, y: -sheet.height / size.height)
        ctx.concatenate(p.getDrawingTransform(.cropBox, rect: CGRect(origin: .zero, size: size), rotate: 0, preserveAspectRatio: true))
        ctx.interpolationQuality = .high
        ctx.drawPDFPage(p)
        ctx.restoreGState()
    }

    // ---- The words on the page (CanvasPdfText.swift): PDFKit reads them, where Core Graphics only draws ----

    /// PDFKit's reader of the same file [doc] draws.
    private static var textDocs: [String: PDFDocument] = [:]

    /// Page `n` (from 1) of the note's PDF `source` as PDFKit has it, for picking its words; nil if it has no such page.
    static func page(_ nb: Notebook, _ source: Int, _ n: Int) -> PDFPage? {
        guard n > 0, let dir = dirs[ObjectIdentifier(nb)] else { return nil }
        let url = dir.appendingPathComponent(PdfSources.name(source))
        var d = textDocs[url.path]
        if d == nil {
            guard let opened = PDFDocument(url: url) else { return nil }
            if textDocs.count >= 6 { textDocs.removeAll() }
            textDocs[url.path] = opened
            d = opened
        }
        guard let doc = d, n <= doc.pageCount else { return nil }
        return doc.page(at: n - 1)
    }
}

extension InkCanvasView {
    /// The PDF page behind this page's ink (drawPdf on Android), when the page shows one.
    func drawPdf(_ ctx: CGContext, _ sheet: CGRect) {
        let number = Int(Int32(bitPattern: model.page.pdfPage))
        guard number > 0, let doc = NotePdfs.doc(notebook, Int(model.page.pdfSource)) else { return }
        NotePdfs.draw(ctx, doc, number, in: sheet)
    }
}
