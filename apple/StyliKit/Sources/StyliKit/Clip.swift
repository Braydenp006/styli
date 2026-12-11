import Foundation

/// A saved group of things from a page, to put down again later. Everything is kept as the page's own kinds
/// (strokes, text boxes, tables, shapes, connectors, fills, pictures, charts), moved so the group's top-left corner is (0, 0).
/// [order] is the layers, bottom first. Never changes once made. In memory only for now.
/// A class: the shelf finds a clip by identity, as Kotlin does.
public final class Clip: Equatable {
    public let name: String
    public let width: Float
    public let height: Float
    public let items: [Item]
    public let texts: [TextBox]
    public let tables: [Table]
    public let shapes: [Shape]
    public let connectors: [Connector]
    public let fills: [Fill]
    public let order: [String]
    public let pictures: [Picture]
    public let charts: [Chart]

    public init(
        _ name: String, _ width: Float, _ height: Float, _ items: [Item], _ texts: [TextBox], _ tables: [Table], _ shapes: [Shape],
        _ connectors: [Connector], _ fills: [Fill], _ order: [String], pictures: [Picture] = [], charts: [Chart] = []
    ) {
        self.name = name; self.width = width; self.height = height; self.items = items; self.texts = texts; self.tables = tables
        self.shapes = shapes; self.connectors = connectors; self.fills = fills; self.order = order; self.pictures = pictures; self.charts = charts
    }

    /// Kotlin's default equals: the same object.
    public static func == (a: Clip, b: Clip) -> Bool { a === b }

    public var isEmpty: Bool { order.isEmpty }

    public func named(_ n: String) -> Clip { Clip(n, width, height, items, texts, tables, shapes, connectors, fills, order, pictures: pictures, charts: charts) }

    /// The same group moved by (dx, dy), every ID changed by [rename] (the same old ID must give the same new one,
    /// so a connector still finds its shape). A connector's end on a shape in the group follows that shape.
    public func moved(_ dx: Float, _ dy: Float, _ rename: (String) -> String) -> Clip {
        let m = Affine.translate(Double(dx), Double(dy))
        func end(_ e: End) -> End { End(e.shape.map(rename), e.anchor, m.x(e.x, e.y), m.y(e.x, e.y), e.fx, e.fy) }
        // Kotlin calls rename in the order the arguments are written; the lists are built in that order here too.
        let newItems = items.map { Item(rename($0.id), $0.tool, $0.color, $0.width, $0.pts.map(m.apply)) }
        let newTexts = texts.map { TextBox(rename($0.id), $0.x + dx, $0.y + dy, $0.width, $0.fontSize, $0.text, color: $0.color, highlight: $0.highlight, angle: $0.angle) }
        let newTables = tables.map { $0.copy(x: $0.x + dx, y: $0.y + dy).withId(rename($0.id)) }
        let newShapes = shapes.map { s -> Shape in
            let it = s.moved(m)
            return Shape(rename(s.id), it.kind, it.x, it.y, it.width, it.height, angle: it.angle, color: it.color, lineWidth: it.lineWidth, dashed: it.dashed,
                         fill: it.fill, corner: it.corner, vertices: it.vertices, text: it.text, textColor: it.textColor, fontSize: it.fontSize)
        }
        let newConnectors = connectors.map {
            Connector(rename($0.id), end($0.from), end($0.to), fromHead: $0.fromHead, toHead: $0.toHead, color: $0.color, lineWidth: $0.lineWidth,
                      dashed: $0.dashed, route: $0.route, bend: $0.bend, via: $0.via.map { (m.x($0.0, $0.1), m.y($0.0, $0.1)) })
        }
        let newFills = fills.map { f -> Fill in let it = f.map(m); return Fill(rename(f.id), it.color, it.rings) }
        let newOrder = order.map(rename)
        let newPictures = pictures.map { p -> Picture in var q = p.moved(m); q.id = rename(p.id); return q }
        // a chart that follows a table in the clip follows the copy; one that follows a table left behind keeps its numbers and lets go
        let newCharts = charts.map { ch -> Chart in
            var c = ch.moved(m)
            c.id = rename(ch.id)
            if let s = ch.source, tables.contains(where: { $0.id == s.table }) { c.source = s.copy(table: rename(s.table)) } else { c.source = nil }
            return c
        }
        return Clip(name, width, height, newItems, newTexts, newTables, newShapes, newConnectors, newFills, newOrder, pictures: newPictures, charts: newCharts)
    }

    /// The things [ids] on [model] as a clip. [box] gives each one's box on the page (the clip's corner is the top
    /// left of them all); nothing (null) if none of them is on the page. A connector end that sits on a shape
    /// that is not in [ids] becomes a free end where it was, because the shape would not be there to hold it.
    public static func of(_ name: String, _ model: PageModel, _ ids: Set<String>, _ box: (String) -> Box?) -> Clip? {
        let boxes = model.order.filter { ids.contains($0) }.compactMap(box)
        if boxes.isEmpty { return nil }
        let l = boxes.map { $0.l }.min()!; let t = boxes.map { $0.t }.min()!
        let shapeOf = model.shapeOf
        func inIds(_ s: String?) -> Bool { s.map { ids.contains($0) } ?? false }
        let conns = model.connectors.filter { ids.contains($0.id) }.map { c -> Connector in
            let (a, b) = c.resolve(shapeOf)
            let fa = c.from.at(a); let tb = c.to.at(b)
            return c.copy(from: inIds(fa.shape) ? fa : End(nil, 0, a.0, a.1), to: inIds(tb.shape) ? tb : End(nil, 0, b.0, b.1))
        }
        return Clip(
            name, Float(boxes.map { $0.r }.max()! - l), Float(boxes.map { $0.b }.max()! - t),
            model.items.filter { ids.contains($0.id) }, model.texts.filter { ids.contains($0.id) }, model.tables.filter { ids.contains($0.id) },
            model.shapes.filter { ids.contains($0.id) }, conns, model.fills.filter { ids.contains($0.id) },
            model.order.filter { ids.contains($0) },
            pictures: model.pictures.filter { ids.contains($0.id) }, charts: model.charts.filter { ids.contains($0.id) }
        ).moved(-Float(l), -Float(t)) { $0 }
    }
}

/// The clips the user has saved, in the order saved. In memory only for now.
public final class ClipShelf {
    public private(set) var clips: [Clip]

    /// The files of the pictures in the clips, by hash (a clip can be put down in any file, so the bytes travel with it).
    public let pictures = PictureStore()

    /// Goes up on every change, so the saver can tell when to write the shelf again.
    public private(set) var version = 0

    public init(_ clips: [Clip] = []) { self.clips = clips }

    /// Saves [clip] (if it has no name, "Clip 1", "Clip 2" and so on).
    @discardableResult
    public func add(_ clip: Clip) -> Clip {
        let c = ClipShelf.isBlank(clip.name) ? clip.named("Clip \(clips.count + 1)") : clip
        clips = clips + [c]
        version += 1
        return c
    }

    public func rename(_ clip: Clip, _ name: String) {
        clips = clips.map { $0 === clip && !ClipShelf.isBlank(name) ? $0.named(name.trimmingCharacters(in: .whitespacesAndNewlines)) : $0 }
        version += 1
    }

    public func remove(_ clip: Clip) { clips = clips.filter { $0 !== clip }; version += 1 }

    /// Kotlin's isBlank: empty or only white space.
    private static func isBlank(_ s: String) -> Bool { s.allSatisfy { $0.isWhitespace } }
}
