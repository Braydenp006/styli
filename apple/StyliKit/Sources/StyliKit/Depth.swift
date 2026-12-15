import Foundation

// From Depth.kt: only the numbers. Drawing the shadows (Modifier.styDepth) stays with the app.

/// The three levels of depth from the design system (decided 2026-12-10): `Raised` for resting cards (with their border),
/// `Card` for things that float over the page, `Focal` for the one thing a screen is about. Each is a token in
/// `design/tokens.json` (shadow-raised, shadow-card, shadow-focal), written as CSS shadows; [StyDepth] holds the same values.
public enum Depth { case raised, card, focal }

/// One CSS shadow layer: moved down [dy], blurred by [blur] (both CSS px, drawn as dp), in [argb].
public struct ShadowLayer: Equatable {
    public var dy: Float
    public var blur: Float
    public var argb: UInt32
    public init(_ dy: Float, _ blur: Float, _ argb: UInt32) { self.dy = dy; self.blur = blur; self.argb = argb }
}

/// A level's shadow layers, and the light line along the top edge that catches the light (CSS `inset 0 1px 0`).
public struct DepthSpec: Equatable {
    public var layers: [ShadowLayer]
    public var topLine: UInt32? = nil
    public init(_ layers: [ShadowLayer], _ topLine: UInt32? = nil) { self.layers = layers; self.topLine = topLine }
}

/// The shadow tokens, light and dark. CSS writes a colour #RRGGBBAA; here it is 0xAARRGGBB. Mirror the tokens, never invent.
public enum StyDepth {
    private static let light: [Depth: DepthSpec] = [
        .raised: DepthSpec([ShadowLayer(1, 2, 0x141E1B17), ShadowLayer(3, 8, 0x121E1B17)], 0x99FFFFFF),
        .card: DepthSpec([ShadowLayer(2, 5, 0x171E1B17), ShadowLayer(8, 24, 0x211E1B17)], 0x99FFFFFF),
        .focal: DepthSpec([ShadowLayer(4, 8, 0x141E1B17), ShadowLayer(24, 60, 0x301E1B17)], 0x99FFFFFF),
    ]
    private static let dark: [Depth: DepthSpec] = [
        .raised: DepthSpec([ShadowLayer(1, 2, 0x59000000), ShadowLayer(3, 8, 0x40000000)], 0x0FFFFFFF),
        .card: DepthSpec([ShadowLayer(4, 12, 0x5E000000), ShadowLayer(12, 30, 0x4A000000)], 0x14FFFFFF),
        .focal: DepthSpec([ShadowLayer(10, 26, 0x73000000), ShadowLayer(26, 64, 0x57000000)], 0x17FFFFFF),
    ]

    public static func spec(_ depth: Depth, dark: Bool) -> DepthSpec { (dark ? self.dark : light)[depth]! }

    /// Android's blur radius for a CSS blur. CSS blurs with a Gaussian of sigma = blur / 2; Android (Skia) turns a blur
    /// radius r into sigma = 0.57735 r + 0.5, so r = (sigma - 0.5) / 0.57735.
    static func blurRadius(_ cssBlur: Float) -> Float { ((cssBlur / 2 - 0.5) / 0.57735).coerceAtLeast(0.1) }

    /// Android's own shadow for a level, for what Android draws in a window of its own (menus and dialogs): the window is cut
    /// to its content, so a drawn shadow would be clipped there. The heights are picked to look like the tokens' larger layer. In dp.
    static func elevation(_ depth: Depth) -> Float {
        switch depth { case .raised: return 2; case .card: return 8; case .focal: return 24 }
    }
}
