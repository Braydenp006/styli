import Foundation

/// Pure maths for the straight-line tool.
public enum LineGeometry {
    /// Shorter than this (0.1 mm) is a tap, not a line.
    public static let MIN_LENGTH: Float = 10

    /// Where the line ends: at (x, y), but within [tolDeg] of horizontal or vertical it is pulled onto it,
    /// keeping the end's other coordinate, so ruling a straight line by hand is easy.
    public static func end(_ sx: Float, _ sy: Float, _ x: Float, _ y: Float, tolDeg: Double = 3.0) -> (Float, Float) {
        if hypot(x - sx, y - sy) == 0 { return (x, y) }
        let deg = atan2(Double(y - sy), Double(x - sx)) * (180.0 / Double.pi)
        let fromFlat = min(abs(deg), abs(abs(deg) - 180.0))
        let fromUpright = abs(abs(deg) - 90.0)
        if fromFlat <= tolDeg { return (x, sy) }
        if fromUpright <= tolDeg { return (sx, y) }
        return (x, y)
    }

    /// The two points of the stroke, or null if it is only a tap.
    public static func points(_ sx: Float, _ sy: Float, _ ex: Float, _ ey: Float, _ ms: Int) -> [Pt]? {
        hypot(ex - sx, ey - sy) < MIN_LENGTH ? nil : [Pt(sx, sy, 0, 1), Pt(ex, ey, ms, 1)]
    }

    /// The line's angle in degrees, from 0 up to (not including) 360, counterclockwise from pointing right: straight up is 90. A point is 0.
    public static func angleDeg(_ sx: Float, _ sy: Float, _ ex: Float, _ ey: Float) -> Double {
        if ex == sx && ey == sy { return 0.0 }
        return (atan2(-Double(ey - sy), Double(ex - sx)) * (180.0 / Double.pi) + 360.0).truncatingRemainder(dividingBy: 360.0)
    }

    /// The angle as shown, one decimal: "37.5°".
    /// Math.toDegrees multiplies by the constant 180/PI, so the same is done here.
    /// Java's %.1f rounds the shortest decimal form half up; Swift's String(format:) rounds the binary value, so this rounds the decimal itself.
    public static func angleLabel(_ deg: Double) -> String {
        guard deg.isFinite else { return deg.isNaN ? "NaN\u{00B0}" : (deg > 0 ? "Infinity\u{00B0}" : "-Infinity\u{00B0}") }
        var exact = Decimal(string: "\(deg)") ?? Decimal(deg)
        var out = Decimal()
        NSDecimalRound(&out, &exact, 1, .plain)
        var s = NSDecimalNumber(decimal: out).stringValue
        if !s.contains(".") { s += ".0" }
        return s + "\u{00B0}"
    }
}

/// How a dotted stroke is drawn: round dots along the path. Sizes are in terms of the pen width.
public enum Dotted {
    /// The dot's diameter.
    public static func dot(_ width: Float) -> Float { width * 1.5 }

    /// From one dot's middle to the next.
    public static func spacing(_ width: Float) -> Float { width * 3.5 }

    /// [pts] without the points closer than [minGap] to the last one kept (the last point always stays), so a long drag is not thousands of points.
    public static func thinned(_ pts: [Pt], minGap: Float = 15) -> [Pt] {
        if pts.count < 3 { return pts }
        var out: [Pt] = []
        out.append(pts[0])
        for k in 1..<(pts.count - 1) where hypot(Double(pts[k].x - out.last!.x), Double(pts[k].y - out.last!.y)) >= Double(minGap) { out.append(pts[k]) }
        out.append(pts.last!)
        return out
    }
}
