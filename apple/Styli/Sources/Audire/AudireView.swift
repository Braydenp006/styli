// UNTESTED: written on Linux, never compiled or run. Check it the first time it is built on a Mac.

import AVFoundation
import StyliKit
import SwiftUI
import UIKit
import UniformTypeIdentifiers

/// The Audire section on the iPad and iPhone (DESIGN.md, Audire), as android/.../AudireScreen.kt: Record, the recordings in
/// every note, and one note's recordings with the player, the transcript (a tap plays from that line), the speakers and
/// Fill out. Apple's speech recognizer comes with the system, so there is no speech model to download here.
struct AudireView: View {
    @EnvironmentObject private var core: CoreBridge
    @Environment(\.statusColumn) private var statusColumn
    @EnvironmentObject private var model: LibraryModel
    @Environment(\.tourFeed) private var tour // the first-run tour's sample recordings, shown in place of this device's
    @EnvironmentObject private var folder: NotesFolder
    @ObservedObject private var rec = AudireRecorder.shared
    @Environment(\.horizontalSizeClass) private var width
    @State private var list: [AudireListed]?
    @State private var tapOnly = false
    @State private var templates: [String] = [] // what a spoken note can be written as, the person's own first
    @State private var speakAs = "" // the template the next spoken note is written in; "" lets the AI pick
    @State private var noticeSeen = true
    @State private var notice = false
    @State private var error: String?
    @State private var showing: String? // the note whose recordings show
    @State private var opening: LocalNote?
    @State private var folders: [String] = [] // "Audire/Work": folders inside the Audire folder
    @State private var inFolder: String? // the folder whose recordings show; nil is the root Audire folder
    @State private var audireOpen = false // only the root Audire folder shows by default; subfolders open accordion-style
    @State private var unfolded: Set<String> = [] // folders inside Audire whose own folders show
    @State private var naming: String? // New folder: the folder it goes in ("Audire" for the top)
    @State private var colouring: String? // the folder whose colour is being picked
    @State private var moving: AudireListed?
    @State private var deleting: AudireListed?
    @State private var dropOver: String? // the folder a dragged recording is over
    @State private var selecting = false // Select: taps pick recordings instead of opening them
    @State private var picked: Set<String> = [] // the notes picked while selecting
    @State private var deletingPicked = false
    /// What Import audio files offers: every sound, and Ogg by its names, which the system doesn't count as sound everywhere.
    private static let sounds = [UTType.audio] + ["opus", "ogg", "oga"].compactMap { UTType(filenameExtension: $0) }
    @State private var importing = false // the file picker of Import audio files shows
    @State private var drop: Drop? // the drop-down of the page's own that shows, if any

    /// The three drop-downs the page draws itself, as the Tabularium's: its own card over the page, not the system's menu.
    private enum Drop: Hashable { case add, sort, template }

    /// Where each drop-down's button is, so its card opens under it.
    private struct DropAnchor: PreferenceKey {
        static let defaultValue: [Drop: Anchor<CGRect>] = [:]
        static func reduce(value: inout [Drop: Anchor<CGRect>], nextValue: () -> [Drop: Anchor<CGRect>]) {
            value.merge(nextValue()) { _, newer in newer }
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space4) {
            if let id = showing {
                AudireNoteView(id: id, onBack: { showing = nil }, onOpen: open)
            } else if nothingYet {
                // Nothing recorded yet: Brayden's empty Audire, its Record Audio starting a recording as Record does.
                speakRow
                HStack {
                    Spacer(minLength: 0)
                    Button("Import audio files") { importing = true }.buttonStyle(StyButtonStyle()).disabled(core.api == nil)
                    HelpButton(section: .audire)
                }
                EmptyPage(kind: .audire) { record() }
            } else {
                header
                listView
            }
        }
        .padding(.horizontal, width == .compact ? StySize.space3 : StySize.space6)
        .padding(.top, StySize.space2)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(Sty.bg.ignoresSafeArea())
        .overlay(alignment: .bottomTrailing) { micButton }
        .overlayPreferenceValue(DropAnchor.self) { a in
            GeometryReader { g in
                if let d = drop, let b = a[d] { dropCard(d, g[b], g.size) }
            }
        }
        .onAppear { rec.makingForShots() }
        .fileImporter(isPresented: $importing, allowedContentTypes: Self.sounds, allowsMultipleSelection: true) { result in
            switch result {
            case .success(let urls): rec.importFiles(urls, into: inFolder, core)
            case .failure(let e): model.notice = whyText(e, "The files couldn't be opened")
            }
        }
        .task(id: "\(rec.changes)-\(core.api != nil)-\(tour != nil)") {
            while !Task.isCancelled { await read(); try? await Task.sleep(for: .seconds(4)) }
        }
        .alert("Let people know you're recording", isPresented: $notice) {
            Button("Record") { rec.showStarting(); Task { _ = try? await core.call { try $0.audireNoticeSeen() }; noticeSeen = true; await rec.start(core, into: inFolder) } }
            Button("Copy a line for the chat") { UIPasteboard.general.string = Audire.chatLine; model.notice = "Copied: \(Audire.chatLine)" }
            Button("Cancel", role: .cancel) {}
        } message: {
            Text("Recording people may need their permission, and the rules differ by place: in some, everyone in the conversation has to agree. Styli keeps your recordings on your own devices.")
        }
        .overlay {
            if let r = moving {
                audireMoveDialog(r)
            } else if let parent = naming {
                NewFolderDialog(onDismiss: { naming = nil }) { name, color in makeFolder(parent, name, color) }
            } else if let f = colouring {
                DialogCard(title: "Colour for \"\(Audire.folderName(f))\"", onDismiss: { colouring = nil }) {
                    Swatches(chosen: libFolder(f)?.color) { c in
                        colouring = nil
                        if let lf = libFolder(f) { lf.color = c; model.changed() }
                    }
                } buttons: { Button("Cancel") { colouring = nil }.buttonStyle(StyButtonStyle()) }
            }
        }
        .alert("Delete \"\(deleting?.title ?? "")\" everywhere?", isPresented: Binding(get: { deleting != nil }, set: { if !$0 { deleting = nil } }), presenting: deleting) { r in
            Button("Delete everywhere", role: .destructive) { delete(r) }
            Button("Cancel", role: .cancel) {}
        } message: { _ in
            Text("The note, its audio and its transcript go to the trash on this device and, when they sync, on the atrium and your other devices. You can bring them back from the trash.")
        }
        .alert(picked.count == 1 ? "Delete 1 recording everywhere?" : "Delete \(picked.count) recordings everywhere?", isPresented: $deletingPicked) {
            Button("Delete everywhere", role: .destructive) { deletePicked() }
            Button("Cancel", role: .cancel) {}
        } message: {
            Text("The notes, their audio and their transcripts go to the trash on this device and, when they sync, on the atrium and your other devices. You can bring them back from the trash.")
        }
        .onChange(of: showing) { _, id in if id != nil { drop = nil } } // a note's recordings take the page: the card goes
        .onChange(of: inFolder) { _, _ in picked = [] } // only what shows can be picked
        .opensNote($opening, root: folder.url, core: core)
    }

    /// Record, from the header or the empty page: the one-time notice first, then the recording.
    private func record() {
        guard rec.note == nil, !rec.starting, core.api != nil else { return }
        if noticeSeen { rec.showStarting(); Task { await rec.start(core, into: inFolder) } } else { notice = true }
    }

    /// Nothing recorded yet and nothing to show: the page speaks its own invitation, and Record is not over it.
    private var nothingYet: Bool {
        guard let l = list else { return false }
        return l.isEmpty && folders.isEmpty && rec.finishing.isEmpty && tour == nil && error == nil
    }

    /// Open a drop-down, or close it when it already shows, as the Tabularium's buttons do.
    private func toggle(_ d: Drop) {
        withAnimation(styMotion(.spring(duration: 0.25))) { drop = drop == d ? nil : d }
    }

    /// One of the page's drop-downs, its card under its button: a row closes the card first, then does its thing.
    @ViewBuilder private func dropCard(_ d: Drop, _ btn: CGRect, _ size: CGSize) -> some View {
        let close: () -> Void = { withAnimation(styMotion(.spring(duration: 0.25))) { drop = nil } }
        StyPopout(btn: btn, size: size, close: close) {
            switch d {
            case .add:
                StyPopoutRow(text: inFolder == nil ? "New folder" : "New folder in \(Audire.folderName(inFolder!))", enabled: core.api != nil) {
                    close()
                    naming = inFolder ?? "Audire"
                }
                StyPopoutRow(text: "Import audio files", enabled: core.api != nil) {
                    close()
                    importing = true
                }
            case .sort:
                ForEach(Self.sorts.indices, id: \.self) { i in
                    StyPopoutRow(text: Self.sorts[i], on: sortBy == i) {
                        close()
                        sortBy = i
                    }
                }
            case .template:
                StyPopoutRow(text: "Any template", on: speakAs.isEmpty) {
                    close()
                    speakAs = ""
                }
                ForEach(templates, id: \.self) { t in
                    StyPopoutRow(text: t, on: speakAs == t) {
                        close()
                        speakAs = t
                    }
                }
            }
        }
    }

    /// Record, over the list's bottom right corner: the honey button, as the Tabularium's add button.
    @ViewBuilder private var micButton: some View {
        if showing == nil, !selecting, !nothingYet, (rec.note == nil && !rec.starting) || tour != nil {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                record()
            } label: {
                Image(systemName: "mic.fill").font(.system(size: 24, weight: .medium)).foregroundStyle(Sty.onHoney).styHoneyFab()
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Record")
            .tourTarget("audire.record")
            .disabled(core.api == nil && tour == nil)
            .opacity(core.api == nil && tour == nil ? 0.5 : 1)
            .padding(.trailing, width == .compact ? cornerMargin(statusColumn) : StySize.space6)
            .padding(.bottom, cornerMargin(statusColumn))
        }
    }

    /// The small pill the list's row buttons wear: the sort and Select, and Select all and Done while selecting.
    private func pill(_ label: some View, doing act: @escaping () -> Void) -> some View {
        Button(action: act) {
            label
                .font(StyType.ui)
                .foregroundStyle(Sty.ink)
                .lineLimit(1)
                .padding(.horizontal, StySize.space3)
                .frame(minHeight: 34)
                .stySoft(in: StyShape.md, fill: Sty.raise, edge: Sty.borderStrong, sunk: false)
                .contentShape(StyShape.md)
        }
        .buttonStyle(.plain)
    }

    /// Select needs something to pick: the API, no tour, and a recording on the page.
    private var canSelect: Bool { core.api != nil && tour == nil && !(list ?? []).isEmpty }

    /// What Select all picks: the recordings showing that can be picked.
    private var pickableNow: [String] { shownNow.filter(pickable).map(\.note) }

    /// Every pickable recording is picked: Select all then clears them.
    private var allPicked: Bool {
        let c = pickableNow
        return !c.isEmpty && c.allSatisfy(picked.contains)
    }

    /// Speak a note: a new note every time, written up from what is said. No notice about recording people: it is the
    /// person's own words. The template beside it is for the next one only; Any lets the AI pick.
    private var speakRow: some View {
        HStack(spacing: StySize.space2) {
            Button {
                let t = speakAs
                speakAs = ""
                rec.showStarting()
                Task { await rec.start(core, into: inFolder, speak: Spoken(template: t)) }
            } label: { Label("Speak a note", systemImage: "mic").frame(maxWidth: .infinity) }
                .buttonStyle(StyButtonStyle())
                .disabled(rec.note != nil || rec.starting || core.api == nil || tour != nil)
            Button { toggle(.template) } label: {
                HStack(spacing: 6) {
                    Text(speakAs.isEmpty ? "Any template" : speakAs).font(StyType.ui).foregroundStyle(Sty.ink).lineLimit(1)
                    Image(systemName: "arrowtriangle.down.fill").font(.system(size: 8)).foregroundStyle(Sty.inkMuted)
                        .rotationEffect(.degrees(drop == .template ? 180 : 0))
                }
                .padding(.horizontal, StySize.space3)
                .frame(minHeight: StySize.touch)
                .stySoft(in: StyShape.md, fill: Sty.raise, edge: Sty.borderStrong, sunk: false)
                .contentShape(StyShape.md)
            }
            .buttonStyle(.plain)
            .anchorPreference(key: DropAnchor.self, value: .bounds) { [.template: $0] }
            .accessibilityLabel("Write it as, \(speakAs.isEmpty ? "any template" : speakAs)")
        }
    }

    /// The recordings showing now (the open folder's), which Select can pick from.
    private var shownNow: [AudireListed] {
        sorted((list ?? []).filter { Audire.folderOf($0, folders) == (inFolder ?? "") })
    }

    /// A recording still being made can't be picked: it is not saved yet.
    private func pickable(_ r: AudireListed) -> Bool { r.note != rec.note }

    private func endSelecting() {
        withAnimation(styMotion(.snappy(duration: 0.2))) { selecting = false; picked = [] }
    }

    /// Deletes every picked recording everywhere, one after another, through the same call as a single delete. They leave
    /// the page at once (the snappy rule: the list believes it, the work catches up in the background); the notice after says
    /// what actually happened, and the reread sets the list straight if something refused.
    private func deletePicked() {
        let ids = shownNow.filter { picked.contains($0.note) && pickable($0) }.map(\.note)
        endSelecting()
        guard !ids.isEmpty else { return }
        withAnimation(styMotion(.snappy(duration: 0.2))) {
            list = (list ?? []).filter { !ids.contains($0.note) }
        }
        Task {
            var done = 0
            var why: String?
            for id in ids {
                do { try await core.call { try $0.deleteEverywhere(id) }; done += 1 } catch { why = whyText(error, "they couldn't be deleted") }
            }
            if done > 0 { core.coreDidChange() }
            await read()
            if let why {
                model.notice = "\(ids.count - done) of \(ids.count) recordings couldn't be deleted: \(why)"
            } else {
                model.notice = done == 1 ? "1 recording went to the trash." : "\(done) recordings went to the trash."
            }
        }
    }

    /// While selecting: how many are picked (the buttons for it are in the header's row).
    private var selectionNote: some View {
        Text(picked.isEmpty ? "Tap recordings to select them" : picked.count == 1 ? "1 recording selected" : "\(picked.count) recordings selected")
            .font(StyType.small).foregroundStyle(Sty.inkMuted)
            .transition(.opacity)
    }

    /// The Tabularium's Move dialog, its tree starting at the Audire folder.
    @ViewBuilder private func audireMoveDialog(_ r: AudireListed) -> some View {
        if let lib = model.lib, let top = libFolder("Audire") {
            MoveDialog(lib: lib, exclude: nil, top: top, topName: "Audire", onDismiss: { moving = nil }) { f in
                move(r, lib.path(f).joined(separator: "/"))
            }
        } else {
            Color.clear.onAppear { moving = nil; model.notice = "The Audire folder isn't ready yet. Try again in a moment." }
        }
    }

    /// The Tabularium's folder at [path] ("Audire/Work"), which holds its colour; nil until the library has read it.
    private func libFolder(_ path: String) -> Folder? {
        var f = model.lib?.root
        for n in path.split(separator: "/") { f = f?.folders.first { $0.name == n } }
        return f
    }

    /// New folder inside [parent], through the Tabularium's library (which keeps its colour) when it is there.
    private func makeFolder(_ parent: String, _ name: String, _ color: UInt32?) {
        let siblings = Audire.children(parent, folders).map { Audire.folderName($0) }
        if Library.taken(name, siblings) { model.notice = "\"\(name.trimmingCharacters(in: .whitespaces))\" already exists here. Try another name."; return }
        naming = nil
        if parent != "Audire" { unfolded.insert(parent) } else { audireOpen = true }
        if let lib = model.lib {
            model.attempt("make the folder") { try lib.newFolder(name, color, parent: try lib.folderAtPath(parent)) }
            Task { await read() }
            return
        }
        Task {
            do { _ = try await core.call { try $0.makeAudireFolder(parent, name: name) }; await read() } catch { model.notice = whyText(error, "That folder couldn't be made") }
        }
    }

    private func move(_ r: AudireListed, _ to: String) {
        moving = nil
        let prev = Audire.folderOf(r, folders)
        let fromFolder = prev.isEmpty ? "Audire" : prev
        let toLabel = to == "Audire" ? "Audire" : Audire.folderName(to)
        Task {
            do {
                _ = try await core.call { try $0.moveNote(r.note, folder: to) }
                core.coreDidChange()
                await read()
                model.say("\"\(r.title)\" moved to \(toLabel).") {
                    Task {
                        do {
                            _ = try await core.call { try $0.moveNote(r.note, folder: fromFolder) }
                            core.coreDidChange()
                            await read()
                        } catch {
                            model.notice = whyText(error, "Could not undo move")
                        }
                    }
                }
            } catch {
                model.notice = whyText(error, "That recording couldn't be moved")
            }
        }
    }

    private func delete(_ r: AudireListed) {
        deleting = nil
        Task {
            do { try await core.call { try $0.deleteEverywhere(r.note) }; core.coreDidChange(); await read() } catch { model.notice = whyText(error, "That recording couldn't be deleted") }
        }
    }

    private func open(_ path: String) {
        drop = nil
        guard let root = folder.url else { return }
        let url = root.appendingPathComponent(path)
        opening = LocalNote(rel: path, url: url, name: url.deletingPathExtension().lastPathComponent, modified: Date())
    }

    private func read() async {
        // CI's screenshot of one note's recordings (-styliAudireOpen YES): a made-up note, as AudireNoteView.sampleNote makes.
        if UserDefaults.standard.bool(forKey: "styliAudireOpen"), showing == nil { showing = "__sample__" }
        if let tour, let got = try? Audire.parseList(tour.audire) {
            list = got.0; tapOnly = got.1.tapOnly; folders = []; inFolder = nil; error = nil; noticeSeen = true
            return
        }
        guard core.api != nil else { return }
        do {
            let json = try await core.call { try $0.audireJSON() }
            let (l, s) = try Audire.parseList(json)
            if l != list { withAnimation(styMotion(.easeOut(duration: 0.3))) { list = l } } // a new recording slides in, a finished one settles
            tapOnly = s.tapOnly; error = nil
            folders = (try? Audire.parseFolders(json, l)) ?? []
            templates = Audire.templates((try? await core.call { $0.speakTemplatesJSON() }) ?? "")
            noticeSeen = Audire.noticeSeen((try? await core.call { try $0.speechJSON() }) ?? "")
        } catch { self.error = whyText(error, "The recordings couldn't be read") }
    }

    /// The order the recordings show in, kept between visits: 0 newest, 1 oldest, 2 name, 3 longest, 4 shortest.
    @AppStorage("styli.audire.sort") private var sortBy = 0
    private static let sorts = ["Newest first", "Oldest first", "Name", "Longest first", "Shortest first"]

    private func sorted(_ l: [AudireListed]) -> [AudireListed] {
        switch sortBy {
        case 1: return l.sorted { $0.made < $1.made }
        case 2: return l.sorted { $0.title.localizedStandardCompare($1.title) == .orderedAscending }
        case 3: return l.sorted { $0.lengthMs > $1.lengthMs }
        case 4: return l.sorted { $0.lengthMs < $1.lengthMs }
        default: return l.sorted { $0.made > $1.made }
        }
    }

    /// Under the folders, over the list: the list's name on the left, then its order and Select on the right, in small
    /// pills. While selecting, Select all takes the sort button's place and Done Select's, so nothing jumps.
    private var sortRow: some View {
        HStack(spacing: StySize.space2) {
            Text(inFolder.map { Audire.folderName($0) } ?? "All recordings").font(StyType.heading).foregroundStyle(Sty.ink).lineLimit(1)
            Spacer(minLength: StySize.space2)
            if selecting {
                pill(Text("Select all")) { picked = allPicked ? [] : Set(pickableNow) }
                    .disabled(pickableNow.isEmpty)
                    .opacity(pickableNow.isEmpty ? 0.5 : 1)
                    .accessibilityLabel(allPicked ? "Select none" : "Select all")
                pill(Text("Done")) { endSelecting() }
            } else {
                pill(HStack(spacing: 6) {
                    Text(Self.sorts[min(max(sortBy, 0), Self.sorts.count - 1)])
                    Image(systemName: "arrowtriangle.down.fill").font(.system(size: 8)).foregroundStyle(Sty.inkMuted)
                        .rotationEffect(.degrees(drop == .sort ? 180 : 0))
                }) { toggle(.sort) }
                    .anchorPreference(key: DropAnchor.self, value: .bounds) { [.sort: $0] }
                    .accessibilityLabel("Sort by, \(Self.sorts[min(max(sortBy, 0), Self.sorts.count - 1)])")
                pill(Text("Select")) {
                    withAnimation(styMotion(.snappy(duration: 0.2))) { drop = nil; selecting = true; picked = [] }
                }
                .disabled(!canSelect)
                .opacity(canSelect ? 1 : 0.5)
            }
        }
        .padding(.top, StySize.space2)
        .tourTarget("audire.sort")
    }

    /// One row beside the title: help, then the plus (the trash while selecting), so nothing jumps when selecting starts
    /// or ends. Select and Select all show on the list's row, and Record is the button at the bottom right.
    @ViewBuilder private var headerButtons: some View {
        HelpButton(section: .audire, look: .bordered)
        if selecting {
            Button(role: .destructive) { deletingPicked = true } label: {
                StyIcon(ic: .trash, color: Sty.danger, size: 18)
                    .frame(width: StySize.touch, height: StySize.touch)
                    .background(Sty.danger.opacity(0.14), in: StyShape.md)
                    .overlay { StyShape.md.strokeBorder(Sty.danger.opacity(0.35), lineWidth: 1) }
                    .contentShape(StyShape.md)
            }
            .buttonStyle(.plain)
            .disabled(picked.isEmpty)
            .opacity(picked.isEmpty ? 0.4 : 1)
            .accessibilityLabel("Delete the selected recordings everywhere")
        } else {
            Button { toggle(.add) } label: {
                StyIcon(ic: .plus).rotationEffect(.degrees(drop == .add ? 45 : 0))
                    .animation(styMotion(.spring(duration: 0.3)), value: drop == .add)
                    .styThemedButton()
            }
            .buttonStyle(.plain)
            .anchorPreference(key: DropAnchor.self, value: .bounds) { [.add: $0] }
            .accessibilityLabel(drop == .add ? "Close the add menu" : "Add")
        }
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            // One row: the title, then the buttons; the title keeps one line and the buttons never wrap.
            HStack(spacing: StySize.space2) {
                Text("Audire").font(StyType.title).foregroundStyle(Sty.ink).lineLimit(1)
                Spacer(minLength: StySize.space1)
                headerButtons
            }
            .frame(minHeight: StySize.touch)
            .padding(.trailing, statusColumn) // clear of the Duo's status icons
            .animation(styMotion(.snappy(duration: 0.2)), value: selecting)
            if selecting { selectionNote } else { speakRow }
            Toggle(isOn: Binding(get: { !tapOnly }, set: { on in
                tapOnly = !on
                Task { do { try await core.call { try $0.setAudireTapOnly(!on) } } catch { model.notice = whyText(error, "That didn't change") } }
            })) {
                VStack(alignment: .leading, spacing: 2) {
                    Text("Fill out notes by themselves").font(StyType.ui).foregroundStyle(Sty.ink)
                    Text("When off, a note is filled out only when you tap Fill out. It runs on your atrium, or on this device with the on-device model in Settings, On-device AI.").font(StyType.small).foregroundStyle(Sty.inkMuted)
                }
            }
            .tint(Sty.honey)
        }
    }

    @ViewBuilder private var listView: some View {
        if let error { Text(error).font(StyType.body).foregroundStyle(Sty.danger) }
        if let l = list {
            let shown = sorted(l.filter { Audire.folderOf($0, folders) == (inFolder ?? "") })
            if l.isEmpty && folders.isEmpty && rec.finishing.isEmpty {
                Text("No recordings yet. Record makes a note in the Audire folder and keeps the audio and its transcript in it.").font(StyType.body).foregroundStyle(Sty.inkMuted)
            } else {
                // Compact folder tree matching FolderPanel and MoveDialog: only the root Audire folder shows by default.
                // Sits outside the List so dragged recordings can drop onto any visible folder row.
                audireFolderTree(l)
            }
            if !l.isEmpty { sortRow }
            // A List for the swipes: right to left deletes, left to right moves. Long press has both too.
            List {
                if inFolder != nil && shown.isEmpty {
                    Text("Nothing in this folder yet. Swipe a recording to the right, press and hold it, or drag it onto this folder, to move it here.").font(StyType.body).foregroundStyle(Sty.inkMuted)
                        .listRowBackground(Color.clear).listRowSeparator(.hidden)
                }
                // A recording that has just stopped is saved before its note can be listed: a skeleton row holds its place.
                if inFolder == nil {
                    ForEach(rec.finishing.filter { id in !l.contains { $0.note == id } }, id: \.self) { _ in
                        finishingRow
                            .listRowInsets(EdgeInsets(top: StySize.space1, leading: 0, bottom: StySize.space1, trailing: 0))
                            .listRowBackground(Color.clear).listRowSeparator(.hidden)
                            .transition(.opacity)
                    }
                }
                ForEach(shown) { r in
                    Button {
                        if !selecting { showing = r.note }
                        else if pickable(r) { if picked.contains(r.note) { picked.remove(r.note) } else { picked.insert(r.note) } }
                    } label: { row(r).tourTarget(r.id == shown.first?.id ? "audire.row" : "audire.row.\(r.id)") }.buttonStyle(.plain)
                        .accessibilityAddTraits(selecting && picked.contains(r.note) ? .isSelected : [])
                        // Lifted, the card keeps its own rounded shape (not the list row's rectangle), and what is dragged
                        // is a small card with the title: Apple's look for a dragged item, as the Tabularium's cards.
                        .contentShape(.contextMenuPreview, StyShape.md)
                        .contentShape(.dragPreview, StyShape.md)
                        .draggable(r.note) {
                            HStack(spacing: StySize.space2) {
                                StyIcon(ic: .audire, color: Sty.inkMuted, size: 20)
                                Text(r.title).font(StyType.bodyStrong).foregroundStyle(Sty.ink).lineLimit(1)
                            }
                            .padding(.horizontal, StySize.space3).padding(.vertical, StySize.space2)
                            .frame(maxWidth: 260)
                            .background(Sty.surface, in: StyShape.md)
                        }
                        .listRowInsets(EdgeInsets(top: StySize.space1, leading: 0, bottom: StySize.space1, trailing: 0))
                        .listRowBackground(Color.clear).listRowSeparator(.hidden)
                        .swipeActions(edge: .trailing, allowsFullSwipe: true) {
                            Button("Delete everywhere", role: .destructive) { deleting = r }
                        }
                        .swipeActions(edge: .leading) {
                            if !folders.isEmpty { Button("Move") { moving = r }.tint(Sty.honey) }
                        }
                        .contextMenu {
                            if !folders.isEmpty { Button("Move to a folder…") { moving = r } }
                            Button("Delete everywhere", role: .destructive) { deleting = r }
                        }
                }
            }
            .listStyle(.plain)
            .animation(styMotion(.easeOut(duration: 0.3)), value: rec.finishing)
            .contentMargins(.bottom, 110, for: .scrollContent) // the last recording clears the menu pill
            .scrollContentBackground(.hidden)
            .styTrackScrollMinimize()
            .tourTarget("audire.list")
            .environment(\.defaultMinListRowHeight, 0)
        } else {
            ListSkeleton(rows: 4)
        }
    }

    /// The row of a recording that has just stopped, before its note is listed.
    private var finishingRow: some View {
        HStack(spacing: StySize.space3) {
            StyIcon(ic: .audire, color: Sty.inkMuted, size: 20)
            RowSkeleton()
            Spacer()
            Text("Saving").font(StyType.small).foregroundStyle(Sty.inkMuted)
        }
        .padding(StySize.space3)
        .frame(maxWidth: .infinity, alignment: .leading)
        .stySurface(in: StyShape.md)
    }

    /// Whether the note is still being made here: recorded now, saved, transcribed or filled out.
    private func making(_ r: AudireListed) -> Bool { r.note == rec.note || rec.working[r.note] != nil || r.state == "filling" }

    /// A row's name and details while its note is still being made: the list skeleton's two lines, pulsing.
    private struct RowSkeleton: View {
        @State private var lit = false

        var body: some View {
            VStack(alignment: .leading, spacing: StySize.space1) {
                Capsule().fill(Sty.raise).frame(width: 170, height: 12)
                Capsule().fill(Sty.raise).frame(width: 90, height: 10).opacity(0.7)
            }
            .padding(.vertical, 3)
            .opacity(lit ? 0.45 : 0.9)
            .onAppear {
                guard !StyA11y.calm else { return }
                withAnimation(.easeInOut(duration: 0.6).repeatForever(autoreverses: true)) { lit = true }
            }
            .accessibilityLabel("Being made")
        }
    }

    /// While the recordings are read: a quiet pulsing stand-in for the list, so the page answers at once (the snappy rule:
    /// work in the background, show where it will land).
    private struct ListSkeleton: View {
        let rows: Int
        @State private var lit = false

        var body: some View {
            VStack(alignment: .leading, spacing: StySize.space2) {
                ForEach(0..<rows, id: \.self) { _ in
                    HStack(spacing: StySize.space3) {
                        Circle().fill(Sty.raise).frame(width: 20, height: 20)
                        VStack(alignment: .leading, spacing: StySize.space1) {
                            Capsule().fill(Sty.raise).frame(width: 170, height: 12)
                            Capsule().fill(Sty.raise).frame(width: 90, height: 10).opacity(0.7)
                        }
                        Spacer(minLength: 0)
                    }
                    .padding(StySize.space2)
                }
            }
            .opacity(lit ? 0.45 : 0.9)
            .onAppear {
                guard !StyA11y.calm else { return }
                withAnimation(.easeInOut(duration: 0.6).repeatForever(autoreverses: true)) { lit = true }
            }
            .accessibilityLabel("Reading the recordings")
        }
    }

    private func audireFolderTree(_ l: [AudireListed]) -> some View {
        let rootCount = l.filter { Audire.folderOf($0, folders).isEmpty }.count
        let hasSubs = !folders.isEmpty
        let rootSelected = inFolder == nil
        return VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 0) {
                Button {
                    withAnimation(styMotion(.snappy(duration: 0.2))) { audireOpen.toggle() }
                } label: {
                    StyIcon(ic: .chevron, color: Sty.inkMuted, size: 18).rotationEffect(.degrees(audireOpen ? 90 : 0))
                        .frame(width: StySize.touch, height: StySize.touch).contentShape(Rectangle())
                }
                .buttonStyle(.plain).disabled(!hasSubs).opacity(hasSubs ? 1 : 0)
                .accessibilityLabel(audireOpen ? "Fold Audire folders" : "Unfold Audire folders")
                FolderIcon(color: Sty.honey).frame(width: 24, height: 19)
                Text("Audire").font(StyType.body).foregroundStyle(rootSelected ? Sty.honeyText : Sty.ink).lineLimit(1).padding(.leading, StySize.space2)
                Spacer(minLength: 0)
                Text("\(rootCount)").font(StyType.small).foregroundStyle(Sty.inkMuted).padding(.trailing, StySize.space2)
            }
            .frame(maxWidth: .infinity, minHeight: StySize.touch, alignment: .leading)
            .background(dropOver == "Audire" || rootSelected ? Sty.honeyTint : Color.clear, in: StyShape.md)
            .overlay { if dropOver == "Audire" { StyShape.md.strokeBorder(Sty.honeyText, lineWidth: 2) } }
            .contentShape(StyShape.md)
            .onTapGesture { inFolder = nil }
            .dropDestination(for: String.self) { ids, _ in dropped(ids, "Audire") } isTargeted: { over in
                dropOver = over ? "Audire" : (dropOver == "Audire" ? nil : dropOver)
            }
            if audireOpen && hasSubs { folderRows("Audire", depth: 1, l) }
        }
        .padding(StySize.space2)
        .background(Sty.sidebar, in: StyShape.lg)
        .overlay { StyShape.lg.strokeBorder(Sty.edge, lineWidth: 1) }
    }

    /// The folders inside [parent], each with its own when unfolded: the Tabularium sidebar's look, a step in per level.
    private func folderRows(_ parent: String, depth: Int, _ l: [AudireListed]) -> AnyView {
        AnyView(ForEach(Audire.children(parent, folders), id: \.self) { f in
            let count = l.filter { Audire.folderOf($0, folders) == f }.count
            let selected = inFolder == f
            let kids = !Audire.children(f, folders).isEmpty
            let open = unfolded.contains(f)
            VStack(alignment: .leading, spacing: 0) {
                HStack(spacing: 0) {
                    Button {
                        withAnimation(styMotion(.snappy(duration: 0.2))) { if open { unfolded.remove(f) } else { unfolded.insert(f) } }
                    } label: {
                        StyIcon(ic: .chevron, color: Sty.inkMuted, size: 18).rotationEffect(.degrees(open ? 90 : 0))
                            .frame(width: StySize.touch, height: StySize.touch).contentShape(Rectangle())
                    }
                    .buttonStyle(.plain).disabled(!kids).opacity(kids ? 1 : 0)
                    .accessibilityLabel(open ? "Fold \(Audire.folderName(f))" : "Unfold \(Audire.folderName(f))")
                    FolderIcon(color: libFolder(f)?.color.map { Color(argb: $0) } ?? Sty.borderStrong).frame(width: 24, height: 19)
                    Text(Audire.folderName(f)).font(StyType.body).foregroundStyle(selected ? Sty.honeyText : Sty.ink).lineLimit(1).padding(.leading, StySize.space2)
                    Spacer(minLength: 0)
                    Text("\(count)").font(StyType.small).foregroundStyle(Sty.inkMuted).padding(.trailing, StySize.space2)
                }
                .padding(.leading, CGFloat(depth) * 20)
                .frame(maxWidth: .infinity, minHeight: StySize.touch, alignment: .leading)
                .background(dropOver == f || selected ? Sty.honeyTint : Color.clear, in: StyShape.md)
                .overlay { if dropOver == f { StyShape.md.strokeBorder(Sty.honeyText, lineWidth: 2) } }
                .contentShape(StyShape.md)
                .onTapGesture { inFolder = f }
                .contextMenu {
                    Button("New folder inside") { naming = f }
                    Button("Colour…") { colouring = f }.disabled(libFolder(f) == nil)
                }
                .dropDestination(for: String.self) { ids, _ in dropped(ids, f) } isTargeted: { over in
                    dropOver = over ? f : (dropOver == f ? nil : dropOver)
                }
                if open && kids { folderRows(f, depth: depth + 1, l) }
            }
        })
    }

    /// A recording dropped on a folder (or on "All recordings", which is the Audire folder itself): moves it there.
    private func dropped(_ ids: [String], _ to: String) -> Bool {
        dropOver = nil
        guard let id = ids.first, let r = list?.first(where: { $0.note == id }), Audire.folderOf(r, folders) != (to == "Audire" ? "" : to) else { return false }
        move(r, to)
        return true
    }

    private func row(_ r: AudireListed) -> some View {
        HStack(spacing: StySize.space3) {
            if selecting {
                SelectHex(picked: picked.contains(r.note)) // the Tabularium's mark, not a round checkbox (DESIGN-SYSTEM.md)
                    .opacity(pickable(r) ? 1 : 0.4)
            } else {
                StyIcon(ic: .audire, color: Sty.inkMuted, size: 20)
            }
            // A note still being made (recorded, saved, transcribed or filled out) shows the skeleton in place of its name
            // and details, so the finished row settles in rather than popping in.
            if making(r) {
                RowSkeleton().transition(.opacity)
            } else {
                VStack(alignment: .leading, spacing: 2) {
                    Text(r.title).font(StyType.bodyStrong).foregroundStyle(Sty.ink).lineLimit(1)
                    let when = r.made > 0 ? Date(timeIntervalSince1970: Double(r.made) / 1000).formatted(date: .abbreviated, time: .shortened) : ""
                    let bits = [when, Audire.clock(r.lengthMs), r.hasAudio ? "" : "Audio removed"].filter { !$0.isEmpty }
                    Text(bits.joined(separator: " · ")).font(StyType.small).foregroundStyle(Sty.inkMuted).lineLimit(1)
                }
                .transition(.opacity)
            }
            Spacer()
            Text(r.note == rec.note ? "Recording" : rec.working[r.note] ?? Audire.stateWords(r.state)).font(StyType.small).foregroundStyle(Sty.inkMuted)
                .contentTransition(.opacity)
        }
        .animation(styMotion(.easeOut(duration: 0.3)), value: making(r))
        .padding(StySize.space3)
        .frame(maxWidth: .infinity, alignment: .leading)
        .stySurface(in: StyShape.md)
        .contentShape(StyShape.md)
    }
}

/// One note's recordings: the player, the transcript, its speakers, and Fill out.
private struct AudireNoteView: View {
    let id: String
    let onBack: () -> Void
    let onOpen: (String) -> Void
    @EnvironmentObject private var core: CoreBridge
    @EnvironmentObject private var model: LibraryModel
    @Environment(\.bottomBarDocked) private var bottomBarDocked
    @ObservedObject private var rec = AudireRecorder.shared
    @StateObject private var player = AudirePlayer()
    @State private var note: AudireNote?
    @State private var error: String?
    @State private var which = 0
    @State private var askReplace = false
    @State private var templates: [String] = [] // what a spoken note can be written as
    @State private var writeAs = "" // the template picked for it, while Replace is asked
    @State private var renaming: String?
    @State private var name = ""
    @State private var naming = false // the recording's own name
    @State private var newName = ""
    @State private var wide = false // landscape, or much wider than tall: the transcript and a panel side by side

    /// CI's screenshot recording (`-styliAudireOpen YES`): a made-up note, so the player and the transcript show something
    /// with nothing recorded. Its id is never a real note's.
    private static let sampleId = "__sample__"
    private static let sampleNote = """
        {"recordings":[{"note":"__sample__","title":"Design review — Atrium sync","path":"Audire/Product",\
        "audio":"design-review.ogg","audio_file":0,"length_ms":184000,"made":0,"state":"transcribed",\
        "names":{"1":"Maya","2":"Sam"},\
        "cues":[\
        {"start_ms":0,"end_ms":28000,"speaker":"Speaker 1","text":"Let's start with the atrium: what has to be true before a note ever leaves the tablet."},\
        {"start_ms":28000,"end_ms":71000,"speaker":"Speaker 2","text":"The atrium holds the vault, so a handwriting page only leaves when the whole notebook is there."},\
        {"start_ms":71000,"end_ms":118000,"speaker":"Speaker 1","text":"That leaves pairing: one code, one tap, and the device is trusted from then on."},\
        {"start_ms":118000,"end_ms":184000,"speaker":"Speaker 2","text":"Every device talks to your own atrium, so nothing goes through anyone else's server."}\
        ]}]}
        """

    var body: some View {
        let r = note?.recordings.indices.contains(which) == true ? note?.recordings[which] : nil
        VStack(alignment: .leading, spacing: StySize.space3) {
            // The back arrow, and the name centred over the screen; a tap on the name renames the recording and its note.
            ZStack {
                Button { if let r { newName = r.listed.title; naming = true } } label: {
                    Text(r?.listed.title ?? "Recording").font(StyType.heading).foregroundStyle(Sty.ink).lineLimit(1)
                }
                .buttonStyle(.plain).disabled(r == nil)
                .padding(.horizontal, StySize.touch + StySize.space2)
                .accessibilityHint("Renames the recording")
                HStack { IconBtn("Back", MoreIcons.back, action: onBack); Spacer() }
            }
            if let error { Text(error).font(StyType.body).foregroundStyle(Sty.danger) }
            if wide, let n = note, let r {
                // Wide: the transcript on the left, and the player, speakers and the note's buttons in a fixed panel on the
                // right, instead of a pill stretched along the bottom (Brayden, Dec 21).
                HStack(alignment: .top, spacing: StySize.space4) {
                    VStack(alignment: .leading, spacing: StySize.space3) { content(n, r, speakersHere: false) }
                        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                    sidePanel(n, r).frame(width: 320)
                }
            } else {
                if let n = note, let r { content(n, r) } else if note != nil { Text("This note has no recordings now.").foregroundStyle(Sty.inkMuted) } else { Text("Reading the recording…").foregroundStyle(Sty.inkMuted) }
                Spacer(minLength: 0)
                if !bottomBarDocked, let n = note, let r { controls(n, r) }
            }
        }
        .onGeometryChange(for: Bool.self) { $0.size.width >= 600 && $0.size.width > $0.size.height * 1.15 } action: { wide = $0 }
        .preference(key: BottomDockKey.self, value: wide ? nil : dockControls)
        .task(id: "\(id)-\(rec.changes)") {
            if id == Self.sampleId { note = try? Audire.parseNote(Self.sampleNote); error = nil; return } // nothing to ask the core
            while !Task.isCancelled {
                do { note = try Audire.parseNote(try await core.call { try $0.recordingsJSON(id) }); error = nil } catch { self.error = whyText(error, "This recording couldn't be read") }
                try? await Task.sleep(for: .seconds(4))
            }
        }
        .task(id: "\(id)-\(r?.listed.audio ?? "")-\(r?.listed.lengthMs ?? 0)") {
            if id != Self.sampleId, let r { await player.load(core, id, r.listed) } // the sample has no audio on disk
        }
        .onDisappear { player.release() }
        .alert("Replace the filled-out notes?", isPresented: $askReplace) {
            Button("Replace", role: .destructive) { if note?.spoken == true { write(writeAs, true) } else { fill(true) } }
            Button("Cancel", role: .cancel) {}
        } message: { Text(note?.spoken == true ? "You've changed this note since it was written up. Writing it again replaces that text; your version is kept in the note's history, and the recording stays." : "You've changed the filled-out section of this note. Filling out again replaces it; the transcript and the audio stay.") }
        .alert("Rename recording", isPresented: $naming) {
            TextField("Name", text: $newName)
            Button("Rename") { rename() }
            Button("Cancel", role: .cancel) {}
        } message: { Text("This renames its note too. The audio and the transcript stay as they are.") }
        .alert("Name this speaker", isPresented: Binding(get: { renaming != nil }, set: { if !$0 { renaming = nil } })) {
            TextField("Name", text: $name)
            Button("Save") { if let k = renaming, let r { saveName(k, r) } }
            Button("Cancel", role: .cancel) {}
        }
    }

    @ViewBuilder private func content(_ n: AudireNote, _ r: AudireRecording, speakersHere: Bool = true) -> some View {
        if n.recordings.count > 1 {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: StySize.space2) {
                    ForEach(n.recordings.indices, id: \.self) { i in
                        Button { which = i } label: { Chip(text: "Recording \(i + 1) · \(Audire.clock(n.recordings[i].listed.lengthMs))", color: i == which ? Sty.honeyText : Sty.inkMuted, background: i == which ? Sty.honeyTint : Sty.surface) }
                            .buttonStyle(.plain)
                    }
                }
            }.scrollClipDisabled()
        }
        let working = rec.working[id]
        if r.cues.isEmpty {
            Text(working ?? "Not transcribed yet.").font(StyType.body).foregroundStyle(Sty.inkMuted)
            if working == nil && r.listed.hasAudio && r.listed.lengthMs > 0 {
                Button("Transcribe") { rec.transcribeAgain(id, r.listed.audio, core) }.buttonStyle(StyButtonStyle(primary: true))
            }
        } else {
            if let working { Text(working).font(StyType.small).foregroundStyle(Sty.inkMuted) }
            if speakersHere { speakers(r, wrap: false) }
            transcript(r)
        }
    }

    /// The speakers, when the transcript is split into them: a tap names one. `wrap` lets the names run onto more lines,
    /// as in the wide layout's panel; otherwise they scroll sideways.
    @ViewBuilder private func speakers(_ r: AudireRecording, wrap: Bool) -> some View {
        let keys = r.cues.map { Audire.speakerKey($0.speaker) }.filter { !$0.isEmpty }.reduce(into: [String]()) { if !$0.contains($1) { $0.append($1) } }
        if !keys.isEmpty {
            let chips = Group {
                Text("Speakers").font(StyType.small).foregroundStyle(Sty.inkMuted)
                ForEach(keys, id: \.self) { k in
                    Button { name = r.names[k] ?? ""; renaming = k } label: { Chip(text: r.names[k] ?? Audire.unnamed(k), color: Sty.ink, background: Sty.surface) }.buttonStyle(.plain)
                }
            }
            if wrap {
                FlowRow(spacing: StySize.space2, lineSpacing: StySize.space2) { chips }
            } else {
                ScrollView(.horizontal, showsIndicators: false) { HStack(spacing: StySize.space2) { chips } }.scrollClipDisabled()
            }
        }
    }

    /// The wide layout's panel: the player, the speakers, Fill out, Open note, Add as to-dos and the filled-out summary.
    private func sidePanel(_ n: AudireNote, _ r: AudireRecording) -> some View {
        let todos = actionItems(n, r)
        let summary = n.filled ? noteText(r).map(Audire.summary) ?? "" : ""
        return ScrollView {
            VStack(alignment: .leading, spacing: StySize.space3) {
                if player.ready {
                    PlayerBar(player: player, stacked: true)
                } else {
                    Text(audioNote(r)).font(StyType.small).foregroundStyle(Sty.inkMuted).frame(maxWidth: .infinity, alignment: .leading)
                }
                speakers(r, wrap: true)
                if n.spoken {
                    writeAsMenu(n)
                } else if n.recordings.contains(where: { !$0.cues.isEmpty }) {
                    Button { if n.filled && n.edited { askReplace = true } else { fill(false) } } label: {
                        Text(n.filling ? "Filling out…" : n.filled ? "Fill out again" : "Fill out").frame(maxWidth: .infinity)
                    }
                    .buttonStyle(StyButtonStyle(primary: true)).disabled(n.filling)
                }
                Button { onOpen(r.listed.path) } label: { Text("Open note").frame(maxWidth: .infinity) }.buttonStyle(StyButtonStyle())
                if !todos.isEmpty {
                    Button { addTodos(todos) } label: { Text("Add as to-dos").frame(maxWidth: .infinity) }.buttonStyle(StyButtonStyle())
                }
                if !summary.isEmpty {
                    VStack(alignment: .leading, spacing: StySize.space1) {
                        Text("Summary").font(StyType.caption).foregroundStyle(Sty.inkMuted)
                        Text(summary).font(StyType.body).foregroundStyle(Sty.ink).fixedSize(horizontal: false, vertical: true)
                    }
                }
            }
            .padding(StySize.space4)
        }
        .scrollBounceBehavior(.basedOnSize)
        .styGlass(in: RoundedRectangle(cornerRadius: 26, style: .continuous), interactive: false)
        .padding(.bottom, StySize.space2)
    }

    private func audioNote(_ r: AudireRecording) -> String {
        !r.listed.hasAudio ? "The audio of this recording was removed. Its transcript stays."
            : r.listed.lengthMs == 0 ? "The audio of this recording isn't on this device yet." : (player.failed ?? "Reading the audio…")
    }

    /// The text of the recording's note, where it is a Markdown note on this device.
    private func noteText(_ r: AudireRecording) -> String? {
        guard let root = model.root else { return nil }
        let u = root.appendingPathComponent(r.listed.path)
        var isDir: ObjCBool = false
        let md = FileManager.default.fileExists(atPath: u.path, isDirectory: &isDir) && isDir.boolValue ? u.appendingPathComponent("note.md") : u
        return try? String(contentsOf: md, encoding: .utf8)
    }

    private func actionItems(_ n: AudireNote, _ r: AudireRecording) -> [String] {
        n.filled ? noteText(r).map(Audire.actionItems) ?? [] : []
    }

    private func addTodos(_ todos: [String]) {
        let card = NoteCard("", NoteCards.TODO, "Action items", todos.map { CardItem(false, $0) })
        Task {
            do {
                _ = try await offMain { try coreCards(id, core.api).put(card, at: -1) }
                model.notice = "Added \(todos.count) \(todos.count == 1 ? "to-do" : "to-dos") to this note."
            } catch {
                model.notice = whyText(error, "Couldn't add those to-dos")
            }
        }
    }

    /// The player and the note's buttons, handed to the bottom pill when the section bar sits along the bottom.
    private var dockControls: BottomDockItem? {
        guard bottomBarDocked, let n = note, n.recordings.indices.contains(which) else { return nil }
        let r = n.recordings[which]
        return BottomDockItem(id: "audire-ctl-\(id)-\(which)-\(n.filling)-\(n.filled)-\(n.edited)-\(n.template)-\(templates.count)-\(r.listed.hasAudio)-\(r.listed.lengthMs)-\(player.ready)-\(player.failed ?? "")", slot: "audire-ctl", tinted: false) { AnyView(controlsContent(n, r)) }
    }

    /// The pill along the bottom, two rows: the player, then Open note and Fill out. Fill out keeps the room of its longest
    /// label, so it never changes size. It floats only when the section bar is not along the bottom; otherwise the bottom bar
    /// docks it.
    private func controls(_ n: AudireNote, _ r: AudireRecording) -> some View {
        controlsContent(n, r)
            .styGlass(in: RoundedRectangle(cornerRadius: 26, style: .continuous))
            .padding(.bottom, StySize.space2)
    }

    /// What the pill holds, shared by the floating pill and the docked bottom bar.
    private func controlsContent(_ n: AudireNote, _ r: AudireRecording) -> some View {
        VStack(spacing: StySize.space2) {
            if player.ready {
                PlayerBar(player: player)
            } else {
                Text(audioNote(r)).font(StyType.small).foregroundStyle(Sty.inkMuted).frame(maxWidth: .infinity, minHeight: StySize.touch)
            }
            let todos = actionItems(n, r)
            HStack(spacing: StySize.space2) {
                Button("Open note") { onOpen(r.listed.path) }.buttonStyle(StyButtonStyle())
                if !todos.isEmpty {
                    Button("Add as to-dos") { addTodos(todos) }.buttonStyle(StyButtonStyle())
                }
                if n.spoken {
                    writeAsMenu(n)
                } else if n.recordings.contains(where: { !$0.cues.isEmpty }) {
                    Button { if n.filled && n.edited { askReplace = true } else { fill(false) } } label: {
                        ReservedLabel(n.filling ? "Filling out…" : n.filled ? "Fill out again" : "Fill out", ["Fill out", "Filling out…", "Fill out again"])
                    }
                    .buttonStyle(StyButtonStyle(primary: true)).disabled(n.filling)
                }
            }
        }
        .padding(StySize.space3)
    }

    /// The line's text with the word being said marked. Only a line's start and end are known, so the word is found by how far
    /// through the line the audio is, spread over its letters.
    /// shortcut: the word is estimated from the line's timing, not heard; use per-word times once the transcript keeps them.
    /// Every word is also a link to its own moment ("seek:<ms>", estimated the same way), so a tap on a word plays from it.
    private func spoken(_ c: AudireCue, _ now: Int64?) -> AttributedString {
        var out = AttributedString(c.text)
        let span = Double(max(1, c.endMs - c.startMs)), count = Double(max(1, c.text.count))
        var i = c.text.startIndex
        while i < c.text.endIndex {
            guard !c.text[i].isWhitespace else { i = c.text.index(after: i); continue }
            var e = i
            while e < c.text.endIndex, !c.text[e].isWhitespace { e = c.text.index(after: e) }
            let ms = c.startMs + Int64(span * Double(c.text.distance(from: c.text.startIndex, to: i)) / count)
            if let lo = AttributedString.Index(i, within: out), let hi = AttributedString.Index(e, within: out) { out[lo..<hi].link = URL(string: "seek:\(ms)") }
            i = e
        }
        guard let now else { return out }
        let f = Double(now - c.startMs) / span
        guard f >= 0, f <= 1, !c.text.isEmpty else { return out }
        let at = c.text.index(c.text.startIndex, offsetBy: min(c.text.count - 1, Int(f * Double(c.text.count))))
        var start = at, end = at
        while start > c.text.startIndex, !c.text[c.text.index(before: start)].isWhitespace { start = c.text.index(before: start) }
        while end < c.text.endIndex, !c.text[end].isWhitespace { end = c.text.index(after: end) }
        if start < end, let lo = AttributedString.Index(start, within: out), let hi = AttributedString.Index(end, within: out) {
            out[lo..<hi].backgroundColor = Sty.honeyTint
            out[lo..<hi].foregroundColor = Sty.honeyText
        }
        return out
    }

    private func transcript(_ r: AudireRecording) -> some View {
        let now = player.positionMs
        let playing = r.cues.lastIndex { $0.startMs <= now } ?? -1
        return ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(alignment: .leading, spacing: StySize.space1) {
                    ForEach(r.cues.indices, id: \.self) { i in
                        let c = r.cues[i]
                        // A tap on the line plays from its start; a tap on a word, from that word (its link, handled below).
                        Group {
                            HStack(alignment: .firstTextBaseline, spacing: StySize.space3) {
                                Text(Audire.clock(c.startMs)).font(StyType.small).foregroundStyle(Sty.honeyText).monospacedDigit().frame(width: 56, alignment: .leading)
                                VStack(alignment: .leading, spacing: 2) {
                                    if !c.speaker.isEmpty { Text(Audire.shownSpeaker(c.speaker, r.names)).font(StyType.caption).foregroundStyle(Sty.inkMuted) }
                                    Text(spoken(c, i == playing && player.playing ? now : nil))
                                        .font(StyType.body).foregroundStyle(Sty.ink).tint(Sty.ink).multilineTextAlignment(.leading)
                                }
                                Spacer(minLength: 0)
                            }
                            .padding(StySize.space2)
                            .background(i == playing && player.playing ? Sty.honeyTint : Color.clear, in: StyShape.md)
                            .contentShape(StyShape.md)
                        }
                        .onTapGesture { player.seek(c.startMs, play: true) }
                        .accessibilityAddTraits(.isButton).id(i)
                    }
                }
                .padding(.bottom, StySize.space6)
            }
            .styTrackScrollMinimize()
            .onChange(of: playing) { _, i in if player.playing && i >= 0 { withAnimation(styMotion(.default)) { proxy.scrollTo(i, anchor: .center) } } }
            .environment(\.openURL, OpenURLAction { url in
                guard url.scheme == "seek", let ms = Int64(url.absoluteString.dropFirst("seek:".count)) else { return .systemAction }
                player.seek(ms, play: true)
                return .handled
            })
        }
    }

    /// A spoken note's own Fill out: written again from the same words in the template picked.
    private func writeAsMenu(_ n: AudireNote) -> some View {
        Menu {
            Button("Any template") { rewrite(n, "") }
            Divider()
            ForEach(templates, id: \.self) { t in
                Button { rewrite(n, t) } label: { if t == n.template && !n.plain { Label(t, systemImage: "checkmark") } else { Text(t) } }
            }
        } label: {
            Text(n.filling ? "Writing it up…" : n.plain ? "Write it up" : "Write it as…").frame(maxWidth: wide ? .infinity : nil)
        }
        .menuStyle(.button).buttonStyle(StyButtonStyle(primary: true)).disabled(n.filling)
        .task { templates = Audire.templates((try? await core.call { $0.speakTemplatesJSON() }) ?? "") }
    }

    private func rewrite(_ n: AudireNote, _ template: String) {
        if n.edited { writeAs = template; askReplace = true } else { write(template, false) }
    }

    private func write(_ template: String, _ replace: Bool) {
        note?.filling = true
        Task {
            do { try await core.callSlow { try $0.writeSpoken(id, audio: "", kind: template, replace: replace) } } catch { model.notice = whyText(error, "This note couldn't be written up") }
            rec.noteChanged(); core.coreDidChange()
        }
    }

    private func fill(_ replace: Bool) {
        Task {
            do { try await core.call { try $0.fillOut(id, replace: replace) } } catch { self.error = whyText(error, "Filling out couldn't start") }
        }
    }

    private func rename() {
        let n = newName.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !n.isEmpty else { return }
        if let hint = portableNameHint(n) { error = hint; return } // a system alert can't show it as it is typed
        Task {
            do {
                _ = try await core.call { try $0.renameNote(id, name: n) }
                rec.noteChanged(); core.coreDidChange()
            } catch { self.error = whyText(error, "That name couldn't be used") }
        }
    }

    private func saveName(_ k: String, _ r: AudireRecording) {
        var names = r.names
        let n = name.trimmingCharacters(in: .whitespacesAndNewlines)
        if n.isEmpty { names[k] = nil } else { names[k] = n }
        let json = Audire.namesJson(names), audio = r.listed.audio
        renaming = nil
        Task { do { try await core.call { try $0.setSpeakers(id, audio: audio, namesJSON: json) } } catch { self.error = whyText(error, "That name couldn't be saved") } }
    }
}

/// A recording's audio, decoded from Ogg Opus to a WAV file in the caches folder, played by Apple's player.
@MainActor
final class AudirePlayer: ObservableObject {
    @Published private(set) var ready = false
    @Published private(set) var playing = false
    @Published private(set) var positionMs: Int64 = 0
    @Published private(set) var lengthMs: Int64 = 0
    @Published private(set) var speed: Float = 1
    @Published private(set) var failed: String?
    private var player: AVAudioPlayer?
    private var file: URL?
    private var ticker: Timer?

    func load(_ core: CoreBridge, _ id: String, _ r: AudireListed) async {
        guard r.hasAudio, r.lengthMs > 0 else { release(); return }
        await load(core, id, audio: r.audio)
    }

    /// Opens `audio`, one of note `id`'s recordings, by its file name (as a time in a note names it).
    func load(_ core: CoreBridge, _ id: String, audio: String) async {
        release()
        do {
            let src = try await core.call { try $0.recordingFile(id, audio: audio) }
            let wav = FileManager.default.temporaryDirectory.appendingPathComponent("audire-play-\(UUID().uuidString).wav")
            try await offMain {
                let raw = wav.appendingPathExtension("raw")
                defer { try? FileManager.default.removeItem(at: raw) }
                try AudireAudio.decode(URL(fileURLWithPath: src), toRaw: raw)
                let body = try Data(contentsOf: raw, options: .mappedIfSafe)
                var d = Audire.wavHeader(dataBytes: body.count)
                d.append(body)
                try d.write(to: wav)
            }
            try AVAudioSession.sharedInstance().setCategory(.playback, mode: .spokenAudio)
            let p = try AVAudioPlayer(contentsOf: wav)
            p.enableRate = true
            p.prepareToPlay()
            player = p; file = wav; lengthMs = Int64(p.duration * 1000); ready = true
        } catch { failed = "The audio couldn't be played: \(whyText(error, "it couldn't be read"))" }
    }

    func toggle() {
        guard let p = player else { return }
        if p.isPlaying { p.pause() } else { try? AVAudioSession.sharedInstance().setActive(true); p.rate = speed; p.play() }
        playingChanged()
    }

    func seek(_ ms: Int64, play: Bool = false) {
        guard let p = player else { return }
        p.currentTime = Double(min(max(ms, 0), lengthMs)) / 1000
        positionMs = ms
        if play && !p.isPlaying { try? AVAudioSession.sharedInstance().setActive(true); p.rate = speed; p.play() }
        playingChanged()
    }

    func nextSpeed() {
        speed = speed == 1 ? 1.25 : speed == 1.25 ? 1.5 : speed == 1.5 ? 2 : 1
        player?.rate = speed
    }

    private func playingChanged() {
        playing = player?.isPlaying ?? false
        ticker?.invalidate()
        if playing {
            ticker = Timer.scheduledTimer(withTimeInterval: 0.2, repeats: true) { [weak self] _ in
                Task { @MainActor [weak self] in
                    guard let self, let p = self.player else { return }
                    self.positionMs = Int64(p.currentTime * 1000)
                    if !p.isPlaying { self.playing = false; self.ticker?.invalidate() }
                }
            }
        }
    }

    /// Shows why nothing can be played, in place of the controls.
    func fail(_ why: String) { release(); failed = why }

    func release() {
        ticker?.invalidate(); ticker = nil
        player?.stop(); player = nil
        if let file { try? FileManager.default.removeItem(at: file) }
        file = nil; ready = false; playing = false; positionMs = 0; failed = nil
    }
}

struct PlayerBar: View {
    @ObservedObject var player: AudirePlayer
    var stacked = false // the wide layout's panel: the bar across the top, the buttons and times under it
    @State private var dragging: Double?

    private var slider: some View {
        Slider(value: Binding(get: { dragging ?? (player.lengthMs > 0 ? Double(player.positionMs) / Double(player.lengthMs) : 0) }, set: { dragging = $0 }),
               onEditingChanged: { editing in if !editing, let d = dragging { player.seek(Int64(d * Double(player.lengthMs))); dragging = nil } })
            .tint(Sty.honey)
    }

    var body: some View {
        if stacked {
            VStack(spacing: StySize.space2) {
                slider
                HStack(spacing: StySize.space2) {
                    Text(Audire.clock(player.positionMs)).font(StyType.small).foregroundStyle(Sty.inkMuted).monospacedDigit()
                    Spacer(minLength: 0)
                    Button(player.speed == 1 ? "1×" : "\(player.speed.formatted())×") { player.nextSpeed() }.buttonStyle(StyTextButtonStyle())
                    Button { player.toggle() } label: {
                        Image(systemName: player.playing ? "pause.fill" : "play.fill").font(.system(.title3, weight: .semibold)).foregroundStyle(Sty.onHoney)
                            .frame(width: 52, height: 52).background(Sty.honey, in: StyShape.md)
                    }
                    .buttonStyle(.plain).accessibilityLabel(player.playing ? "Pause" : "Play")
                    Spacer(minLength: 0)
                    Text(Audire.clock(player.lengthMs)).font(StyType.small).foregroundStyle(Sty.inkMuted).monospacedDigit()
                }
            }
        } else {
            row
        }
    }

    private var row: some View {
        HStack(spacing: StySize.space3) {
            Button { player.toggle() } label: {
                Image(systemName: player.playing ? "pause.fill" : "play.fill").font(.system(.body, weight: .semibold)).foregroundStyle(Sty.onHoney)
                    .frame(width: StySize.touch, height: StySize.touch).background(Sty.honey, in: StyShape.md)
            }
            .buttonStyle(.plain).accessibilityLabel(player.playing ? "Pause" : "Play")
            Text(Audire.clock(player.positionMs)).font(StyType.small).foregroundStyle(Sty.inkMuted).monospacedDigit()
            slider
            Text(Audire.clock(player.lengthMs)).font(StyType.small).foregroundStyle(Sty.inkMuted).monospacedDigit()
            Button(player.speed == 1 ? "1×" : "\(player.speed.formatted())×") { player.nextSpeed() }.buttonStyle(StyTextButtonStyle())
        }
    }
}
