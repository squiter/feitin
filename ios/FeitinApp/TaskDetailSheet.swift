import SwiftUI
import FeitinCore

struct TaskDetailSheet: View {
    let task: FeitinTask

    @Environment(AppViewModel.self) private var viewModel
    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var colorScheme

    @State private var title: String
    @State private var descriptionText: String
    @State private var priority: Int
    @State private var projectID: String
    @State private var sectionID: String?
    @State private var labelsText: String
    @State private var dueDateText: String
    @State private var dueTimeText: String
    @State private var deadlineDateText: String
    @State private var recurrenceUnit: String
    @State private var recurrenceInterval: Int
    @State private var reminders: [TaskReminderInfo] = []
    @State private var newReminderDate: Date = Date().addingTimeInterval(3600)
    @State private var isLoadingReminders = false
    @State private var isChangingReminders = false
    @State private var reminderMessage: String?

    init(task: FeitinTask) {
        self.task = task
        _title = State(initialValue: task.title)
        _descriptionText = State(initialValue: task.description ?? "")
        _priority = State(initialValue: task.priority ?? 4)
        _projectID = State(initialValue: task.projectID)
        _sectionID = State(initialValue: task.sectionID)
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
                Section("Tarefa") {
                    TextField("Título", text: $title)
                    TextField("Descrição", text: $descriptionText, axis: .vertical)
                        .lineLimit(3...6)
                }
                .listRowBackground(FeitinTheme.cardSurface(colorScheme))

                Section("Organização") {
                    Picker("Lista", selection: $projectID) {
                        ForEach(viewModel.activeProjects) { project in
                            Text(project.name).tag(project.id)
                        }
                    }
                    Picker("Seção", selection: $sectionID) {
                        Text("Sem seção").tag(String?.none)
                        ForEach(
                            viewModel.sections
                                .filter { $0.projectID == projectID && !$0.isDeleted }
                                .sorted { $0.sortOrder < $1.sortOrder }
                        ) { section in
                            Text(section.name).tag(String?.some(section.id))
                        }
                    }
                }
                .listRowBackground(FeitinTheme.cardSurface(colorScheme))

                Section("Prioridade e Etiquetas") {
                    Picker("Prioridade", selection: $priority) {
                        Text("P1 (Urgente)").tag(1)
                        Text("P2 (Alta)").tag(2)
                        Text("P3 (Média)").tag(3)
                        Text("P4 (Normal)").tag(4)
                    }
                    TextField("Etiquetas (separadas por vírgula)", text: $labelsText)
                        .textInputAutocapitalization(.never)
                }
                .listRowBackground(FeitinTheme.cardSurface(colorScheme))

                Section("Agendamento") {
                    TextField("Data (AAAA-MM-DD)", text: $dueDateText)
                        .textInputAutocapitalization(.never)
                    TextField("Horário (HH:MM)", text: $dueTimeText)
                        .textInputAutocapitalization(.never)
                    TextField("Prazo final (AAAA-MM-DD)", text: $deadlineDateText)
                        .textInputAutocapitalization(.never)
                }
                .listRowBackground(FeitinTheme.cardSurface(colorScheme))

                Section("Lembretes Push 🔔") {
                    if isLoadingReminders && reminders.isEmpty {
                        ProgressView()
                    } else if reminders.isEmpty {
                        Text("Nenhum lembrete agendado")
                            .font(.footnote)
                            .foregroundStyle(.secondary)
                    } else {
                        ForEach(reminders) { rem in
                            HStack {
                                Image(systemName: "bell.fill")
                                    .font(.caption)
                                    .foregroundStyle(FeitinTheme.lavenderText(colorScheme))
                                Text(formattedReminderDate(rem.remindAt))
                                    .font(.subheadline)
                                Spacer()
                                Button(role: .destructive) {
                                    Task { await removeReminder(id: rem.id) }
                                } label: {
                                    Image(systemName: "trash")
                                        .font(.caption)
                                }
                                .buttonStyle(.plain)
                                .foregroundStyle(.red)
                                .disabled(isChangingReminders)
                                .accessibilityLabel("Remover lembrete")
                            }
                        }
                    }

                    DatePicker(
                        "Data e hora",
                        selection: $newReminderDate,
                        displayedComponents: [.date, .hourAndMinute]
                    )
                    .datePickerStyle(.compact)

                    Button("+ Agendar lembrete") {
                        Task { await addReminder() }
                    }
                    .foregroundStyle(FeitinTheme.goldText(colorScheme))
                    .disabled(isChangingReminders)

                    if let reminderMessage {
                        Text(reminderMessage)
                            .font(.footnote)
                            .foregroundStyle(.red)
                    }
                }
                .listRowBackground(FeitinTheme.cardSurface(colorScheme))

                Section("Recorrência") {
                    Picker("Repetir", selection: $recurrenceUnit) {
                        Text("Nenhuma").tag("none")
                        Text("Diariamente").tag("day")
                        Text("Semanalmente").tag("week")
                        Text("Mensalmente").tag("month")
                        Text("Anualmente").tag("year")
                    }
                    if recurrenceUnit != "none" {
                        Stepper("A cada \(recurrenceInterval)", value: $recurrenceInterval, in: 1...365)
                    }
                }
                .listRowBackground(FeitinTheme.cardSurface(colorScheme))
            }
            .feitinScreenBackground()
            .onChange(of: projectID) { _, newProjectID in
                sectionID = FeitinSection.retainedID(sectionID, inProject: newProjectID, sections: viewModel.sections)
            }
            .navigationTitle("Editar Tarefa")
            .navigationBarTitleDisplayMode(.inline)
            .task {
                isLoadingReminders = true
                reminders = await viewModel.fetchTaskReminders(taskID: task.id)
                isLoadingReminders = false
            }
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancelar") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Salvar") {
                        Task { await save() }
                    }
                    .disabled(title.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                }
            }
        }
    }

    private func addReminder() async {
        isChangingReminders = true
        defer { isChangingReminders = false }
        reminderMessage = nil
        do {
            let result = try await viewModel.addTaskReminder(taskID: task.id, remindAt: newReminderDate)
            reminders.removeAll { $0.id == result.reminder.id }
            reminders.append(result.reminder)
            reminderMessage = result.warning
        } catch is ReminderTimeInPastError {
            reminderMessage = "Escolha um horário no futuro."
        } catch {
            reminderMessage = "Não foi possível agendar o lembrete."
        }
    }

    private func removeReminder(id: String) async {
        isChangingReminders = true
        defer { isChangingReminders = false }
        reminderMessage = nil
        do {
            try await viewModel.removeTaskReminder(id: id)
            reminders.removeAll { $0.id == id }
        } catch {
            reminderMessage = "Não foi possível remover o lembrete."
        }
    }

    private func formattedReminderDate(_ iso: String) -> String {
        guard let date = NotificationPlanner.parseRFC3339(iso) else { return iso }
        let df = DateFormatter()
        df.dateStyle = .short
        df.timeStyle = .short
        return df.string(from: date)
    }

    private func save() async {
        let parsedLabels = labelsText
            .split(separator: ",")
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines).replacingOccurrences(of: "@", with: "") }
            .filter { !$0.isEmpty }

        let recurrence = RecurrenceRule.edited(
            task.recurrence,
            unit: RecurrenceUnit(rawValue: recurrenceUnit),
            interval: recurrenceInterval
        )

        let updated = FeitinTask(
            id: task.id,
            projectID: projectID,
            sectionID: sectionID,
            createdByUserID: task.createdByUserID,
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
