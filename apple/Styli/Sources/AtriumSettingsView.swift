import SwiftUI
import Stylicore

/// Settings, Atrium (AtriumSettings.kt): the atrium's own settings, read and changed on the atrium (DESIGN.md, "Atrium
/// settings from any device"). Each change is sent at once, alone; while the atrium is away the last settings heard are
/// shown, greyed. The same rows, in the same words, as the web page's Atrium sections and the tablet's.
private enum AtriumRow {
    case toggle(String, String, String = "", inverted: Bool = false)
    case number(String, String, String = "")
    case words(String, String, String = "")
    case key(String, String) // a reader's task and the label

    var id: String {
        switch self {
        case let .toggle(p, _, _, _), let .number(p, _, _), let .words(p, _, _): return p
        case let .key(t, _): return "key." + t
        }
    }
}

private let atriumCards: [(String, [AtriumRow])] = [
    ("This Atrium", [.words("name", "Atrium name", "Shown at the top of the Atrium dashboard.")]),
    ("AI", [
        .toggle("ai.filer_on", "Let the AI file notes"),
        .toggle("ai.quick_notes_stay", "File quick notes", "Quick notes wait in the Quick notes folder until the reader files them. Off, they stay in Quick notes.", inverted: true),
        .toggle("ai.linker_on", "Find related notes", "Looks for notes about the same thing and lists them under each note. It changes nothing in your notes."),
        .toggle("ai.link_nightly", "Find related notes every night"),
        .number("ai.link_hour", "Hour to start, 0 to 23"),
        .number("ai.idle_minutes", "Wait before converting, in minutes", "0 means 20 minutes."),
    ]),
    ("Readers", [
        .words("ai.conversion.server", "Reader address", "An OpenAI-compatible server, such as localhost:11434/v1 for Ollama."),
        .words("ai.conversion.model", "Model"),
        .key("conversion", "Reader API key"),
        .words("ai.filing.server", "Filing reader address"),
        .words("ai.filing.model", "Filing model"),
        .key("filing", "Filing API key"),
        .words("ai.linking.server", "Linking reader address"),
        .words("ai.linking.model", "Linking model"),
        .key("linking", "Linking API key"),
    ]),
    ("Version history", [
        .toggle("history.on", "Keep older versions of notes"),
        .number("history.window_minutes", "Combine saves made within, in minutes", "0 keeps every save as its own version."),
        .number("history.max_versions", "Keep at most this many versions of each note"),
        .number("history.max_age_days", "Delete versions older than, in days"),
    ]),
    ("Time check", [
        .toggle("time_check.on", "Check the clock before deleting anything", "It sends none of your notes to the time server."),
        .words("time_check.server", "Time server", "Like pool.ntp.org, or your router's address."),
    ]),
]

/// Atrium settings shown on another page of Settings, not under Atrium: the trash's days on Trash, the suggested paths'
/// order on Nexus (Brayden's settings fixes, 2026-12-19).
private let elsewhereCards: [(String, [AtriumRow])] = [
    ("Trash", [.number("trash_retention_days", "Keep notes in the trash for, in days", "0 keeps everything until you delete it yourself. Your atrium clears the rest.")]),
    ("Paths", [.toggle("ai.path_order_by_ai", "Let the AI choose the order of suggested paths", "Off, a suggested path goes from the oldest note to the newest.")]),
]

/// The value at a dotted path of the hub's JSON.
private func value(_ hub: [String: Any], _ path: String) -> Any? {
    var o = hub
    let parts = path.split(separator: ".").map(String.init)
    for p in parts.dropLast() { guard let next = o[p] as? [String: Any] else { return nil }; o = next }
    return o[parts.last!]
}

/// The core's answer as a JSON object.
private func object(_ json: String) throws -> [String: Any] {
    guard let o = try JSONSerialization.jsonObject(with: Data(json.utf8)) as? [String: Any] else {
        throw NSError(domain: "styli", code: 3, userInfo: [NSLocalizedDescriptionKey: "the core's answer wasn't understood"])
    }
    return o
}

/// {"a":{"b":value}} for the path "a.b".
private func patch(_ path: String, _ v: Any) -> String {
    var o: Any = v
    for p in path.split(separator: ".").reversed() { o = [String(p): o] }
    let data = (try? JSONSerialization.data(withJSONObject: o)) ?? Data("{}".utf8)
    return String(decoding: data, as: UTF8.self)
}

struct AtriumSettingsView: View {
    /// One of the cards kept on another page ("Trash", "Paths"): that card alone, with no section picker.
    var only: String? = nil
    @EnvironmentObject private var core: CoreBridge
    @State private var state: [String: Any]?
    @State private var failed: String?
    @State private var retry: (() -> Void)? // the change to send again once the password is given
    @State private var password = ""
    @State private var toast: String?
    @State private var picked = 0 // the group shown: one at a time, as on the tablet (AtriumSettings.kt)
    /// A reader address outside the person's own network, waiting on the one-time question.
    @State private var outside: OutsideReader?

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            if let only, let card = elsewhereCards.first(where: { $0.0 == only }) {
                if let s = state {
                    let offline = s["offline"] as? Bool ?? false
                    let hub = s["hub"] as? [String: Any] ?? [:]
                    VStack(alignment: .leading, spacing: StySize.space3) {
                        if let toast { Text(toast).font(StyType.small).foregroundStyle(Sty.danger) }
                        ForEach(card.1, id: \.id) { row(for: $0, hub: hub, keys: [:]) }
                        if offline { Note(text: "Your atrium can't be reached, so this shows what it last said. Connect to change it.") }
                    }
                    .styCard()
                    .disabled(offline)
                } else if failed != nil {
                    Note(text: only == "Trash" ? "Once you pair with an atrium, set here how long the trash keeps notes." : "Once you pair with an atrium, its AI can choose the order of suggested paths here.").styCard()
                }
            } else if let s = state {
                let offline = s["offline"] as? Bool ?? false
                let hub = s["hub"] as? [String: Any] ?? [:]
                let keys = s["reader_keys"] as? [String: Any] ?? [:]
                Text(offline ? "Can't reach your atrium. These are the settings this device last heard; connect to change them."
                             : "These are your atrium's settings: a change here applies to every device.")
                    .font(StyType.body).foregroundStyle(offline ? Sty.honeyText : Sty.inkMuted).fixedSize(horizontal: false, vertical: true)
                if let toast { Text(toast).font(StyType.small).foregroundStyle(Sty.danger) }
                Chips(label: "Section", options: atriumCards.map(\.0), chosen: picked) { picked = $0 }
                let card = atriumCards[min(picked, atriumCards.count - 1)]
                let rows = card.1
                VStack(alignment: .leading, spacing: StySize.space3) {
                    if card.0 == "Readers" { readersNotice }
                    ForEach(rows, id: \.id) { row(for: $0, hub: hub, keys: keys) }
                }
                .styCard()
                .disabled(offline)
                .opacity(offline ? 0.6 : 1)
            } else {
                Text(failed ?? "Asking your atrium…").font(StyType.body).foregroundStyle(Sty.inkMuted).styCard()
            }
        }
        .task { await load() }
        .alert("Send notes to this address?", isPresented: Binding(get: { outside != nil }, set: { if !$0 { outside = nil } })) {
            Button("Cancel", role: .cancel) { outside = nil }
            Button("Send notes there") {
                UserDefaults.standard.set(true, forKey: readerOutsideKey)
                outside?.go()
                outside = nil
            }
        } message: {
            Text("\(outside?.host ?? "This address") isn't on your own network. The notes this reader reads will be sent to it, under its owner's privacy policy. You're asked once.")
        }
        .alert("Enter the atrium's password", isPresented: Binding(get: { retry != nil }, set: { if !$0 { retry = nil } })) {
            SecureField("Password", text: $password)
            Button("Cancel", role: .cancel) { retry = nil; password = "" }
            Button("Continue") {
                let again = retry, typed = password
                retry = nil; password = ""
                Task {
                    do { _ = try await core.call { c in try goString { c.confirmAtriumPassword(typed, error: $0) } }; again?() } catch { toast = whyText(error, "That password isn't right") }
                }
            }
        } message: {
            Text("Your atrium asks for it before its settings change from a device. You won't be asked again for 10 minutes.")
        }
    }

    private func load() async {
        do { state = try object(try await core.call { c in try goString { c.atriumSettingsJSON($0) } }) } catch { failed = whyText(error, "The atrium's settings couldn't be read") }
    }

    /// Sends one change; the atrium's answer becomes what is shown.
    private func send(_ call: @escaping (MobileCore) throws -> String) {
        func attempt() {
            Task {
                do {
                    let got = try object(try await core.call(call))
                    if got["need_password"] as? Bool == true { retry = attempt } else { state = got; toast = nil }
                } catch { toast = whyText(error, "That didn't change") }
            }
        }
        attempt()
    }

    @ViewBuilder
    private func row(for r: AtriumRow, hub: [String: Any], keys: [String: Any]) -> some View {
        switch r {
        case let .toggle(path, label, help, inverted):
            let on = (value(hub, path) as? Bool ?? false) != inverted
            Toggle(isOn: Binding(get: { on }, set: { v in send { c in try goString { c.setAtriumSettings(patch(path, v != inverted), error: $0) } } })) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(label).font(StyType.ui).foregroundStyle(Sty.ink)
                    if !help.isEmpty { Text(help).font(StyType.small).foregroundStyle(Sty.inkMuted) }
                }
            }
            .tint(Sty.honey)
            .frame(minHeight: StySize.touch)
        case let .number(path, label, help):
            AtriumField(label: label, help: help, now: (value(hub, path) as? NSNumber)?.stringValue ?? "0", number: true) { typed in
                if let n = Int(typed.trimmingCharacters(in: .whitespaces)) { send { c in try goString { c.setAtriumSettings(patch(path, n), error: $0) } } } else { toast = "\(label): a whole number" }
            }
        case let .words(path, label, help):
            AtriumField(label: label, help: help, now: value(hub, path) as? String ?? "") { typed in
                let address = typed.trimmingCharacters(in: .whitespaces)
                let go = { send { c in try goString { c.setAtriumSettings(patch(path, address), error: $0) } } }
                // A reader's address on someone else's server: asked about once, before notes can go there.
                if path.hasPrefix("ai."), path.hasSuffix(".server"), let host = outsideHost(address),
                   !UserDefaults.standard.bool(forKey: readerOutsideKey) {
                    outside = OutsideReader(host: host, go: go)
                } else {
                    go()
                }
            }
        case let .key(task, label):
            AtriumField(label: label + ((keys[task] as? Bool ?? false) ? " (set)" : " (not set)"), help: "Set here, never shown again. Leave empty and set to forget it.", now: "", secret: true) { typed in
                send { c in try goString { c.setAtriumReaderKey(task, key: typed.trimmingCharacters(in: .whitespaces), error: $0) } }
            }
        }
    }
}

private extension AtriumSettingsView {
    /// What the Readers card says first: where the notes go (the privacy policy, The AI reader).
    var readersNotice: some View {
        VStack(alignment: .leading, spacing: StySize.space1) {
            Text("Where your notes go").font(StyType.ui).foregroundStyle(Sty.ink)
            Text("A reader reads your notes to convert handwriting, file notes and find related ones. Your notes go only to the addresses you enter here, usually a program on your own atrium or computer. If an address belongs to a service run by someone else, the notes it reads are sent to that service, under its own privacy policy.")
                .font(StyType.small).foregroundStyle(Sty.inkMuted).fixedSize(horizontal: false, vertical: true)
        }
        .padding(StySize.space3)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Sty.honeyTint, in: StyShape.md)
    }
}

private let readerOutsideKey = "styliReaderOutsideOK"

private struct OutsideReader {
    let host: String
    let go: () -> Void
}

/// The host of a reader address when it is outside the person's own network: not this device, a private range, a
/// Tailscale address or a local name. nil for an empty or local address.
func outsideHost(_ address: String) -> String? {
    let a = address.trimmingCharacters(in: .whitespaces)
    guard !a.isEmpty else { return nil }
    let withScheme = a.contains("://") ? a : "http://" + a
    guard let host = URLComponents(string: withScheme)?.host?.lowercased(), !host.isEmpty else { return nil }
    if host == "localhost" || host == "::1" || !host.contains(".") && !host.contains(":") { return nil }
    for suffix in [".local", ".lan", ".home", ".home.arpa", ".internal", ".ts.net"] where host.hasSuffix(suffix) { return nil }
    let parts = host.split(separator: ".").compactMap { Int($0) }
    if parts.count == 4 {
        let (a0, a1) = (parts[0], parts[1])
        if a0 == 10 || a0 == 127 || (a0 == 192 && a1 == 168) || (a0 == 172 && (16...31).contains(a1))
            || (a0 == 100 && (64...127).contains(a1)) || (a0 == 169 && a1 == 254) { return nil }
    }
    if host.hasPrefix("fd") || host.hasPrefix("fe80") { return nil }
    return host
}

/// Calls a gomobile method that returns (string, error) via an out-parameter NSErrorPointer.
private func goString(_ call: (NSErrorPointer) -> String) throws -> String {
    var err: NSError?
    let out = call(&err)
    if let err { throw err }
    return out
}

/// A text box saved when Return is pressed or it loses focus, and only if it changed.
private struct AtriumField: View {
    let label: String
    let help: String
    let now: String
    var number = false
    var secret = false
    let save: (String) -> Void
    @State private var typed = ""
    @FocusState private var focused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space1) {
            Text(label).font(StyType.ui).foregroundStyle(Sty.ink)
            Group {
                if secret { SecureField(label, text: $typed) } else { TextField(label, text: $typed) }
            }
            .font(StyType.body)
            .keyboardType(number ? .numberPad : .URL)
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .focused($focused)
            .onSubmit(commit)
            .padding(.horizontal, StySize.space3).frame(minHeight: StySize.touch)
            .stySoft(in: StyShape.md, sunk: true)
            if !help.isEmpty { Text(help).font(StyType.small).foregroundStyle(Sty.inkMuted).fixedSize(horizontal: false, vertical: true) }
        }
        .onAppear { typed = now }
        .onChange(of: now) { _, v in typed = v }
        .onChange(of: focused) { was, isNow in if was && !isNow { commit() } }
    }

    private func commit() { if typed != now { save(typed) } }
}
