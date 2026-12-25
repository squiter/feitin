import SwiftUI

struct MainTabView: View {
    @Environment(AppViewModel.self) private var viewModel
    @State private var isShowingSearch = false

    var body: some View {
        TabView {
            TaskListView(filter: .inbox)
                .tabItem {
                    Label("Inbox", systemImage: "tray.fill")
                }

            TaskListView(filter: .today)
                .tabItem {
                    Label("Today", systemImage: "calendar")
                }

            TaskListView(filter: .upcoming)
                .tabItem {
                    Label("Upcoming", systemImage: "calendar.badge.clock")
                }

            SettingsView()
                .tabItem {
                    Label("Settings", systemImage: "gearshape.fill")
                }
        }
        .tint(FeitinTheme.gold)
        .sheet(isPresented: $isShowingSearch) {
            SearchSheet()
        }
        .task {
            await viewModel.syncNow()
        }
    }
}
