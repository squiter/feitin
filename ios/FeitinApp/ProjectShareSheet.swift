import FeitinCore
import SwiftUI
import UIKit

struct ProjectShareSheet: View {
    let project: Project

    @Environment(AppViewModel.self) private var viewModel
    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var colorScheme

    @State private var shares: ProjectSharesResponse?
    @State private var isLoading = true
    @State private var errorMessage: String?

    @State private var email = ""
    @State private var isInviting = false
    @State private var generatedInviteURL: String?
    @State private var remainingQuota: Int?
    @State private var copiedURL = false

    private var isOwner: Bool {
        project.ownerUserID == viewModel.currentUser?.id
    }

    var body: some View {
        NavigationStack {
            List {
                if isOwner {
                    inviteSection
                }

                if let generatedInviteURL {
                    generatedLinkSection(url: generatedInviteURL)
                }

                if let errorMessage {
                    SwiftUI.Section {
                        Text(errorMessage)
                            .font(.footnote)
                            .foregroundStyle(FeitinTheme.coralText(colorScheme))
                            .listRowBackground(FeitinTheme.cardSurface(colorScheme))
                    }
                }

                if isLoading {
                    SwiftUI.Section {
                        HStack {
                            Spacer()
                            ProgressView()
                            Spacer()
                        }
                        .listRowBackground(FeitinTheme.cardSurface(colorScheme))
                    }
                } else if let shares {
                    ownerSection(owner: shares.owner)
                    membersSection(members: shares.members)
                    if isOwner && !shares.pendingInvites.isEmpty {
                        pendingInvitesSection(invites: shares.pendingInvites)
                    }
                }

                if !isOwner {
                    SwiftUI.Section {
                        Button(role: .destructive) {
                            Task { await leaveProject() }
                        } label: {
                            HStack {
                                Spacer()
                                Label("Sair da lista", systemImage: "rectangle.portrait.and.arrow.right")
                                    .font(.body.weight(.semibold))
                                Spacer()
                            }
                        }
                        .listRowBackground(FeitinTheme.cardSurface(colorScheme))
                    }
                }
            }
            .listStyle(.insetGrouped)
            .feitinScreenBackground()
            .navigationTitle("Compartilhar \"\(project.name)\"")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Fechar") { dismiss() }
                        .foregroundStyle(FeitinTheme.goldText(colorScheme))
                }
            }
            .task {
                await loadShares()
            }
        }
    }

    private var inviteSection: some View {
        SwiftUI.Section("Convidar por e-mail") {
            HStack(spacing: 10) {
                TextField("email@exemplo.com", text: $email)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .keyboardType(.emailAddress)
                    .disabled(isInviting)

                Button {
                    Task { await sendInvite() }
                } label: {
                    if isInviting {
                        ProgressView()
                    } else {
                        Text("Convidar")
                            .font(.subheadline.weight(.semibold))
                    }
                }
                .disabled(email.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || isInviting)
                .foregroundStyle(FeitinTheme.goldText(colorScheme))
            }
            .listRowBackground(FeitinTheme.cardSurface(colorScheme))
        }
    }

    private func generatedLinkSection(url: String) -> some View {
        SwiftUI.Section("Link de convite gerado") {
            VStack(alignment: .leading, spacing: 10) {
                Text("Este e-mail ainda não tem conta no Feitin. Envie este link para a pessoa criar a conta e entrar automaticamente na lista:")
                    .font(.caption)
                    .foregroundStyle(.secondary)

                Text(url)
                    .font(.caption.monospaced())
                    .foregroundStyle(FeitinTheme.lavenderText(colorScheme))
                    .textSelection(.enabled)

                HStack {
                    Button {
                        UIPasteboard.general.string = url
                        copiedURL = true
                    } label: {
                        Label(copiedURL ? "Copiado!" : "Copiar link", systemImage: copiedURL ? "checkmark" : "doc.on.doc")
                            .font(.subheadline.weight(.semibold))
                    }
                    .foregroundStyle(FeitinTheme.goldText(colorScheme))

                    Spacer()

                    if let remainingQuota, remainingQuota >= 0 {
                        Text("Convites restantes: \(remainingQuota)")
                            .font(.caption2)
                            .foregroundStyle(.secondary)
                    }
                }
            }
            .padding(.vertical, 4)
            .listRowBackground(FeitinTheme.cardSurface(colorScheme))
        }
    }

    private func ownerSection(owner: ProjectShareOwner) -> some View {
        SwiftUI.Section("Dono da lista") {
            VStack(alignment: .leading, spacing: 2) {
                Text(owner.displayName?.isEmpty == false ? (owner.displayName ?? owner.email) : owner.email)
                    .font(.body.weight(.medium))
                Text(owner.email)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            .listRowBackground(FeitinTheme.cardSurface(colorScheme))
        }
    }

    private func membersSection(members: [ProjectShareMember]) -> some View {
        SwiftUI.Section("Membros (\(members.count))") {
            if members.isEmpty {
                Text("Nenhum colaborador ainda")
                    .font(.footnote)
                    .foregroundStyle(.secondary)
                    .listRowBackground(FeitinTheme.cardSurface(colorScheme))
            } else {
                ForEach(members, id: \.userID) { member in
                    HStack {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(member.displayName?.isEmpty == false ? (member.displayName ?? member.email) : member.email)
                                .font(.body.weight(.medium))
                            Text(member.email)
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                        Spacer()
                        if isOwner {
                            Button(role: .destructive) {
                                Task { await removeMember(userID: member.userID) }
                            } label: {
                                Text("Remover")
                                    .font(.caption.weight(.semibold))
                            }
                            .buttonStyle(.borderless)
                            .foregroundStyle(FeitinTheme.coralText(colorScheme))
                        }
                    }
                    .listRowBackground(FeitinTheme.cardSurface(colorScheme))
                }
            }
        }
    }

    private func pendingInvitesSection(invites: [ProjectShareInvite]) -> some View {
        SwiftUI.Section("Convites pendentes (\(invites.count))") {
            ForEach(invites, id: \.id) { invite in
                HStack {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(invite.inviteeEmail)
                            .font(.body.weight(.medium))
                        Text("Aguardando resposta")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    Spacer()
                    Button(role: .destructive) {
                        Task { await revokeInvite(inviteID: invite.id) }
                    } label: {
                        Text("Revogar")
                            .font(.caption.weight(.semibold))
                    }
                    .buttonStyle(.borderless)
                    .foregroundStyle(FeitinTheme.coralText(colorScheme))
                }
                .listRowBackground(FeitinTheme.cardSurface(colorScheme))
            }
        }
    }

    private func loadShares() async {
        isLoading = true
        errorMessage = nil
        do {
            shares = try await viewModel.listProjectShares(projectID: project.id)
        } catch {
            errorMessage = error.localizedDescription
        }
        isLoading = false
    }

    private func sendInvite() async {
        let trimmed = email.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        isInviting = true
        errorMessage = nil
        copiedURL = false
        do {
            let result = try await viewModel.shareProject(projectID: project.id, email: trimmed)
            email = ""
            if result.kind == "account_invite", let url = result.inviteURL {
                generatedInviteURL = url
                remainingQuota = result.remainingQuota
            } else {
                generatedInviteURL = nil
                remainingQuota = nil
            }
            await loadShares()
        } catch {
            errorMessage = error.localizedDescription
        }
        isInviting = false
    }

    private func removeMember(userID: String) async {
        errorMessage = nil
        do {
            try await viewModel.removeProjectMember(projectID: project.id, userID: userID)
            await loadShares()
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    private func revokeInvite(inviteID: String) async {
        errorMessage = nil
        do {
            try await viewModel.revokeProjectShareInvite(projectID: project.id, inviteID: inviteID)
            await loadShares()
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    private func leaveProject() async {
        errorMessage = nil
        do {
            try await viewModel.leaveProject(project)
            dismiss()
        } catch {
            errorMessage = error.localizedDescription
        }
    }
}
