// Untested: written on Linux from PdfExport.kt (the export) and MainActivity.kt (Export as PDF); not compiled until it is built on a Mac.
import StyliKit
import SwiftUI
import UIKit

/// Exports a note as one PDF: every page (or only the pages chosen), in reading order, one PDF page each at its own size
/// (PdfExport.sizeOf), drawn by an off-screen canvas as the screen draws it. Android packs a 2048 pixel picture of each page;
/// here the drawing goes straight into the PDF, so ink and text stay sharp at any zoom. Nothing in the note changes.
@MainActor
enum PdfOut {
    enum Failure: LocalizedError {
        case notRead, nonePicked
        var errorDescription: String? {
            switch self {
            case .notRead: return "the note has not been read yet"
            case .nonePicked: return "none of the pages chosen is in the note any more"
            }
        }
    }

    /// Writes `file` (only the pages in `only`, when given) to a new PDF in the app's temporary folder, named after the note, and returns it.
    static func write(_ file: NoteFile, only: [PageModel]? = nil) throws -> URL {
        guard let nb = file.notebook else { throw Failure.notRead }
        let pages = PdfExport.order(nb, only: only)
        if pages.isEmpty { throw Failure.nonePicked }
        let dir = FileManager.default.temporaryDirectory.appendingPathComponent("export-\(UUID().uuidString)", isDirectory: true)
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        let safe = file.name.replacingOccurrences(of: "/", with: "-").replacingOccurrences(of: ":", with: "-")
        let url = dir.appendingPathComponent("\(safe.isEmpty ? "Note" : safe).pdf")
        let info = UIGraphicsPDFRendererFormat()
        info.documentInfo = [kCGPDFContextTitle as String: file.name, kCGPDFContextCreator as String: "Styli"]
        let renderer = UIGraphicsPDFRenderer(bounds: CGRect(x: 0, y: 0, width: 595, height: 842), format: info)
        let noteDir = LibraryModel.disk(file)
        try renderer.writePDF(to: url) { pdf in
            for p in pages {
                _ = PagePicture.withStage(p, width: 1024, pictures: nb.pictureFiles, pdfDir: noteDir) { v, rect in
                    let (w, h) = PdfExport.sizeOf(p, Int(rect.width.rounded()), Int(rect.height.rounded()))
                    let box = CGRect(x: 0, y: 0, width: CGFloat(w), height: CGFloat(h))
                    pdf.beginPage(withBounds: box, pageInfo: [:])
                    let ctx = pdf.cgContext
                    ctx.saveGState()
                    ctx.clip(to: box)
                    ctx.scaleBy(x: box.width / rect.width, y: box.height / rect.height)
                    ctx.translateBy(x: -rect.minX, y: -rect.minY)
                    v.drawPage(ctx)
                    ctx.restoreGState()
                }
            }
        }
        return url
    }
}

/// A file to hand on (the PDF just made), shown in the system's share sheet: Save to Files, AirDrop, Mail and the rest.
struct Exported: Identifiable {
    let url: URL
    var id: URL { url }
}

struct ShareSheet: UIViewControllerRepresentable {
    let items: [Any]
    func makeUIViewController(context: Context) -> UIActivityViewController { UIActivityViewController(activityItems: items, applicationActivities: nil) }
    func updateUIViewController(_ vc: UIActivityViewController, context: Context) {}
}
