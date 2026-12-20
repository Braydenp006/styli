// Untested: written on Linux from FolderPanel.kt; not compiled until it is built on a Mac.
import StyliKit
import SwiftUI

/// The tablet's folder panel (FolderPanel.kt), across the whole screen on a phone: the arrow in the bottom left corner
/// opens it from the Tabularium or from inside a note, to move about quickly, and the same arrow, pointing back, closes it.
/// Tap a folder to go there, a file to open it, the arrow to fold a folder without going there; hold a row for its menu
/// (in the Tabularium only, which holds the dialogs).
struct FolderPanel: View {
    @EnvironmentObject private var model: LibraryModel
    /// A note is open under the panel: rows have no menu.
    let inNote: Bool
    /// In the Tabularium's drawer (FolderDrawer), which moves it and its tab itself.
    var drawer = false
    let onFolder: (Folder?) -> Void // nil is the Tabularium itself
    let onFile: (NoteFile) -> Void
    @State private var dragX: CGFloat = 0
    @State private var dragging = false
    @State private var panelW: CGFloat = 420 // the panel's width, so a swipe carries it all the way off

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
        .background(GeometryReader { g in Color.clear.onAppear { panelW = g.size.width }.onChange(of: g.size.width) { _, w in panelW = w } })
        // Pulled out by a swipe from the Tabularium, it follows the finger until it is let go.
        .offset(x: drawer ? 0 : dragX - (model.panelShown ? 0 : max(0, panelW - (model.panelPeek ?? panelW))))
        .simultaneousGesture(
            DragGesture(minimumDistance: 16)
                .onChanged { g in
                    if !dragging {
                        guard g.translation.width < -12, abs(g.translation.width) > abs(g.translation.height) * 1.3 else { return }
                        dragging = true
                    }
                    dragX = min(0, g.translation.width)
                }
                .onEnded { g in
                    guard dragging else {
                        if dragX != 0 { withAnimation(styMotion(.spring(response: 0.3, dampingFraction: 0.85))) { dragX = 0 } }
                        return
                    }
                    dragging = false
                    if g.translation.width < -90 || g.predictedEndTranslation.width < -220 {
                        // Carried on off the edge from where the finger let go, then taken away with no second slide:
                        // closing with the transition from part way, then setting the offset back, was the bounce.
                        withAnimation(styMotion(.spring(response: 0.28, dampingFraction: 1))) { dragX = -(panelW + 40) } completion: {
                            var t = Transaction(); t.disablesAnimations = true
                            withTransaction(t) { model.panelShown = false }
                            dragX = 0
                        }
                    } else {
                        withAnimation(styMotion(.spring(response: 0.32, dampingFraction: 0.86))) { dragX = 0 }
                    }
                },
            including: drawer ? .subviews : .all // the drawer has its own swipe
        )
        .onAppear {
            // Whatever folder is open shows unfolded, with the ones above it.
            var f = ui.openFolder
            while let x = f { ui.expanded[ObjectIdentifier(x)] = true; f = x.parent }
        }
    }

    private func close() { withAnimation(styMotion(.spring(duration: 0.3))) { model.panelShown = false } }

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
                Button { withAnimation(styMotion(.snappy(duration: 0.2))) { ui.expanded[key] = !open; model.changed() } } label: {
                    StyIcon(ic: .chevron, color: Sty.inkMuted, size: 18).rotationEffect(.degrees(open ? 90 : 0))
                        .frame(width: StySize.touch, height: StySize.touch).contentShape(Rectangle())
                }
                .buttonStyle(.plain).disabled(!has).opacity(has ? 1 : 0)
                .accessibilityLabel(open ? "Fold \(folder.name)" : "Unfold \(folder.name)")
                FolderIcon(color: folder.color.map { Color(argb: $0) } ?? Sty.borderStrong).frame(width: 24, height: 19)
                Text(folder.name).font(StyType.body).foregroundStyle(here ? Sty.honeyText : Sty.ink).lineLimit(1).padding(.leading, StySize.space2)
                Spacer(minLength: 0)
                if folder.pinned { PinBadge(size: 18).padding(.trailing, StySize.space2) }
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
            if file.pinned { PinBadge(size: 18).padding(.trailing, StySize.space2) }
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

/// The folder panel's arrow, in the bottom left corner: the Android tablet's arrow (a honey-edged square of honey tint with
/// a chevron, LibraryScreen.kt). 60 points in the Tabularium, beside its other buttons; 44 inside a note on a phone. In the
/// panel itself it points back and closes it.
struct FolderArrowButton: View {
    @EnvironmentObject private var model: LibraryModel
    var size: CGFloat = 44
    var back = false
    var turned: Bool? = nil // the panel's arrow: which way the chevron points, turning the moment the panel is told to move
    var body: some View {
        Button { withAnimation(styMotion(.spring(duration: 0.3))) { model.panelShown = !back } } label: {
                let shape = RoundedRectangle(cornerRadius: size * 14 / 44, style: .continuous)
                StyIcon(ic: .chevron, size: size / 2).rotationEffect(.degrees(turned ?? back ? 180 : 0))
                    .frame(width: size, height: size)
                    .background(Sty.honeyTint, in: shape)
                    .background(Sty.bg.opacity(0.7), in: shape)
                    .overlay { shape.strokeBorder(Sty.honeyText, lineWidth: 2) }
                    .styDepth(.card, in: shape)
        }
        .buttonStyle(.plain).accessibilityLabel(back ? "Close the folders" : "Folders")
        // Where it sits on the screen, so the panel's arrow (PanelArrow) stands on exactly the same spot.
        .background {
            if !back {
                GeometryReader { g in
                    Color.clear
                        .onAppear { model.arrowFrames[size] = g.frame(in: .global) }
                        .onChange(of: g.frame(in: .global)) { _, r in model.arrowFrames[size] = r }
                }
            }
        }
    }
}

/// The open panel's arrow, pointing back. It is not part of the sliding panel: it stands exactly where the closed arrow was
/// (in the Tabularium, or in a note on a phone), so opening and closing the panel only turns the chevron round, and the
/// arrow itself never moves. Where that spot is not known yet, the left edge (the Tabularium's tab) or the bottom left corner.
struct PanelArrow: View {
    @EnvironmentObject private var model: LibraryModel
    let inNote: Bool
    let open: Bool

    var body: some View {
        let size: CGFloat = inNote ? 44 : 60
        GeometryReader { g in
            if let r = model.arrowFrames[size] {
                let me = g.frame(in: .global)
                FolderArrowButton(size: size, back: true, turned: open)
                    .position(x: r.midX - me.minX, y: r.midY - me.minY)
                    .transaction { $0.animation = nil } // never bounce vertically when arrowFrames settles on first tap
            } else {
                FolderArrowButton(size: size, back: true, turned: open)
                    .padding(.leading, inNote ? StySize.space3 : 0).padding(.bottom, inNote ? StySize.space4 : 0)
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: inNote ? .bottomLeading : .leading)
                    .transaction { $0.animation = nil }
            }
        }
        .ignoresSafeArea()
        .allowsHitTesting(open)
        // Closing, it turns round at once over the closed arrow's spot, then goes once the panel has slid away.
        .animation(open ? nil : .linear(duration: 0.01).delay(0.3)) { $0.opacity(open ? 1 : 0) } // only the fade waits, not the turn
    }
}

/// The folders, as a drawer (Brayden's folder tab), in the Tabularium and over an open Markdown note: shut, only the tab shows,
/// low on the screen at the left edge, with nothing else of the drawer in sight (Brayden, Dec 19). Drag the tab, or swipe in
/// from the screen's left edge, and the folders come out under the finger with the tab riding their right edge; let go past
/// half way and they open, short of it and they go away again. A tap on the tab opens or closes them; a swipe left on the
/// open folders, or a tap on the page beside them, closes them.
/// How far the folders are pulled out while a finger is on them: watched by the drawer alone, so a swipe moves only it.
final class DrawerPeek: ObservableObject {
    static let shared = DrawerPeek()
    @Published var x: CGFloat?
}

/// The folder list inside the drawer, kept from being rebuilt on every frame of a swipe: it changes with the library
/// itself (it watches the model), never with how far it is pulled.
private struct DrawerList: View, Equatable {
    let inNote: Bool
    let onFolder: (Folder?) -> Void
    let onFile: (NoteFile) -> Void
    static func == (a: Self, b: Self) -> Bool { a.inNote == b.inNote }
    var body: some View { FolderPanel(inNote: inNote, drawer: true, onFolder: onFolder, onFile: onFile) }
}

struct FolderDrawer: View {
    @EnvironmentObject private var model: LibraryModel
    @ObservedObject private var peek = DrawerPeek.shared
    var inNote = false
    let onFolder: (Folder?) -> Void
    let onFile: (NoteFile) -> Void
    static let rest: CGFloat = 0 // shut, none of the folders shows: only the tab
    static let edge: CGFloat = 24 // a swipe that starts this close to the screen's left edge pulls the folders out
    static let tabW: CGFloat = 30, tabH: CGFloat = 60 // the tab: raised like the Tabularium's buttons, fixed to the edge
    static let tabAt: CGFloat = 0.74 // how far down the page the tab sits
    @State private var dragFrom: CGFloat?

    var body: some View {
        GeometryReader { g in
            let w = max(0, g.size.width - Self.tabW - 16) // open, the tab still fits beside them
            let shown = min(w, max(Self.rest, peek.x ?? (model.panelShown ? w : Self.rest)))
            let turn = (shown - Self.rest) / max(1, w - Self.rest)
            ZStack(alignment: .topLeading) {
                if model.panelShown {
                    Color.clear.contentShape(Rectangle()).onTapGesture { set(false) }.accessibilityHidden(true)
                } else if inNote {
                    // Over a note nothing else hears the swipe in from the edge (the Tabularium's own page does), so a thin
                    // strip along the left edge does.
                    Color.clear.frame(width: Self.edge).contentShape(Rectangle())
                        .gesture(
                            DragGesture(minimumDistance: 12, coordinateSpace: .global)
                                .onChanged { v in
                                    guard dragFrom != nil || (v.translation.width > 8 && abs(v.translation.width) > abs(v.translation.height) * 1.3) else { return }
                                    if dragFrom == nil { dragFrom = Self.rest }
                                    follow(min(w, max(Self.rest, v.translation.width)))
                                }
                                .onEnded { v in end(v, w) }
                        )
                        .accessibilityHidden(true)
                }
                DrawerList(inNote: inNote, onFolder: onFolder, onFile: onFile).equatable()
                    .frame(width: w)
                    .allowsHitTesting(model.panelShown && peek.x == nil)
                    .accessibilityHidden(!model.panelShown)
                    .styDepth(.card, in: Rectangle())
                    .opacity(shown > 0 ? 1 : 0) // its shadow stays off the screen's edge while it is shut
                    .simultaneousGesture(
                        DragGesture(minimumDistance: 16, coordinateSpace: .global)
                            .onChanged { v in
                                guard model.panelShown || dragFrom != nil else { return }
                                if dragFrom == nil {
                                    guard v.translation.width < -12, abs(v.translation.width) > abs(v.translation.height) * 1.3 else { return }
                                    dragFrom = w
                                }
                                follow(min(w, w + v.translation.width))
                            }
                            .onEnded { v in end(v, w) }
                    )
                    .overlay(alignment: .topTrailing) {
                        tab(turn: turn)
                            .offset(x: 44, y: g.size.height * Self.tabAt - Self.tabH / 2) // the tab sits on the drawer's edge (the screen's, shut), at the left of its 44 point touch target
                            .gesture(
                                DragGesture(minimumDistance: 4, coordinateSpace: .global)
                                    .onChanged { v in
                                        if dragFrom == nil { dragFrom = shown }
                                        follow(min(w, max(Self.rest, (dragFrom ?? shown) + v.translation.width)))
                                    }
                                    .onEnded { v in end(v, w) }
                            )
                    }
                    .offset(x: shown - w)
            }
        }
    }

    private func tab(turn: CGFloat) -> some View {
        // As Brayden asked (Dec 20): a tab on the side of the screen, raised like the plus and menu buttons, square where it
        // meets the edge and rounded on its free side.
        StyIcon(ic: .chevron, size: 16).rotationEffect(.degrees(180 * turn))
            .frame(width: Self.tabW, height: Self.tabH)
            .stySoft(in: StyShape.edgeTab, fill: Sty.raise, edge: Sty.borderStrong, sunk: false)
            .frame(width: 44, height: Self.tabH, alignment: .leading) // a touch target wider than the tab
            .contentShape(Rectangle())
            .onTapGesture { set(!model.panelShown) }
            .accessibilityElement()
            .accessibilityLabel(model.panelShown ? "Close the folders" : "Folders")
            .accessibilityAddTraits(.isButton)
            .accessibilityAction { set(!model.panelShown) }
    }

    private func follow(_ x: CGFloat) {
        var t = Transaction(); t.disablesAnimations = true
        withTransaction(t) { model.panelPeek = x }
    }

    private func end(_ v: DragGesture.Value, _ w: CGFloat) {
        guard let from = dragFrom else { return }
        dragFrom = nil
        let landing = from + v.predictedEndTranslation.width
        set(landing > w / 2)
    }

    private func set(_ open: Bool) {
        withAnimation(styMotion(.spring(response: 0.32, dampingFraction: 0.88))) { model.panelShown = open; model.panelPeek = nil }
    }
}
