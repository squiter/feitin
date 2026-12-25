import SwiftUI
import UniformTypeIdentifiers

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

    // Segurança state
    @State private var newTokenName: String = ""
    @State private var generatedRawToken: String?
    @State private var securityError: String?

    // Dados state
    @State private var exportedJSONURL: URL?
    @State private var isShowingRestoreImporter: Bool = false
    @State private var isShowingClearAccountConfirm: Bool = false
    @State private var dataStatusMessage: String?

    // Admin state
    @State private var generatedInviteLink: String?
    @State private var generatedResetLink: String?
    @State private var adminStatusMessage: String?

    private var visibleTabs: [Tab] {
        if viewModel.currentUser?.role == .admin {
            return Tab.allCases
        }
        return [.geral, .seguranca, .dados]
    }

    var body: some View {
        @Bindable var vm = viewModel

        NavigationStack {
            VStack(spacing: 0) {
                Picker("Seção", selection: $selectedTab) {
                    ForEach(visibleTabs) { tab in
                        Text(tab.rawValue).tag(tab)
                    }
                }
                .pickerStyle(.segmented)
                .padding()

                Form {
                    switch selectedTab {
                    case .geral:
                        geralTab(vm: Bindable(viewModel))
                    case .seguranca:
                        segurancaTab
                    case .dados:
                        dadosTab
                    case .admin:
                        adminTab
                    }
                }
            }
            .navigationTitle("Configurações")
            .task(id: selectedTab) {
                if selectedTab == .seguranca {
                    await viewModel.fetchSecurityData()
                } else if selectedTab == .admin {
                    await viewModel.fetchAdminOverview()
                }
            }
            .fileImporter(
                isPresented: $isShowingRestoreImporter,
                allowedContentTypes: [.json],
                allowsMultipleSelection: false
            ) { result in
                handleRestoreImport(result)
            }
            .confirmationDialog(
                "Limpar minha conta",
                isPresented: $isShowingClearAccountConfirm,
                titleVisibility: .visible
            ) {
                Button("Limpar minha conta", role: .destructive) {
                    Task {
                        do {
                            try await viewModel.clearAccount()
                        } catch {
                            dataStatusMessage = error.localizedDescription
                        }
                    }
                }
                Button("Cancelar", role: .cancel) {}
            } message: {
                Text("Esta ação remove seus dados da conta e encerra sua sessão.")
            }
        }
    }

    @ViewBuilder
    private func geralTab(vm: Bindable<AppViewModel>) -> some View {
        Section("Aparência") {
            Picker("Tema", selection: vm.preferredTheme) {
                Text("Lavanda").tag("dark")
                Text("Ametista").tag("light")
                Text("Sistema").tag("system")
            }
        }

        Section("Experiência") {
            Toggle("Som", isOn: vm.soundEnabled)
        }

        Section("Notificações") {
            Toggle("Notificações locais", isOn: vm.localNotificationsEnabled)
            if viewModel.localNotificationsEnabled {
                Toggle("Resumo diário", isOn: vm.dailyDigestEnabled)
                if viewModel.dailyDigestEnabled {
                    DatePicker(
                        "Horário",
                        selection: vm.dailyDigestDate,
                        displayedComponents: .hourAndMinute
                    )
                }
            }
        }
    }

    @ViewBuilder
    private var segurancaTab: some View {
        Section("Conta") {
            LabeledContent("Servidor", value: viewModel.serverURL)
            LabeledContent("Email", value: viewModel.userEmail)
        }

        Section("Passkeys") {
            if viewModel.passkeys.isEmpty {
                Text("Nenhuma passkey cadastrada.")
                    .foregroundStyle(.secondary)
            } else {
                ForEach(viewModel.passkeys) { passkey in
                    HStack {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(passkey.name)
                            if let createdAt = passkey.createdAt {
                                Text(createdAt)
                                    .font(.caption)
                                    .foregroundStyle(.secondary)
                            }
                        }
                        Spacer()
                        Button("Remover", role: .destructive) {
                            Task {
                                do {
                                    try await viewModel.deletePasskey(id: passkey.id)
                                } catch {
                                    securityError = error.localizedDescription
                                }
                            }
                        }
                        .buttonStyle(.borderless)
                    }
                }
            }
        }

        Section("Tokens de API (CLI / MCP)") {
            HStack {
                TextField("Nome do token", text: $newTokenName)
                    .textInputAutocapitalization(.never)
                Button("Gerar") {
                    Task {
                        do {
                            let name = newTokenName.trimmingCharacters(in: .whitespacesAndNewlines)
                            guard !name.isEmpty else { return }
                            generatedRawToken = try await viewModel.createAPIToken(name: name)
                            newTokenName = ""
                        } catch {
                            securityError = error.localizedDescription
                        }
                    }
                }
                .disabled(newTokenName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }

            if let generatedRawToken {
                VStack(alignment: .leading, spacing: 8) {
                    Text("Copie este token agora — ele não será exibido novamente:")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    Text(generatedRawToken)
                        .font(.caption.monospaced())
                        .textSelection(.enabled)
                    Button("Copiar token") {
                        UIPasteboard.general.string = generatedRawToken
                    }
                    .buttonStyle(.borderedProminent)
                }
            }

            ForEach(viewModel.apiTokens) { token in
                HStack {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(token.name)
                        Text(token.createdAt)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    Spacer()
                    Button("Revogar", role: .destructive) {
                        Task {
                            do {
                                try await viewModel.revokeAPIToken(id: token.id)
                            } catch {
                                securityError = error.localizedDescription
                            }
                        }
                    }
                    .buttonStyle(.borderless)
                }
            }
        }

        if let securityError {
            Section {
                Text(securityError)
                    .font(.caption)
                    .foregroundStyle(FeitinTheme.coral)
            }
        }

        Section {
            Button("Sair da conta", role: .destructive) {
                viewModel.signOut()
            }
        }
    }

    @ViewBuilder
    private var dadosTab: some View {
        Section("Sincronização") {
            LabeledContent("Pendências na fila", value: "\(viewModel.outboxCount)")
            if let lastSyncedAt = viewModel.lastSyncedAt {
                LabeledContent("Última sincronização", value: lastSyncedAt.formatted(date: .omitted, time: .shortened))
            }
            if let syncError = viewModel.syncError {
                Text(syncError)
                    .font(.caption)
                    .foregroundStyle(FeitinTheme.coral)
            }
            Button("Ressincronizar cache local") {
                Task { await viewModel.resyncLocalCache() }
            }
        }

        Section("Backup da Conta (.json)") {
            Button("Preparar exportação .json") {
                Task {
                    do {
                        let data = try await viewModel.exportAccountData()
                        let url = FileManager.default.temporaryDirectory.appendingPathComponent("feitin-export.json")
                        try data.write(to: url, options: .atomic)
                        exportedJSONURL = url
                    } catch {
                        dataStatusMessage = error.localizedDescription
                    }
                }
            }

            if let exportedJSONURL {
                ShareLink("Exportar .json", item: exportedJSONURL)
            }

            Button("Restaurar .json") {
                isShowingRestoreImporter = true
            }

            if let dataStatusMessage {
                Text(dataStatusMessage)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }

        Section("Zona de perigo") {
            Button("Limpar minha conta", role: .destructive) {
                isShowingClearAccountConfirm = true
            }
        }
    }

    @ViewBuilder
    private var adminTab: some View {
        Section("Convites") {
            Button("Convidar Colaborador") {
                Task { await generateInvite(scope: "household") }
            }
            Button("Convidar Novo usuário independente") {
                Task { await generateInvite(scope: "isolated") }
            }
            if let generatedInviteLink {
                VStack(alignment: .leading, spacing: 6) {
                    Text(generatedInviteLink)
                        .font(.caption.monospaced())
                        .textSelection(.enabled)
                    Button("Copiar link de convite") {
                        UIPasteboard.general.string = generatedInviteLink
                    }
                }
            }
        }

        Section("Usuários") {
            ForEach(viewModel.adminUsers) { user in
                VStack(alignment: .leading, spacing: 8) {
                    HStack {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(user.displayName ?? user.email)
                            Text(user.email)
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                        Spacer()
                        Text(user.role)
                            .font(.caption.weight(.semibold))
                            .padding(.horizontal, 8)
                            .padding(.vertical, 3)
                            .background(FeitinTheme.lavender.opacity(0.2))
                            .clipShape(Capsule())
                    }
                    HStack {
                        Button("Resetar senha") {
                            Task {
                                do {
                                    generatedResetLink = try await viewModel.resetUserPassword(userID: user.id)
                                } catch {
                                    adminStatusMessage = error.localizedDescription
                                }
                            }
                        }
                        .buttonStyle(.borderless)

                        Spacer()

                        if user.id != viewModel.currentUser?.id {
                            Button("Excluir", role: .destructive) {
                                Task {
                                    do {
                                        try await viewModel.deleteUser(userID: user.id)
                                    } catch {
                                        adminStatusMessage = error.localizedDescription
                                    }
                                }
                            }
                            .buttonStyle(.borderless)
                        }
                    }
                }
            }

            if let generatedResetLink {
                VStack(alignment: .leading, spacing: 6) {
                    Text("Link de reset (/?reset=):")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    Text(generatedResetLink)
                        .font(.caption.monospaced())
                        .textSelection(.enabled)
                    Button("Copiar link de reset") {
                        UIPasteboard.general.string = generatedResetLink
                    }
                }
            }
        }

        Section("Backup SQLite") {
            Button("Criar backup agora") {
                Task {
                    do {
                        try await viewModel.createBackup()
                        adminStatusMessage = "Backup SQLite criado."
                    } catch {
                        adminStatusMessage = error.localizedDescription
                    }
                }
            }
            if let backup = viewModel.lastBackup {
                LabeledContent("Último snapshot", value: backup.filename)
                LabeledContent("Criado em", value: backup.createdAt)
            } else {
                Text("Nenhum snapshot registrado.")
                    .foregroundStyle(.secondary)
            }
        }

        Section("Servidor") {
            LabeledContent("Versão do servidor", value: viewModel.serverVersion)
            if let adminStatusMessage {
                Text(adminStatusMessage)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
    }

    private func generateInvite(scope: String) async {
        do {
            generatedInviteLink = try await viewModel.createInvite(scope: scope)
        } catch {
            adminStatusMessage = error.localizedDescription
        }
    }

    private func handleRestoreImport(_ result: Result<[URL], Error>) {
        switch result {
        case .success(let urls):
            guard let url = urls.first else { return }
            let accessed = url.startAccessingSecurityScopedResource()
            defer {
                if accessed { url.stopAccessingSecurityScopedResource() }
            }
            do {
                let data = try Data(contentsOf: url)
                Task {
                    do {
                        try await viewModel.restoreAccountData(data)
                        dataStatusMessage = "Dados restaurados com sucesso."
                    } catch {
                        dataStatusMessage = error.localizedDescription
                    }
                }
            } catch {
                dataStatusMessage = error.localizedDescription
            }
        case .failure(let error):
            dataStatusMessage = error.localizedDescription
        }
    }
}
