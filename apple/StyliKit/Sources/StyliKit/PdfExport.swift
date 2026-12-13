import Foundation

// From PdfExport.kt: the order and sizes of the exported pages. Drawing each page (an off-screen InkCanvasView) and packing its
// pixels is the app's; it then hands them to [PdfWriter].

/// Exports a note as one PDF. Every page of the note (or only the pages chosen), in reading order (row by row), becomes one PDF page of its own size and
/// orientation, drawn the way the screen draws it as a picture of [EXPORT_PX] pixels across. A canvas (an infinite page) is
/// exported as the square it shows by default. Nothing in the note changes. See [PdfWriter] for why it is written a page at a time.
public enum PdfExport {
    /// How many pixels across each page picture is: about 250 dpi on an A4 page, and as sharp as a PDF behind it is drawn.
    public static let EXPORT_PX = 2048
    private static let CANVAS_WIDTH_PT = 595

    /// The pages of [nb] in the order they are exported: all of them, or only those in [only] (in reading order all the same).
    public static func order(_ nb: Notebook, only: [PageModel]? = nil) -> [PageModel] {
        guard let only else { return nb.readingOrder() }
        return OverviewTaps.inOrder(nb.readingOrder(), only)
    }

    /// A length in the ink format's page units (0.01 mm) as PDF points (1/72 inch).
    public static func points(_ units: Int) -> Int { (Double(units) * 72.0 / 2540.0).roundToInt().coerceAtLeast(1) }

    /// The size of [p]'s PDF page in points. A canvas has none of its own: it takes the shape of its picture ([imgW] by [imgH]).
    public static func sizeOf(_ p: PageModel, _ imgW: Int, _ imgH: Int) -> (Int, Int) {
        p.page.infinite ? (CANVAS_WIDTH_PT, (CANVAS_WIDTH_PT * imgH / imgW).coerceAtLeast(1)) : (points(Int(p.page.width)), points(Int(p.page.height)))
    }
}
