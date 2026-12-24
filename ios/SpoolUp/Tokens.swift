import Foundation
import Security

/// Device tokens, one per PC id, in the Keychain on this device only. A PC that moved to a new
/// address keeps its token, since nothing here depends on the address.
enum Tokens {
    private static let service = "dev.xattribution.spoolup.token"

    private static func query(_ pcID: String) -> [String: Any] {
        [kSecClass as String: kSecClassGenericPassword,
         kSecAttrService as String: service,
         kSecAttrAccount as String: pcID]
    }

    static func get(_ pcID: String) -> String? {
        var q = query(pcID)
        q[kSecReturnData as String] = true
        var out: CFTypeRef?
        guard SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess, let data = out as? Data else { return nil }
        return String(data: data, encoding: .utf8)
    }

    @discardableResult
    static func set(_ pcID: String, _ token: String) -> Bool {
        guard PCAddress.validID(pcID), valid(token) else { return false }
        SecItemDelete(query(pcID) as CFDictionary)
        var q = query(pcID)
        q[kSecValueData as String] = Data(token.utf8)
        q[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        return SecItemAdd(q as CFDictionary, nil) == errSecSuccess
    }

    static func clear(_ pcID: String) {
        SecItemDelete(query(pcID) as CFDictionary)
    }

    /// Printable ASCII, at most 512 characters.
    static func valid(_ token: String) -> Bool {
        (1...512).contains(token.count) && token.unicodeScalars.allSatisfy { (0x21...0x7e).contains($0.value) }
    }
}
