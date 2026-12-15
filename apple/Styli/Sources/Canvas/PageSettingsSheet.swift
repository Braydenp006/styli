// Untested: written on Linux, not yet built or run.
import StyliKit
import SwiftUI
import UIKit

/// What a page looks like: its style, size and colour, and whether it is a fixed page or an endless canvas.
struct PageChoice: Equatable {
    var template: Template
    var paper: PageSizes.Paper?
    var landscape: Bool
    var infinite: Bool
    var color: UInt32 // 0 = the default paper
}

/// The page settings sheet: paper style, size, orientation and colour, applied to this page or to all of them.
struct PageSettingsSheet: View {
    @State var choice: PageChoice
    let dark: Bool
    @Binding var saved: [UInt32]
    let onChange: (PageChoice, Bool) -> Void
    let onUseForNew: (PageChoice) -> Void
    let onDismiss: () -> Void
    var coverMode = false // the cover editor: a cover keeps its size, so only its paper and colour change
    var onEyedropper: (() -> Void)? = nil // picks the page colour from what is drawn
    @State private var all = false
    @State private var savedNote = false
    @State private var picking = false

    private var fill: UInt32 { Paper.fill(choice.color, dark) }

    var body: some View {
        DialogCard(title: "Page settings", onDismiss: onDismiss) {
            content
        } buttons: {
            if !coverMode {
                Button("Use for new notes") {
                    onUseForNew(choice)
                    savedNote = true
                }.buttonStyle(StyButtonStyle())
            }
            Button("Done", action: onDismiss).buttonStyle(StyButtonStyle(primary: true))
        }
    }

    private var content: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 10) {
                if !coverMode {
                    Chips(label: "Pages", options: ["Fixed pages", "Infinite canvas"], chosen: choice.infinite ? 1 : 0) { i in
                        set { $0.infinite = i == 1 }
                    }
                }

                Text("Paper style").font(StyType.caption).foregroundStyle(Sty.inkMuted)
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 84), spacing: 10)], spacing: 10) {
                    ForEach(Array(Paper.STYLES.enumerated()), id: \.offset) { _, t in
                        StyleTile(t: t, chosen: choice.template == t, fill: fill, dark: Paper.isDark(fill)) {
                            set { $0.template = t }
                        }
                    }
                }

                if !choice.infinite && !coverMode {
                    Chips(label: "Paper size",
                          options: PageSizes.Paper.allCases.map(\.label),
                          chosen: choice.paper.flatMap { PageSizes.Paper.allCases.firstIndex(of: $0) } ?? -1) { i in
                        set { $0.paper = PageSizes.Paper.allCases.indices.contains(i) ? PageSizes.Paper.allCases[i] : nil }
                    }
                    Chips(label: "Orientation", options: ["Portrait", "Landscape"], chosen: choice.landscape ? 1 : 0) { i in
                        set { $0.landscape = i == 1 }
                    }
                }

                Text("Page colour").font(StyType.caption).foregroundStyle(Sty.inkMuted)
                HStack(spacing: 10) {
                    StyShape.md
                        .fill(paperColor(fill))
                        .frame(width: 40, height: 40)
                        .overlay {
                            StyShape.md.strokeBorder(picking ? Sty.honey : Sty.border, lineWidth: picking ? 2 : 1)
                        }
                        .contentShape(StyShape.md)
                        .onTapGesture { picking.toggle() }
                        .accessibilityLabel("Page colour")
                    Text(choice.color == 0 ? "Default" : String(format: "#%06X", choice.color & 0xFFFFFF))
                        .font(StyType.body).foregroundStyle(Sty.ink)
                    Spacer()
                    if choice.color != 0 {
                        Button("Back to default") { set { $0.color = 0 } }.buttonStyle(StyButtonStyle())
                    }
                }

                if picking {
                    let current = choice.color == 0 ? Paper.fill(0, dark) : choice.color
                    InkColorPicker(color: current, onChange: { c in set { $0.color = c | 0xFF00_0000 } }, onEyedropper: onEyedropper)
                    SavedColours(saved: $saved, current: current) { c in set { $0.color = c | 0xFF00_0000 } }
                }

                if !coverMode {
                    Chips(label: "Apply to", options: ["This page", "All pages"], chosen: all ? 1 : 0) { i in
                        all = i == 1
                        if all { onChange(choice, true) }
                    }
                }

                if savedNote {
                    Text("Saved for new notes").font(StyType.caption).foregroundStyle(Sty.inkMuted)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .frame(maxHeight: 560)
    }

    private func set(_ f: (inout PageChoice) -> Void) {
        f(&choice)
        onChange(choice, all)
    }
}

/// The colour of a 0xAARRGGBB argument, ready for SwiftUI.
private func paperColor(_ argb: UInt32) -> Color {
    Color(red: Double((argb >> 16) & 0xFF) / 255,
          green: Double((argb >> 8) & 0xFF) / 255,
          blue: Double(argb & 0xFF) / 255)
}

/// One paper style as a little page drawn with it, ringed when chosen.
private struct StyleTile: View {
    let t: Template
    let chosen: Bool
    let fill: UInt32
    let dark: Bool
    let onTap: () -> Void

    var body: some View {
        VStack(spacing: 4) {
            Canvas { ctx, size in
                ctx.fill(Path(CGRect(origin: .zero, size: size)), with: .color(paperColor(fill)))
                ctx.withCGContext { cg in
                    PaperDraw.draw(cg, t, 7000, 9333, false, 0, 0, 7000, 9333, 0, 0,
                                   Double(size.width) / 7000, dark, px: 1)
                }
            }
            .frame(width: 72, height: 96)
            .overlay {
                StyShape.md.strokeBorder(chosen ? Sty.honey : Sty.border, lineWidth: chosen ? 2 : 1)
            }
            Text(Paper.label(t))
                .font(StyType.small).foregroundStyle(Sty.ink)
                .multilineTextAlignment(.center).lineLimit(2)
        }
        .frame(width: 84)
        .padding(4)
        .background { if chosen { StyShape.md.fill(Sty.honeyTint) } }
        .contentShape(StyShape.md)
        .onTapGesture(perform: onTap)
        .accessibilityLabel(Paper.label(t))
        .accessibilityAddTraits(chosen ? .isSelected : [])
    }
}
