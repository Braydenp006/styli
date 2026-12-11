import Foundation

// From PdfPages.kt: only the file rules and the numbers. Opening and drawing a PDF's pages, and finding its words, use the
// platform's PDF renderer (Android's PdfRenderer), so PdfSources.get and close and PdfPages's drawing stay with the app.

/// The PDFs kept in one note's folder, opened as they are first needed: `source.pdf` is number 0, `source-2.pdf` number 1, and so on.
public enum PdfSources {
    public static func name(_ source: Int) -> String { source == 0 ? "source.pdf" : "source-\(source + 1).pdf" }
}

/// The pages of one PDF as pictures, for drawing behind the ink: here only its numbers (the drawing is the app's).
public enum PdfPages {
    /// Widths a page is drawn at, so zooming does not make a new picture for every step. The biggest is the sharpest it gets.
    public static let BUCKETS = [256, 512, 1024, 2048]

    public static func bucketFor(_ px: Int) -> Int { BUCKETS.first { $0 >= px } ?? BUCKETS.last! }

    /// A page's size in the page units of the ink format (0.01 mm), from its size in PDF points (1/72 inch).
    public static func unitsOf(_ points: Int) -> Int { (Double(points) * 2540.0 / 72.0).roundToInt().coerceAtLeast(1) }
}
