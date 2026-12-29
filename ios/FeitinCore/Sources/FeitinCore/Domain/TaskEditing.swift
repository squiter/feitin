import Foundation

extension ParsedQuickAdd {
    /// Fills what the text left unsaid with the context the task was typed in.
    /// The default section only applies while the task stays in the default list.
    public func applyingDefaults(
        projectID defaultProjectID: String? = nil,
        sectionID defaultSectionID: String? = nil,
        dueDate defaultDueDate: String? = nil
    ) -> ParsedQuickAdd {
        var result = self
        if sectionID == nil, projectID == nil || projectID == defaultProjectID {
            result.sectionID = defaultSectionID
        }
        result.projectID = projectID ?? defaultProjectID
        result.dueDate = dueDate ?? defaultDueDate
        return result
    }
}

extension Section {
    /// `sectionID` if it names a section of `projectID`, otherwise nil.
    public static func retainedID(_ sectionID: String?, inProject projectID: String, sections: [Section]) -> String? {
        sections.contains { $0.id == sectionID && $0.projectID == projectID && !$0.isDeleted } ? sectionID : nil
    }
}

extension RecurrenceRule {
    /// The rule after an edit of the two fields the editor exposes (nil unit: no recurrence).
    /// Everything else the rule carries survives as long as the unit still allows it.
    public static func edited(_ original: RecurrenceRule?, unit: RecurrenceUnit?, interval: Int) -> RecurrenceRule? {
        guard let unit else { return nil }
        return RecurrenceRule(
            mode: original?.mode ?? .fixed,
            unit: unit,
            interval: interval,
            dayOfMonth: unit == .month ? original?.dayOfMonth : nil,
            weekdays: unit == .week ? original?.weekdays : nil
        )
    }
}

extension SyncMutation {
    /// What is sent to the server, which rejects unknown fields.
    var wireValue: SyncMutation {
        var value = self
        value.clientTimestamp = nil
        value.restoredTask = nil
        return value
    }

    /// Undoes a deletion: the server brings the same task back, with its code and comments.
    public static func taskRestore(_ task: FeitinTask, mutationID: String) -> SyncMutation {
        SyncMutation(mutationID: mutationID, type: "task.restore", entityID: task.id, restoredTask: task)
    }

    /// Creates the comment, or replaces its text when it already exists.
    public static func commentUpsert(
        commentID: String, taskID: String, body: String, mutationID: String, now: Date = Date()
    ) -> SyncMutation {
        SyncMutation(
            mutationID: mutationID,
            type: "comment.upsert",
            entityID: commentID,
            taskID: taskID,
            body: body,
            clientTimestamp: ISO8601DateFormatter().string(from: now)
        )
    }

    public static func commentDelete(commentID: String, mutationID: String) -> SyncMutation {
        SyncMutation(mutationID: mutationID, type: "comment.delete", entityID: commentID)
    }

    /// Upsert carrying the task's whole editable state. The server treats an omitted
    /// field as "unchanged", so emptied values are sent explicitly.
    public static func taskUpsert(_ task: FeitinTask, mutationID: String) -> SyncMutation {
        SyncMutation(
            mutationID: mutationID,
            type: "task.upsert",
            entityID: task.id,
            sortOrder: task.sortOrder,
            projectID: task.projectID,
            sectionID: task.sectionID,
            clearSection: task.sectionID == nil,
            title: task.title,
            description: task.description ?? "",
            priority: task.priority,
            labels: task.labels ?? [],
            dueDate: task.dueDate,
            dueTime: task.dueDate == nil ? nil : task.dueTime ?? "",
            clearDue: task.dueDate == nil,
            deadlineDate: task.deadlineDate,
            clearDeadline: task.deadlineDate == nil,
            recurrence: task.recurrence,
            clearRecurrence: task.recurrence == nil
        )
    }
}
