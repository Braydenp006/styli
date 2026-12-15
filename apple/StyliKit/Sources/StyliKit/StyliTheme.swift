import Foundation

// From StyliTheme.kt: only the colour values. The theme itself (Material colour scheme, shapes, StySize in dp,
// DisplayFont) is screen code and stays with the app.

/// The colours of `design/tokens.json` that screens use beyond Material's own slots. Mirror the tokens, never invent.
public struct StyColors {
    public let bg: UInt32, surface: UInt32, sidebar: UInt32, border: UInt32, borderStrong: UInt32
    public let ink: UInt32, inkMuted: UInt32, honey: UInt32, onHoney: UInt32, honeyText: UInt32, honeyTint: UInt32
    public let danger: UInt32
    public let dark: Bool

    public init(
        _ bg: UInt32, _ surface: UInt32, _ sidebar: UInt32, _ border: UInt32, _ borderStrong: UInt32,
        _ ink: UInt32, _ inkMuted: UInt32, _ honey: UInt32, _ onHoney: UInt32, _ honeyText: UInt32, _ honeyTint: UInt32,
        _ danger: UInt32,
        dark: Bool = false
    ) {
        self.bg = bg; self.surface = surface; self.sidebar = sidebar; self.border = border; self.borderStrong = borderStrong
        self.ink = ink; self.inkMuted = inkMuted; self.honey = honey; self.onHoney = onHoney; self.honeyText = honeyText; self.honeyTint = honeyTint
        self.danger = danger
        self.dark = dark
    }
}

let StyLight = StyColors(
    0xFFF6F1E7, 0xFFFFFDF8, 0xFFEDE5D5, 0xFFE2D9C6, 0xFF857760,
    0xFF1E1B17, 0xFF5C5346, 0xFFF2A20F, 0xFF1E1B17, 0xFF975500, 0x33F2A20F,
    0xFFA63A31
)
let StyDark = StyColors(
    0xFF1A1713, 0xFF24201B, 0xFF201C17, 0xFF3A332A, 0xFF7A6E5C,
    0xFFF3ECDF, 0xFFB8AD99, 0xFFF2A20F, 0xFF1E1B17, 0xFFF2A20F, 0x33F2A20F,
    0xFFE8695F, dark: true
)
