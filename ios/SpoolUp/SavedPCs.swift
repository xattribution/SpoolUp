import Foundation
import Combine

/// A PC the player has opened before. Its token is not kept here but in the Keychain
/// (Tokens.swift), filed by the PC's own id.
struct SavedPC: Codable, Identifiable, Equatable {
    var id: UUID
    /// The PC's own id (TXT `id=` and `/api/pair?request=probe`), so a PC whose address
    /// changed is still the same PC. nil until the app has reached it.
    var pcID: String?
    var name: String
    var host: String
    var port: Int
    /// The Bonjour name the PC advertised, so the app can follow it to a new address.
    var serviceName: String?
    var lastUsed: Date

    var address: PCAddress { PCAddress(host: host, port: port) }
}

/// The saved PCs, kept in UserDefaults on this device only.
final class SavedPCStore: ObservableObject {
    @Published private(set) var pcs: [SavedPC] = []

    private let defaults: UserDefaults
    private let key = "savedPCs"
    /// Enough for a home with a few gaming PCs; the oldest drop off.
    static let limit = 12

    init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
        if let data = defaults.data(forKey: key),
           let list = try? JSONDecoder().decode([SavedPC].self, from: data) {
            pcs = list.filter { PCAddress.isLocal($0.host) }
        }
    }

    /// Most recent first.
    var sorted: [SavedPC] { pcs.sorted { $0.lastUsed > $1.lastUsed } }
    var lastUsed: SavedPC? { sorted.first }

    /// Saves (or refreshes) a PC and returns it. The same address, or the same Bonjour name,
    /// is the same PC.
    @discardableResult
    func save(_ address: PCAddress, name: String?, serviceName: String?, pcID: String? = nil, now: Date = Date()) -> SavedPC {
        let label = name.map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }.flatMap { $0.isEmpty ? nil : $0 }
        if let i = pcs.firstIndex(where: { pcID != nil && $0.pcID == pcID })
            ?? pcs.firstIndex(where: { (pcID == nil || $0.pcID == nil)
                && (($0.host == address.host && $0.port == address.port) || (serviceName != nil && $0.serviceName == serviceName)) }) {
            if let pcID = pcID { pcs[i].pcID = pcID }
            pcs[i].host = address.host
            pcs[i].port = address.port
            if let serviceName = serviceName { pcs[i].serviceName = serviceName }
            if let label = label { pcs[i].name = label }
            pcs[i].lastUsed = now
            write()
            return pcs[i]
        }
        let pc = SavedPC(id: UUID(), pcID: pcID, name: label ?? address.host, host: address.host, port: address.port,
                         serviceName: serviceName, lastUsed: now)
        pcs.append(pc)
        if pcs.count > SavedPCStore.limit {
            pcs = Array(sorted.prefix(SavedPCStore.limit))
        }
        write()
        return pc
    }

    func markUsed(_ id: UUID, now: Date = Date()) {
        guard let i = pcs.firstIndex(where: { $0.id == id }) else { return }
        pcs[i].lastUsed = now
        write()
    }

    func remove(_ id: UUID) {
        pcs.removeAll { $0.id == id }
        write()
    }

    /// A saved PC was found on the network, by its id or its Bonjour name, maybe at a new address
    /// (the router handed out another one). Returns true when the address changed.
    @discardableResult
    func follow(serviceName: String, pcID: String? = nil, to address: PCAddress) -> Bool {
        guard let i = pcs.firstIndex(where: { pc in
            if let mine = pc.pcID, let theirs = pcID { return mine == theirs }
            return pc.serviceName == serviceName
        }) else { return false }
        if pcs[i].host == address.host && pcs[i].port == address.port { return false }
        pcs[i].host = address.host
        pcs[i].port = address.port
        write()
        return true
    }

    private func write() {
        if let data = try? JSONEncoder().encode(pcs) { defaults.set(data, forKey: key) }
    }
}
