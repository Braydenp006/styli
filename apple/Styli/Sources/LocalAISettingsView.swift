import Foundation
import Stylicore
import SwiftUI
import UniformTypeIdentifiers

private struct LocalTaskMeta: Identifiable {
    let id: String
    let title: String
    let help: String
}

private let localTasks = [
    LocalTaskMeta(id: "vision", title: "Handwriting reading", help: "Convert handwritten pages and diagrams when you tap Convert."),
    LocalTaskMeta(id: "fillout", title: "Audire note fill-out", help: "Fill out meeting notes from transcripts when you tap Fill out. Transcribing already runs on-device."),
    LocalTaskMeta(id: "embedding", title: "Node linking", help: "Find related notes on this device when you tap Find related notes."),
]

private func fmtBytes(_ bytes: Int64) -> String {
    if bytes <= 0 { return "0 MB" }
    let gb = Double(bytes) / (1024.0 * 1024.0 * 1024.0)
    if gb >= 1.0 { return String(format: "%.1f GB", gb) }
    return "\(max(1, bytes / (1024 * 1024))) MB"
}

/// Settings -> On-device AI (docs/LOCAL-AI.md): per-task local overrides with RAM-matched
/// GGUF recommendations, download size warnings, Delete model, and custom GGUF file picker.
struct LocalAISettingsView: View {
    @EnvironmentObject private var core: CoreBridge
    @State private var snap: [String: Any]?
    @State private var askDownload: [String: Any]?
    @State private var askDelete: [String: Any]?
    @State private var pickingTask: String?
    @State private var hasVoice = false
    @State private var toast: String?

    private let ramMB = LocalLlamaEngine.deviceRamMB

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space4) {
            VStack(alignment: .leading, spacing: StySize.space2) {
                Text("On-device AI").font(StyType.heading).foregroundStyle(Sty.ink)
                let ramLabel = ramMB > 0 ? String(format: "%.1f GB RAM detected.", Double(ramMB) / 1024.0) : ""
                Note(text: "Run AI features locally on this device on-click (no background scanning). \(ramLabel) Recommended models adapt to your device's memory, and will be fine-tuned in Phase 7.")
                if let toast { Note(text: toast) }
            }
            .styCard()

            let tasksObj = snap?["tasks"] as? [String: [String: Any]] ?? [:]
            let recsObj = snap?["recommendations"] as? [String: [String: Any]] ?? [:]
            let modelsArr = snap?["models"] as? [[String: Any]] ?? []
            let dl = snap?["download"] as? [String: Any]

            ForEach(localTasks) { meta in
                let tc = tasksObj[meta.id] ?? [:]
                let enabled = tc["enabled"] as? Bool ?? false
                let activeModelId = tc["model_id"] as? String ?? ""
                let customPath = tc["custom_path"] as? String ?? ""
                let warning = recsObj[meta.id]?["warning"] as? String ?? ""
                let taskModels = modelsArr.filter { ($0["task"] as? String) == meta.id }

                VStack(alignment: .leading, spacing: StySize.space3) {
                    Toggle(isOn: Binding(
                        get: { enabled },
                        set: { on in
                            Task {
                                do {
                                    try await core.call { try $0.setLocalAITask(meta.id, enabled: on, backend: "inapp", modelID: activeModelId, serverURL: "", serverModel: "") }
                                    await reload()
                                } catch { toast = error.localizedDescription }
                            }
                        }
                    )) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(meta.title).font(StyType.heading).foregroundStyle(Sty.ink)
                            Note(text: meta.help)
                        }
                    }
                    .tint(Sty.honey)

                    if !warning.isEmpty {
                        Text(warning).font(StyType.small).foregroundStyle(Sty.honeyText)
                    }
                    if !customPath.isEmpty {
                        Note(text: "Using custom GGUF: \((customPath as NSString).lastPathComponent)")
                    }

                    ForEach(taskModels.indices, id: \.self) { idx in
                        let m = taskModels[idx]
                        let id = m["id"] as? String ?? ""
                        let name = m["name"] as? String ?? id
                        let desc = m["description"] as? String ?? ""
                        let totalBytes = (m["total_bytes"] as? NSNumber)?.int64Value ?? 0
                        let downloaded = m["downloaded"] as? Bool ?? false
                        let recommended = m["recommended"] as? Bool ?? false
                        let inUse = activeModelId == id && customPath.isEmpty
                        let isDownloading = (dl?["model_id"] as? String) == id && ((dl?["error"] as? String) ?? "").isEmpty

                        VStack(alignment: .leading, spacing: StySize.space1) {
                            HStack {
                                Text(name).font(StyType.ui).foregroundStyle(Sty.ink)
                                Spacer()
                                if recommended { Text("Recommended").font(StyType.small).foregroundStyle(Sty.honeyText) }
                            }
                            Note(text: "\(desc) Size: \(fmtBytes(totalBytes)).")
                            if isDownloading, let dl {
                                let done = (dl["downloaded"] as? NSNumber)?.int64Value ?? 0
                                let tot = max(1, (dl["total"] as? NSNumber)?.int64Value ?? 1)
                                ProgressView(value: Double(done), total: Double(tot)).tint(Sty.honey)
                                Note(text: "Downloading \(fmtBytes(done)) of \(fmtBytes(tot))…")
                            } else {
                                HStack(spacing: StySize.space2) {
                                    if !downloaded {
                                        Button("Download (\(fmtBytes(totalBytes)))") { askDownload = m }
                                            .buttonStyle(StyButtonStyle(primary: true))
                                    } else {
                                        if !inUse {
                                            Button("Use model") {
                                                Task {
                                                    do {
                                                        try await core.call { try $0.setLocalAITask(meta.id, enabled: true, backend: "inapp", modelID: id, serverURL: "", serverModel: "") }
                                                        await reload()
                                                    } catch { toast = error.localizedDescription }
                                                }
                                            }
                                            .buttonStyle(StyButtonStyle(primary: true))
                                        } else {
                                            Text("In use").font(StyType.small).foregroundStyle(Sty.honeyText)
                                        }
                                        Button("Delete model") { askDelete = m }
                                            .buttonStyle(StyButtonStyle())
                                    }
                                }
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(StySize.space3)
                        .stySoft(in: StyShape.md, sunk: inUse)
                    }

                    Button("Choose my own GGUF file…") { pickingTask = meta.id }
                        .buttonStyle(StyButtonStyle())
                }
                .styCard()
            }

            // Audire speaker recognition & "Remember my voice" voiceprint card.
            VStack(alignment: .leading, spacing: StySize.space2) {
                Text("Your voice (Audire speakers)").font(StyType.heading).foregroundStyle(Sty.ink)
                Note(text: hasVoice
                    ? "Your voiceprint is saved on this device. Audire labels you as \"You\" and separates other voices as Person 1, Person 2…"
                    : "Save a tiny voiceprint (~1 KB) on this device so Audire automatically recognizes your voice as \"You\" and separates other speakers. Only the voiceprint is kept; nothing is synced or sent anywhere.")
                if hasVoice {
                    Button("Forget my voice") {
                        Task {
                            do {
                                try await core.call { try $0.deleteVoiceprint() }
                                toast = "Voiceprint removed from this device."
                                await reload()
                            } catch { toast = error.localizedDescription }
                        }
                    }
                    .buttonStyle(StyButtonStyle())
                } else {
                    Button("Remember my voice") {
                        Task {
                            do {
                                try await core.call { try $0.enrollVoice("") }
                                toast = "Voiceprint saved."
                                await reload()
                            } catch { toast = error.localizedDescription }
                        }
                    }
                    .buttonStyle(StyButtonStyle(primary: true))
                }
            }
            .styCard()
        }
        .task {
            while !Task.isCancelled {
                await reload()
                let dl = snap?["download"] as? [String: Any]
                let active = dl != nil && ((dl?["error"] as? String) ?? "").isEmpty
                try? await Task.sleep(for: .milliseconds(active ? 800 : 4000))
            }
        }
        .alert("Download \(askDownload?["name"] as? String ?? "model")?", isPresented: Binding(get: { askDownload != nil }, set: { if !$0 { askDownload = nil } })) {
            let id = askDownload?["id"] as? String ?? ""
            let total = (askDownload?["total_bytes"] as? NSNumber)?.int64Value ?? 0
            Button("Download (\(fmtBytes(total)))") {
                askDownload = nil
                Task {
                    do {
                        try await core.call { try $0.downloadLocalModel(id) }
                        await reload()
                    } catch { toast = error.localizedDescription }
                }
            }
            Button("Cancel", role: .cancel) { askDownload = nil }
        } message: {
            let total = (askDownload?["total_bytes"] as? NSNumber)?.int64Value ?? 0
            let estRam = (askDownload?["est_ram_mb"] as? NSNumber)?.int64Value ?? 0
            let free = LocalLlamaEngine.freeStorageBytes
            let freeLine = free > 0 ? " Available storage: \(fmtBytes(free))." : ""
            let ramLine = estRam > 0 ? String(format: " Estimated memory while running: ~%.1f GB RAM.", Double(estRam) / 1024.0) : ""
            Text("Download size: \(fmtBytes(total)), stored privately in Styli on this device.\(freeLine)\(ramLine) You can delete this model at any time.")
        }
        .alert("Delete \(askDelete?["name"] as? String ?? "model")?", isPresented: Binding(get: { askDelete != nil }, set: { if !$0 { askDelete = nil } })) {
            let id = askDelete?["id"] as? String ?? ""
            Button("Delete model", role: .destructive) {
                askDelete = nil
                Task {
                    do {
                        try await core.call { try $0.deleteLocalModel(id) }
                        await reload()
                    } catch { toast = error.localizedDescription }
                }
            }
            Button("Cancel", role: .cancel) { askDelete = nil }
        } message: {
            let sz = (askDelete?["disk_bytes"] as? NSNumber)?.int64Value ?? 0
            Text("This removes the model file (\(fmtBytes(sz))) from this device. You can download it again later.")
        }
        .fileImporter(
            isPresented: Binding(get: { pickingTask != nil }, set: { if !$0 { pickingTask = nil } }),
            allowedContentTypes: [.data]
        ) { result in
            guard let task = pickingTask else { return }
            pickingTask = nil
            guard case let .success(url) = result else { return }
            Task {
                do {
                    let copied = try LocalLlamaEngine.copyCustomModel(from: url, task: task)
                    try await core.call { try $0.useCustomLocalModel(task, ggufPath: copied.path, mmprojPath: "") }
                    toast = "Custom GGUF model selected."
                    await reload()
                } catch { toast = error.localizedDescription }
            }
        }
    }

    private func reload() async {
        hasVoice = (try? await core.call { $0.hasVoiceprint() }) ?? false
        guard let raw = try? await core.call({ $0.localAIJSON(ramMB) }),
              let data = raw.data(using: .utf8),
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else { return }
        snap = obj
    }
}
