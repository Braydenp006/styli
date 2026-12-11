// Small helpers that keep the port's numbers the same as the Kotlin app's, where Swift's own versions differ.
// Kotlin's roundToInt is Java's Math.round: floor(x + 0.5), so -2.5 rounds to -2. Swift's rounded() gives -3.
// The ink format stores rounded coordinates, so a stroke must round the same way on every device.

import Foundation

extension Float {
    /// Kotlin's `roundToInt()`: halves round up (towards positive infinity), clamped to the Int32 range as on the JVM.
    /// Kotlin throws for NaN; this gives 0, and the port checks for NaN wherever the Kotlin code relied on that throw.
    public func roundToInt() -> Int {
        if isNaN { return 0 }
        let r = (self + 0.5).rounded(.down)
        if r >= Float(Int32.max) { return Int(Int32.max) }
        if r <= Float(Int32.min) { return Int(Int32.min) }
        return Int(r)
    }
}

extension Double {
    /// Kotlin's `roundToInt()` for a Double: halves round up, clamped to the Int32 range as on the JVM.
    public func roundToInt() -> Int {
        if isNaN { return 0 }
        let r = (self + 0.5).rounded(.down)
        if r >= Double(Int32.max) { return Int(Int32.max) }
        if r <= Double(Int32.min) { return Int(Int32.min) }
        return Int(r)
    }

    /// Kotlin's `roundToLong()`: halves round up.
    public func roundToLong() -> Int {
        if isNaN { return 0 }
        let r = (self + 0.5).rounded(.down)
        if r >= 9.2e18 { return Int.max }
        if r <= -9.2e18 { return Int.min }
        return Int(r)
    }
}

extension Comparable {
    /// Kotlin's `coerceIn(lo, hi)`.
    public func coerceIn(_ lo: Self, _ hi: Self) -> Self { min(max(self, lo), hi) }
    /// Kotlin's `coerceAtLeast(lo)`.
    public func coerceAtLeast(_ lo: Self) -> Self { max(self, lo) }
    /// Kotlin's `coerceAtMost(hi)`.
    public func coerceAtMost(_ hi: Self) -> Self { min(self, hi) }
}
