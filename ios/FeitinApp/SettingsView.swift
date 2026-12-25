import SwiftUI

struct SettingsView: View {
    enum Tab: String, CaseIterable, Identifiable {
        case geral = "Geral"
        case seguranca = "Segurança"
        case dados = "Dados"
        case admin = "Admin"

        var id: String { rawValue }
    }

    @Environment(AppViewModel.self) private var viewModel
    @State private var selectedTab: Tab = .geral

    var body: some View {
        @Bindable var vm = viewModel

        NavigationStack {
            VStack(spacing: 0) {
                Picker("Settings Section", selection: $selectedTab) {
                    ForEach(Tab.allCases) { tab in
                        Text(tab.rawValue).tag(tab)
                    }
                }
                .pickerStyle(.segmented)
                .padding()

                Form {
                    switch selectedTab {
                    case .geral:
                        Section("Appearance") {
                            Picker("Theme", selection: $vm.preferredTheme) {
                                Text("System").tag("system")
                                Text("Lavanda Dark").tag("dark")
                                Text("Ametista Light").tag("light")
                            }
                        }
                        Section("Notifications") {
                            Toggle("Daily Digest", isOn: $vm.dailyDigestEnabled)
                            if vm.dailyDigestEnabled {
                                TextField("Digest time (HH:MM)", text: $vm.dailyDigestTime)
                                    .textInputAutocapitalization(.never)
                            }
                        }

                    case .seguranca:
                        Section("Account") {
                            LabeledContent("Server", value: viewModel.serverURL)
                            LabeledContent("Email", value: viewModel.userEmail)
                        }
                        Section {
                            Button("Sign Out", role: .destructive) {
                                viewModel.signOut()
                            }
                        }

                    case .dados:
                        Section("Sync Status") {
                            LabeledContent("Pending Outbox", value: "\(viewModel.outboxCount)")
                            if let lastSyncedAt = viewModel.lastSyncedAt {
                                LabeledContent("Last Sync", value: lastSyncedAt.formatted(date: .omitted, time: .shortened))
                            }
                            if let syncError = viewModel.syncError {
                                Text(syncError)
                                    .font(.caption)
                                    .foregroundStyle(FeitinTheme.coral)
                            }
                            Button("Sync Now") {
                                Task { await viewModel.syncNow() }
                            }
                        }

                    case .admin:
                        Section("Server & Role") {
                            LabeledContent("Role", value: viewModel.currentUser?.role ?? "member")
                            LabeledContent("Scope", value: viewModel.currentUser?.scope ?? "household")
                        }
                    }
                }
            }
            .navigationTitle("Settings")
        }
    }
}
