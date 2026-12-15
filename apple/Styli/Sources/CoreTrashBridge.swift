// UNTESTED: written on Linux from SyncCore.kt's CoreTrash part (lines 187 to 205); not compiled until it is built on a Mac.
import Foundation
import StyliKit
import Stylicore

/// StyliKit's CoreTrash over the Go core (SyncCore.kt's), so synced notes are deleted through the core's trash. Its calls
/// block (scans, the network): StyliKit's deleteItems and the rest call them off the main thread. CoreBridge tells it
/// when the core opens and closes. The Go core takes calls from any thread, as on Android.
final class CoreTrashBridge: CoreTrash, @unchecked Sendable {
    private let lock = NSLock()
    private var core: MobileCore?
    private var openError: String?

    /// The core that is open (nil while none), and why it could not open (nil while opening or open).
    func set(_ core: MobileCore?, _ openError: String?) { lock.lock(); self.core = core; self.openError = openError; lock.unlock() }

    private func state() -> (MobileCore?, String?) { lock.lock(); defer { lock.unlock() }; return (core, openError) }

    private func theCore() throws -> MobileCore {
        guard let c = state().0 else { throw ModelError.io("sync is still starting; try again in a moment") }
        return c
    }

    /// SyncCore.kt's `asked`: the core's refusal as ModelError.io with its sentence.
    private func asked<T>(_ body: () throws -> T) throws -> T {
        do { return try body() } catch let e as ModelError { throw e } catch {
            let m = (error as NSError).localizedDescription
            throw ModelError.io(m.isEmpty ? "the sync core refused" : m)
        }
    }

    func idFor(_ rel: String) throws -> String? {
        let (c, failed) = state()
        guard let c else { if failed != nil { return nil }; throw ModelError.io("sync is still starting; try again in a moment") }
        if !c.paired() { return nil } // unpaired: this device's own trash
        let id = try asked { try c.idForPath(rel) }
        return id.isEmpty ? nil : id
    }

    func deleteEverywhere(_ id: String) throws { let c = try theCore(); try asked { try c.deleteEverywhere(id) } }
    func clearHere(_ id: String) throws { let c = try theCore(); try asked { try c.clearHere(id) } }
    func restore(_ id: String) throws -> String { let c = try theCore(); return try asked { try c.restoreTrashed(id) } }
    func forever(_ id: String) throws { let c = try theCore(); try asked { try c.deleteForever(id) } }

    /// Throws while the core is not open (Kotlin answers an empty list), so the library's trash is not emptied of the
    /// core's notes before it opens.
    func list() throws -> [CoreTrashed] { let c = try theCore(); return try asked { try parseCoreTrash(try c.trashJSON()) } }
}
