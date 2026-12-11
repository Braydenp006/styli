import Foundation

/// A box in page units: left, top, right, bottom.
public struct HRect: Equatable, Hashable {
    public var l: Float
    public var t: Float
    public var r: Float
    public var b: Float
    public init(_ l: Float, _ t: Float, _ r: Float, _ b: Float) { self.l = l; self.t = t; self.r = r; self.b = b }
    public var h: Float { b - t }
}

/// Words of a PDF page taken in with the highlighter: one box for each line of text, the colour, and the quoted words (kept so highlights
/// can later become notes). It sits above the PDF and below the ink, and is not one of the layers ([PageModel.order]).
public struct TextHighlight: Equatable, Hashable {
    public var id: String
    public var color: UInt32
    public var rects: [HRect]
    public var text: String
    public init(_ id: String, _ color: UInt32, _ rects: [HRect], _ text: String) { self.id = id; self.color = color; self.rects = rects; self.text = text }

    public func copy(id: String? = nil, color: UInt32? = nil, rects: [HRect]? = nil, text: String? = nil) -> TextHighlight {
        TextHighlight(id ?? self.id, color ?? self.color, rects ?? self.rects, text ?? self.text)
    }
}

public enum TextLines {
    /// Kotlin's sortedBy: stable.
    private static func sortedBy<T>(_ list: [T], _ key: (T) -> Float) -> [T] {
        list.enumerated().sorted { let ka = key($0.element), kb = key($1.element); return ka != kb ? ka < kb : $0.offset < $1.offset }.map { $0.element }
    }

    /// The boxes of the words found by the PDF renderer made into one bar for each line of text: boxes on the same line (they overlap
    /// mostly in height) all take the line's full height, and ones that touch or nearly touch (a space between words) become one.
    /// So the colour is even, and where two boxes overlapped it does not go darker.
    public static func merge(_ boxes: [HRect]) -> [HRect] {
        var lines: [[HRect]] = []
        for b in sortedBy(boxes.filter { $0.r > $0.l && $0.b > $0.t }, { $0.t }) {
            let idx = lines.firstIndex { l in
                let top = l.map { $0.t }.min()!; let bottom = l.map { $0.b }.max()!
                let shared = min(bottom, b.b) - max(top, b.t)
                return shared > 0.5 * min(bottom - top, b.h)
            }
            if let i = idx { lines[i].append(b) } else { lines.append([b]) }
        }
        var out: [HRect] = []
        for line in sortedBy(lines, { l in l.map { $0.t }.min()! }) {
            let top = line.map { $0.t }.min()!; let bottom = line.map { $0.b }.max()!
            let gap = 0.6 * (bottom - top) // a word space is smaller than this; a gap between columns is bigger
            var cur: HRect? = nil
            for b in sortedBy(line, { $0.l }) {
                if let c = cur, b.l <= c.r + gap { cur = HRect(c.l, top, max(c.r, b.r), bottom) }
                else { if let c = cur { out.append(c) }; cur = HRect(b.l, top, b.r, bottom) }
            }
            if let c = cur { out.append(c) }
        }
        return out
    }
}
