import Foundation

/// The paper behind the ink: the styles to choose from, their names, and how each is drawn. One drawing routine serves the page
/// itself and the small pictures in the page settings, so the pictures show exactly what the page will look like.
/// Sizes are in page units (0.01 mm).
///
/// Only the logic is ported: Kotlin's draw and dots render with android.graphics and are left out. The constants
/// that only they used are kept, internal instead of private, for a Swift drawing layer.
public enum Paper {
    /// In the order the page settings show them.
    public static let STYLES: [Template] = [
        .blank, .linedNarrow, .lined, .linedWide,
        .grid, .gridMedium, .gridLarge,
        .dotsSmall, .dots, .isoDots,
        .cornell, .music, .todo,
    ]

    /// What a new note starts on: the 7 mm grid (the 5 mm one was too tight to write on).
    public static let NEW_NOTE: Template = .gridMedium

    public static func label(_ t: Template) -> String {
        switch t {
        case .linedNarrow: return "Narrow lines"
        case .lined: return "Lined"
        case .linedWide: return "Wide lines"
        case .grid: return "Small grid"
        case .gridMedium: return "Grid"
        case .gridLarge: return "Large grid"
        case .dotsSmall: return "Small dots"
        case .dots: return "Dots"
        case .isoDots: return "Isometric dots"
        case .cornell: return "Cornell notes"
        case .music: return "Music staff"
        case .todo: return "To-do list"
        default: return "Blank"
        }
    }

    /// The gap between lines or dots, for the styles that are a plain row or grid; 0 for the others.
    public static func step(_ t: Template) -> Int {
        switch t {
        case .linedNarrow: return 600
        case .lined: return 800
        case .linedWide: return 1000
        case .grid: return 500
        case .gridMedium: return 700
        case .gridLarge: return 1000
        case .dotsSmall: return 500
        case .dots: return 700
        case .isoDots: return 700
        default: return 0
        }
    }

    public static let DARK_PAGE: UInt32 = 0xFF1C1C1E // the dark sheet (the page in dark mode)
    public static let DARK_DESK: UInt32 = 0xFF0E0E10 // the desk round the pages in dark mode, a little darker

    /// android.graphics.Color.WHITE.
    static let WHITE: UInt32 = 0xFFFFFFFF

    /// The colour of a page's paper: [color] (opaque ARGB) when one was set, otherwise white, or the dark page when the app is dark.
    public static func fill(_ color: UInt32, _ systemDark: Bool) -> UInt32 { color != 0 ? color : (systemDark ? DARK_PAGE : WHITE) }

    /// True when [fill] is dark enough that black ink is drawn white on it.
    public static func isDark(_ fill: UInt32) -> Bool {
        let r = Int(fill >> 16 & 0xFF); let g = Int(fill >> 8 & 0xFF); let b = Int(fill & 0xFF)
        return 0.299 * Double(r) + 0.587 * Double(g) + 0.114 * Double(b) < 128
    }

    public static let LINED_TOP = 1600 // 16 mm of space above the first line of a lined page
    public static let MAX_DOTS = 20000

    public static func rule(_ dark: Bool) -> UInt32 { dark ? 0xFF2B3850 : 0xFFC3D3EA } // the blue of ruled paper
    public static func grid(_ dark: Bool) -> UInt32 { dark ? 0xFF3A3A3A : 0xFFD5D5D5 }
    public static func dot(_ dark: Bool) -> UInt32 { dark ? 0xFF5A5A5A : 0xFFB0B0B0 }
}
