import SwiftUI
import FeitinCore

struct SearchSheet: View {
    @Environment(AppViewModel.self) private var viewModel
    @Environment(\.dismiss) private var dismiss

    @State private var query: String = ""
    @State private var selectedTask: FeitinTask?

    private var results: [FeitinTask] {
        let normalizedQuery = query
            .folding(options: [.diacriticInsensitive, .caseInsensitive], locale: .current)
            .trimmingCharacters(in: .whitespacesAndNewlines)

        guard !normalizedQuery.isEmpty else {
            return viewModel.activeTasks
        }

        return viewModel.activeTasks.filter { task in
            let titleMatch = task.title
                .folding(options: [.diacriticInsensitive, .caseInsensitive], locale: .current)
                .contains(normalizedQuery)
            let descMatch = (task.description ?? "")
                .folding(options: [.diacriticInsensitive, .caseInsensitive], locale: .current)
                .contains(normalizedQuery)
            let labelMatch = (task.labels ?? []).contains {
                $0.folding(options: [.diacriticInsensitive, .caseInsensitive], locale: .current)
                    .contains(normalizedQuery)
            }
            return titleMatch || descMatch || labelMatch
        }
    }

    var body: some View {
        NavigationStack {
            List(results, id: \.id) { task in
                Button {
                    selectedTask = task
                } label: {
                    VStack(alignment: .leading, spacing: 4) {
                        Text(task.title)
                            .foregroundStyle(.primary)
                        if let due = task.dueDate {
                            Text(due)
                                .font(.caption)
                                .foregroundStyle(FeitinTheme.cyan)
                        }
                    }
                }
            }
            .searchable(text: $query, prompt: "Search tasks, descriptions, @labels")
            .navigationTitle("Search")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Close") { dismiss() }
                }
            }
            .sheet(item: $selectedTask) { task in
                TaskDetailSheet(task: task)
            }
        }
    }
}
