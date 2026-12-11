import Foundation

// From TextRender.kt: only the colour rules. Laying out and drawing a TextBox (StaticLayout, Canvas) stays with the app.

/// Draws a [TextBox] in page units. The editor ([InkCanvasView]'s `EditText`) is set up to look the same.
public enum TextRender {
    /// On a dark page a grey (black and white included) is drawn as its lightness opposite, so black is white and a darker grey comes out
    /// lighter than a lighter one; the alpha stays. A colour is grey when its red, green and blue are within [GREY_SPREAD] of each other.
    /// Every other colour is drawn as stored. Nothing stored changes.
    public static func tone(_ color: UInt32, _ dark: Bool) -> UInt32 {
        if !dark { return color }
        let r = Int(color >> 16 & 0xFF), g = Int(color >> 8 & 0xFF), b = Int(color & 0xFF)
        if max(r, g, b) - min(r, g, b) > GREY_SPREAD { return color }
        return (color & 0xFF000000) | UInt32(255 - r) << 16 | UInt32(255 - g) << 8 | UInt32(255 - b)
    }
    private static let GREY_SPREAD = 10

    /// A zero-alpha colour means the page's ordinary ink colour (the format's rule), black, which a [dark] page draws white.
    public static func ink(_ color: UInt32, _ dark: Bool = false) -> UInt32 { tone(color >> 24 == 0 ? 0xFF000000 : color, dark) }

    /// Highlight is behind the text; zero alpha means none.
    public static func hasHighlight(_ highlight: UInt32) -> Bool { highlight >> 24 != 0 }
}
