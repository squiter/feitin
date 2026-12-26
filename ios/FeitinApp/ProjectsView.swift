import FeitinCore
import SwiftUI

struct ProjectsView: View {
    @Environment(AppViewModel.self) private var viewModel
    @Environment(\.colorScheme) private var colorScheme

    @State private var showingNewProject = false
    @State private var newName = ""
    @State private var newVisibility: ProjectVisibility = .personal
    @State private var newColor = "#b362ff"
    @State private var editingProject: Project?
    @State private var sharingProject: Project?
    @State private var editName = ""
    @State private var editVisibility: ProjectVisibility = .personal
    @State private var editColor = "#b362ff"

    private let colorSwatches = ["#b362ff", "#fad000", "#a5ff90", "#ff9d00", "#ff628c", "#9effff", "#7986ff"]

    private var canUseShared: Bool {
        (viewModel.currentUser?.scope ?? .household) == .household
    }

    private var sharedProjects: [Project] {
        viewModel.activeProjects.filter { !$0.isInbox && $0.visibility == .shared }
    }

    private var personalProjects: [Project] {
        viewModel.activeProjects.filter { !$0.isInbox && $0.visibility == .personal }
    }

    private func openCount(for projectID: String) -> Int {
        viewModel.activeTasks.filter { $0.projectID == projectID && !$0.isCompleted }.count
    }

    var body: some View {
        NavigationStack {
            List {
                if !viewModel.pendingProjectInvites.isEmpty {
                    SwiftUI.Section("Convites de listas") {
                        ForEach(viewModel.pendingProjectInvites) { invite in
                            VStack(alignment: .leading, spacing: 8) {
                                HStack(spacing: 8) {
                                    Circle()
                                        .fill(Color(hex: invite.projectColor.isEmpty ? "#b362ff" : invite.projectColor))
                                        .frame(width: 10, height: 10)
                                    Text(invite.projectName)
                                        .font(.body.weight(.semibold))
                                }
                                Text("Convidado por \(invite.invitedByName?.isEmpty == false ? (invite.invitedByName ?? invite.invitedByEmail) : invite.invitedByEmail)")
                                    .font(.caption)
                                    .foregroundStyle(.secondary)
                                HStack(spacing: 12) {
                                    Button {
                                        Task { await viewModel.acceptProjectInvite(invite) }
                                    } label: {
                                        Text("Aceitar")
                                            .font(.subheadline.weight(.semibold))
                                    }
                                    .buttonStyle(.borderedProminent)
                                    .tint(FeitinTheme.lavenderText(colorScheme))

                                    Button(role: .destructive) {
                                        Task { await viewModel.declineProjectInvite(invite) }
                                    } label: {
                                        Text("Recusar")
                                            .font(.subheadline.weight(.semibold))
                                    }
                                    .buttonStyle(.bordered)
                                }
                            }
                            .padding(.vertical, 4)
                            .listRowBackground(FeitinTheme.cardSurface(colorScheme))
                        }
                    }
                }

                SwiftUI.Section {
                    NavigationLink {
                        TaskListView(filter: .inbox)
                    } label: {
                        HStack(spacing: 12) {
                            Circle()
                                .fill(FeitinTheme.cyanText(colorScheme))
                                .frame(width: 10, height: 10)
                            Text("Caixa de Entrada")
                                .font(.body.weight(.medium))
                            Spacer()
                            if let inbox = viewModel.inboxProject {
                                Text("\(openCount(for: inbox.id))")
                                    .font(.caption.weight(.semibold))
                                    .foregroundStyle(.secondary)
                            }
                        }
                    }
                    .listRowBackground(FeitinTheme.cardSurface(colorScheme))
                }

                if canUseShared {
                    SwiftUI.Section("Compartilhados") {
                        if sharedProjects.isEmpty {
                            Text("Nenhuma lista compartilhada")
                                .font(.footnote)
                                .foregroundStyle(.secondary)
                                .listRowBackground(FeitinTheme.cardSurface(colorScheme))
                        } else {
                            ForEach(sharedProjects) { project in
                                projectRow(project)
                            }
                        }
                    }
                }

                SwiftUI.Section("Pessoais") {
                    if personalProjects.isEmpty {
                        Text("Nenhuma lista pessoal")
                            .font(.footnote)
                            .foregroundStyle(.secondary)
                            .listRowBackground(FeitinTheme.cardSurface(colorScheme))
                    } else {
                        ForEach(personalProjects) { project in
                            projectRow(project)
                        }
                    }
                }
            }
            .listStyle(.insetGrouped)
            .feitinScreenBackground()
            .navigationTitle("Listas")
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button {
                        newName = ""
                        newVisibility = .personal
                        newColor = "#b362ff"
                        showingNewProject = true
                    } label: {
                        Label("Nova lista", systemImage: "plus")
                    }
                    .foregroundStyle(FeitinTheme.goldText(colorScheme))
                }
            }
            .refreshable {
                await viewModel.syncNow()
            }
            .sheet(isPresented: $showingNewProject) {
                newProjectSheet
            }
            .sheet(item: $editingProject) { project in
                editProjectSheet(project)
            }
            .sheet(item: $sharingProject) { project in
                ProjectShareSheet(project: project)
            }
        }
    }

    @ViewBuilder
    private func projectRow(_ project: Project) -> some View {
        NavigationLink {
            TaskListView(filter: .project(project))
        } label: {
            HStack(spacing: 12) {
                Circle()
                    .fill(Color(hex: project.color.isEmpty ? "#b362ff" : project.color))
                    .frame(width: 10, height: 10)
                Text(project.name)
                    .font(.body.weight(.medium))
                if project.visibility == .shared {
                    Image(systemName: "person.2.fill")
                        .font(.caption2)
                        .foregroundStyle(FeitinTheme.lavenderText(colorScheme))
                }
                Spacer()
                Text("\(openCount(for: project.id))")
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(.secondary)
            }
        }
        .listRowBackground(FeitinTheme.cardSurface(colorScheme))
        .contextMenu {
            Button {
                sharingProject = project
            } label: {
                Label("Compartilhar", systemImage: "person.badge.plus")
            }

            if project.ownerUserID == viewModel.currentUser?.id {
                Button {
                    editName = project.name
                    editVisibility = project.visibility
                    editColor = project.color.isEmpty ? "#b362ff" : project.color
                    editingProject = project
                } label: {
                    Label("Editar", systemImage: "pencil")
                }

                Button(role: .destructive) {
                    Task { await viewModel.deleteProject(project) }
                } label: {
                    Label("Excluir", systemImage: "trash")
                }
            }
        }
        .swipeActions(edge: .leading) {
            if project.ownerUserID == viewModel.currentUser?.id {
                Button {
                    editName = project.name
                    editVisibility = project.visibility
                    editColor = project.color.isEmpty ? "#b362ff" : project.color
                    editingProject = project
                } label: {
                    Label("Editar", systemImage: "pencil")
                }
                .tint(FeitinTheme.lavenderText(colorScheme))
            } else {
                Button {
                    sharingProject = project
                } label: {
                    Label("Compartilhar", systemImage: "person.2")
                }
                .tint(FeitinTheme.lavenderText(colorScheme))
            }
        }
        .swipeActions(edge: .trailing) {
            if project.ownerUserID == viewModel.currentUser?.id {
                Button(role: .destructive) {
                    Task { await viewModel.deleteProject(project) }
                } label: {
                    Label("Excluir", systemImage: "trash")
                }
            }
        }
    }

    private func editProjectSheet(_ project: Project) -> some View {
        NavigationStack {
            Form {
                SwiftUI.Section("Nome da lista") {
                    TextField("Ex: Mercado, Casa, Trabalho...", text: $editName)
                        .listRowBackground(FeitinTheme.cardSurface(colorScheme))
                }

                if canUseShared && project.ownerUserID == viewModel.currentUser?.id {
                    SwiftUI.Section("Visibilidade") {
                        Picker("Visibilidade", selection: $editVisibility) {
                            Text("Pessoal (só eu)").tag(ProjectVisibility.personal)
                            Text("Compartilhada (colaboradores)").tag(ProjectVisibility.shared)
                        }
                        .pickerStyle(.segmented)
                        .listRowBackground(FeitinTheme.cardSurface(colorScheme))
                    }
                }

                SwiftUI.Section("Cor") {
                    HStack(spacing: 12) {
                        ForEach(colorSwatches, id: \.self) { hex in
                            Button {
                                editColor = hex
                            } label: {
                                Circle()
                                    .fill(Color(hex: hex))
                                    .frame(width: 28, height: 28)
                                    .overlay(
                                        Circle()
                                            .stroke(Color.primary, lineWidth: editColor == hex ? 2.5 : 0)
                                    )
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(.vertical, 4)
                    .listRowBackground(FeitinTheme.cardSurface(colorScheme))
                }

                SwiftUI.Section {
                    Button {
                        editingProject = nil
                        sharingProject = project
                    } label: {
                        Label("Compartilhar lista", systemImage: "person.badge.plus")
                            .foregroundStyle(FeitinTheme.lavenderText(colorScheme))
                    }
                    .listRowBackground(FeitinTheme.cardSurface(colorScheme))
                }
            }
            .feitinScreenBackground()
            .navigationTitle("Editar lista")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancelar") { editingProject = nil }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Salvar") {
                        let trimmed = editName.trimmingCharacters(in: .whitespacesAndNewlines)
                        guard !trimmed.isEmpty else { return }
                        let vis: ProjectVisibility = (canUseShared && project.ownerUserID == viewModel.currentUser?.id)
                            ? editVisibility
                            : project.visibility
                        Task {
                            await viewModel.updateProject(project, name: trimmed, visibility: vis, color: editColor)
                            editingProject = nil
                        }
                    }
                    .disabled(editName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                }
            }
        }
    }

    private var newProjectSheet: some View {
        NavigationStack {
            Form {
                SwiftUI.Section("Nome da lista") {
                    TextField("Ex: Mercado, Casa, Trabalho...", text: $newName)
                        .listRowBackground(FeitinTheme.cardSurface(colorScheme))
                }

                if canUseShared {
                    SwiftUI.Section("Visibilidade") {
                        Picker("Visibilidade", selection: $newVisibility) {
                            Text("Pessoal (só eu)").tag(ProjectVisibility.personal)
                            Text("Compartilhada (colaboradores)").tag(ProjectVisibility.shared)
                        }
                        .pickerStyle(.segmented)
                        .listRowBackground(FeitinTheme.cardSurface(colorScheme))
                    }
                }

                SwiftUI.Section("Cor") {
                    HStack(spacing: 12) {
                        ForEach(colorSwatches, id: \.self) { hex in
                            Button {
                                newColor = hex
                            } label: {
                                Circle()
                                    .fill(Color(hex: hex))
                                    .frame(width: 28, height: 28)
                                    .overlay(
                                        Circle()
                                            .stroke(Color.primary, lineWidth: newColor == hex ? 2.5 : 0)
                                    )
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(.vertical, 4)
                    .listRowBackground(FeitinTheme.cardSurface(colorScheme))
                }
            }
            .feitinScreenBackground()
            .navigationTitle("Nova lista")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancelar") { showingNewProject = false }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Criar") {
                        let trimmed = newName.trimmingCharacters(in: .whitespacesAndNewlines)
                        guard !trimmed.isEmpty else { return }
                        let vis: ProjectVisibility = canUseShared ? newVisibility : .personal
                        Task {
                            await viewModel.createProject(name: trimmed, visibility: vis, color: newColor)
                            showingNewProject = false
                        }
                    }
                    .disabled(newName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    .foregroundStyle(FeitinTheme.goldText(colorScheme))
                }
            }
        }
    }
}
