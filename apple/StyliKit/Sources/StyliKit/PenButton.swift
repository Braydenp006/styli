// PenButton.kt: the logic only (what the pen's side button does). Reading the button is the app's.

public enum PenAction: CaseIterable {
    case none, pen, highlighter, eraserPart, eraserStroke, lasso, laser, previous, undo, redo
    case paste

    public var label: String {
        switch self {
        case .none: return "Nothing"; case .pen: return "Pen"; case .highlighter: return "Highlighter"
        case .eraserPart: return "Eraser (part)"; case .eraserStroke: return "Eraser (whole)"; case .lasso: return "Lasso"
        case .laser: return "Laser pointer"; case .previous: return "Previous tool"; case .undo: return "Undo"; case .redo: return "Redo"
        case .paste: return "Paste"
        }
    }

    public var tool: InkTool? {
        switch self {
        case .pen: return .pen; case .highlighter: return .highlighter; case .eraserPart: return .eraserPart
        case .eraserStroke: return .eraserStroke; case .lasso: return .lasso; case .laser: return .laser
        default: return nil
        }
    }

    /// The actions that make sense while the button is held: a tool to be, or nothing.
    public static let HOLD = allCases.filter { $0 == .none || $0.tool != nil }
    public var ordinal: Int { Self.allCases.firstIndex(of: self)! }
}
