import Foundation

/// Asks a PC whether SpoolUp 3 is there before its deck loads (`GET /api/pair?request=probe`,
/// docs/PROTOCOL.md §8), so the app learns the PC's id and can say something clear when it
/// isn't. Talks only to the home network address it is given.
enum PCProbe {
    struct Info: Equatable {
        let id: String
        let name: String?
    }

    enum Result: Equatable {
        case ok(Info)
        /// Something answers there, but not SpoolUp 3 (SpoolUp 2, another server).
        case notCore
        case unreachable
    }

    private static let session: URLSession = {
        let config = URLSessionConfiguration.ephemeral
        config.timeoutIntervalForRequest = 2.5
        config.timeoutIntervalForResource = 4
        config.connectionProxyDictionary = [:]
        return URLSession(configuration: config)
    }()

    static func ask(_ address: PCAddress) async -> Result {
        guard PCAddress.isLocal(address.host),
              let url = URL(string: "http://\(address.host):\(address.port)/api/pair?request=probe"),
              let (data, response) = try? await session.data(from: url) else { return .unreachable }
        guard (response as? HTTPURLResponse)?.statusCode == 200, let info = parse(data) else { return .notCore }
        return .ok(info)
    }

    static func parse(_ data: Data) -> Info? {
        guard data.count <= 8192,
              let body = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let core = body["core"] as? String, let major = Int(core.split(separator: ".").first ?? ""), major >= 3,
              let pc = body["pc"] as? [String: Any], let id = pc["id"] as? String, PCAddress.validID(id) else { return nil }
        return Info(id: id, name: cleanName(pc["name"] as? String))
    }

    /// A name fit to show: no control characters, at most 63 characters, never empty.
    static func cleanName(_ raw: String?) -> String? {
        let kept = String((raw ?? "").unicodeScalars.filter { $0.value >= 0x20 && $0.value != 0x7f })
        let name = String(kept.trimmingCharacters(in: .whitespaces).prefix(63))
        return name.isEmpty ? nil : name
    }
}
