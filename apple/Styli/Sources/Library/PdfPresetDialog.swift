// Untested: written on Linux from MainActivity.kt ("Add the PDF as"); not compiled until it is built on a Mac.

import StyliKit
import SwiftUI

/// "Add the PDF as": which of the atrium's PDF presets reads the PDF that was just added. The first is chosen at start.
struct PdfPresetDialog: View {
    let presets: [PdfPreset]
    let onChoose: (PdfPreset) -> Void
    let onDismiss: () -> Void

    @State private var chosen: PdfPreset?

    init(presets: [PdfPreset], onChoose: @escaping (PdfPreset) -> Void, onDismiss: @escaping () -> Void) {
        self.presets = presets
        self.onChoose = onChoose
        self.onDismiss = onDismiss
        _chosen = State(initialValue: presets.first)
    }

    var body: some View {
        DialogCard(title: "Add the PDF as", onDismiss: onDismiss) {
            VStack(spacing: 0) {
                ForEach(presets, id: \.id) { p in
                    Button { chosen = p } label: { row(p) }.buttonStyle(.plain)
                }
            }
        } buttons: {
            Button("Cancel", action: onDismiss).buttonStyle(StyButtonStyle())
            Button("Add") { if let c = chosen { onChoose(c) } }.buttonStyle(StyButtonStyle(primary: true))
        }
    }

    private func row(_ p: PdfPreset) -> some View {
        let on = chosen?.id == p.id
        return HStack(alignment: .top, spacing: StySize.space2) {
            ZStack {
                Circle().strokeBorder(on ? Sty.honeyText : Sty.borderStrong, lineWidth: on ? 2 : 1)
                if on { Circle().fill(Sty.honeyText).frame(width: 10, height: 10) }
            }
            .frame(width: 20, height: 20)
            VStack(alignment: .leading, spacing: 2) {
                Text(p.name).font(StyType.body).foregroundStyle(Sty.ink)
                Text(subtitle(p)).font(StyType.caption).foregroundStyle(Sty.inkMuted)
            }
            Spacer(minLength: 0)
        }
        .padding(.vertical, StySize.space2)
        .contentShape(Rectangle())
    }

    /// What the preset does, e.g. "Slides · in Talks · only when you ask".
    private func subtitle(_ p: PdfPreset) -> String {
        var s: String
        switch p.kind {
        case "slides": s = "Slides"
        case "textbook": s = "Textbook"
        default: s = "Don't convert"
        }
        if !p.folder.isEmpty { s += " · in \(p.folder)" }
        if p.manual { s += " · only when you ask" }
        return s
    }
}
