import Foundation

// From NexusSky.kt: only the speck field, the part that is not drawing. The engraved chart itself stays with the app.

public enum NexusSky {
    public struct Speck: Equatable, Hashable {
        public var x: Double, y: Double, r: Double, a: Double
        public init(x: Double, y: Double, r: Double, a: Double) { self.x = x; self.y = y; self.r = r; self.a = a }
    }

    public static func speckField(_ seed: Int, _ count: Int, _ spread: Double) -> [Speck] {
        var a = UInt32(truncatingIfNeeded: seed) // Kotlin's Int arithmetic wraps at 32 bits; the bits are the same unsigned
        func rand() -> Double {
            a = a &+ 0x6d2b79f5
            var t = a
            t = (t ^ (t >> 15)) &* (t | 1)
            t = t ^ (t &+ (t ^ (t >> 7)) &* (t | 61))
            return Double(t ^ (t >> 14)) / 4294967296.0
        }
        let n = count > 0 ? count : 0
        let reach = spread > 0 ? spread : 0.0
        var out: [Speck] = []
        out.reserveCapacity(n)
        for _ in 0..<n {
            let radius = reach * rand().squareRoot()
            let angle = rand() * 2 * Double.pi
            out.append(Speck(x: cos(angle) * radius, y: sin(angle) * radius, r: 0.5 + rand() * 1.1, a: 0.18 + rand() * 0.37))
        }
        return out
    }
}
