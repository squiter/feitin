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
    @Environment(\.colorScheme) private var colorScheme
    @State private var selectedTab: Tab = .geral

    // Segurança state
    @State private var newTokenName: String = ""
    @State private var generatedRawToken: String?
    @State private var copiedMCPPrompt = false
    @State private var securityError: String?

    // Dados state
    @State private var exportedJSONURL: URL?
    @State private var isShowingRestoreImporter: Bool = false
    @State private var isShowingClearAccountConfirm: Bool = false
    @State private var dataStatusMessage: String?
    @State private var isShowingTodoistImporter: Bool = false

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
                    Group {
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
                    .listRowBackground(FeitinTheme.cardSurface(colorScheme))
                }
                .scrollContentBackground(.hidden)
            }
            .background(FeitinTheme.appGradient(colorScheme).ignoresSafeArea())
            .navigationTitle("Ajustes")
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
            .fileImporter(
                isPresented: $isShowingTodoistImporter,
                allowedContentTypes: [.commaSeparatedText, .plainText],
                allowsMultipleSelection: true
            ) { result in
                handleTodoistImport(result)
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
            Button {
                Task {
                    securityError = nil
                    do {
                        try await viewModel.registerPasskey(name: UIDevice.current.name)
                    } catch {
                        securityError = error.localizedDescription
                    }
                }
            } label: {
                Label("Adicionar passkey", systemImage: "person.badge.key.fill")
                    .foregroundStyle(FeitinTheme.goldText(colorScheme))
            }

            if viewModel.passkeys.isEmpty {
                Text("Nenhuma passkey cadastrada.")
                    .foregroundStyle(.secondary)
            } else {
                ForEach(viewModel.passkeys) { passkey in
                    HStack {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(passkey.name)
                            if !passkey.createdAt.isEmpty {
                                Text(passkey.createdAt)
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
            VStack(alignment: .leading, spacing: 8) {
                Text("Salve o token como FEITIN_TOKEN nos segredos do agente. Cole no chat só o prompt.")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                Button {
                    UIPasteboard.general.string = "Configure o servidor MCP “feitin” via Streamable HTTP em \(viewModel.serverURL)/api/v1/mcp. "
                        + "Use o segredo FEITIN_TOKEN no cabeçalho Authorization: Bearer <token>. "
                        + "Se faltar, oriente-me a configurá-lo sem pedir o valor no chat. Valide com tools/list, sem alterar tarefas."
                    copiedMCPPrompt = true
                } label: {
                    Label(copiedMCPPrompt ? "Prompt MCP copiado" : "Copiar prompt MCP", systemImage: copiedMCPPrompt ? "checkmark" : "doc.on.doc")
                        .foregroundStyle(FeitinTheme.goldText(colorScheme))
                }
                .buttonStyle(.borderless)
                .task(id: copiedMCPPrompt) {
                    guard copiedMCPPrompt else { return }
                    try? await Task.sleep(for: .seconds(2))
                    copiedMCPPrompt = false
                }
            }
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
                    .foregroundStyle(FeitinTheme.coralText(colorScheme))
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
                    .foregroundStyle(FeitinTheme.coralText(colorScheme))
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

            Button("Importar do Todoist (.csv)") {
                isShowingTodoistImporter = true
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
            Button("Convidar colaborador (vê listas compartilhadas)") {
                Task { await generateInvite(scope: "household") }
            }
            Button("Convidar novo usuário (conta independente)") {
                Task { await generateInvite(scope: "isolated") }
            }
            if let generatedInviteLink {
                VStack(alignment: .leading, spacing: 8) {
                    Text(generatedInviteLink)
                        .font(.caption.monospaced())
                        .textSelection(.enabled)
                    HStack(spacing: 12) {
                        Button("Copiar link") {
                            UIPasteboard.general.string = generatedInviteLink
                            adminStatusMessage = "Link de convite copiado."
                        }
                        if let url = URL(string: generatedInviteLink) {
                            ShareLink(item: url) {
                                Label("Compartilhar", systemImage: "square.and.arrow.up")
                            }
                        }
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

    private func handleTodoistImport(_ result: Result<[URL], Error>) {
        switch result {
        case let .success(urls):
            Task {
                var files: [(name: String, text: String)] = []
                for url in urls {
                    let granted = url.startAccessingSecurityScopedResource()
                    defer {
                        if granted { url.stopAccessingSecurityScopedResource() }
                    }
                    if let data = try? Data(contentsOf: url),
                       let text = String(data: data, encoding: .utf8) {
                        files.append((name: url.lastPathComponent, text: text))
                    }
                }
                guard !files.isEmpty else {
                    dataStatusMessage = "Nenhum arquivo CSV válido selecionado."
                    return
                }
                let summary = await viewModel.importTodoistCSVFiles(files)
                dataStatusMessage = "Importados \(summary.projects) projeto(s) e \(summary.tasks) tarefa(s) do Todoist."
            }
        case let .failure(error):
            dataStatusMessage = error.localizedDescription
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
