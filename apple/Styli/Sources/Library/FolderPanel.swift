// Untested: written on Linux from FolderPanel.kt; not compiled until it is built on a Mac.
import StyliKit
import SwiftUI

/// The tablet's folder panel (FolderPanel.kt), across the whole screen on a phone: the menu button opens it from the
/// Tabularium or from inside a note, to move about quickly. Tap a folder to go there, a file to open it, the arrow to fold
/// a folder without going there; hold a row for its menu (in the Tabularium only, which holds the dialogs). Select and
/// View options sit at its top while no note is open.
struct FolderPanel: View {
    @EnvironmentObject private var model: LibraryModel
    /// A note is open under the panel: rows have no menu and Select and View options are left out.
    let inNote: Bool
    let onFolder: (Folder?) -> Void // nil is the Tabularium itself
    let onFile: (NoteFile) -> Void

    private var ui: LibUi { model.ui }

    var body: some View {
        _ = model.version
        return VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: StySize.space3) {
                Text("Folders").font(StyType.title).foregroundStyle(Sty.ink)
                Spacer(minLength: 0)
                Button { close() } label: { MenuIcon(open: true).styGlassButton() }
                    .buttonStyle(.plain).accessibilityLabel("Close the folders")
            }
            .padding(.horizontal, StySize.space4).padding(.top, StySize.space3)
            if !inNote {
                HStack(spacing: StySize.space2) {
                    Button("Select") { close(); ui.startSelect(); model.changed() }.buttonStyle(StyButtonStyle())
                    Button("View options") { close(); model.request = .viewOptions }.buttonStyle(StyButtonStyle())
                }
                .padding(.horizontal, StySize.space4).padding(.top, StySize.space3)
            }
            if let lib = model.lib {
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 0) {
                        let here = ui.openFolder
                        row(depth: 0, on: here == nil) {
                            Text("Tabularium").font(StyType.body).foregroundStyle(here == nil ? Sty.honeyText : Sty.ink).padding(.leading, StySize.space3)
                        } tap: { onFolder(nil); close() }
                        ForEach(sortedFolders(lib.root), id: \.id) { f in branch(lib, f.folder, depth: 0) }
                        let loose = lib.sorted(lib.root.files, ui.sort)
                        ForEach(loose.indices, id: \.self) { i in fileRow(lib.root, loose[i], depth: -1) }
                        Text(inNote ? "Tap a folder to go there, or a note to open it." : "Tap a folder to go there, or a note to open it. Hold one for more.")
                            .font(StyType.small).foregroundStyle(Sty.inkMuted).padding(StySize.space3).padding(.top, StySize.space4)
                    }
                    .padding(.horizontal, StySize.space2).padding(.vertical, StySize.space3)
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(Sty.bg.ignoresSafeArea())
        .onAppear {
            // Whatever folder is open shows unfolded, with the ones above it.
            var f = ui.openFolder
            while let x = f { ui.expanded[ObjectIdentifier(x)] = true; f = x.parent }
        }
    }

    private func close() { withAnimation(.easeInOut(duration: 0.25)) { model.panelShown = false } }

    private struct Named { let folder: Folder; var id: ObjectIdentifier { ObjectIdentifier(folder) } }

    private func sortedFolders(_ f: Folder) -> [Named] { f.folders.sorted { $0.name.lowercased() < $1.name.lowercased() }.map(Named.init) }

    private func row<L: View>(depth: Int, on: Bool, @ViewBuilder label: () -> L, tap: @escaping () -> Void) -> some View {
        // A tap on the row rather than a Button around it, so the fold arrow inside gets its own taps.
        HStack(spacing: 0) { label() }
            .padding(.leading, CGFloat(max(depth, 0)) * 20)
            .frame(maxWidth: .infinity, minHeight: StySize.touch, alignment: .leading)
            .background(on ? Sty.honeyTint.opacity(0.5) : Color.clear, in: StyShape.md)
            .contentShape(StyShape.md)
            .onTapGesture(perform: tap)
            .accessibilityElement(children: .contain)
            .accessibilityAddTraits(.isButton)
    }

    private func branch(_ lib: Library, _ folder: Folder, depth: Int) -> AnyView {
        let key = ObjectIdentifier(folder)
        let open = ui.expanded[key] == true
        let has = !folder.folders.isEmpty || !folder.files.isEmpty
        let here = ui.openFolder === folder
        return AnyView(VStack(alignment: .leading, spacing: 0) {
            row(depth: depth, on: here) {
                // The arrow folds and unfolds without going there.
                Button { ui.expanded[key] = !open; model.changed() } label: {
                    StyIcon(ic: .chevron, color: Sty.inkMuted, size: 18).rotationEffect(.degrees(open ? 90 : 0))
                        .frame(width: StySize.touch, height: StySize.touch).contentShape(Rectangle())
                }
                .buttonStyle(.plain).disabled(!has).opacity(has ? 1 : 0)
                .accessibilityLabel(open ? "Fold \(folder.name)" : "Unfold \(folder.name)")
                FolderIcon(color: folder.color.map { Color(argb: $0) } ?? Sty.borderStrong).frame(width: 24, height: 19)
                Text(folder.name).font(StyType.body).foregroundStyle(here ? Sty.honeyText : Sty.ink).lineLimit(1).padding(.leading, StySize.space2)
                Spacer(minLength: 0)
                if folder.pinned { StyIcon(ic: .pin, color: Sty.honey, size: 20).padding(.trailing, StySize.space2) }
            } tap: { ui.expanded[key] = true; onFolder(folder); close() }
            .contextMenu { if !inNote { folderMenu(lib, folder) } }
            if open {
                ForEach(sortedFolders(folder), id: \.id) { f in branch(lib, f.folder, depth: depth + 1) }
                let files = lib.sorted(folder.files, ui.sort)
                ForEach(files.indices, id: \.self) { i in fileRow(folder, files[i], depth: depth) }
            }
        })
    }

    private func fileRow(_ folder: Folder, _ file: NoteFile, depth: Int) -> some View {
        row(depth: 0, on: model.open === file || model.markdown === file) {
            Text(file.name).font(StyType.body).foregroundStyle(Sty.ink).lineLimit(1)
            Spacer(minLength: 0)
            if file.pinned { StyIcon(ic: .pin, color: Sty.honey, size: 20).padding(.trailing, StySize.space2) }
        } tap: { onFile(file); close() }
        .padding(.leading, CGFloat(depth) * 20 + 40 + StySize.space3)
        .contextMenu {
            if !inNote {
                Button(file.pinned ? "Unpin" : "Pin") { model.lib?.setPinned(file, !file.pinned); model.changed() }
                Button("Rename") { ask(.renameFile(folder, file)) }
                Button("Move to folder") { ask(.moveFile(folder, file)) }
                Button("Delete", role: .destructive) { ask(.deleteFile(folder, file)) }
            }
        }
    }

    @ViewBuilder private func folderMenu(_ lib: Library, _ folder: Folder) -> some View {
        Button(folder.pinned ? "Unpin" : "Pin") { lib.setPinned(folder, !folder.pinned); model.changed() }
        Button("New folder inside") { ui.expanded[ObjectIdentifier(folder)] = true; ask(.newFolder(folder)) }
        Button("Change colour") { ask(.colourFolder(folder)) }
        Button("Rename folder") { ask(.renameFolder(folder)) }
        Button("Move to folder") { ask(.moveFolder(folder)) }
        Button("Delete folder", role: .destructive) { ask(.deleteFolder(folder)) }
    }

    /// The Tabularium holds the dialogs: the panel closes and asks it.
    private func ask(_ a: LibAction) { close(); model.request = a }
}

/// The round glass menu button that opens the folder panel, for the Tabularium's bar and the note screens.
struct FolderPanelButton: View {
    @EnvironmentObject private var model: LibraryModel

    var body: some View {
        Button { withAnimation(.easeInOut(duration: 0.25)) { model.panelShown = true } } label: { MenuIcon(open: false).styGlassButton() }
            .buttonStyle(.plain).accessibilityLabel("Folders")
    }
}

/// The folder panel's arrow inside a note on a phone: the Android tablet's arrow (a honey-edged square of honey tint with a
/// chevron, LibraryScreen.kt), smaller, in the bottom right corner.
struct FolderArrowButton: View {
    @EnvironmentObject private var model: LibraryModel

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: 14, style: .continuous)
        Button { withAnimation(.easeInOut(duration: 0.25)) { model.panelShown = true } } label: {
            StyIcon(ic: .chevron, size: 22)
                .frame(width: 44, height: 44)
                .background(Sty.honeyTint, in: shape)
                .background(Sty.bg.opacity(0.7), in: shape)
                .overlay { shape.strokeBorder(Sty.honey, lineWidth: 2) }
                .styDepth(.card, in: shape)
        }
        .buttonStyle(.plain).accessibilityLabel("Folders")
    }
}
