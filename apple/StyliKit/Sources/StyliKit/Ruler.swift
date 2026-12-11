import Foundation

// Kotlin's Float cos, sin and atan2 work in Double and round to Float; these do the same.
private func fcos(_ a: Float) -> Float { Float(cos(Double(a))) }
private func fsin(_ a: Float) -> Float { Float(sin(Double(a))) }
private func fatan2(_ y: Float, _ x: Float) -> Float { Float(atan2(Double(y), Double(x))) }

/// A ruler lying on the screen (not on the page, and never saved). Units are screen pixels; [angle] is in
/// radians. The pen snaps to its two long edges. [u] runs along the ruler from its centre, [v] across it.
public final class Ruler {
    public var cx: Float
    public var cy: Float
    public var angle: Float
    public let length: Float
    public let thickness: Float

    public init(_ cx: Float, _ cy: Float, _ angle: Float, _ length: Float, _ thickness: Float) {
        self.cx = cx; self.cy = cy; self.angle = angle; self.length = length; self.thickness = thickness
    }

    private func u(_ x: Float, _ y: Float) -> Float { (x - cx) * fcos(angle) + (y - cy) * fsin(angle) }
    private func v(_ x: Float, _ y: Float) -> Float { -(x - cx) * fsin(angle) + (y - cy) * fcos(angle) }
    private func at(_ u: Float, _ v: Float) -> (Float, Float) { (cx + u * fcos(angle) - v * fsin(angle), cy + u * fsin(angle) + v * fcos(angle)) }

    public func contains(_ x: Float, _ y: Float) -> Bool { abs(u(x, y)) <= length / 2 && abs(v(x, y)) <= thickness / 2 }

    /// Which long edge (-1 or 1) a pen at (x, y) is within [reach] of, or 0 if neither (or it is past the ends).
    public func edgeNear(_ x: Float, _ y: Float, _ reach: Float) -> Int {
        if abs(u(x, y)) > length / 2 + reach { return 0 }
        let v = v(x, y)
        for side in [-1, 1] where abs(v - Float(side) * thickness / 2) <= reach { return side }
        return 0
    }

    /// The point on the long edge [side] nearest to (x, y), kept within the ruler's length.
    public func onEdge(_ x: Float, _ y: Float, _ side: Int) -> (Float, Float) {
        at(u(x, y).coerceIn(-length / 2, length / 2), Float(side) * thickness / 2)
    }

    /// The corner points of the body, for drawing.
    public func corners() -> [(Float, Float)] {
        [at(-length / 2, -thickness / 2), at(length / 2, -thickness / 2), at(length / 2, thickness / 2), at(-length / 2, thickness / 2)]
    }

    /// Where along the edge the ruler's mark [along] is (0 at the left end), and which way across is "up", for ticks.
    public func edgePoint(_ along: Float, _ side: Int) -> (Float, Float) { at(-length / 2 + along, Float(side) * thickness / 2) }

    public func move(_ dx: Float, _ dy: Float) { cx += dx; cy += dy }

    /// Two fingers moved from ([ax], [ay]) and ([bx], [by]) to ([ax2], [ay2]) and ([bx2], [by2]): it follows both.
    public func follow(_ ax: Float, _ ay: Float, _ bx: Float, _ by: Float, _ ax2: Float, _ ay2: Float, _ bx2: Float, _ by2: Float) {
        move((ax2 + bx2 - ax - bx) / 2, (ay2 + by2 - ay - by) / 2)
        // Turn about the fingers' middle, so the ruler stays under them.
        let turn = fatan2(by2 - ay2, bx2 - ax2) - fatan2(by - ay, bx - ax)
        let mx = (ax2 + bx2) / 2
        let my = (ay2 + by2) / 2
        let dx = cx - mx
        let dy = cy - my
        cx = mx + dx * fcos(turn) - dy * fsin(turn)
        cy = my + dx * fsin(turn) + dy * fcos(turn)
        angle += turn
    }
}

/// What the ruler's edges measure: metric on the top edge, inches on the top edge, or metric above and inches below.
public enum RulerUnits: CaseIterable { case metric, inches, both }

/// One tick along the ruler: [along] pixels from its left end, [rank] 0 for the longest, a [label] on the numbered ones.
public struct Mark: Equatable, Hashable {
    public let along: Float
    public let rank: Int
    public let label: String?
    public init(_ along: Float, _ rank: Int, _ label: String?) { self.along = along; self.rank = rank; self.label = label }
}

/// Pure maths for the ruler's ticks. They measure the page, so they follow the zoom.
public enum RulerScale {
    /// Ticks closer than this (pixels) are left out, finest first.
    public static let MIN_GAP_PX: Float = 4

    /// A number is written only where the numbered ticks are at least this far apart.
    public static let MIN_LABEL_GAP_PX: Float = 30

    private static let INCH = 2540.0 // page units (0.01 mm)

    /// The ticks for a ruler [lengthPx] long when one page unit is [pxPerUnit] pixels. Metric: every mm, with longer
    /// ticks at 5 mm and cm (numbered). Inches: every 1/16, longer at 1/8, 1/4, 1/2 and the inch (numbered).
    public static func marks(_ imperial: Bool, _ lengthPx: Float, _ pxPerUnit: Double) -> [Mark] {
        let step = (imperial ? INCH / 16 : 100.0) * pxPerUnit // one finest tick, in pixels
        if step <= 0.0 || step * 10 < Double(MIN_GAP_PX) { return [] }
        let perMajor = imperial ? 16 : 10
        var out: [Mark] = []
        // Kotlin's Double.toInt() saturates and maps NaN to 0.
        let q = Double(lengthPx) / step
        let n = q.isNaN ? 0 : (q >= Double(Int32.max) ? Int(Int32.max) : (q <= Double(Int32.min) ? Int(Int32.min) : Int(q)))
        if n < 0 { return out }
        for k in 0...n {
            let rank: Int
            if imperial {
                if k % 16 == 0 { rank = 0 } else if k % 8 == 0 { rank = 1 } else if k % 4 == 0 { rank = 2 } else if k % 2 == 0 { rank = 3 } else { rank = 4 }
            } else {
                if k % 10 == 0 { rank = 0 } else if k % 5 == 0 { rank = 1 } else { rank = 2 }
            }
            let gap = step * Double(imperial ? [16, 8, 4, 2, 1][rank] : [10, 5, 1][rank]) // to the next tick this long or longer
            if gap < Double(MIN_GAP_PX) { continue }
            out.append(Mark(Float(Double(k) * step), rank, rank == 0 && step * Double(perMajor) >= Double(MIN_LABEL_GAP_PX) ? String(k / perMajor) : nil))
        }
        return out
    }
}
