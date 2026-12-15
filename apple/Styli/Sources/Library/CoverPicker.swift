// Untested: written on Linux from CoverUi.kt; not compiled until it is built on a Mac.
import StyliKit
import SwiftUI
import UIKit

/// A small picture of a cover page, drawn by an off-screen canvas (a cover is white paper, light, whatever the theme).
@MainActor
struct CoverThumb: View {
    let page: PageModel
    let width: CGFloat

    @State private var picture: UIImage?

    init(page: PageModel, width: CGFloat = 96) {
        self.page = page
        self.width = width
    }

    private static let aspect = CGFloat(CoverPage.WIDTH) / CGFloat(CoverPage.HEIGHT)

    var body: some View {
        Color.white
            .aspectRatio(Self.aspect, contentMode: .fit)
            .frame(width: width)
            .overlay { if let picture { Image(uiImage: picture).resizable().scaledToFill() } }
            .clipShape(StyShape.md)
            .overlay { StyShape.md.stroke(Sty.border, lineWidth: 1) }
            .onAppear { draw() }
            .onChange(of: page.revision) { _ in draw() }
    }

    private func draw() { picture = PagePicture.make(page, width: width * 2) }
}

/// The cover menu of one note: its own cover (edit it, or go back to the first page), the saved designs (tap one to use it;
/// hold it to rename or delete it), and a button for a new cover. Using a design copies it into the note, so the two are
/// separate afterwards.
@MainActor
struct CoverPicker: View {
    let file: NoteFile
    let c: CoverControls
    let onDismiss: () -> Void

    @State private var shown = false
    @State private var templates: [CoverTemplate] = []
    @State private var renameOpen = false
    @State private var renameTarget: CoverTemplate?
    @State private var name = ""
    @State private var problem: String?

    private static let tile: CGFloat = 96
    private static let aspect = CGFloat(CoverPage.WIDTH) / CGFloat(CoverPage.HEIGHT)

    var body: some View {
        Color.clear
            .styDialog(isPresented: $shown) { card }
            .onAppear {
                templates = c.shelf.templates
                shown = true
            }
            .onChange(of: shown) { if !$0 { onDismiss() } }
    }

    private var card: some View {
        DialogCard(title: "Cover of \(file.name)", onDismiss: close) {
            Text(file.cover == nil ? "Now showing: the first page." : "Now showing: its own cover.")
                .font(StyType.small).foregroundStyle(Sty.inkMuted)
            Text("Your cover designs").font(StyType.caption).foregroundStyle(Sty.inkMuted)
            FlowLayout(spacing: StySize.space3, lineSpacing: StySize.space3) {
                // The button for a new cover comes first, so it is always in the same place.
                newTile
                ForEach(Array(templates.enumerated()), id: \.offset) { _, t in tile(t) }
            }
            if templates.isEmpty {
                Text("Make a cover with New cover, then Save as template in the editor, and it shows up here.")
                    .font(StyType.small).foregroundStyle(Sty.inkMuted).fixedSize(horizontal: false, vertical: true)
            }
            if let problem {
                Text(problem).font(StyType.small).foregroundStyle(Sty.danger)
                    .multilineTextAlignment(.center).fixedSize(horizontal: false, vertical: true)
            }
        } buttons: {
            if file.cover != nil {
                Button("Edit this cover") { close(); c.edit(file) }.buttonStyle(StyButtonStyle())
                Button("Use the first page") { takeOff() }.buttonStyle(StyButtonStyle())
            }
            Button("Close") { close() }.buttonStyle(StyButtonStyle())
        }
        .alert("Rename cover design", isPresented: $renameOpen) {
            TextField("Name", text: $name).textInputAutocapitalization(.words)
            Button("Cancel", role: .cancel) { renameTarget = nil }
            Button("Save") { rename() }.disabled(name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
        }
    }

    private var newTile: some View {
        Button(action: newCover) {
            VStack(spacing: 0) {
                StyShape.md.stroke(Sty.honeyText, lineWidth: 1)
                    .aspectRatio(Self.aspect, contentMode: .fit)
                    .frame(width: Self.tile)
                    .overlay { Text("+").font(StyType.title).foregroundStyle(Sty.honey) }
                Text("New cover").font(StyType.caption).foregroundStyle(Sty.ink).padding(.top, StySize.space1)
            }
            .frame(width: Self.tile)
        }
        .buttonStyle(.plain)
    }

    private func tile(_ t: CoverTemplate) -> some View {
        Button { use(t) } label: {
            VStack(spacing: 0) {
                CoverThumb(page: t.page, width: Self.tile)
                Text(t.name).font(StyType.caption).foregroundStyle(Sty.ink)
                    .multilineTextAlignment(.center).lineLimit(2).padding(.top, StySize.space1)
            }
            .frame(width: Self.tile)
        }
        .buttonStyle(.plain)
        .contextMenu {
            Button("Rename") {
                renameTarget = t
                name = t.name
                renameOpen = true
            }
            // Takes the design off the shelf only; the note that uses it keeps its own copy.
            Button("Delete this design", role: .destructive) { delete(t) }
        }
    }

    private func attempt(_ what: String, _ block: () throws -> Void) {
        do {
            try block()
            problem = nil
        } catch {
            problem = "Could not \(what): \(error.localizedDescription)"
        }
    }

    private func newCover() {
        attempt("make the cover") { try c.vault.writeCover(file, CoverPage.blank()) }
        close()
        if file.cover != nil { c.edit(file) }
    }

    private func use(_ t: CoverTemplate) {
        attempt("use the cover") { try c.vault.writeCover(file, CoverPage.copy(t.page)) }
        close()
    }

    private func takeOff() {
        attempt("take the cover off") { try c.vault.removeCover(file) }
        close()
    }

    private func rename() {
        guard let t = renameTarget else { return }
        attempt("rename the cover design") {
            c.shelf.rename(t, name)
            try c.vault.saveCovers(c.shelf)
        }
        renameTarget = nil
        templates = c.shelf.templates
    }

    private func delete(_ t: CoverTemplate) {
        attempt("delete the cover design") {
            c.shelf.remove(t)
            try c.vault.saveCovers(c.shelf)
        }
        templates = c.shelf.templates
    }

    private func close() { shown = false }
}
