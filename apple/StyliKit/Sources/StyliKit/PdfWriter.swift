import Foundation

/// Writes a PDF in which every page is one picture, a page at a time, so a long document never has to be in memory at once.
/// (Android's own PdfDocument keeps every picture until the end.) The structure is the plain one: a header, then for each page
/// its page object, a one-line content stream that draws the picture to fill the page, and the picture (raw RGB, Flate
/// compressed, so nothing is lost); at the end the page tree, the catalogue and the cross-reference table. No Android in here.
///
///     let w = PdfWriter(out); w.addPage(595, 842, imgW, imgH, deflatedRgb); ...; w.finish()
public final class PdfWriter {
    private let out: OutputStream
    private var pos = 0
    private var offsets: [Int: Int] = [:] // object number to where it starts
    private var pages: [Int] = []
    private var finished = false

    /// [out] must be open; it is written to as it goes and is not closed here.
    public init(_ out: OutputStream) throws {
        self.out = out
        try put("%PDF-1.4\n%âãÏÓ\n")
    }

    private func put(_ text: String) throws { try put(text.data(using: .isoLatin1)!) }
    private func put(_ bytes: Data) throws {
        try bytes.withUnsafeBytes { (raw: UnsafeRawBufferPointer) in
            guard let base = raw.bindMemory(to: UInt8.self).baseAddress else { return }
            var done = 0
            while done < raw.count { // an OutputStream may take part of the bytes at a time
                let n = out.write(base + done, maxLength: raw.count - done)
                if n <= 0 { throw out.streamError ?? IOException("could not write the PDF") }
                done += n
            }
        }
        pos += bytes.count
    }
    private func begin(_ id: Int) throws { offsets[id] = pos; try put("\(id) 0 obj\n") }

    /// One page [widthPt] by [heightPt] points (1/72 inch), filled by the picture [imgW] by [imgH] pixels whose Flate-compressed RGB bytes are [flateRgb].
    public func addPage(_ widthPt: Int, _ heightPt: Int, _ imgW: Int, _ imgH: Int, _ flateRgb: Data) throws {
        precondition(!finished, "already finished")
        guard widthPt > 0 && heightPt > 0 && imgW > 0 && imgH > 0 else { throw ModelError.illegalArgument("empty page") } // Kotlin's require
        let page = PdfWriter.FIRST_PAGE + 3 * pages.count; let content = page + 1; let image = page + 2
        pages.append(page)
        try begin(page)
        try put("<< /Type /Page /Parent \(PdfWriter.PAGE_TREE) 0 R /MediaBox [0 0 \(widthPt) \(heightPt)] /Resources << /XObject << /Im0 \(image) 0 R >> >> /Contents \(content) 0 R >>\nendobj\n")
        let draw = "q \(widthPt) 0 0 \(heightPt) 0 0 cm /Im0 Do Q".data(using: .isoLatin1)!
        try begin(content); try put("<< /Length \(draw.count) >>\nstream\n"); try put(draw); try put("\nendstream\nendobj\n")
        try begin(image)
        try put("<< /Type /XObject /Subtype /Image /Width \(imgW) /Height \(imgH) /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length \(flateRgb.count) >>\nstream\n")
        try put(flateRgb); try put("\nendstream\nendobj\n")
    }

    /// Writes the page tree, catalogue and cross-reference table. Does not close the stream. At least one page is needed.
    public func finish() throws {
        precondition(!finished, "already finished")
        guard !pages.isEmpty else { throw ModelError.illegalArgument("a PDF needs at least one page") } // Kotlin's require
        finished = true
        try begin(PdfWriter.PAGE_TREE); try put("<< /Type /Pages /Count \(pages.count) /Kids [\(pages.map { "\($0) 0 R" }.joined(separator: " "))] >>\nendobj\n")
        try begin(PdfWriter.CATALOG); try put("<< /Type /Catalog /Pages \(PdfWriter.PAGE_TREE) 0 R >>\nendobj\n")
        let count = PdfWriter.FIRST_PAGE + 3 * pages.count // objects 0 to count - 1
        let xref = pos
        var table = "xref\n0 \(count)\n0000000000 65535 f \n"
        for id in 1..<count {
            let o = String(offsets[id]!)
            table += String(repeating: "0", count: max(0, 10 - o.count)) + o + " 00000 n \n"
        }
        try put(table)
        try put("trailer\n<< /Size \(count) /Root \(PdfWriter.CATALOG) 0 R >>\nstartxref\n\(xref)\n%%EOF\n")
    }

    private static let CATALOG = 1
    private static let PAGE_TREE = 2
    private static let FIRST_PAGE = 3
}
