// Untested: written on Linux from PathPanel.kt; not compiled until it is built on a Mac.
import SwiftUI
import StyliKit

/// The Paths section of the Nexus: the list of paths and the suggested ones, or the picked path with its overview and its
/// stops. `route` says which stops have a spot on the map; tapping one of those flies the map to it (`onFocusStop`).
struct PathsPanel: View {
    @ObservedObject var ctl: PathController
    let route: PathRules.Route?
    var suggest = true // Nexus setting "Suggested paths"
    let onFocusStop: (Int) -> Void
    let onOpen: (LocalNote) -> Void
    var stop: PathStopInfo? = nil // the stop picked on the map: the panel shows it in place of the path's overview
    var onLeaveStop: () -> Void = {}
    var grab: SheetGrab? = nil // the phone's sheet: a drag on the header moves it
    var onTall: () -> Void = {} // the keyboard is coming up: the sheet stands tall
    let onClose: () -> Void

    var body: some View {
        if ctl.id == nil { PathList(ctl: ctl, suggest: suggest, grab: grab, onTall: onTall, onClose: onClose) } else {
            PathDetail(ctl: ctl, route: route, stop: stop, grab: grab, onFocusStop: onFocusStop, onOpen: onOpen, onLeaveStop: onLeaveStop, onClose: onClose)
        }
    }
}

private let CLOSE_X = "M18 6L6 18M6 6l12 12"
private let SEARCH = "M11 4a7 7 0 100 14 7 7 0 100-14M20 20l-4.3-4.3"

/// The Paths sheet's grab on a phone: a drag moves the sheet with the finger (`move`, by how far down), and letting go settles
/// it (`drop`, by how far a flick would carry it).
struct SheetGrab {
    let move: (CGFloat) -> Void
    let drop: (CGFloat) -> Void
}

extension View {
    /// A drag here moves the Paths sheet; with no grab (a wide screen) the drag is off. Uses highPriorityGesture
    /// on the grab handle and header so vertical drags always track the finger smoothly without fighting ScrollViews.
    func sheetGrab(_ g: SheetGrab?, priority: Bool = false) -> some View {
        let drag = DragGesture(minimumDistance: 4, coordinateSpace: .global)
            .onChanged { g?.move($0.translation.height) }
            .onEnded { g?.drop($0.predictedEndTranslation.height) }
        return Group {
            if g == nil {
                self
            } else if priority {
                self.highPriorityGesture(drag)
            } else {
                self.simultaneousGesture(drag)
            }
        }
    }
}

/// The stop picked on the map, as the Nexus knows it: which stop, its note, and that note on this device.
struct PathStopInfo {
    let stop: Int
    let noteId: String
    let folder: String
    let file: LocalNote?
    let looked: Bool
}

private struct PathList: View {
    @ObservedObject var ctl: PathController
    let suggest: Bool
    let grab: SheetGrab?
    let onTall: () -> Void
    let onClose: () -> Void
    @EnvironmentObject private var core: CoreBridge
    @State private var searching = false // the search field in place of the header
    @State private var query = ""
    @FocusState private var searchFocus: Bool
    @State private var paths: [SyncCore.PathListed]?
    @State private var why = ""
    @State private var suggested: [SyncCore.SuggestedPath] = []
    @State private var busy = false
    @State private var naming = false
    @State private var notice: String?

    var body: some View {
        let q = query.trimmingCharacters(in: .whitespacesAndNewlines)
        let shown = (paths ?? []).filter { q.isEmpty || $0.title.localizedCaseInsensitiveContains(q) || $0.about.localizedCaseInsensitiveContains(q) }
        VStack(alignment: .leading, spacing: StySize.space2) {
            HStack(spacing: StySize.space2) {
                if searching {
                    TextField("Find a path", text: $query).font(StyType.body).foregroundStyle(Sty.ink)
                        .focused($searchFocus).submitLabel(.search)
                        .padding(StySize.space2).overlay { StyShape.md.strokeBorder(Sty.edge, lineWidth: 1) }
                        .onAppear { searchFocus = true }
                    IconBtn("Stop finding", CLOSE_X) { searching = false; query = "" }
                } else {
                    Text("Paths").font(StyType.heading).foregroundStyle(Sty.ink).frame(maxWidth: .infinity, alignment: .leading)
                    IconBtn("Find a path", SEARCH) { searching = true }
                    Button("New path") { naming = true }.buttonStyle(StyButtonStyle(primary: true))
                    IconBtn("Close", CLOSE_X, action: onClose)
                }
            }
            .sheetGrab(grab, priority: true)
            .onChange(of: searchFocus) { _, on in if on { onTall() } }
            if searching && !q.isEmpty && shown.isEmpty && paths?.isEmpty == false {
                Text("No paths match.").font(StyType.body).foregroundStyle(Sty.inkMuted)
            }
            if !why.isEmpty { Text(why).font(StyType.body).foregroundStyle(Sty.inkMuted) }
            if paths == nil && why.isEmpty {
                Text("Loading…").font(StyType.body).foregroundStyle(Sty.inkMuted)
            } else if paths?.isEmpty == true {
                Text("No paths yet. A path is a way through your notes, in the order you choose.").font(StyType.body).foregroundStyle(Sty.inkMuted)
            }
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 0) {
                    ForEach(shown, id: \.id) { p in
                        Button { ctl.open(p.id) } label: {
                            VStack(alignment: .leading, spacing: StySize.space1) {
                                Text(p.title.isEmpty ? "An untitled path" : p.title).font(StyType.bodyStrong).foregroundStyle(Sty.honeyText)
                                Text(PathRules.stopCount(p.stops) + (p.about.isEmpty ? "" : " · " + p.about))
                                    .font(StyType.small).foregroundStyle(Sty.inkMuted).lineLimit(2)
                            }
                            .frame(maxWidth: .infinity, minHeight: 48, alignment: .leading).padding(.vertical, StySize.space2)
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        Divider().overlay(Sty.border)
                    }
                    if !suggested.isEmpty && !searching {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("Suggested").font(StyType.bodyStrong).foregroundStyle(Sty.ink)
                            Text("Paths put together from notes that belong together. Nothing is saved until you accept one.").font(StyType.small).foregroundStyle(Sty.inkMuted)
                        }
                        .padding(.top, StySize.space5)
                        ForEach(suggested, id: \.key) { p in suggestion(p) }
                    }
                }
            }
        }
        // A shortcut outside the panel (the Nexus one in the menu bar) can ask it to start a new path.
        .onChange(of: ctl.creatingPath, initial: true) { _, on in
            guard on else { return }
            ctl.creatingPath = false
            naming = true
        }
        .task(id: ctl.listed) {
            let api = core.api
            do {
                paths = try await offMain { try api?.paths() } ?? []
                why = ""
            } catch {
                if !Task.isCancelled { why = whyText(error, "The paths could not be read.") }
            }
        }
        // Asked of the atrium once each time the list shows, not on every change (it is a network call).
        .task(id: suggest) {
            guard suggest else { suggested = []; return }
            let api = core.api; suggested = (try? await offMain { api?.suggestedPaths() }) ?? []
        }
        .sheet(isPresented: $naming) { NewPathDialog(ctl: ctl) { naming = false }.presentationDetents([.medium]) }
        .notice($notice)
    }

    private func suggestion(_ p: SyncCore.SuggestedPath) -> some View {
        VStack(alignment: .leading, spacing: StySize.space1) {
            Text(p.title).font(StyType.bodyStrong).foregroundStyle(Sty.honeyText)
            if !p.about.isEmpty { Text(p.about).font(StyType.small).foregroundStyle(Sty.inkMuted) }
            ForEach(Array(p.steps.enumerated()), id: \.offset) { i, step in
                Text(PathRules.roman(i + 1) + ". " + suggestedStepText(step)).font(StyType.body).foregroundStyle(Sty.ink)
            }
            HStack(spacing: StySize.space2) {
                Button("Accept") { act(p) { try $0.acceptSuggested(p.key) } }.buttonStyle(StyButtonStyle(primary: true)).disabled(busy)
                Button("Not now") { act(p) { try $0.dismissSuggested(p.key); return nil } }.buttonStyle(StyButtonStyle()).disabled(busy)
            }
            .padding(.top, StySize.space1)
            Divider().overlay(Sty.border).padding(.top, StySize.space2)
        }
        .padding(.vertical, StySize.space2)
    }

    private func act(_ p: SyncCore.SuggestedPath, _ work: @escaping (CoreAPI) throws -> String?) {
        busy = true
        Task { @MainActor in
            defer { busy = false }
            do {
                guard let api = core.api else { throw IOException("The sync core is still starting.") }
                let opened = try await offMain { try work(api) }
                suggested.removeAll { $0.key == p.key }
                if let opened { ctl.open(opened) }
            } catch {
                notice = whyText(error, "Something went wrong.")
            }
        }
    }
}

/// "New path": a title, then taps on the map add notes in the order tapped.
private struct NewPathDialog: View {
    let ctl: PathController
    let onDone: () -> Void
    @EnvironmentObject private var core: CoreBridge
    @State private var name = ""
    @State private var making = false // making a path takes seconds on a large vault: one tap, one path
    @State private var notice: String?
    @FocusState private var focused: Bool

    var body: some View {
        NavigationStack {
            VStack(alignment: .leading, spacing: StySize.space3) {
                Text("Next, tap notes on the map to add them in the order you tap.").font(StyType.small).foregroundStyle(Sty.inkMuted)
                TextField("Title", text: $name).textFieldStyle(.roundedBorder).font(StyType.body).focused($focused)
                Button { create() } label: { SteadyText(making ? "Creating…" : "Create path", all: ["Creating…", "Create path"]) }
                    .buttonStyle(StyButtonStyle(primary: true))
                    .disabled(name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || making)
                Spacer()
            }
            .padding(StySize.space4)
            .navigationTitle("New path").navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Cancel", action: onDone).disabled(making) } }
        }
        .interactiveDismissDisabled(making)
        .onAppear { focused = true }
        .notice($notice)
    }

    private func create() {
        let t = name.trimmingCharacters(in: .whitespacesAndNewlines)
        making = true
        Task { @MainActor in
            defer { making = false }
            do {
                guard let api = core.api else { throw IOException("The sync core is still starting.") }
                let made = try await offMain { try api.newPath(t) }
                onDone()
                ctl.open(made)
                ctl.adding = true
            } catch {
                notice = whyText(error, "This path could not be made.")
            }
        }
    }
}

private struct PathDetail: View {
    @ObservedObject var ctl: PathController
    let route: PathRules.Route?
    let stop: PathStopInfo?
    let grab: SheetGrab?
    let onFocusStop: (Int) -> Void
    let onOpen: (LocalNote) -> Void
    let onLeaveStop: () -> Void
    let onClose: () -> Void
    @State private var title = ""
    // A stop being dragged by its grip: which, how far, and its height, so the stops it passes step aside.
    @State private var dragIndex: Int?
    @State private var dragDY: CGFloat = 0
    @State private var dragH: CGFloat = 0
    @State private var description = ""
    @State private var finding = false
    @FocusState private var field: Field?

    private enum Field { case title, description }

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            // One row: back (to the path's overview from a stop, else to every path), the path's name (tap to rename), Close.
            HStack(spacing: StySize.space2) {
                if stop != nil {
                    Button("Overview", action: onLeaveStop).buttonStyle(StyTextButtonStyle())
                } else {
                    Button("All paths") { onLeaveStop(); ctl.open(nil) }.buttonStyle(StyTextButtonStyle())
                }
                TextField("Title", text: $title)
                    .font(StyType.heading).foregroundStyle(Sty.ink).multilineTextAlignment(.center).lineLimit(1)
                    .focused($field, equals: .title).disabled(ctl.conflict || !ctl.ready).submitLabel(.done)
                    .onSubmit { field = nil }
                    .accessibilityLabel("Path name")
                    .frame(maxWidth: .infinity)
                IconBtn("Close", CLOSE_X) { onLeaveStop(); ctl.open(nil); onClose() }
            }
            .sheetGrab(grab, priority: true)
            // Always-visible compact traversal bar when viewing a stop, so even in the smallest folded sheet state
            // the user can see which stop they are on and tap clear, clickable prev/next arrows to traverse the path.
            if let stop, ctl.ready, ctl.entries.indices.contains(stop.stop) {
                PathTraversalBar(ctl: ctl, stop: stop.stop, onStop: onFocusStop)
                    .sheetGrab(grab, priority: true)
            }
            if !ctl.failed.isEmpty {
                Text(ctl.failed).font(StyType.body).foregroundStyle(Sty.inkMuted)
                Button("Try again") { ctl.reload() }.buttonStyle(StyButtonStyle())
            } else if !ctl.ready {
                Text("Loading…").font(StyType.body).foregroundStyle(Sty.inkMuted)
            } else if let stop, ctl.entries.indices.contains(stop.stop) {
                PathStopView(ctl: ctl, info: stop, onStop: onFocusStop, onOpen: onOpen)
            } else {
                ScrollView { content } // scrolls on its own, so the stops can be long
            }
        }
        .onAppear { title = ctl.title; description = ctl.description }
        .onChange(of: ctl.title) { _, t in if field != .title { title = t } }
        .onChange(of: ctl.description) { _, d in if field != .description { description = d } }
        .onChange(of: ctl.id) { _, _ in title = ctl.title; description = ctl.description }
        .onChange(of: field) { old, _ in
            if old == .title { ctl.commitTitle(title) }
            if old == .description { ctl.commitDescription(description) }
        }
        .sheet(isPresented: $finding) { PathFindDialog(ctl: ctl) { finding = false } }
    }

    private var content: some View {
        let lock = ctl.conflict
        return VStack(alignment: .leading, spacing: StySize.space2) {
            // Primary action at the very top: yellow button to tap notes on the map and add them.
            if !lock {
                FlowRow {
                    if ctl.adding {
                        Button("Done adding") { ctl.adding = false }.buttonStyle(StyButtonStyle(primary: true))
                    } else {
                        Button("Tap notes to add them") { ctl.adding = true }.buttonStyle(StyButtonStyle(primary: true))
                    }
                    Button("Find a note") { finding = true }.buttonStyle(StyButtonStyle())
                }
                if ctl.adding {
                    Text("Tap notes on the map to add them, in order.").font(StyType.small).foregroundStyle(Sty.honeyText)
                }
            }
            TextField("What this path is for", text: $description, axis: .vertical)
                .lineLimit(2...)
                .font(StyType.body).foregroundStyle(Sty.ink)
                .focused($field, equals: .description).disabled(lock)
                .onChange(of: description) { _, d in if d.count > 400 { description = String(d.prefix(400)) } }
                .padding(StySize.space2).overlay { StyShape.md.strokeBorder(Sty.edge, lineWidth: 1) }
            if lock {
                Text("This path was changed on two devices. Settle it in the editor first.").font(StyType.small).foregroundStyle(Sty.inkMuted)
                if let f = ctl.local[ctl.path], f.canOpen { Button("Open in the editor") { onOpen(f) }.buttonStyle(StyButtonStyle()) }
            }

            PathOverviewSection(ctl: ctl)

            Text(ctl.entries.isEmpty ? "Stops" : PathRules.stopCount(ctl.entries.count)).font(StyType.bodyStrong).foregroundStyle(Sty.ink)
                .padding(.top, StySize.space3)
            if ctl.entries.isEmpty { Text("No stops yet. Tap notes on the map, or find one by name.").font(StyType.body).foregroundStyle(Sty.inkMuted) }
            let target = dragIndex.map { dragTarget($0, Float(dragDY), Float(dragH), ctl.entries.count) }
            ForEach(Array(ctl.entries.enumerated()), id: \.offset) { i, e in
                StopRow(ctl: ctl, index: i, entry: e, onMap: (route?.at.indices.contains(i) == true) && route!.at[i] >= 0, lock: lock,
                        offset: dragIndex == i ? dragDY : stepAside(i, target), dragging: dragIndex == i,
                        onDrag: { dy, h in dragIndex = i; dragDY = dy; dragH = h }, onDrop: drop,
                        onFocusStop: onFocusStop, onOpen: onOpen)
                    .id("\(i)-\(e.path)")
            }
        }
    }

    /// How far stop `i` steps aside while another is dragged towards `target`: up or down by the dragged stop's height.
    private func stepAside(_ i: Int, _ target: Int?) -> CGFloat {
        guard let from = dragIndex, let to = target else { return 0 }
        if from < i && i <= to { return -dragH }
        if to <= i && i < from { return dragH }
        return 0
    }

    private func drop() {
        guard let from = dragIndex else { return }
        let to = dragTarget(from, Float(dragDY), Float(dragH), ctl.entries.count)
        // The rows take their new places at once: easing them back from where they stood aside would flash the wrong stop.
        var t = Transaction(); t.disablesAnimations = true
        withTransaction(t) { dragIndex = nil; dragDY = 0; ctl.move(from, to) }
    }
}

/// One stop: its numeral, its note (tap: show it on the map), where this device is, the note's state, a note about the stop.
private struct StopRow: View {
    @ObservedObject var ctl: PathController
    let index: Int
    let entry: SyncCore.PathEntry
    let onMap: Bool
    let lock: Bool
    let offset: CGFloat // where the row is drawn: under the finger while dragged, or stepped aside for the one dragged
    let dragging: Bool
    let onDrag: (CGFloat, CGFloat) -> Void // how far it is dragged, and this row's height
    let onDrop: () -> Void
    let onFocusStop: (Int) -> Void
    let onOpen: (LocalNote) -> Void
    @EnvironmentObject private var model: LibraryModel
    @State private var comment = ""
    @State private var height: CGFloat = 0
    @FocusState private var focused: Bool

    var body: some View {
        let file = ctl.fileOf(entry)
        let i = index
        VStack(alignment: .leading, spacing: StySize.space1) {
            HStack(spacing: 0) {
                if !lock {
                    Image(systemName: "line.3.horizontal").foregroundStyle(Sty.inkMuted)
                        .frame(width: 40, height: 40).contentShape(Rectangle())
                        // On the screen, not the row: the row moves under the finger.
                        .gesture(DragGesture(coordinateSpace: .global)
                            .onChanged { onDrag($0.translation.height, height) }
                            .onEnded { _ in onDrop() })
                        .accessibilityLabel("Drag to reorder")
                }
                Text(PathRules.roman(i + 1)).font(StyType.heading.weight(.regular)).foregroundStyle(Sty.honeyText)
                    .frame(width: 36, alignment: .leading).accessibilityLabel("Stop \(i + 1)")
                cover(file).padding(.trailing, StySize.space2)
                Button {
                    if onMap { onFocusStop(i) } else if let file, file.canOpen { ctl.visited(entry.id); onOpen(file) }
                } label: {
                    Text(entry.title.isEmpty ? "An untitled note" : entry.title).font(StyType.bodyStrong)
                        .foregroundStyle(onMap || file?.canOpen == true ? Sty.honeyText : Sty.ink)
                        .frame(maxWidth: .infinity, minHeight: 40, alignment: .leading)
                }
                .buttonStyle(.plain).disabled(!(onMap || file?.canOpen == true))
                if !entry.id.isEmpty && entry.id == ctl.here { Chip(text: "You are here") }
                if !lock { IconBtn("Remove \(entry.title) from this path", CLOSE_X) { ctl.remove(i) } }
            }
            let earlier = (!lock && i > 0) ? ctl.entries.prefix(i).enumerated().compactMap { idx, pe in pe.id.isEmpty ? nil : (idx, pe) } : []
            if earlier.count > 1 {
                let curParents = PathRules.parentsOf(ctl.entries, i)
                FlowLayout(spacing: StySize.space1, lineSpacing: StySize.space1) {
                    Text("From:").font(StyType.caption).foregroundStyle(Sty.inkMuted)
                    ForEach(earlier, id: \.0) { idx, pe in
                        let on = curParents.contains(idx)
                        Button { ctl.toggleParent(i, pe.id) } label: {
                            Text(PathRules.roman(idx + 1))
                                .font(StyType.caption).foregroundStyle(on ? Sty.honeyText : Sty.inkMuted)
                                .padding(.horizontal, StySize.space2).padding(.vertical, 4)
                                .background(on ? Sty.honeyTint : Sty.bg, in: Capsule())
                                .overlay(Capsule().strokeBorder(on ? Sty.honeyText : Sty.edge, lineWidth: 1))
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel("Branch from \(pe.title)")
                    }
                }
            }
            if let s = PathRules.stateText(entry.state) {
                HStack {
                    Text(s).font(StyType.small).foregroundStyle(Sty.inkMuted)
                    if !lock && entry.state == "not_here" { Button("Download") { ctl.download(entry) }.buttonStyle(StyTextButtonStyle()) }
                    if !lock && entry.state == "trash" { Button("Restore") { ctl.restore(entry) }.buttonStyle(StyTextButtonStyle()) }
                }
            }
            if !onMap && entry.state == "here" { Text(PathRules.offMapText(entry.state)).font(StyType.small).foregroundStyle(Sty.inkMuted) }
            TextField("About this stop", text: $comment, axis: .vertical)
                .font(StyType.body).foregroundStyle(Sty.ink)
                .focused($focused).disabled(lock)
                .padding(StySize.space2).overlay { StyShape.md.strokeBorder(Sty.edge, lineWidth: 1) }
                .accessibilityLabel("About \(entry.title) on this path")
            Divider().overlay(Sty.border).padding(.top, StySize.space1)
        }
        .padding(.vertical, StySize.space2)
        .background(GeometryReader { g in Color.clear.onAppear { height = g.size.height }.onChange(of: g.size.height) { _, h in height = h } })
        .background(dragging ? Sty.surface : Color.clear) // lifted over the stops it passes
        .offset(y: offset)
        .animation(styMotion(dragging ? nil : .spring(duration: 0.25)), value: offset) // the dragged row follows the finger; the rest ease aside
        .zIndex(dragging ? 1 : 0)
        .onAppear { comment = entry.comment }
        .onChange(of: entry.comment) { _, c in if !focused { comment = c } }
        .onChange(of: focused) { _, on in if !on { ctl.setComment(i, comment) } }
    }

    /// The note's cover, small, as the Nexus list shows it; the Nexus mark when it is not on this device.
    private func cover(_ file: LocalNote?) -> some View {
        Group {
            if let file, let nf = NotePreview.libraryFile(file, model) {
                CoverView(file: nf, width: 30, height: 40, refresh: model.version)
            } else {
                StyShape.md.fill(Sty.bg).overlay { StyIcon(ic: .nexus, color: Sty.inkMuted, size: 14) }
            }
        }
        .frame(width: 30, height: 40)
        .clipShape(StyShape.md)
        .overlay { StyShape.md.strokeBorder(Sty.edge, lineWidth: 1) }
        .accessibilityHidden(true)
    }
}

/// The path's overview: a few lines that sum up the whole path, written by the reader when asked, with a notice when the stops
/// changed since and the stops it left out. Writing and editing are off while the path is in conflict.
private struct PathOverviewSection: View {
    @ObservedObject var ctl: PathController
    @EnvironmentObject private var core: CoreBridge
    @State private var writing = false
    @State private var problem = ""
    @State private var editing = false
    @State private var text = ""

    var body: some View {
        let shown = ctl.overview
        let ids = PathRules.overviewNotes(ctl.entries)
        let tooMany = ids.count > PathRules.MAX_PATH_NOTES
        let lock = ctl.conflict
        VStack(alignment: .leading, spacing: StySize.space2) {
            Text("Overview").font(StyType.bodyStrong).foregroundStyle(Sty.ink)
            if editing {
                TextField("", text: $text, axis: .vertical).lineLimit(4...)
                    .font(StyType.body).foregroundStyle(Sty.ink)
                    .padding(StySize.space2).overlay { StyShape.md.strokeBorder(Sty.edge, lineWidth: 1) }
                    .accessibilityLabel("The overview")
                HStack(spacing: StySize.space2) {
                    Button("Save") {
                        editing = false
                        let t = text.trimmingCharacters(in: .whitespacesAndNewlines)
                        var next = shown ?? PathOverview("")
                        next.text = t
                        ctl.save(t.isEmpty ? PathOverview("") : next)
                    }.buttonStyle(StyButtonStyle(primary: true))
                    Button("Cancel") { editing = false }.buttonStyle(StyTextButtonStyle())
                }
            } else {
                if let shown {
                    ForEach(Array(shown.text.split(separator: "\n").map(String.init).filter { !$0.trimmingCharacters(in: .whitespaces).isEmpty }.enumerated()), id: \.offset) { _, l in
                        Text(l).font(StyType.body).foregroundStyle(Sty.ink)
                    }
                    if shown.stale { Chip(text: "Stops changed since this was written") }
                    let left = PathRules.skippedTitles(ctl.entries, shown.skip)
                    if !left.isEmpty {
                        Text("Left out because they are locked or empty: \(left.joined(separator: ", ")).").font(StyType.small).foregroundStyle(Sty.inkMuted)
                    }
                } else {
                    Text("A few lines that sum up the whole path, written by your reader when you ask.").font(StyType.small).foregroundStyle(Sty.inkMuted)
                }
                if tooMany { Text("An overview takes up to \(PathRules.MAX_PATH_NOTES) stops.").font(StyType.small).foregroundStyle(Sty.inkMuted) }
                if !problem.isEmpty { Text(problem).font(StyType.small).foregroundStyle(Sty.danger) }
                FlowRow {
                    Button(writing ? "Writing…" : shown != nil ? "Write it again" : "Write an overview") { write(ids, shown) }
                        .buttonStyle(StyButtonStyle())
                        .disabled(lock || tooMany || ids.isEmpty || writing)
                    if shown != nil && !lock {
                        Button("Edit") { text = shown?.text ?? ""; editing = true }.buttonStyle(StyTextButtonStyle())
                        Button("Remove") { ctl.save(PathOverview("")) }.buttonStyle(StyTextButtonStyle())
                    }
                }
            }
        }
        .padding(.top, StySize.space4)
        .onChange(of: ctl.id) { _, _ in writing = false; problem = ""; editing = false }
    }

    private func write(_ ids: [String], _ shown: PathOverview?) {
        writing = true; problem = ""
        let pid = ctl.id
        Task { @MainActor in
            defer { writing = false }
            do {
                guard let api = core.api else { throw IOException("Pair with the atrium to write an overview.") }
                var o = try await offMain { try api.pathOverview(ids) }
                o.extra = shown?.extra ?? ""
                if ctl.id == pid { ctl.save(o) }
            } catch {
                problem = whyText(error, "Something went wrong.")
            }
        }
    }
}

/// Finding a note by name to add to the path: what is on this device first, then what the atrium has.
private struct PathFindDialog: View {
    @ObservedObject var ctl: PathController
    let onDismiss: () -> Void
    @EnvironmentObject private var core: CoreBridge
    @State private var q = ""
    @State private var choices: [SyncCore.PathEntry] = []
    @FocusState private var focus: Bool

    var body: some View {
        NavigationStack {
            VStack(alignment: .leading, spacing: StySize.space2) {
                TextField("Find a note", text: $q).focused($focus).textFieldStyle(.roundedBorder).font(StyType.body)
                if choices.isEmpty && !q.trimmingCharacters(in: .whitespaces).isEmpty {
                    Text("No notes found.").font(StyType.small).foregroundStyle(Sty.inkMuted)
                }
                List(Array(choices.enumerated()), id: \.offset) { _, c in
                    let already = ctl.entries.contains { (!c.id.isEmpty && $0.id == c.id) || $0.path == c.path }
                    Button { ctl.add(c) } label: {
                        VStack(alignment: .leading) {
                            Text(c.title).font(StyType.body).foregroundStyle(already ? Sty.inkMuted : Sty.ink)
                            Text(already ? "Already on this path" : !c.id.isEmpty ? "Not on this device" : (pathTarget(ctl.path, c.path) ?? ""))
                                .font(StyType.small).foregroundStyle(Sty.inkMuted)
                        }
                    }
                    .disabled(already)
                }
                .listStyle(.plain)
            }
            .padding(StySize.space4)
            .navigationTitle("Find a note").navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done", action: onDismiss) } }
        }
        .onAppear { focus = true }
        .task(id: q) {
            if q.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty { choices = []; return }
            try? await Task.sleep(for: .milliseconds(250))
            if Task.isCancelled { return }
            let api = core.api, query = q
            let hits = try? await offMain { api?.searchAtrium(query) }
            if Task.isCancelled { return }
            choices = addChoices(query, ctl.local.mapValues(\.name), hits, ctl.path)
        }
    }
}

/// A stop, in the path's panel (DESIGN.md, Nexus paths, stop view): the note's name and folder on the left, arrows to the
/// stops either side on the right (a sideways swipe does the same), its description, and below, scrolling, the note's sticky notes and
/// to-dos, the way into the note, and moving the stop up or down the path. The note's cover floats beside it on the map.
struct PathStopView: View {
    @ObservedObject var ctl: PathController
    let info: PathStopInfo
    let onStop: (Int) -> Void
    let onOpen: (LocalNote) -> Void
    @EnvironmentObject private var core: CoreBridge
    @State private var comment = ""
    @FocusState private var focused: Bool

    // Closing the path empties its stops before this view is gone, and its body can run once more in between: read the
    // stop only while it is there.
    var body: some View {
        if ctl.entries.indices.contains(info.stop) { page(ctl.entries[info.stop]) }
    }

    private func page(_ e: SyncCore.PathEntry) -> some View {
        let stop = info.stop, last = ctl.entries.count - 1
        return ScrollView {
            VStack(spacing: StySize.space3) {
                // The note's name on the left with its folder beside it, and the arrows to the stops either side on the right.
                HStack(alignment: .center, spacing: StySize.space2) {
                    ViewThatFits(in: .horizontal) {
                        HStack(alignment: .firstTextBaseline, spacing: StySize.space2) { stopTitle(e); stopFolder }
                        VStack(alignment: .leading, spacing: 2) { stopTitle(e); stopFolder }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    let prevs = PathRules.parentsOf(ctl.entries, stop)
                    let nexts = PathRules.childrenOf(ctl.entries, stop)
                    if prevs.count > 1 {
                        FlowLayout(spacing: StySize.space1, lineSpacing: StySize.space1) {
                            ForEach(prevs, id: \.self) { t in
                                branchArrow("Previous stop: \(ctl.entries[t].title)", "‹ \(PathRules.roman(t + 1))") { onStop(t) }
                            }
                        }
                    } else {
                        arrow(left: true, enabled: prevs.first != nil) { if let p = prevs.first { onStop(p) } }
                    }
                    if nexts.count > 1 {
                        FlowLayout(spacing: StySize.space1, lineSpacing: StySize.space1) {
                            ForEach(nexts, id: \.self) { t in
                                branchArrow("Next stop: \(ctl.entries[t].title)", "\(PathRules.roman(t + 1)) ›") { onStop(t) }
                            }
                        }
                    } else {
                        arrow(left: false, enabled: nexts.first != nil) { if let n = nexts.first { onStop(n) } }
                    }
                }
                VStack(alignment: .leading, spacing: StySize.space2) {
                    if !e.id.isEmpty && e.id == ctl.here { Chip(text: "You are here") }
                    TextField("About this stop", text: $comment, axis: .vertical)
                        .font(StyType.body).foregroundStyle(Sty.ink)
                        .focused($focused).disabled(ctl.conflict)
                        .padding(StySize.space2).overlay { StyShape.md.strokeBorder(Sty.edge, lineWidth: 1) }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                VStack(alignment: .leading, spacing: StySize.space2) {
                    NoteCardsSection(store: coreCards(info.noteId, core.api), key: info.noteId)
                    if let file = info.file, file.canOpen {
                        Button("Go to this note") { ctl.visited(e.id); onOpen(file) }.buttonStyle(StyButtonStyle(primary: true))
                    } else if info.file == nil {
                        Text(!info.looked ? "Finding it on this device…" : "This note is not on this device.").font(StyType.small).foregroundStyle(Sty.inkMuted)
                    }
                    if !ctl.conflict {
                        HStack(spacing: StySize.space2) {
                            Button("Move up") { ctl.move(stop, stop - 1); onStop(stop - 1) }.buttonStyle(StyButtonStyle()).disabled(stop == 0)
                            Button("Move down") { ctl.move(stop, stop + 1); onStop(stop + 1) }.buttonStyle(StyButtonStyle()).disabled(stop >= last)
                        }
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            .padding(.vertical, StySize.space2)
        }
        // A swipe that is mostly sideways goes to the next or previous stop; up and down still scroll.
        .simultaneousGesture(DragGesture(minimumDistance: 30).onEnded { g in
            guard abs(g.translation.width) > 60, abs(g.translation.height) < abs(g.translation.width) / 2 else { return }
            let targets = g.translation.width < 0 ? PathRules.childrenOf(ctl.entries, stop) : PathRules.parentsOf(ctl.entries, stop)
            if targets.count == 1, ctl.entries.indices.contains(targets[0]) { onStop(targets[0]) }
        })
        .onAppear { comment = e.comment }
        .onChange(of: stop) { old, s in
            if focused { ctl.setComment(old, comment) }
            if ctl.entries.indices.contains(s) { comment = ctl.entries[s].comment }
        }
        .onChange(of: e.comment) { _, c in if !focused { comment = c } }
        .onChange(of: focused) { _, on in if !on { ctl.setComment(stop, comment) } }
    }

    private func stopTitle(_ e: SyncCore.PathEntry) -> some View {
        Text(e.title).font(StyType.heading).foregroundStyle(Sty.ink).lineLimit(2)
    }

    @ViewBuilder private var stopFolder: some View {
        if !info.folder.isEmpty && info.folder != "." { Text(info.folder).font(StyType.small).foregroundStyle(Sty.inkMuted).lineLimit(1) }
    }

    /// A Roman numeral branch choice shown in place of a single arrow at a fork or rejoin.
    private func branchArrow(_ what: String, _ label: String, _ go: @escaping () -> Void) -> some View {
        Button(action: go) {
            Text(label).font(StyType.ui).foregroundStyle(Sty.honeyText)
                .padding(.horizontal, StySize.space2).padding(.vertical, 6)
                .frame(minHeight: 36)
                .background(Sty.honeyTint, in: Capsule())
                .overlay(Capsule().strokeBorder(Sty.honeyText, lineWidth: 1))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(what)
    }

    /// An arrow beside the stop's name, to the stop before or after it: styled as a tactile clickable button.
    private func arrow(left: Bool, enabled: Bool, _ go: @escaping () -> Void) -> some View {
        Button(action: go) {
            StyIcon(ic: .chevron, color: enabled ? Sty.honeyText : Sty.border, size: 18).rotationEffect(.degrees(left ? 180 : 0))
                .frame(width: 40, height: 36)
                .stySoft(in: StyShape.md, fill: enabled ? Sty.honeyTint : Sty.raise, edge: enabled ? Sty.honeyText : Sty.border)
                .opacity(enabled ? 1 : 0.45)
                .contentShape(StyShape.md)
        }
        .buttonStyle(.plain).disabled(!enabled)
        .accessibilityLabel(left ? "Previous stop" : "Next stop")
    }
}

/// Compact always-visible stop traversal strip shown under the header (even in the smallest folded sheet state).
private struct PathTraversalBar: View {
    @ObservedObject var ctl: PathController
    let stop: Int
    let onStop: (Int) -> Void

    var body: some View {
        let prevs = PathRules.parentsOf(ctl.entries, stop)
        let nexts = PathRules.childrenOf(ctl.entries, stop)
        HStack(spacing: StySize.space2) {
            navButton(left: true, enabled: prevs.first != nil) { if let p = prevs.first { onStop(p) } }
            Text("Stop \(PathRules.roman(stop + 1)) of \(ctl.entries.count)")
                .font(StyType.ui).foregroundStyle(Sty.honeyText)
                .frame(maxWidth: .infinity)
                .lineLimit(1)
            navButton(left: false, enabled: nexts.first != nil) { if let n = nexts.first { onStop(n) } }
        }
    }

    private func navButton(left: Bool, enabled: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            StyIcon(ic: .chevron, color: enabled ? Sty.honeyText : Sty.border, size: 16)
                .rotationEffect(.degrees(left ? 180 : 0))
                .frame(width: 40, height: 34)
                .stySoft(in: StyShape.md, fill: enabled ? Sty.honeyTint : Sty.raise, edge: enabled ? Sty.honeyText : Sty.border)
                .opacity(enabled ? 1 : 0.42)
                .contentShape(StyShape.md)
        }
        .buttonStyle(.plain)
        .disabled(!enabled)
        .accessibilityLabel(left ? "Previous stop" : "Next stop")
    }
}
