import Foundation

// From Covers.kt: which page a note's card shows and when its picture is out of date. Making the picture (an off-screen
// InkCanvasView, scaled bitmaps, a cache) is drawing, and stays with the app.

/// Small pictures of each ink file's first page, for the Library covers. A picture is made once and kept until the page
/// changes (its revision number goes up, which says when).
public enum Covers {
    private static let MAX_LEVEL = 600

    /// What the first page's picture is based on; it changes whenever the page does. (A page read again counts from the start, so how often that was is part of it.)
    public static func version(_ file: NoteFile) -> Int {
        let read = file.stamp << 21
        if let c = file.cover { _ = file.coverStamp; return read + COVER_BASE + c.revision } // the note's own cover is always drawn
        guard let it = file.notebook?.pages.first else { return 0 }
        return it.order.isEmpty && it.page.pdfPage == 0 ? 0 : read + it.revision + 1
    }

    private static let COVER_BASE = 1_000_000 // keeps a cover's version apart from a first page's, so switching between them draws again

    /// The page the Tabularium shows for [file]: its own cover, or its first page.
    public static func shown(_ file: NoteFile) -> PageModel? { file.cover ?? file.notebook?.pages.first }

    /// The stored level that covers a [px]-wide drawing: the same choice Pyramid.pick makes when it draws.
    public static func bucket(_ px: Int) -> Int {
        if px <= 75 { return 75 }
        if px <= 150 { return 150 }
        if px <= 300 { return 300 }
        return MAX_LEVEL
    }
}
