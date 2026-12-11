import Foundation

/// A saved clip as an ink log (the same format as a page, so one writer and reader do both), and back.
public enum ClipFile {
    /// The log of [clip]: every object as its own event, then a layer move for each so the order comes back exactly.
    public static func encode(_ clip: Clip, _ writer: InkLogWriter) -> Data {
        var events: [Ev] = []
        clip.items.forEach { events.append(.added($0)) }
        clip.texts.forEach { events.append(.textSet($0)) }
        clip.tables.forEach { events.append(.tableSet($0)) }
        clip.shapes.forEach { events.append(.shapeSet($0)) }
        clip.connectors.forEach { events.append(.connectorSet($0)) }
        clip.fills.forEach { events.append(.fillSet($0)) }
        clip.pictures.forEach { events.append(.pictureSet($0)) }
        clip.charts.forEach { events.append(.chartSet($0)) }
        for (i, id) in clip.order.enumerated() { events.append(.zMoved(id: id, above: i == 0 ? nil : clip.order[i - 1])) }
        return writer.header() + writer.encode(events)
    }

    public static func decode(_ name: String, _ width: Float, _ height: Float, _ bytes: Data) throws -> Clip {
        let p = try InkLogReader.read(bytes).page
        return Clip(name, width, height, p.items, p.texts, p.tables, p.shapes, p.connectors, p.fills, p.order, pictures: p.pictures, charts: p.charts)
    }
}
