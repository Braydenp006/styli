// Untested: written on Linux from TextRender.kt; not compiled or run until it is built on a Mac.
import UIKit
import StyliKit

/// An ARGB colour as the model stores it (0xAARRGGBB), for Core Graphics.
func cgColor(_ c: UInt32) -> CGColor {
    UIColor(
        red: CGFloat((c >> 16) & 0xFF) / 255, green: CGFloat((c >> 8) & 0xFF) / 255,
        blue: CGFloat(c & 0xFF) / 255, alpha: CGFloat((c >> 24) & 0xFF) / 255
    ).cgColor
}

func uiColor(_ c: UInt32) -> UIColor { UIColor(cgColor: cgColor(c)) }

/// Draws a [TextBox] in page units. The editor ([InkCanvasView]'s `UITextView`) is set up to look the same.
/// The drawing half of TextRender.kt. The colour rules (tone, ink, hasHighlight) are StyliKit's TextRender.
extension TextRender {
    /// The text of a box laid out: what to draw and how tall it is, in page units (StaticLayout on Android).
    struct Layout {
        let text: NSAttributedString
        let width: CGFloat
        let height: CGFloat

        /// Draws at (0, 0) in the current UIKit context (its matrix already puts page units where they belong).
        func draw() {
            text.draw(with: CGRect(x: 0, y: 0, width: width, height: max(height, 1)), options: [.usesLineFragmentOrigin], context: nil)
        }
    }

    /// The text wrapped to [width], sans-serif at [size], in page units. Its height is the box's height.
    static func layout(_ text: String, width: Float, size: Float, color: UInt32, align: NSTextAlignment = .natural, bold: Bool = false) -> Layout {
        let para = NSMutableParagraphStyle()
        para.alignment = align
        para.lineBreakMode = .byWordWrapping
        let font = bold ? UIFont.boldSystemFont(ofSize: CGFloat(size)) : UIFont.systemFont(ofSize: CGFloat(size))
        let s = NSAttributedString(string: text, attributes: [.font: font, .foregroundColor: UIColor(cgColor: cgColor(color)), .paragraphStyle: para])
        let w = CGFloat(max(1, Int(width)))
        // An empty box is one line high, like Android's empty StaticLayout.
        let measure = text.isEmpty ? NSAttributedString(string: " ", attributes: [.font: font]) : s
        let h = measure.boundingRect(with: CGSize(width: w, height: .greatestFiniteMagnitude), options: [.usesLineFragmentOrigin], context: nil).height
        return Layout(text: s, width: w, height: ceil(h))
    }

    static func layout(_ box: TextBox, align: NSTextAlignment = .natural, dark: Bool = false) -> Layout {
        layout(box.text, width: box.width, size: box.fontSize, color: ink(box.color, dark), align: align)
    }

    static func draw(_ ctx: CGContext, _ box: TextBox, _ layout: Layout) {
        ctx.saveGState()
        ctx.translateBy(x: CGFloat(box.x), y: CGFloat(box.y))
        ctx.rotate(by: CGFloat(box.angle)) // clockwise on screen (y down), about the top left
        if hasHighlight(box.highlight) {
            ctx.setFillColor(cgColor(box.highlight))
            ctx.fill(CGRect(x: 0, y: 0, width: CGFloat(box.width), height: layout.height))
        }
        layout.draw()
        ctx.restoreGState()
    }
}
