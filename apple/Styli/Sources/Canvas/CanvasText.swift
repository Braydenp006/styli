// Untested: written on Linux from InkCanvasView.kt's text boxes; not compiled or run until it is built on a Mac.
import UIKit
import StyliKit

extension InkCanvasView: UITextViewDelegate {
    func layoutOf(_ box: TextBox) -> TextRender.Layout {
        if let c = layouts[box.id], c.0 === box { return c.1 }
        let l = TextRender.layout(box, dark: inkDark)
        layouts[box.id] = (box, l)
        return l
    }

    // A pen gesture with the text tool: a tap on a box edits it, a drag over empty page draws the new box's
    // width (and where it starts), a tap on empty page does nothing, and anything while editing only finishes.

    func textDown(_ px: Float, _ py: Float) {
        textHit = nil
        shapeHit = nil
        tableHit = nil
        textDragging = false
        if editor != nil { finishText(); return } // tapping away finishes; it does not also start another
        textHit = model.texts.last { $0.contains(px, py, Float(layoutOf($0).height)) }
        if textHit != nil { return }
        shapeHit = model.order.reversed().lazy.compactMap { id in self.model.shapeOf(id).flatMap { $0.contains(px, py) ? $0 : nil } }.first
        if shapeHit != nil { return } // a tap in a shape types in it
        tableHit = model.tables.last { $0.contains(px, py) }
        if tableHit != nil { return } // a tap in a table opens its data window
        textDragging = true
        textFromX = px; textFromY = py; textToX = px; textToY = py
    }

    func textGesture(_ phase: Phase, _ t: UITouch) {
        switch phase {
        case .move:
            if textDragging { textToX = pageX(t); textToY = pageY(t); invalidate() }
        case .up, .cancel:
            textTapping = false
            let cancelled = phase == .cancel
            let hit = textHit, shape = shapeHit, table = tableHit
            textHit = nil; shapeHit = nil; tableHit = nil
            if !cancelled, let h = hit { startEdit(h, false) }
            else if !cancelled, let s = shape { startShapeEdit(s) }
            else if !cancelled, let tb = table { onTableEdit?(tb) }
            if textDragging {
                textDragging = false
                invalidate()
                if !cancelled { newTextBox() }
            }
        }
    }

    /// The dragged rectangle becomes a box: its left edge, top and width; the height follows the text.
    func newTextBox() {
        var left = min(textFromX, textToX), right = max(textFromX, textToX)
        if !geometry.infinite { left = min(max(left, 0), Float(geometry.pageW)); right = min(max(right, 0), Float(geometry.pageW)) }
        if right - left < Self.TEXT_MIN_WIDTH { return } // a tap or a sliver: not a box
        startEdit(TextBox("", left, min(textFromY, textToY), right - left, Self.TEXT_SIZE, "", color: textColor, highlight: textHighlight), true)
    }

    func startShapeEdit(_ s: StyliKit.Shape) {
        let (x, y) = s.toPage(Self.SHAPE_PAD, 0)
        editShape = s
        startEdit(TextBox("", x, y, max(1, s.width - 2 * Self.SHAPE_PAD), s.fontSize, s.text, color: s.textColor, highlight: 0, angle: s.angle), false, fixedHeight: s.height)
    }

    func startEdit(_ box: TextBox, _ isNew: Bool, fixedHeight: Float? = nil) {
        let s = geometry.scale
        editScale = s
        editBox = box
        editIsNew = isNew
        editFixedHeight = fixedHeight
        let ed = UITextView()
        ed.text = box.text
        ed.font = UIFont.systemFont(ofSize: CGFloat(Double(box.fontSize) * s))
        ed.textContainerInset = .zero
        ed.textContainer.lineFragmentPadding = 0
        ed.isScrollEnabled = false
        ed.autocapitalizationType = .sentences
        ed.textAlignment = fixedHeight != nil ? .center : .natural // a shape's text is centred
        ed.delegate = self
        ed.layer.anchorPoint = .zero // turns and zooms about the top left, the pivot
        let w = max(1, CGFloat(Double(box.width) * s))
        ed.bounds = CGRect(x: 0, y: 0, width: w, height: fixedHeight.map { max(1, CGFloat(Double($0) * s)) } ?? ed.sizeThatFits(CGSize(width: w, height: .greatestFiniteMagnitude)).height)
        editor = ed
        styleEditor()
        addSubview(ed) // above the live layer, like Android's addView
        positionEditor()
        centreShapeText()
        ed.becomeFirstResponder()
        invalidate()
    }

    func styleEditor() {
        guard let ed = editor, let box = editBox else { return }
        ed.textColor = uiColor(TextRender.ink(box.color, inkDark))
        ed.backgroundColor = TextRender.hasHighlight(box.highlight) ? uiColor(box.highlight) : .clear
    }

    /// Puts the editor over the box, following pan and zoom without laying it out again.
    func positionEditor() {
        guard let ed = editor, let box = editBox else { return }
        let g = geometry
        ed.layer.position = CGPoint(x: g.toScreenX(Double(box.x)), y: g.toScreenY(Double(box.y)))
        let k = CGFloat(g.scale / editScale)
        ed.transform = CGAffineTransform(scaleX: k, y: k).rotated(by: CGFloat(box.angle))
    }

    /// The box grows with its text (a shape's keeps the shape's height and centres the text up and down).
    func textViewDidChange(_ textView: UITextView) {
        guard textView === editor else { return }
        if editFixedHeight == nil {
            let w = textView.bounds.width
            textView.bounds.size.height = textView.sizeThatFits(CGSize(width: w, height: .greatestFiniteMagnitude)).height
        }
        centreShapeText()
    }

    private func centreShapeText() {
        guard let ed = editor, editFixedHeight != nil else { return }
        let used = ed.sizeThatFits(CGSize(width: ed.bounds.width, height: .greatestFiniteMagnitude)).height - ed.textContainerInset.top - ed.textContainerInset.bottom
        ed.textContainerInset = UIEdgeInsets(top: max(0, (ed.bounds.height - used) / 2), left: 0, bottom: 0, right: 0)
    }

    /// Sets the colours for new boxes and for the box being edited (they are saved with the text).
    func setTextStyle(_ color: UInt32, _ highlight: UInt32) {
        textColor = color
        textHighlight = highlight
        editBox = editBox?.copy(color: color, highlight: highlight)
        styleEditor()
        // Not editing: the boxes the lasso holds take the colours, all in one undo step.
        if editor == nil && model.setTexts(model.texts.filter { selection.contains($0.id) }.map { $0.copy(color: color, highlight: highlight) }) { changed(true) }
        if editor == nil && model.setShapes(model.shapes.filter { selection.contains($0.id) }.map { $0.copy(textColor: color) }) { changed(true) } // and the text in selected shapes
    }

    /// Ends editing: the box is added or changed (one undo step), or removed if its text is empty.
    func finishText() {
        guard let ed = editor, let box = editBox else { return }
        let text = ed.text ?? ""
        editor = nil
        editBox = nil
        editFixedHeight = nil
        ed.resignFirstResponder()
        ed.removeFromSuperview()
        if let shape = editShape { // typing in a shape: blank clears its text
            editShape = nil
            if let s = model.shapeOf(shape.id), s.text != text || s.textColor != box.color { _ = model.setShape(s.copy(text: text, textColor: box.color)) }
            changed(true)
            return
        }
        let now = box.copy(text: text)
        if text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            if !editIsNew { _ = model.delete([box.id]) }
        } else if editIsNew {
            _ = model.addText(box.x, box.y, box.width, box.fontSize, text, color: box.color, highlight: box.highlight)
        } else if let old = model.texts.first(where: { $0.id == box.id }), old.text != text || old.color != box.color || old.highlight != box.highlight {
            _ = model.setText(now)
        }
        changed(true)
    }
}
