// Untested: written on Linux from ItinerariumScreen.kt; not compiled until it is built on a Mac.
import SwiftUI
import StyliKit

/// The Itinerarium tab: the paths on this device, by title, a button to start one, and the paths the atrium suggests. A path
/// opens in place, over the list, and comes back here when it is closed.
struct ItinerariumView: View {
    /// A path to open at once (a path just started from the Nexus), and what to call once it is open.
    var start: String? = nil
    var onStarted: () -> Void = {}
    @EnvironmentObject private var core: CoreBridge
    @State private var open: String?
    @State private var paths: [SyncCore.PathListed]?
    @State private var why: String?
    @State private var naming = false
    @State private var name = ""
    @State private var suggested: [SyncCore.SuggestedPath] = []
    @State private var busy = false
    @State private var notice: String?

    var body: some View {
        Group {
            if let id = open {
                ItinPathView(id: id) { open = nil }
            } else {
                list
            }
        }
        .background(Sty.bg.ignoresSafeArea())
        .onChange(of: start, initial: true) { _, s in if let s { open = s; onStarted() } }
        .notice($notice)
    }

    private var lead: String {
        if paths == nil && why == nil && core.api != nil { return "Reading your paths…" }
        if paths?.isEmpty ?? true { return "No paths yet. Make one with New path, or from a note in the Nexus." }
        return "Paths you choose through your notes, in an order you set."
    }

    private var list: some View {
        let now = Int(Date().timeIntervalSince1970 * 1000)
        return ScrollView {
            LazyVStack(alignment: .leading, spacing: 0) {
                HStack(spacing: StySize.space2) {
                    Text("Itinerarium").font(StyType.title).foregroundStyle(Sty.ink).frame(maxWidth: .infinity, alignment: .leading)
                    Button("New path") { name = ""; naming = true }.buttonStyle(StyButtonStyle(primary: true))
                }
                Text(lead).font(StyType.body).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space2)
                if core.api == nil {
                    Text("The sync core is still starting.").font(StyType.body).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space4)
                } else if let why {
                    Text(why).font(StyType.body).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space4)
                }
                ForEach(paths ?? [], id: \.id) { p in
                    Button { open = p.id } label: {
                        VStack(alignment: .leading, spacing: StySize.space1) {
                            Text(p.title.trimmingCharacters(in: .whitespaces).isEmpty ? "An untitled path" : p.title)
                                .font(StyType.bodyStrong).foregroundStyle(Sty.honeyText)
                            let place = itinPlace(p.path)
                            Text((place.isEmpty ? "" : place + " · ") + agoText(now, p.modified)).font(StyType.small).foregroundStyle(Sty.inkMuted)
                        }
                        .frame(maxWidth: .infinity, alignment: .leading).padding(.vertical, StySize.space3).contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    Divider().overlay(Sty.border)
                }
                if !suggested.isEmpty {
                    VStack(alignment: .leading, spacing: StySize.space1) {
                        Text("Suggested").font(StyType.heading).foregroundStyle(Sty.ink)
                        Text("Paths the AI put together from notes that belong together. Nothing is saved until you accept one.")
                            .font(StyType.body).foregroundStyle(Sty.inkMuted)
                    }
                    .padding(.top, StySize.space6)
                    ForEach(suggested, id: \.key) { p in suggestion(p) }
                }
            }
            .padding(StySize.space5)
            .frame(maxWidth: 900, alignment: .leading)
            .frame(maxWidth: .infinity)
        }
        .task(id: "\(core.changes) \(core.api != nil)") { await readPaths() } // read again when the core opens or changes notes
        // Asked of the atrium once each time the list shows, not on every change here (it is a network call).
        .task(id: core.api != nil) { await readSuggested() }
        .alert("New path", isPresented: $naming) {
            TextField("Name", text: $name)
            Button("Make path") { make(name.trimmingCharacters(in: .whitespacesAndNewlines)) }
                .disabled(name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            Button("Cancel", role: .cancel) {}
        }
    }

    private func suggestion(_ p: SyncCore.SuggestedPath) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            Text(p.title).font(StyType.bodyStrong).foregroundStyle(Sty.honeyText)
            Text(p.about).font(StyType.small).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space1)
            ForEach(Array(p.steps.enumerated()), id: \.offset) { i, step in
                Text("\(i + 1). " + suggestedStepText(step)).font(StyType.body).foregroundStyle(Sty.ink)
            }
            HStack(spacing: StySize.space2) {
                Button("Accept") { act { api in let id = try await offMain { try api.acceptSuggested(p.key) }; drop(p); open = id } }
                    .buttonStyle(StyButtonStyle(primary: true))
                Button("Not now") { act { api in try await offMain { try api.dismissSuggested(p.key) }; drop(p) } }
                    .buttonStyle(StyTextButtonStyle())
            }
            .disabled(busy)
            .padding(.top, StySize.space2)
            Divider().overlay(Sty.border).padding(.top, StySize.space3)
        }
        .padding(.vertical, StySize.space3)
    }

    private func drop(_ p: SyncCore.SuggestedPath) { suggested.removeAll { $0.key == p.key } }

    /// Accept or Not now on a suggestion: one at a time, and what went wrong said.
    private func act(_ work: @escaping (CoreAPI) async throws -> Void) {
        Task { @MainActor in
            busy = true
            defer { busy = false }
            do {
                guard let api = core.api else { throw IOException("The sync core is still starting.") }
                try await work(api)
            } catch {
                notice = whyText(error, "That could not be done.")
            }
        }
    }

    private func readPaths() async {
        guard let api = core.api else { return }
        do {
            let got = try await offMain { try api.itineraria() }
            paths = got; why = nil
        } catch {
            if Task.isCancelled { return }
            why = whyText(error, "The paths could not be read.")
        }
    }

    private func readSuggested() async {
        guard let api = core.api else { return }
        suggested = (try? await offMain { api.suggestedPaths() }) ?? []
    }

    private func make(_ title: String) {
        Task { @MainActor in
            do {
                guard let api = core.api else { throw IOException("This path could not be made.") }
                open = try await offMain { try api.newPath(title) }
            } catch {
                notice = whyText(error, "This path could not be made.")
            }
        }
    }
}
