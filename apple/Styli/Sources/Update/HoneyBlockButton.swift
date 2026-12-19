import SwiftUI

/// The cards' raised button, drawn as Brayden's crash page draws it: a honey block outlined in charcoal ink, its right and
/// bottom faces in a deeper honey so it stands off the page. Pressed, the face sinks onto its sides. Used for the review
/// button at the bottom of Settings and for Send Crash Report.
struct HoneyBlockButton: View {
    let title: String
    var width: CGFloat? = nil
    /// On the honey page itself the face is a lighter honey; on the paper of Settings it is honey.
    var onHoney = false
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(title)
                .font(StyType.bodyStrong)
                .foregroundStyle(Sty.onHoney)
                .lineLimit(1)
                .minimumScaleFactor(0.8)
                .padding(.horizontal, StySize.space5)
                .frame(minWidth: width, minHeight: 54)
        }
        .buttonStyle(HoneyBlockStyle(onHoney: onHoney))
        .accessibilityLabel(title)
    }
}

private struct HoneyBlockStyle: ButtonStyle {
    let onHoney: Bool
    private let depth: CGFloat = 7

    func makeBody(configuration: Configuration) -> some View {
        let down: CGFloat = configuration.isPressed ? depth - 2 : 0
        let ink = Sty.onHoney
        let face = onHoney ? Color(red: 0.98, green: 0.76, blue: 0.38) : Sty.honey
        let side = onHoney ? Color(red: 0.84, green: 0.47, blue: 0.08) : Color(red: 0.78, green: 0.46, blue: 0.05)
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
