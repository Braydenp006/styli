// Untested: written on Linux, not yet built or run. Build it on a Mac (iOS 17 SDK) before trusting any line of it.
import StyliKit
import SwiftUI
import UIKit

/// What the SwiftUI side knows about the canvas, and the way it talks to it: the tool, and whether undo and redo can go.
/// The toolbar reads and sets this; the canvas reports back through its callbacks.
@MainActor
final class CanvasController: ObservableObject {
    @Published var tool: InkCanvasView.Tool = .pen { didSet { if view?.tool != tool { view?.tool = tool } } }
    @Published private(set) var canUndo = false
    @Published private(set) var canRedo = false
    fileprivate weak var view: InkCanvasView?

    func undo() { view?.undo(); refresh() }
    func redo() { view?.redo(); refresh() }

    fileprivate func refresh() {
        guard let v = view else { return }
        if canUndo != v.canUndo { canUndo = v.canUndo }
        if canRedo != v.canRedo { canRedo = v.canRedo }
        if tool != v.tool { tool = v.tool } // the canvas changes tool by itself too (Pencil double-tap, a new text box)
    }
}

/// The handwriting canvas (InkCanvasView) in SwiftUI.
struct NoteCanvas: UIViewRepresentable {
    let notebook: Notebook
    @ObservedObject var controller: CanvasController

    func makeUIView(context: Context) -> InkCanvasView {
        let v = InkCanvasView(notebook: notebook)
        v.tool = controller.tool
        controller.view = v
        let c = controller
        v.onChanged = { [weak c] in c?.refresh() }
        v.onToolChanged = { [weak c] _ in c?.refresh() }
        return v
    }

    func updateUIView(_ v: InkCanvasView, context: Context) {
        if v.tool != controller.tool { v.tool = controller.tool }
    }

    static func dismantleUIView(_ v: InkCanvasView, coordinator: ()) {
        v.finishText() // keep a text box that is still open
    }
}
