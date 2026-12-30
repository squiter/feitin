import SwiftUI
import FeitinCore

struct TaskListView: View {
    enum Filter {
        case inbox
        case today
        case upcoming
        case project(Project)

        var title: String {
            switch self {
            case .inbox: return "Caixa de Entrada"
            case .today: return "Hoje"
            case .upcoming: return "Em breve"
            case let .project(p): return p.name
            }
        }

        var defaultProjectID: String? {
            if case let .project(p) = self { return p.id }
            return nil
        }

        var defaultDueDate: String? {
            if case .today = self { return ViewsFilter.todayISO() }
            return nil
        }

        var emptyMessage: String {
            switch self {
            case .inbox: return "Caixa de Entrada limpa."
            case .today: return "Tudo feitin por hoje!"
            case .upcoming: return "Nenhuma tarefa agendada nos próximos dias."
            case .project: return "Lista vazia. Adicione a primeira tarefa acima."
            }
        }
    }

    let filter: Filter

    @Environment(AppViewModel.self) private var viewModel
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.dismiss) private var dismiss

    @State private var quickAddText: String = ""
    @State private var selectedTask: FeitinTask?
    @State private var isShowingSearch: Bool = false
    @State private var collapsedSectionIDs: Set<String> = []
    @State private var newSectionName: String = ""
    @State private var inlineSectionID: String?
    @State private var inlineTaskText: String = ""
    @FocusState private var isInlineTaskFocused: Bool

    private var filteredTasks: [FeitinTask] {
        let todayString = Self.todayDateString()
        return viewModel.activeTasks.filter { task in
            switch filter {
            case .inbox:
                if let inboxID = viewModel.inboxProject?.id {
                    return task.projectID == inboxID
                }
                return true
            case .today:
                guard let due = task.dueDate else { return false }
                return due <= todayString
            case .upcoming:
                return task.dueDate != nil
            case let .project(p):
                return task.projectID == p.id
            }
        }
        .sorted { lhs, rhs in
            if lhs.sortOrder != rhs.sortOrder {
                return lhs.sortOrder < rhs.sortOrder
            }
            return (lhs.priority ?? 4) < (rhs.priority ?? 4)
        }
    }

    /// Another device or user can remove the open list. New tasks there would be rejected by the server.
    /// An open sheet stays, so its unsaved text is not lost.
    private var shouldLeaveRemovedList: Bool {
        guard case let .project(p) = filter, selectedTask == nil, !isShowingSearch else { return false }
        return !viewModel.activeProjects.contains { $0.id == p.id }
    }

    private var parsedPreview: QuickAddResult {
        QuickAddParser.parse(quickAddText)
    }

    private var hashSuggestions: [HashSuggestion] {
        let parts = quickAddText.split(separator: " ", omittingEmptySubsequences: false)
        guard let last = parts.last, last.hasPrefix("#") else { return [] }
        let query = String(last.dropFirst())
        return QuickAddParser.hashSuggestions(for: query, projects: viewModel.activeProjects, sections: viewModel.sections)
    }

    private var hasOverdueTasks: Bool {
        guard case .today = filter else { return false }
        let today = Self.todayDateString()
        return filteredTasks.contains { ($0.dueDate ?? today) < today }
    }

    private var projectSections: [FeitinSection] {
        guard case let .project(p) = filter else { return [] }
        return viewModel.sections
            .filter { $0.projectID == p.id && $0.deletedAt == nil }
            .sorted { $0.sortOrder < $1.sortOrder }
    }

    var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                quickAddBar
                    .padding(.horizontal, 14)
                    .padding(.vertical, 10)
                    .background(
                        RoundedRectangle(cornerRadius: 14, style: .continuous)
                            .fill(FeitinTheme.cardSurface(colorScheme))
                    )
                    .overlay(
                        RoundedRectangle(cornerRadius: 14, style: .continuous)
                            .stroke(
                                colorScheme == .dark
                                    ? FeitinTheme.gold.opacity(0.55)
                                    : FeitinTheme.goldText(colorScheme).opacity(0.6),
                                lineWidth: 1
                            )
                    )
                    .padding(.horizontal, 16)
                    .padding(.vertical, 10)

                if !hashSuggestions.isEmpty {
                    hashSuggestionsDropdown
                        .padding(.horizontal, 16)
                        .padding(.bottom, 6)
                }

                if hasOverdueTasks {
                    HStack {
                        Label("Tarefas atrasadas", systemImage: "exclamationmark.circle.fill")
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(FeitinTheme.coralText(colorScheme))
                        Spacer()
                        Button {
                            Task { await viewModel.rescheduleOverdueToToday() }
                        } label: {
                            Text("Reagendar para hoje")
                                .foregroundStyle(.black)
                        }
                        .font(.caption.weight(.semibold))
                        .buttonStyle(.borderedProminent)
                        .tint(FeitinTheme.gold)
                    }
                    .padding(.horizontal, 16)
                    .padding(.bottom, 8)
                }

                // A list always renders, so "+ Nova seção" stays reachable while it is empty.
                if filteredTasks.isEmpty && filter.defaultProjectID == nil {
                    Spacer()
                    emptyState
                    Spacer()
                } else {
                    List {
                        if case let .project(p) = filter {
                            let sectionIDs = Set(projectSections.map(\.id))
                            let unsectioned = filteredTasks.filter { $0.sectionID == nil || !sectionIDs.contains($0.sectionID ?? "") }
                            if filteredTasks.isEmpty && projectSections.isEmpty {
                                emptyState
                                    .frame(maxWidth: .infinity)
                                    .listRowBackground(Color.clear)
                                    .listRowSeparator(.hidden)
                            }

                            ForEach(unsectioned, id: \.id) { task in
                                taskRow(task)
                            }
                            .onMove { source, destination in
                                var reordered = unsectioned
                                reordered.move(fromOffsets: source, toOffset: destination)
                                Task { await viewModel.reorderTasks(reordered) }
                            }

                            ForEach(projectSections) { section in
                                let sectionTasks = filteredTasks.filter { $0.sectionID == section.id }
                                let isCollapsed = collapsedSectionIDs.contains(section.id)
                                Section {
                                    if !isCollapsed {
                                        ForEach(sectionTasks, id: \.id) { task in
                                            taskRow(task)
                                        }
                                        if inlineSectionID == section.id {
                                            inlineTaskRow(projectID: p.id, section: section)
                                        }
                                    }
                                } header: {
                                    HStack(spacing: 8) {
                                        Button {
                                            if isCollapsed {
                                                collapsedSectionIDs.remove(section.id)
                                            } else {
                                                collapsedSectionIDs.insert(section.id)
                                            }
                                        } label: {
                                            HStack(spacing: 6) {
                                                Image(systemName: isCollapsed ? "chevron.right" : "chevron.down")
                                                    .font(.caption.weight(.semibold))
                                                Text(section.name)
                                                    .font(.subheadline.weight(.semibold))
                                                Text("\(sectionTasks.count)")
                                                    .font(.caption2.weight(.semibold))
                                                    .padding(.horizontal, 6)
                                                    .padding(.vertical, 2)
                                                    .background(FeitinTheme.lavender.opacity(0.2))
                                                    .clipShape(Capsule())
                                            }
                                            .foregroundStyle(.primary)
                                        }
                                        .buttonStyle(.plain)

                                        Spacer()

                                        Button("+ Tarefa") {
                                            collapsedSectionIDs.remove(section.id)
                                            inlineTaskText = ""
                                            inlineSectionID = section.id
                                        }
                                        .font(.caption.weight(.semibold))
                                        .foregroundStyle(FeitinTheme.goldText(colorScheme))
                                        .buttonStyle(.plain)

                                        Button(role: .destructive) {
                                            Task { await viewModel.deleteSection(section) }
                                        } label: {
                                            Image(systemName: "trash")
                                                .font(.caption)
                                                .foregroundStyle(FeitinTheme.coralText(colorScheme))
                                        }
                                        .buttonStyle(.plain)
                                    }
                                    .padding(.vertical, 4)
                                }
                            }

                            Section {
                                HStack(spacing: 8) {
                                    TextField("+ Nova seção", text: $newSectionName)
                                        .textFieldStyle(.plain)
                                        .onSubmit { submitNewSection(projectID: p.id) }
                                    Button {
                                        submitNewSection(projectID: p.id)
                                    } label: {
                                        Image(systemName: "plus.circle.fill")
                                            .foregroundStyle(FeitinTheme.lavenderText(colorScheme))
                                    }
                                    .disabled(newSectionName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                                }
                                .padding(.horizontal, 14)
                                .padding(.vertical, 10)
                                .background(
                                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                                        .fill(FeitinTheme.cardSurface(colorScheme))
                                )
                                .overlay(
                                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                                        .stroke(FeitinTheme.border(colorScheme), lineWidth: 1)
                                )
                                .listRowBackground(Color.clear)
                                .listRowSeparator(.hidden)
                                .listRowInsets(EdgeInsets(top: 6, leading: 16, bottom: 12, trailing: 16))
                            }
                        } else {
                            ForEach(filteredTasks, id: \.id) { task in
                                taskRow(task)
                            }
                            .onMove { source, destination in
                                var reordered = filteredTasks
                                reordered.move(fromOffsets: source, toOffset: destination)
                                Task { await viewModel.reorderTasks(reordered) }
                            }
                        }
                    }
                    .listStyle(.plain)
                    .scrollContentBackground(.hidden)
                    .refreshable {
                        await viewModel.syncNow()
                    }
                }
            }
            .overlay(alignment: .bottom) {
                if let undoMessage = viewModel.undoBannerMessage {
                    HStack(spacing: 12) {
                        Text(undoMessage)
                            .font(.subheadline.weight(.medium))
                            .foregroundStyle(.primary)
                        Spacer()
                        Button("Desfazer") {
                            Task { await viewModel.undoLastAction() }
                        }
                        .font(.subheadline.weight(.bold))
                        .foregroundStyle(FeitinTheme.goldText(colorScheme))
                    }
                    .padding(.horizontal, 16)
                    .padding(.vertical, 12)
                    .background(
                        RoundedRectangle(cornerRadius: 14, style: .continuous)
                            .fill(FeitinTheme.cardSurface(colorScheme))
                            .shadow(color: .black.opacity(0.2), radius: 8, y: 4)
                    )
                    .overlay(
                        RoundedRectangle(cornerRadius: 14, style: .continuous)
                            .stroke(FeitinTheme.border(colorScheme), lineWidth: 1)
                    )
                    .padding(.horizontal, 16)
                    .padding(.bottom, 16)
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                }
            }
            .background(FeitinTheme.appGradient(colorScheme).ignoresSafeArea())
            .navigationTitle(filter.title)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button {
                        isShowingSearch = true
                    } label: {
                        Image(systemName: "magnifyingglass")
                    }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    if viewModel.isSyncing {
                        ProgressView()
                    } else {
                        Button {
                            Task { await viewModel.syncNow() }
                        } label: {
                            Image(systemName: "arrow.triangle.2.circlepath")
                        }
                    }
                }
            }
            .sheet(item: $selectedTask) { task in
                TaskDetailSheet(task: task)
            }
            .sheet(isPresented: $isShowingSearch) {
                SearchSheet()
            }
        }
        .onChange(of: shouldLeaveRemovedList) { _, shouldLeave in
            if shouldLeave { dismiss() }
        }
    }

    private var emptyState: some View {
        VStack(spacing: 10) {
            Image(systemName: "checkmark.seal.fill")
                .font(.system(size: 40))
                .foregroundStyle(FeitinTheme.mintText(colorScheme))
            Text(filter.emptyMessage)
                .font(.headline)
                .foregroundStyle(.primary)
                .multilineTextAlignment(.center)
        }
        .padding()
    }

    private func inlineTaskRow(projectID: String, section: FeitinSection) -> some View {
        HStack(spacing: 8) {
            TextField("Nova tarefa em \(section.name)", text: $inlineTaskText)
                .textFieldStyle(.plain)
                .focused($isInlineTaskFocused)
                .onSubmit { submitInlineTask(projectID: projectID, sectionID: section.id) }
            Button {
                submitInlineTask(projectID: projectID, sectionID: section.id)
            } label: {
                Image(systemName: "plus.circle.fill")
                    .foregroundStyle(FeitinTheme.goldText(colorScheme))
            }
            .disabled(inlineTaskText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            .accessibilityLabel("Adicionar tarefa")
            Button {
                inlineSectionID = nil
            } label: {
                Image(systemName: "xmark.circle")
                    .foregroundStyle(.secondary)
            }
            .accessibilityLabel("Cancelar")
        }
        .buttonStyle(.borderless)
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
        .background(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .fill(FeitinTheme.cardSurface(colorScheme))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(FeitinTheme.border(colorScheme), lineWidth: 1)
        )
        .listRowBackground(Color.clear)
        .listRowSeparator(.hidden)
        .listRowInsets(EdgeInsets(top: 5, leading: 16, bottom: 5, trailing: 16))
        .onAppear { isInlineTaskFocused = true }
    }

    private var quickAddBar: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 10) {
                TextField("Adicionar tarefa... (ex: Pagar luz hj 15h #Casa)", text: $quickAddText)
                    .textFieldStyle(.plain)
                    .onSubmit { submitQuickAdd() }

                Button(action: submitQuickAdd) {
                    Image(systemName: "plus.circle.fill")
                        .font(.title2)
                        .foregroundStyle(FeitinTheme.goldText(colorScheme))
                }
                .disabled(quickAddText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }

            if !quickAddText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 6) {
                        if parsedPreview.priority < 4 {
                            chip("P\(parsedPreview.priority)", color: FeitinTheme.priorityColor(parsedPreview.priority, scheme: colorScheme))
                        }
                        if let due = parsedPreview.dueDate {
                            let label = ViewsFilter.formatDueLabel(dueDate: due, dueTime: parsedPreview.dueTime)
                            chip(label, color: FeitinTheme.cyanText(colorScheme))
                        }
                        ForEach(parsedPreview.labels, id: \.self) { label in
                            chip("@\(label)", color: FeitinTheme.lavenderText(colorScheme))
                        }
                    }
                }
            }
        }
    }

    private func chip(_ text: String, color: Color) -> some View {
        Text(text)
            .font(.caption2.weight(.semibold))
            .padding(.horizontal, 8)
            .padding(.vertical, 3)
            .background(color.opacity(0.18))
            .foregroundStyle(color)
            .clipShape(Capsule())
    }

    private var hashSuggestionsDropdown: some View {
        VStack(alignment: .leading, spacing: 0) {
            ForEach(hashSuggestions) { suggestion in
                Button {
                    applyHashSuggestion(suggestion)
                } label: {
                    HStack {
                        Text(suggestion.display)
                            .font(.subheadline)
                            .foregroundStyle(.primary)
                        Spacer()
                        Text(suggestion.insertText)
                            .font(.caption.monospaced())
                            .foregroundStyle(FeitinTheme.lavenderText(colorScheme))
                    }
                    .padding(.horizontal, 12)
                    .padding(.vertical, 9)
                }
                .buttonStyle(.plain)
                if suggestion.id != hashSuggestions.last?.id {
                    Divider()
                }
            }
        }
        .background(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .fill(FeitinTheme.cardSurface(colorScheme))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(FeitinTheme.border(colorScheme), lineWidth: 1)
        )
    }

    private func applyHashSuggestion(_ suggestion: HashSuggestion) {
        var parts = quickAddText.split(separator: " ", omittingEmptySubsequences: false).map(String.init)
        if !parts.isEmpty {
            parts[parts.count - 1] = suggestion.insertText
        }
        quickAddText = parts.joined(separator: " ") + " "
    }

    @ViewBuilder
    private func taskRow(_ task: FeitinTask) -> some View {
        TaskRowView(task: task, commentCount: viewModel.commentsByTask[task.id]?.count ?? 0) {
            Task { await viewModel.toggleComplete(task) }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .background(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .fill(FeitinTheme.cardSurface(colorScheme))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(FeitinTheme.border(colorScheme), lineWidth: 1)
        )
        .listRowBackground(Color.clear)
        .listRowSeparator(.hidden)
        .listRowInsets(EdgeInsets(top: 5, leading: 16, bottom: 5, trailing: 16))
        .contentShape(Rectangle())
        .onTapGesture {
            selectedTask = task
        }
        .swipeActions(edge: .leading, allowsFullSwipe: true) {
            Button {
                Task { await viewModel.toggleComplete(task) }
            } label: {
                Label("Concluir", systemImage: "checkmark")
            }
            .tint(FeitinTheme.mintText(colorScheme))
        }
        .swipeActions(edge: .trailing, allowsFullSwipe: true) {
            Button(role: .destructive) {
                Task { await viewModel.deleteTask(task) }
            } label: {
                Label("Excluir", systemImage: "trash")
            }
        }
    }

    private func submitNewSection(projectID: String) {
        let trimmed = newSectionName.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        newSectionName = ""
        Task {
            await viewModel.createSection(projectID: projectID, name: trimmed)
        }
    }
    private func submitQuickAdd() {
        let text = quickAddText
        quickAddText = ""
        Task {
            await viewModel.addTaskFromQuickAdd(
                text,
                defaultProjectID: filter.defaultProjectID,
                defaultDueDate: filter.defaultDueDate
            )
        }
    }

    private func submitInlineTask(projectID: String, sectionID: String) {
        let text = inlineTaskText
        guard !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return }
        inlineTaskText = ""
        inlineSectionID = nil
        Task {
            await viewModel.addTaskFromQuickAdd(text, defaultProjectID: projectID, defaultSectionID: sectionID)
        }
    }

    private static func todayDateString() -> String {
        let formatter = DateFormatter()
        formatter.dateFormat = "yyyy-MM-dd"
        formatter.locale = Locale(identifier: "en_US_POSIX")
        return formatter.string(from: Date())
    }
}

private struct TaskRowView: View {
    @Environment(\.colorScheme) private var colorScheme
    let task: FeitinTask
    let commentCount: Int
    let onToggle: () -> Void

    private var hasDetails: Bool {
        task.dueDate != nil || task.deadlineDate != nil || !(task.labels ?? []).isEmpty || commentCount > 0
    }

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            Button(action: onToggle) {
                Image(systemName: task.completedAt == nil ? "circle" : "checkmark.circle.fill")
                    .font(.title3)
                    .foregroundStyle(FeitinTheme.priorityColor(task.priority, scheme: colorScheme))
            }
            .buttonStyle(.plain)

            VStack(alignment: .leading, spacing: 4) {
                // Without a details line, the code shares the title's last line instead of adding one.
                HStack(alignment: .lastTextBaseline, spacing: 8) {
                    Text(task.title)
                        .font(.body)
                        .strikethrough(task.completedAt != nil)
                    if !hasDetails {
                        Spacer(minLength: 0)
                        codeLabel
                    }
                }

                if hasDetails {
                    HStack(alignment: .lastTextBaseline, spacing: 8) {
                        if let due = task.dueDate {
                            HStack(spacing: 4) {
                                Image(systemName: "calendar")
                                    .accessibilityHidden(true)
                                Text(ViewsFilter.formatDueLabel(dueDate: due, dueTime: task.dueTime))
                            }
                            .font(.caption)
                            .foregroundStyle(FeitinTheme.cyanText(colorScheme))
                            .lineLimit(1)
                            .layoutPriority(1)
                        }

                        if let deadline = task.deadlineDate {
                            Text("🎯 \(ViewsFilter.formatDueLabel(dueDate: deadline))")
                                .font(.caption)
                                .foregroundStyle(FeitinTheme.coralText(colorScheme))
                                .lineLimit(1)
                                .layoutPriority(1)
                        }

                        if let labels = task.labels, !labels.isEmpty {
                            // The only part of the line that may be cut short.
                            Text(labels.map { "@\($0)" }.joined(separator: "  "))
                                .font(.caption)
                                .foregroundStyle(FeitinTheme.lavenderText(colorScheme))
                                .lineLimit(1)
                        }

                        if commentCount > 0 {
                            HStack(spacing: 4) {
                                Image(systemName: "bubble.left")
                                Text("\(commentCount)")
                            }
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                            .layoutPriority(1)
                            .accessibilityElement(children: .ignore)
                            .accessibilityLabel(commentCount == 1 ? "1 comentário" : "\(commentCount) comentários")
                        }

                        Spacer(minLength: 0)
                        codeLabel
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.vertical, 4)
    }

    @ViewBuilder
    private var codeLabel: some View {
        if let code = task.code {
            Text(code)
                .font(.caption2)
                .foregroundStyle(.secondary)
                .lineLimit(1)
                .fixedSize()
        }
    }
}
