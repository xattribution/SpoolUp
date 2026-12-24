import XCTest
@testable import SpoolUp

final class PCAddressTests: XCTestCase {
    private func parse(_ text: String) -> PCAddress? {
        if case .success(let address) = PCAddress.parse(text) { return address }
        return nil
    }

    private func problem(_ text: String) -> PCAddress.Problem? {
        if case .failure(let why) = PCAddress.parse(text) { return why }
        return nil
    }

    func testTypedAddresses() {
        XCTAssertEqual(parse("192.168.1.20"), PCAddress(host: "192.168.1.20", port: 8765))
        XCTAssertEqual(parse(" 192.168.1.20:8790 "), PCAddress(host: "192.168.1.20", port: 8790))
        XCTAssertEqual(parse("10.0.0.5"), PCAddress(host: "10.0.0.5", port: 8765))
        XCTAssertEqual(parse("172.20.1.2:9000"), PCAddress(host: "172.20.1.2", port: 9000))
        XCTAssertEqual(parse("Gaming-PC.local"), PCAddress(host: "gaming-pc.local", port: 8765))
        XCTAssertEqual(parse("gaming-pc"), PCAddress(host: "gaming-pc", port: 8765))
    }

    func testQRCodeAddress() {
        let address = parse("http://192.168.1.20:8765/?pair=K7QD-M2XP")
        XCTAssertEqual(address?.host, "192.168.1.20")
        XCTAssertEqual(address?.port, 8765)
        XCTAssertEqual(address?.code, "K7QD-M2XP")
        XCTAssertEqual(address?.deckURL(code: address?.code)?.absoluteString, "http://192.168.1.20:8765/?pair=K7QD-M2XP")
        XCTAssertEqual(address?.deckURL()?.absoluteString, "http://192.168.1.20:8765/")
    }

    func testBadPairingCodeIsDropped() {
        XCTAssertNil(parse("http://192.168.1.20:8765/?pair=ab_12")?.code)
        XCTAssertNil(parse("http://192.168.1.20:8765/?t=1a2b3c4d")?.code)
        XCTAssertNil(parse("http://192.168.1.20:8765/?pair=")?.code)
    }

    func testOnlyHomeNetwork() {
        XCTAssertEqual(problem(""), .empty)
        XCTAssertEqual(problem("8.8.8.8"), .notLocal)
        XCTAssertEqual(problem("172.32.0.1"), .notLocal)
        XCTAssertEqual(problem("example.com"), .notLocal)
        XCTAssertEqual(problem("localhost"), .notLocal)
        XCTAssertEqual(problem("127.0.0.1"), .notLocal)
        XCTAssertEqual(problem("999.168.1.1"), .notLocal)
        XCTAssertEqual(problem("https://192.168.1.20"), .notHTTP)
        XCTAssertEqual(problem("ftp://192.168.1.20"), .notHTTP)
        XCTAssertNotNil(problem("javascript:alert(1)"))
        XCTAssertEqual(problem("[fe80::1]:8765"), .ipv6)
        XCTAssertEqual(problem("192.168.1.20:0"), .badPort)
        XCTAssertNotNil(problem("192.168.1.20:70000"))
    }
}

final class SavedPCStoreTests: XCTestCase {
    private var defaults: UserDefaults!

    override func setUp() {
        super.setUp()
        defaults = UserDefaults(suiteName: "SavedPCStoreTests")
        defaults.removePersistentDomain(forName: "SavedPCStoreTests")
    }

    func testSaveDedupesAndPersists() {
        let store = SavedPCStore(defaults: defaults)
        let a = store.save(PCAddress(host: "192.168.1.20", port: 8765), name: "Desk", serviceName: nil)
        let b = store.save(PCAddress(host: "192.168.1.20", port: 8765), name: nil, serviceName: nil)
        XCTAssertEqual(a.id, b.id)
        XCTAssertEqual(store.pcs.count, 1)
        XCTAssertEqual(SavedPCStore(defaults: defaults).pcs.first?.name, "Desk")
    }

    func testFollowsBonjourNameToNewAddress() {
        let store = SavedPCStore(defaults: defaults)
        store.save(PCAddress(host: "192.168.1.20", port: 8765), name: "Desk", serviceName: "Desk")
        XCTAssertTrue(store.follow(serviceName: "Desk", to: PCAddress(host: "192.168.1.31", port: 8765)))
        XCTAssertEqual(store.pcs.first?.host, "192.168.1.31")
        XCTAssertFalse(store.follow(serviceName: "Other", to: PCAddress(host: "192.168.1.40", port: 8765)))
    }

    func testLastUsedAndLimit() {
        let store = SavedPCStore(defaults: defaults)
        for i in 0..<(SavedPCStore.limit + 3) {
            store.save(PCAddress(host: "192.168.1.\(i + 2)", port: 8765), name: nil, serviceName: nil,
                       now: Date(timeIntervalSince1970: TimeInterval(i)))
        }
        XCTAssertEqual(store.pcs.count, SavedPCStore.limit)
        XCTAssertEqual(store.lastUsed?.host, "192.168.1.\(SavedPCStore.limit + 4)")
    }
}

final class BridgeTests: XCTestCase {
    private func call(_ name: String, _ a: String = "", _ b: String = "") -> Bridge.Message? {
        Bridge.read(["call": name, "a": a, "b": b])
    }

    func testMessages() {
        XCTAssertEqual(call("haptic", "tap"), .haptic("tap"))
        XCTAssertEqual(call("switchPC"), .switchPC)
        XCTAssertEqual(call("keepAwake", "1"), .keepAwake(true))
        XCTAssertEqual(call("keepAwake"), .keepAwake(false))
        XCTAssertEqual(call("setToken", "ab12", "secret"), .setToken("ab12", "secret"))
        XCTAssertNil(call("setToken", "ab12", "two words"))
        XCTAssertNil(call("getToken", "../x"))
        XCTAssertNil(call("haptic", String(repeating: "x", count: 100)))
        XCTAssertNil(call("other"))
        XCTAssertNil(Bridge.read("tap"))
    }

    func testTokens() {
        Tokens.clear("test-pc")
        XCTAssertNil(Tokens.get("test-pc"))
        XCTAssertTrue(Tokens.set("test-pc", "one"))
        XCTAssertTrue(Tokens.set("test-pc", "two"))
        XCTAssertEqual(Tokens.get("test-pc"), "two")
        Tokens.clear("test-pc")
        XCTAssertNil(Tokens.get("test-pc"))
    }
}

final class ProbeTests: XCTestCase {
    func testAnswers() {
        let ok = PCProbe.parse(Data(#"{"core":"3.0.0","pc":{"id":"ab12","name":" Desk "}}"#.utf8))
        XCTAssertEqual(ok, PCProbe.Info(id: "ab12", name: "Desk"))
        XCTAssertNil(PCProbe.parse(Data(#"{"core":"2.2.1","pc":{"id":"ab12"}}"#.utf8)))
        XCTAssertNil(PCProbe.parse(Data(#"{"core":"3.0.0","pc":{"id":"a/b"}}"#.utf8)))
        XCTAssertNil(PCProbe.parse(Data("<html>".utf8)))
    }

    func testFoundPC() {
        let new = FoundPC(serviceName: "s", txt: ["v": "3", "id": "ab12", "name": "Desk"], address: nil)
        XCTAssertEqual(new.pcID, "ab12")
        XCTAssertEqual(new.name, "Desk")
        XCTAssertFalse(new.old)
        XCTAssertTrue(FoundPC(serviceName: "s", txt: ["v": "2.2.1"], address: nil).old)
    }

    func testFollowsID() {
        let defaults = UserDefaults(suiteName: "ProbeTests")!
        defaults.removePersistentDomain(forName: "ProbeTests")
        let store = SavedPCStore(defaults: defaults)
        store.save(PCAddress(host: "192.168.1.20", port: 8765), name: "Desk", serviceName: nil, pcID: "ab12")
        XCTAssertTrue(store.follow(serviceName: "other", pcID: "ab12", to: PCAddress(host: "192.168.1.31", port: 8765)))
        store.save(PCAddress(host: "192.168.1.31", port: 8765), name: "Laptop", serviceName: nil, pcID: "cd34")
        XCTAssertEqual(store.pcs.count, 2)
    }
}
