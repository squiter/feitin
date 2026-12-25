import SwiftUI

struct MainTabView: View {
    @Environment(AppViewModel.self) private var viewModel
    @Environment(\.colorScheme) private var colorScheme
    @State private var isShowingSearch = false

    var body: some View {
        TabView {
            TaskListView(filter: .today)
                .tabItem {
                    Label("Hoje", systemImage: "sun.max.fill")
                }

            TaskListView(filter: .upcoming)
                .tabItem {
                    Label("Em breve", systemImage: "calendar")
                }

            ProjectsView()
                .tabItem {
                    Label("Listas", systemImage: "list.bullet")
                }

            SettingsView()
                .tabItem {
                    Label("Ajustes", systemImage: "gearshape.fill")
                }
        }
        .tint(colorScheme == .dark ? FeitinTheme.gold : Color(hex: "#6D28D9"))
        .toolbarBackground(Color(hex: "#181734"), for: .tabBar)
        .toolbarBackground(.visible, for: .tabBar)
        .toolbarColorScheme(.dark, for: .tabBar)
        .sheet(isPresented: $isShowingSearch) {
            SearchSheet()
        }
        .task {
            await viewModel.syncNow()
        }
    }
}
