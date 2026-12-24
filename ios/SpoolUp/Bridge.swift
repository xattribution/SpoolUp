import Foundation
import WebKit

/// The deck's side of the app: `window.SpoolUpApp`, the same calls the Android app offers
/// (deck/js/core/conn.js, wake.js and haptics.js check for each before using it). Calls that
/// answer return a Promise, which the deck allows for.
///
/// - `getToken(pcId)`, `setToken(pcId, token)`, `clearToken(pcId)`: the device token, only for
///   the PC this deck belongs to.
/// - `deviceName()`, `appVersion()`
/// - `keepAwake(on)`: the deck's "keep the screen on" setting.
/// - `haptic(kind)`
/// - `switchPC()`: leaves the deck for the app's list of PCs.
enum Bridge {
    static let handlerName = "spoolUp"

    /// Runs before the deck's own scripts, in the top frame only.
    static let script = #"""
    (function () {
      var handlers = window.webkit && window.webkit.messageHandlers;
      var h = handlers && handlers.spoolUp;
      if (!h || window.SpoolUpApp) return;
      var ask = function (call, a, b) {
        return h.postMessage({ call: call, a: a === undefined ? "" : String(a), b: b === undefined ? "" : String(b) });
      };
      window.SpoolUpApp = Object.freeze({
        getToken: function (id) { return ask("getToken", id); },
        setToken: function (id, token) { return ask("setToken", id, token); },
        clearToken: function (id) { return ask("clearToken", id); },
        deviceName: function () { return ask("deviceName"); },
        appVersion: function () { return ask("appVersion"); },
        keepAwake: function (on) { ask("keepAwake", on ? "1" : ""); },
        haptic: function (kind) { ask("haptic", kind); },
        switchPC: function () { ask("switchPC"); }
      });
    })();
    """#

    enum Message: Equatable {
        case getToken(String)
        case setToken(String, String)
        case clearToken(String)
        case deviceName
        case appVersion
        case keepAwake(Bool)
        case haptic(String)
        case switchPC
    }

    static func read(_ body: Any) -> Message? {
        guard let dict = body as? [String: Any], let call = dict["call"] as? String else { return nil }
        let a = dict["a"] as? String ?? "", b = dict["b"] as? String ?? ""
        switch call {
        case "getToken": return PCAddress.validID(a) ? .getToken(a) : nil
        case "setToken": return PCAddress.validID(a) && Tokens.valid(b) ? .setToken(a, b) : nil
        case "clearToken": return PCAddress.validID(a) ? .clearToken(a) : nil
        case "deviceName": return .deviceName
        case "appVersion": return .appVersion
        case "keepAwake": return .keepAwake(!a.isEmpty)
        case "haptic": return (1...16).contains(a.count) ? .haptic(a) : nil
        case "switchPC": return .switchPC
        default: return nil
        }
    }
}

/// WKUserContentController keeps its handlers alive; this breaks the cycle back to the
/// coordinator that owns the web view.
final class WeakMessageHandler: NSObject, WKScriptMessageHandlerWithReply {
    weak var target: WKScriptMessageHandlerWithReply?

    init(_ target: WKScriptMessageHandlerWithReply) {
        self.target = target
    }

    func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage,
                               replyHandler: @escaping (Any?, String?) -> Void) {
        guard let target = target else { return replyHandler(nil, nil) }
        target.userContentController(controller, didReceive: message, replyHandler: replyHandler)
    }
}
