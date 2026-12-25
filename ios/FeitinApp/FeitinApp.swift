import SwiftUI

@main
struct FeitinApp: App {
    @State private var viewModel = AppViewModel()

    init() {
        _ = LocalNotificationManager.shared
    }

    var body: some Scene {
        WindowGroup {
            Group {
                switch viewModel.authState {
                case .signedOut:
                    LoginView()
                case .signedIn:
                    MainTabView()
                }
            }
            .environment(viewModel)
            .preferredColorScheme(viewModel.colorSchemeOverride)
        }
    }
}
