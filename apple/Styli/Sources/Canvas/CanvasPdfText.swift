// Untested: written on Linux from InkCanvasView.kt's text snapping and PdfPages.kt's textBoxes and pick; not compiled
// until it is built on a Mac.
import PDFKit
import StyliKit
import UIKit

/// Where a highlighter's text drag is: the PDF page it started on, the character it started at and has reached, and the
/// words picked so far. Held by the canvas (InkCanvasView.textSnap), so nothing of PDFKit leaks out of this file.
final class PdfTextDrag {
    var active = false
    var page = 0 // the PDF page the drag started on (from 1)
    var source = 0 // which of the note's PDFs
    var from = -1 // the character the pen went down on
    var to = -1 // the character it has reached
    var built = -2 // the character [rects] were picked for, so the same spot is not picked twice
    var rects: [HRect] = [] // the picked words as one bar for each line, in page units
    var text = ""
}

/// Highlighting the words of a PDF page: with the highlighter started on a word of a PDF page, the drag takes in the
/// words from there to the pen, line by line, instead of drawing a stroke, and lifting keeps them as a text highlight.
/// PDFKit reads the words (Core Graphics, which draws the page, cannot). Started off the words, or with the setting off,
/// the highlighter draws as before.
extension InkCanvasView {
    /// Starts a text drag if the pen went down on a word of a PDF page; false (nothing done) otherwise.
    func beginTextSnap(_ x: Float, _ y: Float) -> Bool {
        let n = Int(Int32(bitPattern: model.page.pdfPage)) // PDF pages are signed: negative for a page kept off a PDF's own numbers
        let source = Int(model.page.pdfSource)
        guard snapToText, n > 0, !geometry.infinite, geometry.pageW > 0, geometry.pageH > 0,
              let p = NotePdfs.page(notebook, source, n), let i = textIndex(p, x, y) else { return false }
        let s = textSnap
        s.active = true
        s.page = n; s.source = source; s.from = i; s.to = i; s.built = -2; s.rects = []; s.text = ""
        askTextSnap(x, y)
        return true
    }

    /// The rest of a text drag: the words follow the pen, and lifting keeps them as a highlight of the highlighter's colour.
    func textSnapGesture(_ phase: Phase, _ t: UITouch) {
        switch phase {
        case .move: askTextSnap(pageX(t), pageY(t))
        case .up, .cancel:
            let s = textSnap
            s.active = false
            let keep = phase == .up ? s.rects : []
            let text = s.text
            s.rects = []; s.text = ""; s.built = -2
            defer { invalidate() }
            guard !keep.isEmpty, model.addHighlight(highlighterColor, keep, text) != nil else { return }
            changed(true)
        }
    }

    /// The words from where the drag started to (x, y), as one bar for each line of the page. A pen that has not moved
    /// picks the character it is on, so tapping a word with the highlighter marks it.
    func askTextSnap(_ x: Float, _ y: Float) {
        let s = textSnap
        guard s.active, let p = NotePdfs.page(notebook, s.source, s.page) else { return }
        if let j = textIndex(p, x, y) { s.to = j }
        guard s.to != s.built else { return } // the same character as last time: nothing to pick again
        s.built = s.to
        let from = min(s.from, s.to), to = max(s.from, s.to)
        guard from >= 0, let sel = p.selection(for: NSRange(location: from, length: to - from + 1)) else { return } // a tap takes the one character
        let box = p.bounds(for: .cropBox)
        guard box.width > 0, box.height > 0 else { return }
        let w = Float(geometry.pageW), h = Float(geometry.pageH)
        s.rects = sel.selectionsByLine().compactMap { line in
            let r = line.bounds(for: p)
            guard r.width > 0, r.height > 0 else { return nil }
            // PDFKit's page space has y up from the bottom left: the page's fractions go down, as the canvas has them.
            let l = (Float(r.minX) - Float(box.minX)) / Float(box.width)
            let right = (Float(r.maxX) - Float(box.minX)) / Float(box.width)
            let top = (Float(box.maxY) - Float(r.maxY)) / Float(box.height)
            let bottom = (Float(box.maxY) - Float(r.minY)) / Float(box.height)
            return HRect(l * w, top * h, right * w, bottom * h)
        }
        s.text = sel.string ?? ""
        invalidate()
    }

    /// PDFKit's character at a point of the page (in page units, as the canvas has them), or nil if no word is there.
    private func textIndex(_ p: PDFPage, _ x: Float, _ y: Float) -> Int? {
        let box = p.bounds(for: .cropBox)
        guard box.width > 0, box.height > 0, geometry.pageW > 0, geometry.pageH > 0 else { return nil }
        // A turned PDF page (its /Rotate) would need its own mapping: the highlighter draws freely on one instead.
        let turn = ((p.rotation % 360) + 360) % 360
        guard turn == 0 else { return nil }
        let fx = CGFloat(x / Float(geometry.pageW)), fy = CGFloat(y / Float(geometry.pageH))
        let at = CGPoint(x: box.minX + fx * box.width, y: box.maxY - fy * box.height)
        let i = p.characterIndex(at: at)
        guard i != NSNotFound, let ch = p.selection(for: NSRange(location: i, length: 1))?.bounds(for: p) else { return nil }
        // PDFKit answers with the nearest character: a pen in the margin must still draw, so only its own box counts.
        return ch.insetBy(dx: -4, dy: -4).contains(at) ? i : nil
    }
}
