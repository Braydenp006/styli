import Foundation
import StyliKit
import UIKit

/// Why an ink note could not be drawn.
enum InkPdfError: LocalizedError {
    case noPages(URL)

    var errorDescription: String? {
        switch self {
        case .noPages(let url): return "No ink pages in \(url.lastPathComponent)"
        }
    }
}

/// Draws a note's ink log as a PDF, one PDF page per page of ink, so Messages can send a whole handwritten note
/// as a single file. Ink is stored in the tablet's page units, far larger than points, so everything is scaled to
/// fit its PDF page.
enum InkPdfRenderer {
    /// The smallest PDF page: A4, 595 by 842 points.
    private static let minPage = CGSize(width: 595, height: 842)
    /// A page unit is worth a quarter of a point at most: a 2480-unit page fills A4's width.
    private static let unitsPerPoint: CGFloat = 0.25
    /// How solid a highlighter's stroke is drawn, so the ink under it still shows.
    private static let highlighterAlpha: CGFloat = 0.35
    /// The ink a text box means when it stores no colour of its own (the left-out zero alpha, the format's rule).
    private static let ink = UIColor(red: 0.16, green: 0.14, blue: 0.12, alpha: 1)

    /// Draws every page of the ink at [inkURL] into one PDF at [pdfURL]: the file itself when it is an `.ink` log,
    /// or the `.ink` and `.page` logs of a note folder, in file-name order. [title] becomes the PDF's title.
    static func export(inkURL: URL, title: String, to pdfURL: URL) throws {
        let logs = try logFiles(at: inkURL)
        let pages = try logs.map { try InkLogReader.read(try Data(contentsOf: $0)).page }
        guard let first = pages.first else { throw InkPdfError.noPages(inkURL) }
        try FileManager.default.createDirectory(at: pdfURL.deletingLastPathComponent(), withIntermediateDirectories: true)

        let format = UIGraphicsPDFRendererFormat()
        format.documentInfo = [kCGPDFContextTitle as String: title, kCGPDFContextCreator as String: "Styli"]
        let renderer = UIGraphicsPDFRenderer(bounds: box(for: first), format: format)
        try renderer.writePDF(to: pdfURL) { pdf in
            for page in pages {
                pdf.beginPage(withBounds: box(for: page), pageInfo: [:])
                draw(page, in: pdf)
            }
        }
    }

    /// The logs to read, in file-name order: the file itself, or a note folder's own `.ink` and `.page` logs.
    private static func logFiles(at inkURL: URL) throws -> [URL] {
        var isFolder: ObjCBool = false
        guard FileManager.default.fileExists(atPath: inkURL.path, isDirectory: &isFolder) else {
            throw CocoaError(.fileNoSuchFile, userInfo: [NSFilePathErrorKey: inkURL.path])
        }
        if !isFolder.boolValue { return [inkURL] }
        return try FileManager.default.contentsOfDirectory(atPath: inkURL.path)
            .filter { $0.hasSuffix(".ink") || $0.hasSuffix(".page") }
            .sorted()
            .map { inkURL.appendingPathComponent($0) }
    }

    /// The PDF page a page of ink is drawn on: its own size at a quarter, and never smaller than A4.
    private static func box(for page: PageModel) -> CGRect {
        CGRect(
            x: 0, y: 0,
            width: max(minPage.width, CGFloat(page.page.width) * unitsPerPoint),
            height: max(minPage.height, CGFloat(page.page.height) * unitsPerPoint)
        )
    }

    /// One page of ink: its paper, its strokes, then its text, the lot scaled from the page's units to the PDF page.
    private static func draw(_ page: PageModel, in pdf: UIGraphicsPDFRendererContext) {
        let rect = box(for: page)
        let width = max(CGFloat(page.page.width), 1)
        let height = max(CGFloat(page.page.height), 1)
        let scale = min(rect.width / width, rect.height / height)
        let cg = pdf.cgContext

        cg.saveGState()
        cg.setFillColor(paper(page).cgColor)
        cg.fill(CGRect(origin: .zero, size: rect.size))
        // The ink is centred in the page, so a page whose shape differs from A4 keeps its proportions.
        cg.translateBy(x: (rect.width - width * scale) / 2, y: (rect.height - height * scale) / 2)
        cg.scaleBy(x: scale, y: scale)

        cg.setLineCap(.round)
        cg.setLineJoin(.round)
        for item in page.items {
            guard let start = item.pts.first else { continue }
            cg.setStrokeColor(color(item.color, alpha: item.tool == .highlighter ? highlighterAlpha : nil).cgColor)
            cg.setLineWidth(max(CGFloat(item.width), 1))
            cg.beginPath()
            let pts = item.pts
            let p0 = CGPoint(x: CGFloat(start.x), y: CGFloat(start.y))
            cg.move(to: p0)
            if pts.count == 1 {
                cg.addLine(to: p0)
            } else if pts.count == 2 {
                cg.addLine(to: CGPoint(x: CGFloat(pts[1].x), y: CGFloat(pts[1].y)))
            } else {
                let p1 = CGPoint(x: CGFloat(pts[1].x), y: CGFloat(pts[1].y))
                cg.addLine(to: CGPoint(x: (p0.x + p1.x) * 0.5, y: (p0.y + p1.y) * 0.5))
                for i in 1..<(pts.count - 1) {
                    let cur = CGPoint(x: CGFloat(pts[i].x), y: CGFloat(pts[i].y))
                    let nxt = CGPoint(x: CGFloat(pts[i + 1].x), y: CGFloat(pts[i + 1].y))
                    cg.addQuadCurve(to: CGPoint(x: (cur.x + nxt.x) * 0.5, y: (cur.y + nxt.y) * 0.5), control: cur)
                }
                let last = pts[pts.count - 1]
                cg.addLine(to: CGPoint(x: CGFloat(last.x), y: CGFloat(last.y)))
            }
            cg.strokePath()
        }
        for text in page.texts { drawText(text) }
        cg.restoreGState()
    }

    /// A typed text box, in page units on the page's own scale.
    private static func drawText(_ text: TextBox) {
        guard !text.text.isEmpty else { return }
        let style = NSMutableParagraphStyle()
        style.lineBreakMode = .byWordWrapping
        let attributes: [NSAttributedString.Key: Any] = [
            .font: UIFont.systemFont(ofSize: max(CGFloat(text.fontSize), 1)),
            .foregroundColor: text.color == 0 ? ink : color(text.color),
            .paragraphStyle: style,
        ]
        // The box stores no height: the text is laid out inside a generous one, as the app lays it out itself.
        let frame = CGRect(
            x: CGFloat(text.x), y: CGFloat(text.y),
            width: max(CGFloat(text.width), 1),
            height: max(CGFloat(text.fontSize), 1) * CGFloat(max(text.text.count, 1)) * 2
        )
        NSAttributedString(string: text.text, attributes: attributes)
            .draw(with: frame, options: [.usesLineFragmentOrigin, .usesFontLeading], context: nil)
    }

    /// The paper colour: the page's own, or white when the log leaves it out.
    private static func paper(_ page: PageModel) -> UIColor {
        page.page.color == 0 ? .white : color(page.page.color)
    }

    /// A `0xAARRGGBB` colour, as the ink format stores them, with the alpha [alpha] overrides if given.
    private static func color(_ argb: UInt32, alpha: CGFloat? = nil) -> UIColor {
        UIColor(
            red: CGFloat((argb >> 16) & 0xFF) / 255,
            green: CGFloat((argb >> 8) & 0xFF) / 255,
            blue: CGFloat(argb & 0xFF) / 255,
            alpha: alpha ?? CGFloat((argb >> 24) & 0xFF) / 255
        )
    }
}
