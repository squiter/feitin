import SwiftUI
import FeitinCore

struct TaskListView: View {
    enum Filter {
        case inbox
        case today
        case upcoming

        var title: String {
            switch self {
            case .inbox: return "Inbox"
            case .today: return "Today"
            case .upcoming: return "Upcoming"
            }
        }
    }

    let filter: Filter

    @Environment(AppViewModel.self) private var viewModel
    @Environment(\.colorScheme) private var colorScheme

    @State private var quickAddText: String = ""
    @State private var selectedTask: FeitinTask?
    @State private var isShowingSearch: Bool = false

    private var filteredTasks: [FeitinTask] {
        let todayString = Self.todayDateString()
        return viewModel.activeTasks.filter { task in
            switch filter {
            case .inbox:
                if let inboxID = viewModel.inboxProject?.id {
                    return task.projectId == inboxID
                }
                return true
            case .today:
                guard let due = task.dueDate else { return false }
                return due <= todayString
            case .upcoming:
                return task.dueDate != nil
            }
        }
        .sorted { lhs, rhs in
            (lhs.priority ?? 4) < (rhs.priority ?? 4)
        }
    }

    private var parsedPreview: QuickAddResult {
        QuickAddParser.parse(quickAddText)
    }

    var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                quickAddBar
                    .padding(.horizontal, 16)
                    .padding(.vertical, 10)
                    .background(FeitinTheme.surface(colorScheme))

                List {
                    ForEach(filteredTasks, id: \.id) { task in
                        TaskRowView(task: task) {
                            Task { await viewModel.toggleComplete(task) }
                        }
                        .contentShape(Rectangle())
                        .onTapGesture {
                            selectedTask = task
                        }
                        .swipeActions(edge: .leading, allowsFullSwipe: true) {
                            Button {
                                Task { await viewModel.toggleComplete(task) }
                            } label: {
                                Label("Complete", systemImage: "checkmark")
                            }
                            .tint(FeitinTheme.mint)
                        }
                        .swipeActions(edge: .trailing, allowsFullSwipe: true) {
                            Button(role: .destructive) {
                                Task { await viewModel.deleteTask(task) }
                            } label: {
                                Label("Delete", systemImage: "trash")
                            }
                        }
                    }
                }
                .listStyle(.plain)
                .refreshable {
                    await viewModel.syncNow()
                }
            }
            .background(FeitinTheme.background(colorScheme))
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
    }

    private var quickAddBar: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 10) {
                TextField("Quick add (e.g. Pay rent tomorrow 09:00 p1 @home)", text: $quickAddText)
                    .textFieldStyle(.plain)
                    .onSubmit { submitQuickAdd() }

                Button(action: submitQuickAdd) {
                    Image(systemName: "plus.circle.fill")
                        .font(.title2)
                        .foregroundStyle(FeitinTheme.gold)
                }
                .disabled(quickAddText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }

            if !quickAddText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 6) {
                        if let priority = parsedPreview.priority {
                            chip("P\(priority)", color: FeitinTheme.priorityColor(priority))
                        }
                        if let due = parsedPreview.dueDate {
                            let label = parsedPreview.dueTime.map { "\(due) \($0)" } ?? due
                            chip(label, color: FeitinTheme.cyan)
                        }
                        if let deadline = parsedPreview.deadlineDate {
                            chip("🎯 \(deadline)", color: FeitinTheme.coral)
                        }
                        ForEach(parsedPreview.labels, id: \.self) { label in
                            chip("@\(label)", color: FeitinTheme.lavender)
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

    private func submitQuickAdd() {
        let text = quickAddText
        quickAddText = ""
        Task {
            await viewModel.addTaskFromQuickAdd(text)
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
    let task: FeitinTask
    let onToggle: () -> Void

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            Button(action: onToggle) {
                Image(systemName: task.completedAt == nil ? "circle" : "checkmark.circle.fill")
                    .font(.title3)
                    .foregroundStyle(FeitinTheme.priorityColor(task.priority))
            }
            .buttonStyle(.plain)

            VStack(alignment: .leading, spacing: 4) {
                Text(task.title)
                    .font(.body)
                    .strikethrough(task.completedAt != nil)

                HStack(spacing: 8) {
                    if let due = task.dueDate {
                        Label(
                            task.dueTime.map { "\(due) \($0)" } ?? due,
                            systemImage: "calendar"
                        )
                        .font(.caption)
                        .foregroundStyle(FeitinTheme.cyan)
                    }

                    if let deadline = task.deadlineDate {
                        Text("🎯 \(deadline)")
                            .font(.caption)
                            .foregroundStyle(FeitinTheme.coral)
                    }

                    if let labels = task.labels, !labels.isEmpty {
                        ForEach(labels, id: \.self) { label in
                            Text("@\(label)")
                                .font(.caption)
                                .foregroundStyle(FeitinTheme.lavender)
                        }
                    }
                }
            }
        }
        .padding(.vertical, 4)
    }
}
