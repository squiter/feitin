import SwiftUI
import FeitinCore

struct TaskDetailSheet: View {
    let task: FeitinTask

    @Environment(AppViewModel.self) private var viewModel
    @Environment(\.dismiss) private var dismiss

    @State private var title: String
    @State private var descriptionText: String
    @State private var priority: Int
    @State private var labelsText: String
    @State private var dueDateText: String
    @State private var dueTimeText: String
    @State private var deadlineDateText: String
    @State private var recurrenceUnit: String
    @State private var recurrenceInterval: Int

    init(task: FeitinTask) {
        self.task = task
        _title = State(initialValue: task.title)
        _descriptionText = State(initialValue: task.description ?? "")
        _priority = State(initialValue: task.priority ?? 4)
        _labelsText = State(initialValue: (task.labels ?? []).joined(separator: ", "))
        _dueDateText = State(initialValue: task.dueDate ?? "")
        _dueTimeText = State(initialValue: task.dueTime ?? "")
        _deadlineDateText = State(initialValue: task.deadlineDate ?? "")
        _recurrenceUnit = State(initialValue: task.recurrence?.unit.rawValue ?? "none")
        _recurrenceInterval = State(initialValue: task.recurrence?.interval ?? 1)
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("Task") {
                    TextField("Title", text: $title)
                    TextField("Description", text: $descriptionText, axis: .vertical)
                        .lineLimit(3...6)
                }

                Section("Priority & Labels") {
                    Picker("Priority", selection: $priority) {
                        Text("P1 (Urgent)").tag(1)
                        Text("P2 (High)").tag(2)
                        Text("P3 (Medium)").tag(3)
                        Text("P4 (Normal)").tag(4)
                    }
                    TextField("Labels (comma-separated)", text: $labelsText)
                        .textInputAutocapitalization(.never)
                }

                Section("Schedule") {
                    TextField("Due date (YYYY-MM-DD)", text: $dueDateText)
                        .textInputAutocapitalization(.never)
                    TextField("Due time (HH:MM)", text: $dueTimeText)
                        .textInputAutocapitalization(.never)
                    TextField("Deadline (YYYY-MM-DD)", text: $deadlineDateText)
                        .textInputAutocapitalization(.never)
                }

                Section("Recurrence") {
                    Picker("Repeat", selection: $recurrenceUnit) {
                        Text("None").tag("none")
                        Text("Daily").tag("day")
                        Text("Weekly").tag("week")
                        Text("Monthly").tag("month")
                        Text("Yearly").tag("year")
                    }
                    if recurrenceUnit != "none" {
                        Stepper("Every \(recurrenceInterval)", value: $recurrenceInterval, in: 1...30)
                    }
                }
            }
            .navigationTitle("Edit Task")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Save") {
                        Task { await save() }
                    }
                    .disabled(title.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                }
            }
        }
    }

    private func save() async {
        let parsedLabels = labelsText
            .split(separator: ",")
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines).replacingOccurrences(of: "@", with: "") }
            .filter { !$0.isEmpty }

        let recurrence: RecurrenceRule? = {
            guard recurrenceUnit != "none",
                  let unit = RecurrenceRule.Unit(rawValue: recurrenceUnit) else {
                return nil
            }
            return RecurrenceRule(
                mode: .fixed,
                unit: unit,
                interval: recurrenceInterval,
                dayOfMonth: nil,
                weekdays: nil
            )
        }()

        let updated = FeitinTask(
            id: task.id,
            projectId: task.projectId,
            sectionId: task.sectionId,
            createdByUserId: task.createdByUserId,
            title: title.trimmingCharacters(in: .whitespacesAndNewlines),
            description: descriptionText.isEmpty ? nil : descriptionText,
            priority: priority,
            labels: parsedLabels.isEmpty ? nil : parsedLabels,
            dueDate: dueDateText.isEmpty ? nil : dueDateText,
            dueTime: dueTimeText.isEmpty ? nil : dueTimeText,
            deadlineDate: deadlineDateText.isEmpty ? nil : deadlineDateText,
            recurrence: recurrence,
            completedAt: task.completedAt,
            sortOrder: task.sortOrder,
            createdAt: task.createdAt,
            updatedAt: ISO8601DateFormatter().string(from: Date()),
            deletedAt: task.deletedAt
        )

        await viewModel.updateTask(updated)
        dismiss()
    }
}
