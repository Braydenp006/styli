import Foundation

// The tool icons' path data and the rail's ink colours from ToolRail.kt (the rail itself is a screen and lives in the app).

/// Icons24 from ToolRail.kt: the constants Sidebar.swift uses, values copied exactly.
public enum Icons24 {
    public static let PEN = "M12 20h9M16.5 3.5a2.1 2.1 0 013 3L7 19l-4 1 1-4z"
    public static let HIGHLIGHTER = "M9 11l-6 6v3h9l3-3M22 12l-4.6 4.6a2 2 0 01-2.8 0l-5.2-5.2a2 2 0 010-2.8L14 4"
    public static let ERASER = "M7 21l-4.3-4.3a1 1 0 010-1.4l10-10a1 1 0 011.4 0l5.6 5.6a1 1 0 010 1.4L11 21M22 21H7M5 11l9 9"
    public static let LINE = "M4 20L20 4"
    public static let LASSO = "M7 22a5 5 0 01-2-4M3.3 14A7 7 0 013 12c0-4.4 4-8 9-8s9 3.6 9 8-4 8-9 8a10 10 0 01-3-.5M5 18a2 2 0 100-4 2 2 0 000 4z"
    public static let TEXT = "M4 7V4h16v3M9 20h6M12 4v16"
    public static let SHAPE = "M3 3h10v10H3zM17 11a4 4 0 100 8 4 4 0 000-8z"
    public static let TABLE = "M5 3h14a2 2 0 012 2v14a2 2 0 01-2 2H5a2 2 0 01-2-2V5a2 2 0 012-2zM3 10h18M3 15h18M9 3v18"
    public static let CONNECTOR = "M3 4h5v5H3zM16 15h5v5h-5zM8 6.5h4a4 4 0 014 4V15"
    public static let BUCKET = "M19 11l-8-8-8.6 8.6a2 2 0 000 2.8l5.2 5.2a2 2 0 002.8 0zM5 2l5 5M2 13h15M22 20a2 2 0 11-4 0c0-1.6 1.7-2.4 2-4 .3 1.6 2 2.4 2 4z"
    public static let CHART = "M3 3v18h18M7 16v-5M12 16V7M17 16v-3"
    public static let LASER = "M10 12a2 2 0 104 0 2 2 0 10-4 0M12 3v3M12 18v3M3 12h3M18 12h3M5.6 5.6l2.1 2.1M16.3 16.3l2.1 2.1M18.4 5.6l-2.1 2.1M7.7 16.3l-2.1 2.1"
    public static let IMAGE = "M5 3h14a2 2 0 012 2v14a2 2 0 01-2 2H5a2 2 0 01-2-2V5a2 2 0 012-2zM8.5 10a1.5 1.5 0 100-3 1.5 1.5 0 000 3zM21 15l-5-5L5 21"
    public static let SHAPES = "M12 3l5 8H7zM5 14h6v6H5zM17.5 14a3.5 3.5 0 100 7 3.5 3.5 0 000-7z"
    public static let UNDO = "M9 14L4 9l5-5M4 9h11a5 5 0 010 10h-3"
    public static let REDO = "M15 14l5-5-5-5M20 9H9a5 5 0 000 10h3"
    public static let CLIPBOARD = "M9 3h6v3H9zM9 4.5H6a1 1 0 00-1 1V20a1 1 0 001 1h12a1 1 0 001-1V5.5a1 1 0 00-1-1h-3"
    public static let RULER = "M3 17L17 3l4 4L7 21zM7 13l2 2M10 10l2 2M13 7l2 2"
    public static let ASSIST = "M12 3l1.8 5.2L19 10l-5.2 1.8L12 17l-1.8-5.2L5 10l5.2-1.8zM19 16l.7 2.3L22 19l-2.3.7L19 22l-.7-2.3L16 19l2.3-.7z"
    public static let LOCK = "M6 11h12a2 2 0 012 2v6a2 2 0 01-2 2H6a2 2 0 01-2-2v-6a2 2 0 012-2zM8 11V7a4 4 0 018 0v4"
    public static let DIVIDER = "M4 12h16"
    public static let SPACER = "M12 4v16M8 8l4-4 4 4M8 16l4 4 4-4"
}


/// The ink colours on the rail (black, blue and red, as in the mockup).
public let RAIL_INKS: [UInt32] = [0xFF000000, 0xFF2F4FA8, 0xFFB3261E]
