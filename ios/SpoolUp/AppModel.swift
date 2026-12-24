import Foundation
import SwiftUI

/// The deck's own colors (deck/css/base.css), so opening it doesn't flash.
enum Palette {
    static let background = Color(red: 0x05 / 255, green: 0x08 / 255, blue: 0x0f / 255)
    static let panel = Color(red: 0x0b / 255, green: 0x17 / 255, blue: 0x26 / 255)
    static let raised = Color(red: 0x12 / 255, green: 0x25 / 255, blue: 0x3b / 255)
    static let line = Color(red: 0x1f / 255, green: 0x3a / 255, blue: 0x58 / 255)
    static let accent = Color(red: 0x38 / 255, green: 0xe1 / 255, blue: 0xff / 255)
    static let text = Color(red: 0xe8 / 255, green: 0xee / 255, blue: 0xf5 / 255)
    static let dim = Color(red: 0x8a / 255, green: 0xa0 / 255, blue: 0xb8 / 255)
    static let warn = Color(red: 0xff / 255, green: 0xb0 / 255, blue: 0x20 / 255)
}

/// Which screen is up, and the moves between them.
@MainActor
final class AppModel: ObservableObject {
    @Published private(set) var deck: DeckTarget?
    /// Why the last deck closed, shown on the list of PCs until the next try.
    @Published var notice: String?

    let saved: SavedPCStore
    let discovery: Discovery
    /// The PC being asked whether SpoolUp is there.
    @Published private(set) var connecting: String?
    private var attempt: Task<Void, Never>?
    private var autoOpened = false

    init(saved: SavedPCStore = SavedPCStore()) {
        let discovery = Discovery()
        self.saved = saved
        self.discovery = discovery
        discovery.onResolved = { [weak saved] pc in
            guard let address = pc.address else { return }
            saved?.follow(serviceName: pc.serviceName, pcID: pc.pcID, to: address)
        }
    }

    /// The first time the app starts up, it goes straight to the PC used last, as the
    /// Android app does. Switch PC (or a PC that doesn't answer) brings the list back.
    func openLastOnLaunch() {
        guard !autoOpened else { return }
        autoOpened = true
        #if DEBUG
        // For tests in the simulator: simctl launch … -open http://192.168.1.20:8765/?pair=CODE, or -open demo
        if let link = UserDefaults.standard.string(forKey: "open") {
            if link == "demo" { return openDemo() }
            if case .success(let address) = PCAddress.parse(link) { return open(address, name: nil) }
        }
        #endif
        if let pc = saved.lastUsed { open(pc) }
    }

    func open(_ pc: SavedPC) {
        connect(to: pc.address, name: pc.name, serviceName: pc.serviceName, requireID: pc.pcID)
    }

    func open(_ found: FoundPC) {
        guard let address = found.address else { return }
        connect(to: address, name: found.name, serviceName: found.serviceName, requireID: found.pcID)
    }

    /// A typed address or a scanned QR code. The QR code's pairing code goes to the deck once.
    func open(_ address: PCAddress, name: String?) {
        connect(to: address, name: name, serviceName: nil, requireID: nil)
    }

    /// Asks the PC whether SpoolUp 3 is there, for up to 8 seconds, then opens its deck. With
    /// `requireID` only that PC will do, and Bonjour may move it to a new address meanwhile.
    private func connect(to start: PCAddress, name: String?, serviceName: String?, requireID: String?) {
        cancelConnect()
        notice = nil
        let label = name.flatMap { $0.isEmpty ? nil : $0 } ?? start.host
        connecting = label
        attempt = Task { @MainActor [weak self] in
            let deadline = Date().addingTimeInterval(8)
            while !Task.isCancelled, let self = self {
                var address = start
                if let id = requireID, let seen = self.discovery.found.first(where: { $0.pcID == id })?.address { address = seen }
                let answer = await PCProbe.ask(address)
                if Task.isCancelled { return }
                switch answer {
                case .ok(let info) where requireID == nil || info.id == requireID:
                    let pc = self.saved.save(address, name: name.flatMap { $0.isEmpty ? nil : $0 } ?? info.name,
                                             serviceName: serviceName, pcID: info.id)
                    self.connecting = nil
                    guard let url = address.deckURL(code: start.code) else { return }
                    self.show(DeckTarget(url: url, title: pc.name, pcID: info.id))
                    return
                case .notCore:
                    self.connecting = nil
                    self.notice = NSLocalizedString("That PC isn't running SpoolUp 3. Update SpoolUp on it.", comment: "")
                    return
                default:
                    if Date() > deadline {
                        self.connecting = nil
                        self.notice = NSLocalizedString("The PC didn't answer. Is SpoolUp running on it, on the same network?", comment: "")
                        return
                    }
                    try? await Task.sleep(nanoseconds: 700_000_000)
                }
            }
        }
    }

    func cancelConnect() {
        attempt?.cancel()
        attempt = nil
        connecting = nil
    }

    func openDemo() {
        cancelConnect()
        show(DeckTarget(url: DemoScheme.startURL, title: NSLocalizedString("Demo", comment: "")))
    }

    func leaveDeck(_ reason: String?) {
        notice = reason
        deck = nil
    }

    private func show(_ target: DeckTarget) {
        notice = nil
        deck = target
    }

    static func message(for problem: PCAddress.Problem) -> String {
        switch problem {
        case .empty:
            return NSLocalizedString("Type the address the SpoolUp window shows on your PC.", comment: "")
        case .notHTTP:
            return NSLocalizedString("That isn't a SpoolUp address. It starts with http://", comment: "")
        case .notLocal:
            return NSLocalizedString("SpoolUp only connects to PCs on your home network, like 192.168.1.20.", comment: "")
        case .ipv6:
            return NSLocalizedString("Use the PC's IPv4 address, like 192.168.1.20.", comment: "")
        case .badPort:
            return NSLocalizedString("The port must be a number from 1 to 65535.", comment: "")
        }
    }
}
