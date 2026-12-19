import SwiftUI

/// The cards' raised button, drawn as Brayden's card mockups draw it: a block in charcoal ink lines, its right and bottom
/// faces drawn as depth so it stands off the page, and nothing filled in on the honey page. Pressed, the face sinks onto
/// its sides. Used for the review
/// button at the bottom of Settings and for Send Crash Report.
struct HoneyBlockButton: View {
    let title: String
    var width: CGFloat? = nil
    /// On the honey page itself the face is a lighter honey; on the paper of Settings it is honey.
    var onHoney = false
    /// Drawn in this colour's lines alone, on a page that is not honey (the empty Audire's Record Audio, in the theme's gold).
    var ink: Color? = nil
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(title)
                .font(StyType.bodyStrong)
                .foregroundStyle(ink ?? Sty.onHoney)
                .lineLimit(1)
                .minimumScaleFactor(0.8)
                .padding(.horizontal, StySize.space5)
                .frame(minWidth: width, minHeight: 54)
        }
        .buttonStyle(HoneyBlockStyle(onHoney: onHoney || ink != nil, ink: ink ?? Sty.onHoney))
        .accessibilityLabel(title)
    }
}

private struct HoneyBlockStyle: ButtonStyle {
    let onHoney: Bool
    let ink: Color
    private let depth: CGFloat = 7

    func makeBody(configuration: Configuration) -> some View {
        let down: CGFloat = configuration.isPressed ? depth - 2 : 0
        // As Brayden draws it: on the honey page the block is ink lines alone, the page showing through; on paper (the
        // review button in Settings) it is honey with the same ink lines. No other shades.
        let face = onHoney ? Color.clear : Sty.honey
        let side = onHoney ? Color.clear : Sty.honey
        return configuration.label
            // The face, which sinks onto its sides when pressed, carrying the words with it.
            .background { Rectangle().fill(face).overlay { Rectangle().strokeBorder(ink, lineWidth: 1.8) } }
            .offset(x: down, y: down)
            .padding(.trailing, depth).padding(.bottom, depth)
            .background {
                // The sides: the block's right and bottom faces, seen from above and to the left.
                GeometryReader { g in
                    let w = g.size.width - depth, h = g.size.height - depth
                    let sides = Path { p in
                        p.move(to: CGPoint(x: w, y: 0))
                        p.addLine(to: CGPoint(x: w + depth, y: depth))
                        p.addLine(to: CGPoint(x: w + depth, y: h + depth))
                        p.addLine(to: CGPoint(x: depth, y: h + depth))
                        p.addLine(to: CGPoint(x: 0, y: h))
                        p.addLine(to: CGPoint(x: w, y: h))
                        p.closeSubpath()
                    }
                    sides.fill(side)
                    sides.stroke(ink, style: StrokeStyle(lineWidth: 1.6, lineCap: .round, lineJoin: .round))
                    Path { p in
                        p.move(to: CGPoint(x: w, y: h))
                        p.addLine(to: CGPoint(x: w + depth, y: h + depth))
                    }
                    .stroke(ink, style: StrokeStyle(lineWidth: 1.4, lineCap: .round))
                }
            }
            .contentShape(Rectangle())
            .animation(styMotion(.easeOut(duration: 0.08)), value: configuration.isPressed)
    }
}
