// Untested: written on Linux from ClashScreen.kt; not compiled until it is built on a Mac.
import StyliKit
import Stylicore
import SwiftUI

private let PICTURE_PT: CGFloat = 700 // ClashScreen.kt's 1400 px, as points on a 2x screen

/// Settles the conflicts of `note`, one page at a time, from pictures of both versions. The note is not open: the core makes
/// the change, and only if the two are still what was shown here (see core/mobile/clash.go).
struct ClashView: View {
    let note: NoteFile
    let onClose: () -> Void
    @EnvironmentObject private var model: LibraryModel
    @EnvironmentObject private var core: CoreBridge
    @State private var round = 0 // goes up to look again
    @State private var found: Clashes?
    @State private var total = 0
    @State private var error: String?
    @State private var mine: UIImage? // the device's
    @State private var theirs: UIImage? // the atrium's
    @State private var merged: UIImage?
    @State private var drawn: Clash? // what the pictures are of; nothing can be chosen before they show
    @State private var busy = false
    @State private var sure: Clash?

    var body: some View {
        let c = found?.list.first
        VStack(alignment: .leading, spacing: StySize.space4) {
            HStack(spacing: StySize.space3) {
                Button(action: onClose) { StyIcon(ic: .chevron).rotationEffect(.degrees(180)).frame(width: StySize.touch, height: StySize.touch) }
                    .buttonStyle(.plain).accessibilityLabel("Back")
                Text(note.name).font(StyType.heading).foregroundStyle(Sty.ink).lineLimit(1).frame(maxWidth: .infinity, alignment: .leading)
                if let got = found, c != nil, total > 1 {
                    Text("Conflict \(total - got.list.count + 1) of \(total)").font(StyType.caption).foregroundStyle(Sty.ink)
                        .padding(.horizontal, StySize.space3).padding(.vertical, StySize.space1).background(Sty.honeyTint, in: StyShape.md)
                }
            }
            if let error {
                centred {
                    Text("The conflicts could not be shown: \(error)").foregroundStyle(Sty.ink)
                    Button("Try again") { round += 1 }.buttonStyle(StyButtonStyle())
                }
            } else if let got = found {
                if let c {
                    if drawn != c {
                        centred { Text("Drawing…").foregroundStyle(Sty.inkMuted) }
                    } else {
                        ScrollView { versions(got, c).frame(maxWidth: .infinity, alignment: .leading) }
                    }
                } else {
                    centred {
                        Text("A picture or a PDF was changed on two devices. Both are kept in the note's folder.").foregroundStyle(Sty.ink)
                        Button("Mark as settled") { act { try $0.markSettled(got.id) } }.buttonStyle(StyButtonStyle(primary: true)).disabled(busy)
                    }
                }
            } else {
                centred { Text("Looking…").foregroundStyle(Sty.inkMuted) }
            }
        }
        .font(StyType.body)
        .padding(StySize.space5)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(Sty.bg.ignoresSafeArea())
        .task(id: round) { await look() }
        .sheet(item: Binding(get: { sure.map(SureClash.init) }, set: { if $0 == nil { sure = nil } })) { s in
            DialogCard(title: "Delete this page everywhere?", onDismiss: { sure = nil }) {
                Text("It is removed from the note on this device, the atrium and your other devices. Its file is put aside in the note's folder.").foregroundStyle(Sty.ink)
            } buttons: {
                Button("Cancel") { sure = nil }.buttonStyle(StyButtonStyle())
                Button("Delete everywhere") { sure = nil; choose(s.clash, "delete") }.buttonStyle(DangerButtonStyle())
            }
            .presentationDetents([.medium])
        }
    }

    @ViewBuilder private func versions(_ got: Clashes, _ c: Clash) -> some View {
        let choices = c.choices()
        let atriumChoice = choices.first { $0.0 == "atrium" }
        let deviceChoice = choices.first { $0.0 == "device" }
        let pairCards = c.hasPage && atriumChoice != nil && deviceChoice != nil
        let primaryChoice = choices.contains { $0.0 == "both" } ? "both" : choices.contains { $0.0 == "merge" } ? "merge" : nil
        let rowChoices = pairCards ? choices.filter { $0.0 != "atrium" && $0.0 != "device" } : choices
        VStack(alignment: .leading, spacing: StySize.space4) {
            // shortcut: the page's number needs NoteFile.pageNames, internal to StyliKit, so the text says "a page" (what(nil)).
            Text(c.what(nil)).foregroundStyle(Sty.ink)
            HStack(alignment: .top, spacing: StySize.space4) {
                if c.hasPage {
                    Shot(label: c.deleted ? "As it is now" : "The atrium's", image: theirs) {
                        if pairCards, let a = atriumChoice { Button(a.1) { pick(c, "atrium") }.buttonStyle(StyButtonStyle()).disabled(!can("atrium")).frame(maxWidth: .infinity) }
                    }
                }
                Shot(label: c.deleted ? "When it was deleted, or before" : "The device's", image: mine) {
                    if pairCards, let d = deviceChoice { Button(d.1) { pick(c, "device") }.buttonStyle(StyButtonStyle()).disabled(!can("device")).frame(maxWidth: .infinity) }
                }
            }
            if merged != nil {
                Shot(label: "Merged together", image: merged) { EmptyView() }.containerRelativeFrame(.horizontal) { w, _ in w / 2 }
            }
            if !rowChoices.isEmpty {
                FlowLayout(spacing: StySize.space2, lineSpacing: StySize.space2) {
                    ForEach(rowChoices.indices, id: \.self) { i in
                        let (choice, label) = rowChoices[i]
                        if choice == primaryChoice {
                            Button(label) { pick(c, choice) }.buttonStyle(StyButtonStyle(primary: true)).disabled(!can(choice))
                        } else {
                            Button(label) { pick(c, choice) }.buttonStyle(StyButtonStyle()).foregroundStyle(choice == "delete" ? Sty.danger : Sty.ink).disabled(!can(choice))
                        }
                    }
                }
            }
            Text("A version you do not keep is put aside in the note's folder on every device, not erased.")
                .font(StyType.small).foregroundStyle(Sty.inkMuted).styCard(padding: StySize.space4)
        }
    }

    private func centred<C: View>(@ViewBuilder _ content: () -> C) -> some View {
        ScrollView {
            VStack(spacing: StySize.space5) { content() }.multilineTextAlignment(.center).padding(StySize.space6).frame(maxWidth: .infinity)
        }
        .frame(maxHeight: .infinity)
    }

    /// A version that cannot be drawn cannot be read: it is never made the page.
    private func can(_ choice: String) -> Bool { !busy && !(["device", "both"].contains(choice) && mine == nil) && !(choice == "merge" && merged == nil) }

    private func pick(_ c: Clash, _ choice: String) { if choice == "delete" { sure = c } else { choose(c, choice) } }

    private func choose(_ c: Clash, _ choice: String) {
        guard let id = found?.id else { return }
        act { try $0.settleClash(id, copyName: c.copy, copyVersion: c.copyVersion, page: c.page, pageVersion: c.pageVersion, choice: choice) }
    }

    /// The note's path inside the notes folder, with slashes, or nil if it is not there.
    private func rel() -> String? {
        guard let d = LibraryModel.disk(note), let root = model.root else { return nil }
        let r = root.standardizedFileURL.path, p = d.standardizedFileURL.path
        return p.hasPrefix(r + "/") ? String(p.dropFirst(r.count + 1)) : nil
    }

    private func look() async {
        drawn = nil; mine = nil; theirs = nil; merged = nil; error = nil
        do {
            guard let at = rel(), let dir = LibraryModel.disk(note) else { throw NSError(domain: "styli", code: 3, userInfo: [NSLocalizedDescriptionKey: "the note is not there any more"]) }
            let got = try Clashes.parse(try await core.call { try $0.clashesJSON(at) })
            found = got
            total = max(total, got.list.count)
            if got.list.isEmpty && !got.flagged { model.notice = "\"\(note.name)\" is settled"; onClose(); return }
            guard let c = got.list.first else { return }
            if c.hasPage { theirs = await picture { try Data(contentsOf: dir.appendingPathComponent(c.page)) } }
            mine = await picture { try Data(contentsOf: dir.appendingPathComponent(c.copy)) }
            if c.canMerge {
                let id = got.id
                merged = await picture { try await core.call { try $0.mergedPage(id, copyName: c.copy, copyVersion: c.copyVersion, page: c.page, pageVersion: c.pageVersion) } }
            }
            drawn = c
        } catch {
            self.error = Self.why(error, "it could not be read")
        }
    }

    /// A page's log as a picture, drawn as the covers are; nil if it cannot be read. Reading is done off the main thread.
    private func picture(_ read: @escaping () async throws -> Data) async -> UIImage? {
        guard let data = try? await read() else { return nil }
        guard let page = try? await Task.detached(operation: { try InkLogReader.read(data).page }).value else { return nil }
        return PagePicture.make(page, width: PICTURE_PT)
    }

    /// Does `what` with the core, with rescans kept out, and looks again. It is not cut short if the screen goes away.
    private func act(_ what: @escaping (MobileCore) throws -> Void) {
        if busy { return }
        busy = true
        model.lib?.store?.saveAll() // the core is not given a note that is not wholly on disk
        let lock = model.ui.disk
        Task { @MainActor in
            var why: String?
            do { try await core.call { c in lock.lock(); defer { lock.unlock() }; try what(c) } } catch { why = Self.why(error, "the sync core refused") }
            if let why { model.notice = "Nothing was changed: \(why)" }
            core.coreDidChange() // the library follows what the core did
            busy = false; round += 1
        }
    }

    private static func why(_ e: Error, _ fallback: String) -> String {
        let m = LibraryModel.message(e)
        return m.isEmpty ? fallback : m
    }
}

/// `sure` as a sheet item.
private struct SureClash: Identifiable {
    let clash: Clash
    var id: Int { clash.hashValue }
}

/// One version of the page inside a surface card, with an optional full-width action directly below.
private struct Shot<Action: View>: View {
    let label: String
    let image: UIImage?
    @ViewBuilder let action: () -> Action

    var body: some View {
        VStack(spacing: StySize.space3) {
            VStack(alignment: .leading, spacing: StySize.space3) {
                Text(label).font(StyType.bodyStrong).foregroundStyle(Sty.ink)
                if let image {
                    Image(uiImage: image).resizable().aspectRatio(contentMode: .fit).clipShape(StyShape.md).accessibilityLabel(label)
                } else {
                    Text("This version cannot be shown.").foregroundStyle(Sty.danger)
                }
            }
            .styCard(padding: StySize.space4)
            action()
        }
        .frame(maxWidth: .infinity)
    }
}
