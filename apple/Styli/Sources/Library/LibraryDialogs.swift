// Untested: written on Linux from LibraryScreen.kt; not compiled until it is built on a Mac.
import StyliKit
import SwiftUI

/// One dialog as a floating card (shown with styDialog): a title, what it asks and its buttons, all centred, the card no
/// bigger than they need; it scrolls only when it would not fit on the screen.
struct DialogCard<Content: View, Buttons: View>: View {
    let title: String
    let onDismiss: () -> Void
    @ViewBuilder let content: () -> Content
    @ViewBuilder let buttons: () -> Buttons

    var body: some View {
        let inner = VStack(spacing: StySize.space4) {
            Text(title).font(StyType.heading).foregroundStyle(Sty.ink).multilineTextAlignment(.center).fixedSize(horizontal: false, vertical: true)
            VStack(spacing: StySize.space2) { content() }.multilineTextAlignment(.center)
            FlowLayout(spacing: StySize.space2, lineSpacing: StySize.space2) { buttons() }
        }
        .padding(StySize.space5)
        .frame(maxWidth: .infinity)
        ViewThatFits(in: .vertical) {
            inner
            ScrollView { inner }
        }
        .frame(maxWidth: 420)
        .fixedSize(horizontal: false, vertical: true)
        .background(Sty.surface, in: StyShape.lg)
        .overlay { StyShape.lg.strokeBorder(Sty.border, lineWidth: 1) }
        .styDepth(.focal, in: StyShape.lg)
        .onDisappear(perform: onDismiss) // the dim tapped is Cancel
    }
}

/// A text field in the app's look, with its label above when it has one.
struct NameField: View {
    var label: String? = nil
    @Binding var text: String

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space1) {
            if let label { Text(label).font(StyType.caption).foregroundStyle(Sty.inkMuted) }
            TextField(label ?? "", text: $text)
                .textFieldStyle(.plain).font(StyType.body).foregroundStyle(Sty.ink)
                .padding(.horizontal, StySize.space3).frame(minHeight: StySize.touch)
                .background(Sty.surface, in: StyShape.md)
                .overlay { StyShape.md.strokeBorder(Sty.borderStrong, lineWidth: 1) }
        }
    }
}

private func blank(_ s: String) -> Bool { s.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

struct NameDialog: View {
    let title: String
    let start: String
    let onDismiss: () -> Void
    let onOk: (String) -> Void
    @State private var text: String?

    var body: some View {
        let t = Binding(get: { text ?? start }, set: { text = $0 })
        DialogCard(title: title, onDismiss: onDismiss) {
            NameField(text: t)
        } buttons: {
            Button("Cancel", action: onDismiss).buttonStyle(StyButtonStyle())
            Button("Save") { onOk(t.wrappedValue) }.buttonStyle(StyButtonStyle(primary: true)).disabled(blank(t.wrappedValue))
        }
    }
}

/// Pick a folder; `exclude` and what is inside it are left out (a folder cannot move into itself).
struct MoveDialog: View {
    let lib: Library
    let exclude: Folder?
    let onDismiss: () -> Void
    let onPick: (Folder) -> Void

    var body: some View {
        DialogCard(title: "Move to which folder?", onDismiss: onDismiss) {
            ForEach(Array(folderChoices(lib, exclude).enumerated()), id: \.offset) { _, c in
                Button { onPick(c.0) } label: {
                    Text(c.1.replacingOccurrences(of: "    ", with: " ")).font(StyType.ui).foregroundStyle(Sty.honeyText)
                        .frame(maxWidth: .infinity, minHeight: StySize.touch, alignment: .leading).contentShape(Rectangle())
                }.buttonStyle(.plain)
            }
        } buttons: {
            Button("Cancel", action: onDismiss).buttonStyle(StyButtonStyle())
        }
    }
}

/// The folder colours as round swatches with their names; the chosen one has a thick ring.
struct Swatches: View {
    let chosen: UInt32?
    let onPick: (UInt32?) -> Void

    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 0) {
                ForEach(folderColours.indices, id: \.self) { i in
                    let (label, c) = folderColours[i]
                    Button { onPick(c) } label: {
                        VStack(spacing: StySize.space1) {
                            Circle().fill(c.map { Color(argb: $0) } ?? Sty.surface).frame(width: 40, height: 40)
                                .overlay { Circle().strokeBorder(c == chosen ? Sty.ink : Sty.borderStrong, lineWidth: c == chosen ? 3 : 1) }
                            Text(label).font(StyType.caption).foregroundStyle(Sty.inkMuted)
                        }
                        .padding(StySize.space1).contentShape(StyShape.md)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(label).accessibilityAddTraits(c == chosen ? .isSelected : [])
                }
            }
        }
    }
}

struct NewFolderDialog: View {
    let onDismiss: () -> Void
    let onOk: (String, UInt32?) -> Void
    @State private var name = ""
    @State private var color: UInt32?

    var body: some View {
        DialogCard(title: "New folder", onDismiss: onDismiss) {
            NameField(label: "Name", text: $name)
            Swatches(chosen: color) { color = $0 }
        } buttons: {
            Button("Cancel", action: onDismiss).buttonStyle(StyButtonStyle())
            Button("Create") { onOk(name, color) }.buttonStyle(StyButtonStyle(primary: true)).disabled(blank(name))
        }
    }
}

struct ViewOptionsDialog: View {
    let ui: LibUi
    let onChange: () -> Void
    let onDone: () -> Void
    @State private var tick = 0 // LibUi is a plain class: draw again after each pick

    var body: some View {
        _ = tick
        let sizes = Size3.allCases, sorts = Sort.allCases
        return DialogCard(title: "View options", onDismiss: onDone) {
            Chips(label: "File size", options: sizes.map(\.label), chosen: sizes.firstIndex(of: ui.noteSize) ?? 0) { ui.noteSize = sizes[$0]; picked() }
            Chips(label: "Folder size", options: sizes.map(\.label), chosen: sizes.firstIndex(of: ui.folderSize) ?? 0) { ui.folderSize = sizes[$0]; picked() }
            Chips(label: "Sort files by", options: ["Name", "Last opened", "Created"], chosen: sorts.firstIndex(of: ui.sort) ?? 0) { ui.sort = sorts[$0]; picked() }
        } buttons: {
            Button("Done", action: onDone).buttonStyle(StyButtonStyle(primary: true))
        }
    }

    private func picked() { tick += 1; onChange() }
}

/// A new ink file: name, folder, and the first page's starting look (each page can change it later).
struct NewFileDialog: View {
    let lib: Library
    let start: Folder
    let look: NewFileLook
    let onDismiss: () -> Void
    let onCreate: (String, Folder, NewFileLook) -> Void
    @State private var name = ""
    @State private var folder: Folder?
    @State private var chosen: NewFileLook?

    var body: some View {
        let here = folder ?? start
        let l = chosen ?? look
        let papers = PageSizes.Paper.allCases
        DialogCard(title: "New file", onDismiss: onDismiss) {
            NameField(label: "Name", text: $name)
            Text("Folder").font(StyType.caption).foregroundStyle(Sty.inkMuted)
            Menu {
                ForEach(Array(folderChoices(lib).enumerated()), id: \.offset) { _, c in
                    Button(c.1.replacingOccurrences(of: "    ", with: " ")) { folder = c.0 }
                }
            } label: {
                Text(lib.path(here).isEmpty ? "Tabularium (top level)" : lib.path(here).joined(separator: " / "))
                    .font(StyType.ui).foregroundStyle(Sty.honeyText).frame(minHeight: StySize.touch)
            }
            Chips(label: "Paper", options: papers.map(\.label), chosen: papers.firstIndex(of: l.paper) ?? 0) { i in edit { $0.paper = papers[i] } }
            Chips(label: "Orientation", options: ["Portrait", "Landscape"], chosen: l.landscape ? 1 : 0) { i in edit { $0.landscape = i == 1 } }
            Chips(label: "Pages", options: ["Fixed", "Infinite canvas"], chosen: l.infinite ? 1 : 0) { i in edit { $0.infinite = i == 1 } }
            Chips(label: "Paper style", options: Paper.STYLES.map(Paper.label), chosen: Paper.STYLES.firstIndex(of: l.template) ?? -1) { i in edit { $0.template = Paper.STYLES[i] } }
        } buttons: {
            Button("Cancel", action: onDismiss).buttonStyle(StyButtonStyle())
            Button("Create") { onCreate(name, here, l) }.buttonStyle(StyButtonStyle(primary: true)).disabled(blank(name))
        }
    }

    private func edit(_ change: (inout NewFileLook) -> Void) { var l = chosen ?? look; change(&l); chosen = l }
}
