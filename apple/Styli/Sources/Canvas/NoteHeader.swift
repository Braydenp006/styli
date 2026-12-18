// Untested: written on Linux, not yet built or run.

import StyliKit
import SwiftUI

private enum NoteHeaderIcons {
    static let plus = "M12 5v14M5 12h14"
    static let full = "M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7"
    static let camera = "M4 7h3l2-3h6l2 3h3a1 1 0 011 1v11a1 1 0 01-1 1H4a1 1 0 01-1-1V8a1 1 0 011-1zM12 10a3.5 3.5 0 100 7 3.5 3.5 0 000-7z"
    static let page = "M6 3h8l4 4v14H6zM14 3v4h4"
    static let back = "M15 18l-6-6 6-6"
}

struct NoteHeader<Menu: View>: View {
    let title: String
    let subtitle: String
    let status: String?
    let convertWhyNot: String?
    let onBack: () -> Void
    let onAdd: () -> Void
    let onFull: () -> Void
    let onConvert: () -> Void
    let onConvertBlocked: (String) -> Void
    /// A phone (ToolRail.kt's isPhone): the name, Add, Convert now and the menu; the status takes the subtitle's line,
    /// Full screen is in the menu, and the lock that is not built yet is left out.
    var phone = false
    var onRename: (() -> Void)? = nil // a tap on the name renames the note
    @ViewBuilder let menu: () -> Menu

    private var shownSubtitle: String { phone && status != nil ? status! : subtitle }

    var body: some View {
        HStack(spacing: 8) {
            IconBtn("Back to the Tabularium", NoteHeaderIcons.back, action: onBack)

            VStack(alignment: .leading, spacing: 0) {
                Text(title)
                    .font(.custom("Marcellus", size: 17, relativeTo: .headline))
                    .foregroundStyle(Sty.ink)
                    .lineLimit(1)
                if !shownSubtitle.isEmpty { Text(shownSubtitle)
                    .font(StyType.caption)
                    .foregroundStyle(Sty.inkMuted)
                    .lineLimit(1) }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .contentShape(Rectangle())
            .onTapGesture { onRename?() }
            .accessibilityAddTraits(onRename == nil ? [] : .isButton)
            .accessibilityHint(onRename == nil ? "" : "Renames the note")

            if let status, !phone {
                Text(status)
                    .font(StyType.caption)
                    .fontWeight(.medium)
                    .foregroundStyle(Sty.inkMuted)
            }

            if !phone { IconBtn("Lock: the AI won't change this note (not built yet)", Icons24.LOCK, enabled: false) {} }

            IconBtn("Add an image or a photo", NoteHeaderIcons.plus, action: onAdd).tourTarget("ink.add")

            if !phone { IconBtn("Full screen", NoteHeaderIcons.full, action: onFull) }

            Button("Convert now") {
                if let why = convertWhyNot {
                    onConvertBlocked(why)
                } else {
                    onConvert()
                }
            }
            .buttonStyle(StyButtonStyle(primary: true))
            .opacity(convertWhyNot == nil ? 1 : 0.4)
            .accessibilityLabel(convertWhyNot == nil ? "Convert now" : "Convert now, not available: \(convertWhyNot!)")
            .tourTarget("ink.convert")

            menu()
        }
        .padding(.horizontal, phone ? 4 : 12)
        .frame(height: 48)
        .frame(maxWidth: .infinity)
        .background(Sty.surface)
        .overlay(alignment: .bottom) {
            Rectangle()
                .fill(Sty.border)
                .frame(height: 1)
        }
    }
}

struct ConvertBar: View {
    let c: Conversion
    let canCancel: Bool
    let onCancel: () -> Void

    var body: some View {
        HStack(spacing: 8) {
            VStack(alignment: .leading, spacing: 0) {
                Text(ConvertState.barTitle())
                    .font(StyType.ui)
                    .foregroundStyle(Sty.ink)
                ProgressView(value: Double(ConvertState.barFraction(c)))
                    .tint(Sty.honey)
                    .padding(.vertical, StySize.space2)
                    .accessibilityLabel("Converting: \(ConvertState.barCount(c))")
                Text(ConvertState.barCount(c))
                    .font(StyType.caption)
                    .foregroundStyle(Sty.inkMuted)
            }
            .frame(maxWidth: .infinity, alignment: .leading)

            Button("Cancel", action: onCancel)
                .buttonStyle(StyButtonStyle())
                .disabled(!canCancel)
        }
        .padding(.leading, StySize.space4)
        .padding(.trailing, StySize.space2)
        .padding(.vertical, StySize.space2)
        .frame(maxWidth: 520)
        .stySurface(in: StyShape.md, depth: .card)
    }
}

struct AddCard: View {
    let onImage: () -> Void
    let onCamera: () -> Void
    let onPdf: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Text("Add to this page")
                .font(StyType.caption)
                .foregroundStyle(Sty.inkMuted)
                .padding(.horizontal, 20)
                .padding(.bottom, 4)

            row("Image", Icons24.IMAGE, onImage)
            row("Camera", NoteHeaderIcons.camera, onCamera)
            row("PDF", NoteHeaderIcons.page, onPdf)
        }
        .frame(width: 250)
        .padding(.vertical, 8)
        .stySurface(in: StyShape.lg, depth: .card)
    }

    private func row(_ label: String, _ path: String, _ action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack(spacing: 12) {
                SvgIcon(d: path)
                    .frame(width: 22, height: 22)
                Text(label)
                    .font(StyType.ui)
                    .foregroundStyle(Sty.ink)
            }
            .frame(minHeight: 48)
            .padding(.horizontal, 20)
            .frame(maxWidth: .infinity, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }
}
