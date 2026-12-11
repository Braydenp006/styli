import Foundation

/// The things that can go on the tool rail, in the order the Settings list offers them. "sep" (a line) and "gap" (a space) can be added any number of times.
public enum SidebarItems {
    public struct Def {
        public let key: String
        public let label: String
        public let icon: String
        public init(_ key: String, _ label: String, _ icon: String) { self.key = key; self.label = label; self.icon = icon }
    }

    public static let all = [
        Def("pen", "Pen", Icons24.PEN), Def("highlighter", "Highlighter", Icons24.HIGHLIGHTER), Def("eraser", "Eraser", Icons24.ERASER),
        Def("line", "Line", Icons24.LINE), Def("lasso", "Lasso", Icons24.LASSO), Def("text", "Text box", Icons24.TEXT),
        Def("shape", "Shape", Icons24.SHAPE), Def("table", "Table", Icons24.TABLE), Def("connector", "Connector", Icons24.CONNECTOR),
        Def("bucket", "Paint bucket", Icons24.BUCKET), Def("chart", "Chart", Icons24.CHART), Def("laser", "Laser pointer", Icons24.LASER),
        Def("image", "Add image", Icons24.IMAGE), Def("more", "More tools", Icons24.SHAPES),
        Def("ink0", "Black ink", Icons24.PEN), Def("ink1", "Blue ink", Icons24.PEN), Def("ink2", "Red ink", Icons24.PEN),
        Def("undo", "Undo", Icons24.UNDO), Def("redo", "Redo", Icons24.REDO),
        Def("clip", "Clipboard", Icons24.CLIPBOARD), Def("ruler", "Ruler", Icons24.RULER), Def("assist", "Pen assist", Icons24.ASSIST), Def("lock", "Lock page view", Icons24.LOCK),
    ]
    public static let sep = Def("sep", "Divider line", Icons24.DIVIDER)
    public static let gap = Def("gap", "Space", Icons24.SPACER)

    public static func def(_ key: String) -> Def? { all.first { $0.key == key } ?? [sep, gap].first { $0.key == key } }

    public static let DEFAULT = [
        "pen", "highlighter", "eraser", "line", "lasso", "text", "more", "sep", "ink0", "ink1", "ink2", "sep", "undo", "redo", "sep", "clip", "ruler", "assist", "lock",
    ]
}
