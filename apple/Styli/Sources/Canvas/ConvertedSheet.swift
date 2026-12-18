// Untested: written on Linux, not yet built or run.

import StyliKit
import SwiftUI

/// The sheet under a notebook's page: folded to its bar, half, or tall, with the converted text, the highlights list and the note view.
struct ConvertedSheet<Note: View>: View {
    @Binding var height: SheetHeight
    let highlights: [HighlightRow]
    let text: String?
    let ended: Bool
    let hasNote: Bool
    let onOpenNote: () -> Void
    let onGo: (HighlightRow) -> Void
    @ViewBuilder let note: () -> Note
    let screenHeight: CGFloat
    var bottomInset: CGFloat = 0 // the home bar's room: the sheet's surface runs under it, its text stays above
    var onTuck: (() -> Void)? = nil // folded, its down arrow tucks the whole bottom section away, leaving one arrow to bring it back

    @State private var list = 0 // 0 converted text, 1 highlights, 2 note
    @State private var dragDp: CGFloat?

    private var open: Bool { height != .closed }
    private var listing: Bool { list == 1 && !highlights.isEmpty }
    private var noting: Bool { list == 2 && hasNote }
    private var shown: CGFloat { dragDp ?? dp(height) }

    private var shape: UnevenRoundedRectangle {
        UnevenRoundedRectangle(topLeadingRadius: 16, topTrailingRadius: 16)
    }

    private func dp(_ h: SheetHeight) -> CGFloat { CGFloat(SheetState.dp(h, Float(screenHeight))) }

    private func show(_ v: Int, tall: Bool = false) {
        list = v
        if tall {
            height = .tall
        } else if !open {
            height = .half
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            bar
            if open || dragDp != nil {
                bodyUnderBar
            }
        }
        .padding(.leading, 28)
        .padding(.trailing, 12)
        .frame(maxWidth: .infinity, alignment: .topLeading)
        .frame(height: shown, alignment: .topLeading)
        .padding(.bottom, bottomInset)
        .background(Sty.surface, in: shape)
        .overlay(shape.stroke(Sty.edge, lineWidth: 1))
        .styDepth(.card, in: shape)
        // Its height animates with what sits on it (the page bar, the zoom bar, the folders arrow): see NoteScreen.
    }

    private var bar: some View {
        VStack(alignment: .leading, spacing: 0) {
            Capsule()
                .fill(Sty.borderStrong)
                .frame(width: 36, height: 4)
                .frame(maxWidth: .infinity, alignment: .center)
                .padding(.top, 4)
            HStack(spacing: 8) {
                Button { if !open { height = .half } } label: {
                    Text(noting ? "Note" : listing ? "Highlights" : "Converted text")
                        .font(StyType.ui)
                        .fontWeight(.semibold)
                        .foregroundStyle(Sty.ink)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityHint(open ? "" : "Opens the converted text")
                if !highlights.isEmpty {
                    let hl = "Highlights (\(highlights.count))"
                    Button { if listing { list = 0 } else { show(1) } } label: {
                        SteadyText(listing ? "Converted text" : hl, all: ["Converted text", hl])
                    }
                    .buttonStyle(StyButtonStyle())
                }
                if hasNote {
                    Button { if noting { list = 0 } else { onOpenNote(); show(2, tall: true) } } label: {
                        SteadyText(noting ? "Converted text" : "Note", all: ["Converted text", "Note"])
                    }
                    .buttonStyle(StyButtonStyle())
                }
                // Always points down: open, it folds the sheet to its bar; folded, it tucks the bar away (see NoteScreen).
                IconBtn(label: open ? "Fold converted text" : "Hide this bar", action: {
                    if open { height = .closed } else { onTuck?() }
                }) {
                    SvgIcon(d: "M6 9l6 6 6-6")
                }
            }
        }
        .contentShape(Rectangle())
        .gesture(drag)
    }

    private var drag: some Gesture {
        // Measured on the screen: the bar moves with the sheet, so measured on itself the finger seems to move less (the stutter).
        DragGesture(minimumDistance: 4, coordinateSpace: .global)
            .onChanged { value in
                dragDp = min(
                    max(dp(height) - value.translation.height, CGFloat(SheetState.CLOSED_DP)),
                    dp(.tall)
                )
            }
            .onEnded { value in
                let at = dragDp ?? dp(height)
                let next = SheetState.settle(Float(at), Float(-value.velocity.height), Float(screenHeight))
                withAnimation(styMotion(.spring(duration: 0.3))) { dragDp = nil; height = next } // glides on from where the finger let go
            }
    }

    @ViewBuilder private var bodyUnderBar: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                if noting {
                    note()
                } else if listing {
                    ForEach(highlights.indices, id: \.self) { i in
                        let h = highlights[i]
                        Button { onGo(h) } label: {
                            HStack(alignment: .top, spacing: 10) {
                                Circle()
                                    .fill(colour(h.color))
                                    .frame(width: 12, height: 12)
                                    .padding(.top, 4)
                                Text("Page \(h.number)")
                                    .font(StyType.small)
                                    .foregroundStyle(Sty.inkMuted)
                                    .frame(width: 64, alignment: .leading)
                                Text(h.text)
                                    .font(StyType.body)
                                    .foregroundStyle(Sty.ink)
                                    .multilineTextAlignment(.leading)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                            }
                            .padding(.vertical, 6)
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                    }
                } else {
                    if ended {
                        Text(ConvertState.CLOSE_TO_BRING_IN)
                            .font(StyType.small)
                            .fontWeight(.medium)
                            .foregroundStyle(Sty.honeyText)
                            .padding(.bottom, 8)
                    }
                    Text(text ?? ConvertState.NO_TEXT)
                        .font(StyType.body)
                        .foregroundStyle(text == nil ? Sty.inkMuted : Sty.ink)
                        .multilineTextAlignment(.leading)
                        .textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(.top, 4)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.top, 8)
            .padding(.bottom, 12)
        }
        .frame(maxHeight: .infinity, alignment: .top)
    }

    /// A highlight's colour is 0xAARRGGBB; the alpha is dropped so the swatch draws at full opacity.
    private func colour(_ argb: UInt32) -> Color {
        Color(
            red: Double((argb >> 16) & 0xFF) / 255,
            green: Double((argb >> 8) & 0xFF) / 255,
            blue: Double(argb & 0xFF) / 255
        )
    }
}
