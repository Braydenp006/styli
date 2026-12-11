import Foundation

/// Throwaway: a few clips for trying the clipboard grid by hand (a star, a tick, a wavy underline, a labelled box and a small table).
/// Added once, the first time the app runs with an empty shelf. Remove with the `clipSamples` setting when the grid is tested.
public func sampleClips() -> [Clip] {
    var random = SystemRandomNumberGenerator()
    func id() -> String { (0..<16).map { _ in String(format: "%02x", UInt8.random(in: 0...255, using: &random)) }.joined() } // the format wants 16 random bytes as hex
    func stroke(_ pts: [(Float, Float)], color: UInt32 = 0xFF000000, width: Int = 40) -> Item {
        Item(id(), .pen, color, width, pts.enumerated().map { i, p in Pt(p.0, p.1, i * 8, 1) })
    }
    /// A smooth line through a formula, dense like real pen input.
    func curve(_ count: Int, _ color: UInt32 = 0xFF000000, _ at: (Float) -> (Float, Float)) -> Item {
        Item(id(), .pen, color, 40, (0...count).map { i in let p = at(Float(i) / Float(count)); return Pt(p.0, p.1, i * 8, 1) })
    }
    func clip(_ name: String, _ w: Float, _ h: Float, items: [Item] = [], texts: [TextBox] = [], tables: [Table] = [], shapes: [Shape] = []) -> Clip {
        Clip(name, w, h, items, texts, tables, shapes, [], [], items.map { $0.id } + texts.map { $0.id } + tables.map { $0.id } + shapes.map { $0.id })
    }

    let star = curve(100, 0xFFC0392B) { t in
        let k = min(Int(t * 5), 4); let f = t * 5 - Float(k)
        func pt(_ i: Int) -> (Float, Float) { let j = i * 2 % 5; return (1000 + 900 * Float(cos(-Double.pi / 2 + Double(j) * 2 * Double.pi / 5)), 1000 + 900 * Float(sin(-Double.pi / 2 + Double(j) * 2 * Double.pi / 5))) }
        let a = pt(k); let b = pt(k + 1)
        return (a.0 + (b.0 - a.0) * f, a.1 + (b.1 - a.1) * f)
    }
    let tick = curve(60, 0xFF2E7D32) { t in t < 0.3 ? (200 + t / 0.3 * 300, 700 + t / 0.3 * 400) : (500 + (t - 0.3) / 0.7 * 1100, 1100 - (t - 0.3) / 0.7 * 1100) }
    let wave = curve(120, 0xFF1B3A8A) { t in (t * 2400, 200 + 120 * Float(sin(Double(t) * 6 * Double.pi))) }
    let boxed = clip(
        "Key idea", 2400, 900,
        items: [stroke([(0, 0), (2400, 0), (2400, 900), (0, 900), (0, 0)], color: 0xFFD9772B, width: 60)],
        texts: [TextBox(id(), 150, 250, 2100, 330, "Remember this", color: 0xFF000000)]
    )
    let table = Table(id(), 0, 0, [800, 800, 800], [400, 400, 400], 40, cellText: ["x", "f(x)", "f'(x)", "1", "2", "2", "2", "4", "4"], headerRow: true)
    return [
        clip("Star", 2000, 2000, items: [star]),
        clip("Tick", 1600, 1100, items: [tick]),
        clip("Wavy underline", 2400, 400, items: [wave]),
        boxed,
        clip("Small table", 2400, 1200, tables: [table]),
        clip("Circle", 1600, 1600, shapes: [ShapePreset.circle.make(id(), 0, 0, 1600, 1600, color: 0xFF1B3A8A)]),
        clip("Arrow", 2000, 900, shapes: [ShapePreset.arrow.make(id(), 0, 0, 2000, 900, color: 0xFFC0392B)]),
    ]
}
