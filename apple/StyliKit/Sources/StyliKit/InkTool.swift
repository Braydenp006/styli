// InkCanvasView.Tool from InkCanvasView.kt. A top-level enum here, because the app's own InkCanvasView is the UIView.

public enum InkTool: String, CaseIterable { // the raw values are Kotlin's names, which view.json keeps
    case pen = "PEN", highlighter = "HIGHLIGHTER", eraserStroke = "ERASER_STROKE", eraserPart = "ERASER_PART", lasso = "LASSO"
    case line = "LINE", lineHighlighter = "LINE_HIGHLIGHTER", dotted = "DOTTED", lineDotted = "LINE_DOTTED", laser = "LASER"
    case text = "TEXT", table = "TABLE", shape = "SHAPE", bucket = "BUCKET", connector = "CONNECTOR", chart = "CHART"
}
