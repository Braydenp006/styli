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
        .stySurface(in: StyShape.lg, depth: .focal)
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
                .stySurface(in: StyShape.md, border: Sty.borderStrong)
            // Every NameField names a file or folder, so each says as it is typed when Windows can't hold the name.
            if let hint = portableNameHint(text) { Text(hint).font(StyType.caption).foregroundStyle(Sty.danger) }
        }
    }
}

private func blank(_ s: String) -> Bool { s.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

/// Blank or a name Windows can't hold: the dialog's OK button stays off.
private func unusable(_ s: String) -> Bool { blank(s) || portableNameHint(s) != nil }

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
            Button("Save") { onOk(t.wrappedValue) }.buttonStyle(StyButtonStyle(primary: true)).disabled(unusable(t.wrappedValue))
        }
    }
}

/// Pick a folder, as the side folder panel shows them (DESIGN.md, Library): fold arrows, the coloured folder icons and names.
/// A tap picks a folder, "Show notes" lists what is already in it (to look at, not to tap), and "Move here" moves.
/// `exclude` and what is inside it are left out (a folder cannot move into itself).
struct MoveDialog: View {
    let lib: Library
    let exclude: Folder?
    var top: Folder? = nil // where the tree starts (Audire's own folder); the root otherwise
    var topName = "Tabularium"
    let onDismiss: () -> Void
    let onPick: (Folder) -> Void
    @State private var picked: Folder?
    @State private var open: Set<ObjectIdentifier> = []
    @State private var showNotes = false

    var body: some View {
        let skip = exclude?.allFolders() ?? []
        DialogCard(title: "Move to which folder?", onDismiss: onDismiss) {
            VStack(alignment: .leading, spacing: 0) { branch(top ?? lib.root, depth: 0, skip: skip) }
                .frame(maxWidth: .infinity, alignment: .leading)
            if let p = picked {
                Button(showNotes ? "Hide notes" : "Show notes") { withAnimation(styMotion(.snappy(duration: 0.2))) { showNotes.toggle() } }
                    .buttonStyle(StyTextButtonStyle()).frame(maxWidth: .infinity, alignment: .leading)
                if showNotes { notes(in: p) }
            }
        } buttons: {
            Button("Cancel", action: onDismiss).buttonStyle(StyButtonStyle())
            Button("Move here") { if let p = picked { onPick(p) } }.buttonStyle(StyButtonStyle(primary: true)).disabled(picked == nil)
        }
    }

    private func branch(_ folder: Folder, depth: Int, skip: [Folder]) -> AnyView {
        if skip.contains(where: { $0 === folder }) { return AnyView(EmptyView()) }
        let key = ObjectIdentifier(folder)
        let isRoot = folder === (top ?? lib.root)
        let unfolded = isRoot || open.contains(key)
        let kids = folder.folders.filter { f in !skip.contains(where: { $0 === f }) }.sorted { $0.name.lowercased() < $1.name.lowercased() }
        let on = picked === folder
        return AnyView(VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 0) {
                // The arrow folds and unfolds without picking.
                Button {
                    withAnimation(styMotion(.snappy(duration: 0.2))) {
                        if open.contains(key) { open.remove(key) } else { open.insert(key) }
                    }
                } label: {
                    StyIcon(ic: .chevron, color: Sty.inkMuted, size: 18).rotationEffect(.degrees(unfolded ? 90 : 0))
                        .frame(width: StySize.touch, height: StySize.touch).contentShape(Rectangle())
                }
                .buttonStyle(.plain).disabled(isRoot || kids.isEmpty).opacity(isRoot || kids.isEmpty ? 0 : 1)
                .accessibilityLabel(unfolded ? "Fold \(folder.name)" : "Unfold \(folder.name)")
                FolderIcon(color: folder.color.map { Color(argb: $0) } ?? Sty.borderStrong).frame(width: 24, height: 19)
                Text(isRoot ? topName : folder.name).font(StyType.body).foregroundStyle(on ? Sty.honeyText : Sty.ink)
                    .lineLimit(1).padding(.leading, StySize.space2)
                Spacer(minLength: 0)
            }
            .padding(.leading, CGFloat(depth) * 20)
            .frame(maxWidth: .infinity, minHeight: StySize.touch, alignment: .leading)
            .background(on ? Sty.honeyTint : Color.clear, in: StyShape.md)
            .contentShape(StyShape.md)
            .onTapGesture { picked = folder; showNotes = false }
            .accessibilityElement(children: .contain)
            .accessibilityAddTraits(on ? [.isButton, .isSelected] : .isButton)
            if unfolded { ForEach(kids.indices, id: \.self) { i in branch(kids[i], depth: depth + 1, skip: skip) } }
        })
    }

    /// The notes already in `folder`, in grey: to see what is there, not to open.
    private func notes(in folder: Folder) -> some View {
        let files = folder.files.sorted { $0.name.lowercased() < $1.name.lowercased() }
        return VStack(alignment: .leading, spacing: StySize.space1) {
            if files.isEmpty { Text("No notes in this folder").font(StyType.small).foregroundStyle(Sty.inkMuted) }
            ForEach(files.indices, id: \.self) { i in Text(files[i].name).font(StyType.small).foregroundStyle(Sty.inkMuted).lineLimit(1) }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .multilineTextAlignment(.leading)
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
            Button("Create") { onOk(name, color) }.buttonStyle(StyButtonStyle(primary: true)).disabled(unusable(name))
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
            CyclePicker(label: "Orientation", options: ["Portrait", "Landscape"], chosen: l.landscape ? 1 : 0) { i in edit { $0.landscape = i == 1 } }
            CyclePicker(label: "Pages", options: ["Fixed", "Infinite canvas"], chosen: l.infinite ? 1 : 0) { i in edit { $0.infinite = i == 1 } }
            TemplatePicker(look: l) { t in edit { $0.template = t } }
        } buttons: {
            Button("Cancel", action: onDismiss).buttonStyle(StyButtonStyle())
            Button("Create") { onCreate(name, here, l) }.buttonStyle(StyButtonStyle(primary: true)).disabled(unusable(name))
        }
    }

    private func edit(_ change: (inout NewFileLook) -> Void) { var l = chosen ?? look; change(&l); chosen = l }
}

/// One choice at a time with an arrow each side that steps through the options and wraps around (DESIGN.md, iPhone layout).
struct CyclePicker: View {
    let label: String
    let options: [String]
    let chosen: Int
    let onPick: (Int) -> Void

    var body: some View {
        let n = options.count
        VStack(spacing: StySize.space1) {
            Text(label).font(StyType.caption).foregroundStyle(Sty.inkMuted)
            HStack(spacing: StySize.space2) {
                arrow("Previous \(label.lowercased())", flip: true) { onPick((chosen - 1 + n) % n) }
                Text(options.indices.contains(chosen) ? options[chosen] : "").font(StyType.ui).foregroundStyle(Sty.ink).frame(minWidth: 140)
                arrow("Next \(label.lowercased())", flip: false) { onPick((chosen + 1) % n) }
            }
        }
        .accessibilityElement(children: .contain)
    }

    private func arrow(_ name: String, flip: Bool, _ go: @escaping () -> Void) -> some View {
        Button(action: go) {
            StyIcon(ic: .chevron, size: 20).rotationEffect(.degrees(flip ? 180 : 0))
                .frame(width: StySize.touch, height: StySize.touch).contentShape(Rectangle())
        }
        .buttonStyle(.plain).accessibilityLabel(name)
    }
}

/// The paper styles as small pages, drawn as they will look, in a row to swipe through; the chosen one has the honey edge.
struct TemplatePicker: View {
    let look: NewFileLook
    let onPick: (Template) -> Void
    @Environment(\.colorScheme) private var scheme

    var body: some View {
        VStack(spacing: StySize.space1) {
            Text("Template").font(StyType.caption).foregroundStyle(Sty.inkMuted)
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(alignment: .top, spacing: StySize.space3) {
                    ForEach(Paper.STYLES, id: \.self) { t in tile(t) }
                }
                .padding(.vertical, StySize.space2).padding(.horizontal, StySize.space1)
            }
        }
    }

    private func tile(_ t: Template) -> some View {
        let page = look.pageSet()
        let pw = Int(page.width), ph = Int(page.height)
        let w: CGFloat = 64, h = w * CGFloat(ph) / CGFloat(max(pw, 1))
        let on = t == look.template
        let dark = scheme == .dark
        return Button { onPick(t) } label: {
            VStack(spacing: StySize.space1) {
                Canvas { ctx, size in
                    ctx.withCGContext { cg in
                        PaperDraw.draw(cg, t, pw, ph, false, 0, 0, Double(pw), Double(ph), 0, 0, Double(size.width) / Double(pw), dark, px: 0.5)
                    }
                }
                .frame(width: w, height: h)
                .background(Sty.surface, in: RoundedRectangle(cornerRadius: 4))
                .overlay { RoundedRectangle(cornerRadius: 4).strokeBorder(on ? Sty.honey : Sty.edge, lineWidth: on ? 3 : 1) }
                Text(Paper.label(t)).font(StyType.caption).foregroundStyle(on ? Sty.honeyText : Sty.inkMuted).lineLimit(2).multilineTextAlignment(.center).frame(width: w + 12)
            }
        }
        .buttonStyle(.plain)
        .accessibilityLabel(Paper.label(t)).accessibilityAddTraits(on ? .isSelected : [])
    }
}

/// Choose a template (a file in the top-level Templates folder) and a name for the note made from it (LibraryScreen.kt).
struct TemplateDialog: View {
    let templates: [NoteFile]
    let onDismiss: () -> Void
    let onOk: (NoteFile, String) -> Void
    @State private var chosen: NoteFile?
    @State private var name = ""

    var body: some View {
        if templates.isEmpty {
            DialogCard(title: "New from template", onDismiss: onDismiss) {
                Text("Make a folder called Templates and put notes in it to use them as templates.").font(StyType.body).foregroundStyle(Sty.ink)
            } buttons: { Button("OK", action: onDismiss).buttonStyle(StyButtonStyle(primary: true)) }
        } else {
            DialogCard(title: "New from template", onDismiss: onDismiss) {
                ForEach(templates.indices, id: \.self) { i in
                    let t = templates[i]
                    let on = t === (chosen ?? templates.first)
                    Button { chosen = t } label: {
                        Text(t.name + (t.kind == .ink ? " (handwritten)" : "")).font(StyType.body).foregroundStyle(Sty.ink)
                            .padding(.horizontal, StySize.space3).frame(maxWidth: .infinity, minHeight: StySize.touch, alignment: .leading)
                            .background(on ? Sty.honeyTint : .clear, in: StyShape.md).contentShape(Rectangle())
                    }.buttonStyle(.plain).accessibilityAddTraits(on ? .isSelected : [])
                }
                NameField(label: "Name", text: $name)
            } buttons: {
                Button("Cancel", action: onDismiss).buttonStyle(StyButtonStyle())
                Button("Create") { onOk(chosen ?? templates[0], name.trimmingCharacters(in: .whitespaces)) }
                    .buttonStyle(StyButtonStyle(primary: true)).disabled(unusable(name))
            }
        }
    }
}
