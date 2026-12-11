import Foundation

// From NoteView.kt: only what is not tied to the canvas. NoteView.capture reads InkCanvasView (the drawing view), a screen
// type, so it stays with the app. NoteView.tool is at the end, with InkTool (see _Stub_vault.swift).

/// Where a note was left: the zoom (as a multiple of the page fitted to the width) and the surface point at the top left of the screen.
public struct ViewState {
    public let zoom: Double
    public let left: Double
    public let top: Double
    public init(_ zoom: Double, _ left: Double, _ top: Double) { self.zoom = zoom; self.left = left; self.top = top }
}

/// What is kept for each note beside its pages, in `view.json`: the tool it was left on, where it was scrolled and zoomed to,
/// and the pens in it (used when the Settings say each note keeps its own pens). Plain numbers and words, like the other small files.
public enum NoteView {
    public static func view(_ m: JsonMap?) -> ViewState? {
        guard let z = m?["zoom"] as? Int, let l = m?["left"] as? Int, let t = m?["top"] as? Int else { return nil }
        return z > 0 ? ViewState(Double(z) / 1000.0, Double(l), Double(t)) : nil
    }
}

extension NoteView {
    /// The tool [m] was left on (from NoteView.kt, now that InkTool is here).
    public static func tool(_ m: JsonMap?) -> InkTool? { (m?["tool"] as? String).flatMap { InkTool(rawValue: $0) } }
}
