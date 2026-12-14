// Untested: written on Linux from InkCanvasView.kt and MainActivity.kt (clips); not compiled until it is built on a Mac.
import StyliKit
import SwiftUI
import UIKit

/// The Clipboard popout: saved groups of things. Save what the lasso has selected, then put a copy on any page.
struct ClipMenu: View {
    let shelf: ClipShelf
    let thumb: (String) -> UIImage?
    let onSave: () -> Void
    let onPlace: (Clip) -> Void
    let onRename: (Clip) -> Void
    let onClose: () -> Void

    /// The clip held down, whose Rename and Delete rows show.
    @State private var actionFor: Clip?
    /// The shelf's clips as they were when this was opened (the shelf is not watched, so a delete is copied in here).
    @State private var clips: [Clip]

    init(
        shelf: ClipShelf, thumb: @escaping (String) -> UIImage?, onSave: @escaping () -> Void,
        onPlace: @escaping (Clip) -> Void, onRename: @escaping (Clip) -> Void, onClose: @escaping () -> Void
    ) {
        self.shelf = shelf; self.thumb = thumb; self.onSave = onSave
        self.onPlace = onPlace; self.onRename = onRename; self.onClose = onClose
        _clips = State(initialValue: shelf.clips)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            PopHeading("Clipboard")
            PopRow(text: "Save the selection as a clip") {
                onSave()
                onClose()
            }
            PopHeading(clips.isEmpty
                ? "Nothing saved yet. Lasso something, then save it."
                : "Tap a clip, then tap the page with the pen. Hold one to rename or delete it.")
            ForEach(Array(rows().enumerated()), id: \.offset) { row in
                HStack(spacing: 0) {
                    ForEach(Array(row.element.enumerated()), id: \.offset) { cell in
                        ClipTile(
                            c: cell.element, thumb: thumb, chosen: actionFor === cell.element,
                            onTap: { self.onPlace(cell.element); self.onClose() },
                            onHold: { self.actionFor = cell.element },
                        )
                    }
                }
                .padding(.horizontal, 12)
            }
            if let c = actionFor {
                PopHeading(c.name)
                PopRow(text: "Rename") {
                    onRename(c)
                    onClose()
                }
                PopRow(text: "Delete this clip") {
                    shelf.remove(c)
                    clips = shelf.clips
                    actionFor = nil
                }
            }
        }
    }

    /// The clips three to a line, as the grid shows them.
    private func rows() -> [[Clip]] {
        stride(from: 0, to: clips.count, by: 3).map { i in Array(clips[i..<min(i + 3, clips.count)]) }
    }
}

/// One clip in the clipboard grid: a picture of it and its name.
private struct ClipTile: View {
    let c: Clip
    let thumb: (String) -> UIImage?
    let chosen: Bool
    let onTap: () -> Void
    let onHold: () -> Void

    var body: some View {
        VStack(spacing: 0) {
            ClipPreview(c: c, dim: 60, thumb: thumb)
                .frame(width: 76, height: 76)
                .background(Sty.bg, in: StyShape.md)
                .overlay { StyShape.md.strokeBorder(Sty.border, lineWidth: 1) }
            Text(c.name).font(.system(size: 11)).foregroundStyle(Sty.ink).lineLimit(1).padding(.top, 4)
        }
        .padding(6)
        .background(chosen ? Sty.honeyTint : Color.clear, in: StyShape.md)
        .contentShape(StyShape.md)
        .onTapGesture(perform: onTap)
        .onLongPressGesture(perform: onHold)
        .padding(2)
        .frame(width: 96)
        .accessibilityElement(children: .combine)
        .accessibilityLabel(c.name)
        .accessibilityAddTraits(chosen ? .isSelected : [])
    }
}

/// A small picture of a clip: its pictures cropped and turned as they are, and an outline round everything else.
private struct ClipPreview: View {
    let c: Clip
    let dim: CGFloat
    let thumb: (String) -> UIImage?

    var body: some View {
        Canvas { ctx, size in
            let k = min(size.width / CGFloat(max(c.width, 1)), size.height / CGFloat(max(c.height, 1)))
            func pt(_ x: Float, _ y: Float) -> CGPoint { CGPoint(x: CGFloat(x) * k, y: CGFloat(y) * k) }
            func poly(_ pts: [(Float, Float)], _ closed: Bool) {
                guard pts.count > 1 else { return }
                var path = Path()
                for i in 0..<(pts.count - (closed ? 0 : 1)) {
                    let a = pts[i]; let b = pts[(i + 1) % pts.count]
                    path.move(to: pt(a.0, a.1)); path.addLine(to: pt(b.0, b.1))
                }
                ctx.stroke(path, with: .color(Sty.ink), lineWidth: 2)
            }
            for pic in c.pictures { // the picture itself, cropped and turned as it is
                guard let img = thumb(pic.sha) else { poly(pic.corners(), true); continue }
                var sub = ctx
                sub.translateBy(x: CGFloat(pic.x) * k, y: CGFloat(pic.y) * k)
                sub.rotate(by: .radians(Double(pic.angle)))
                let dest = CGRect(x: 0, y: 0, width: CGFloat(pic.width) * k, height: CGFloat(pic.height) * k)
                sub.clip(to: Path(dest))
                // Only the cropped part shows: the whole picture is drawn scaled so that part fills the box.
                let full = CGRect(
                    x: -CGFloat(pic.cropX / pic.cropW) * dest.width, y: -CGFloat(pic.cropY / pic.cropH) * dest.height,
                    width: dest.width / CGFloat(pic.cropW), height: dest.height / CGFloat(pic.cropH),
                )
                sub.draw(Image(uiImage: img), in: full)
            }
            for i in c.items { poly(i.pts.map { ($0.x, $0.y) }, false) }
            for t in c.tables { poly([(t.x, t.y), (t.x + t.width, t.y), (t.x + t.width, t.y + t.height), (t.x, t.y + t.height)], true) }
            for s in c.shapes { poly(s.corners(), true) }
            for p in c.pictures { poly(p.corners(), true) }
            for ch in c.charts { poly(ch.corners(), true) }
            for t in c.texts { poly(t.corners(t.fontSize * 1.3), true) }
            for f in c.fills { for r in f.rings { poly(r, true) } }
            for n in c.connectors { poly(n.path { id in c.shapes.first { $0.id == id } }, false) }
        }
        .frame(width: dim, height: dim)
    }
}
