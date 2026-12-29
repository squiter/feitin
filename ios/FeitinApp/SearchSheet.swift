import SwiftUI
import FeitinCore

struct SearchSheet: View {
    @Environment(AppViewModel.self) private var viewModel
    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var colorScheme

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
            let codeMatch = (task.code ?? "")
                .folding(options: [.diacriticInsensitive, .caseInsensitive], locale: .current)
                .contains(normalizedQuery)
            return titleMatch || descMatch || labelMatch || codeMatch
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
                            Text(ViewsFilter.formatDueLabel(dueDate: due, dueTime: task.dueTime))
                                .font(.caption)
                                .foregroundStyle(FeitinTheme.cyanText(colorScheme))
                        }
                    }
                }
                .listRowBackground(FeitinTheme.cardSurface(colorScheme))
            }
            .feitinScreenBackground()
            .searchable(text: $query, prompt: "Buscar tarefas, descrições, @etiquetas")
            .navigationTitle("Buscar")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Fechar") { dismiss() }
                }
            }
            .sheet(item: $selectedTask) { task in
                TaskDetailSheet(task: task)
            }
        }
    }
}
