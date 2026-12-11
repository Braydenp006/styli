// Untested: written on Linux, not yet built or run. Build it on a Mac (iOS 17 SDK) before trusting any line of it.
import SwiftUI

// shortcut: a minimal row of tools for the canvas. The full ToolRail with its popouts (colours, widths, shape kinds, tables,
// charts, ruler, laser, bucket, connectors) is a later step.

/// Pen, highlighter, eraser, lasso, text and shape, then undo and redo.
struct CanvasToolbar: View {
    @ObservedObject var controller: CanvasController

    private static let tools: [(InkCanvasView.Tool, String, String)] = [
        (.pen, "pencil.tip", "Pen"),
        (.highlighter, "highlighter", "Highlighter"),
        (.eraserStroke, "eraser", "Eraser"),
        (.lasso, "lasso", "Lasso"),
        (.text, "textformat", "Text"),
        (.shape, "square.on.circle", "Shape"),
    ]

    var body: some View {
        HStack(spacing: StySize.space2) {
            ForEach(Self.tools, id: \.2) { tool, icon, name in
                let on = controller.tool == tool || (tool == .eraserStroke && controller.tool == .eraserPart)
                Button { controller.tool = tool } label: {
                    Image(systemName: icon)
                        .frame(width: StySize.touch, height: StySize.touch)
                        .foregroundStyle(on ? Sty.onHoney : Sty.ink)
                        .background(on ? Sty.honey : Color.clear, in: StyShape.md)
                        .contentShape(StyShape.md)
                }
                .buttonStyle(.plain)
                .accessibilityLabel(name)
                .accessibilityAddTraits(on ? .isSelected : [])
            }
            Divider().frame(height: StySize.space6)
            Button { controller.undo() } label: { Image(systemName: "arrow.uturn.backward").frame(width: StySize.touch, height: StySize.touch) }
                .buttonStyle(.plain).foregroundStyle(Sty.ink).disabled(!controller.canUndo).opacity(controller.canUndo ? 1 : 0.5)
                .accessibilityLabel("Undo")
            Button { controller.redo() } label: { Image(systemName: "arrow.uturn.forward").frame(width: StySize.touch, height: StySize.touch) }
                .buttonStyle(.plain).foregroundStyle(Sty.ink).disabled(!controller.canRedo).opacity(controller.canRedo ? 1 : 0.5)
                .accessibilityLabel("Redo")
        }
        .padding(.horizontal, StySize.space2)
        .background(Sty.surface, in: StyShape.lg)
        .overlay { StyShape.lg.strokeBorder(Sty.border, lineWidth: 1) }
    }
}
