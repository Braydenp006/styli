// Ported from NexusPalette.kt.

import Foundation

/// The Nexus topic palettes, mirrored from the nexus-<id>-1..5 tokens in design/tokens.json (generated from it: change the tokens,
/// not these). Each is five stops, light and dark; a topic's colour is shaded along them by its tone (0..1), as the web does.
public enum NexusPalette {
    public struct Palette {
        public let name: String
        public let light: [UInt32]
        public let dark: [UInt32]

        public init(_ name: String, _ light: [UInt32], _ dark: [UInt32]) {
            self.name = name; self.light = light; self.dark = dark
        }
    }

    public static let ALL: [Palette] = [
        Palette("Chart", [0xFFC2A25A, 0xFFB9744A, 0xFFB0605A, 0xFF7F9A6A, 0xFF5E9A96], [0xFFE2CB8A, 0xFFD99A72, 0xFFD68F86, 0xFFA9C294, 0xFF8CC0BB]),
        Palette("Honey", [0xFFB8860B, 0xFFC8902E, 0xFFB5651D, 0xFF9C3D2E, 0xFF6E3B5A], [0xFFF0C46A, 0xFFE0AE57, 0xFFE08A4F, 0xFFD9705E, 0xFFC489B0]),
        Palette("Spectrum", [0xFFC0392B, 0xFFB87A0E, 0xFF3D8B37, 0xFF2E7D9A, 0xFF6A4C9C], [0xFFF28B82, 0xFFF5C26B, 0xFF8FD3A8, 0xFF7CC4E0, 0xFFB9A3E3]),
        Palette("Ocean", [0xFF2A8C7A, 0xFF1F7A99, 0xFF3366B8, 0xFF5552B0, 0xFF6E44A0], [0xFF74D1BF, 0xFF6EC3E0, 0xFF8EAEF5, 0xFFA9A4F5, 0xFFC29CF0]),
        Palette("Forest", [0xFF6A8F2A, 0xFF2E6B45, 0xFF3F6E5E, 0xFF8A7A1E, 0xFF7A5230], [0xFFB5D67A, 0xFF8FD3A8, 0xFF86C2AE, 0xFFE0CF7A, 0xFFD4A57A]),
    ]

    /// The colour at [x] (0..1) along [stops], shaded straight between them (nexus.js shade).
    public static func shade(_ stops: [UInt32], _ x: Double) -> UInt32 {
        let f = x.coerceIn(0.0, 1.0) * Double(stops.count - 1)
        let i = min(f.isNaN ? 0 : Int(f), stops.count - 2) // Kotlin's toInt() gives 0 for NaN
        let t = f - Double(i)
        func ch(_ c: UInt32, _ s: UInt32) -> Double { Double((c >> s) & 0xFF) }
        func mix(_ s: UInt32) -> UInt32 { UInt32(truncatingIfNeeded: (ch(stops[i], s) + (ch(stops[i + 1], s) - ch(stops[i], s)) * t).roundToLong()) }
        return (0xFF << 24) | (mix(16) << 16) | (mix(8) << 8) | mix(0)
    }
}
