import SwiftUI
import UIKit

@main
struct SpoolUpApp: App {
    @StateObject private var model = AppModel()

    var body: some Scene {
        WindowGroup {
            RootView()
                .environmentObject(model)
                .environmentObject(model.saved)
                .environmentObject(model.discovery)
                .preferredColorScheme(.dark)
                .tint(Palette.accent)
        }
    }
}

struct RootView: View {
    @EnvironmentObject private var model: AppModel

    var body: some View {
        ZStack {
            Palette.background.ignoresSafeArea()
            if let target = model.deck {
                DeckScreen(target: target)
                    .id(target.id)
            } else {
                HomeView()
            }
        }
    }
}

/// The deck, edge to edge, with the screen kept on while it's up.
struct DeckScreen: View {
    let target: DeckTarget
    @EnvironmentObject private var model: AppModel
    @Environment(\.scenePhase) private var scenePhase
    @State private var keepAwake = true

    var body: some View {
        DeckView(target: target, onLeave: { model.leaveDeck($0) }, onKeepAwake: { keepAwake = $0 })
            .ignoresSafeArea()
            .statusBarHidden(true)
            .persistentSystemOverlays(.hidden)
            // The quick bar sits at the bottom edge: a tap there is a press, not a swipe home.
            .defersSystemGestures(on: .bottom)
            .onAppear { UIApplication.shared.isIdleTimerDisabled = true }
            .onDisappear { UIApplication.shared.isIdleTimerDisabled = false }
            .onChange(of: keepAwake) { on in UIApplication.shared.isIdleTimerDisabled = on }
            .onChange(of: scenePhase) { phase in
                // iOS can reset this while the app is in the background.
                UIApplication.shared.isIdleTimerDisabled = phase == .active && keepAwake
            }
    }
}
