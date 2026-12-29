import Foundation

extension LocalState {
    /// The cached server entities with the queued mutations applied, for display.
    /// Without this, changes made offline disappear from view until they are pushed.
    public func projectingOutbox(now: Date = Date()) -> LocalState {
        guard !outbox.isEmpty else { return self }
        let timestamp = ISO8601DateFormatter().string(from: now)
        var next = self
        for mutation in outbox {
            next.apply(mutation, at: timestamp)
        }
        return next
    }

    private mutating func apply(_ mutation: SyncMutation, at timestamp: String) {
        let id = mutation.entityID
        switch mutation.type {
        case "project.upsert":
            if let index = projects.firstIndex(where: { $0.id == id }) {
                if let name = mutation.name { projects[index].name = name }
                if let visibility = mutation.visibility { projects[index].visibility = visibility }
                if let color = mutation.color { projects[index].color = color }
                if let sortOrder = mutation.sortOrder { projects[index].sortOrder = sortOrder }
            } else if let name = mutation.name {
                projects.append(Project(
                    id: id,
                    ownerUserID: userID ?? "local",
                    name: name,
                    visibility: mutation.visibility ?? .personal,
                    color: mutation.color ?? "#808080",
                    sortOrder: mutation.sortOrder ?? 0,
                    createdAt: timestamp,
                    updatedAt: timestamp
                ))
            }
        case "project.delete":
            projects.removeAll { $0.id == id }
            sections.removeAll { $0.projectID == id }
            tasks.removeAll { $0.projectID == id }
        case "section.upsert":
            if let index = sections.firstIndex(where: { $0.id == id }) {
                if let name = mutation.name { sections[index].name = name }
                if let sortOrder = mutation.sortOrder { sections[index].sortOrder = sortOrder }
            } else if let name = mutation.name, let projectID = mutation.projectID {
                sections.append(Section(
                    id: id,
                    projectID: projectID,
                    name: name,
                    sortOrder: mutation.sortOrder ?? 0,
                    createdAt: timestamp,
                    updatedAt: timestamp
                ))
            }
        case "section.delete":
            sections.removeAll { $0.id == id }
            for index in tasks.indices where tasks[index].sectionID == id {
                tasks[index].sectionID = nil
            }
        case "task.upsert":
            if let index = tasks.firstIndex(where: { $0.id == id }) {
                tasks[index].apply(mutation)
            } else if let title = mutation.title, let projectID = mutation.projectID {
                var task = FeitinTask(
                    id: id,
                    projectID: projectID,
                    createdByUserID: userID ?? "local",
                    title: title,
                    createdAt: timestamp,
                    updatedAt: timestamp
                )
                task.apply(mutation)
                tasks.append(task)
            }
        case "task.complete":
            // The server advances a recurring task instead of completing it.
            if let index = tasks.firstIndex(where: { $0.id == id }), tasks[index].recurrence == nil {
                tasks[index].completedAt = timestamp
            }
        case "task.reopen":
            if let index = tasks.firstIndex(where: { $0.id == id }) {
                tasks[index].completedAt = nil
            }
        case "task.delete":
            tasks.removeAll { $0.id == id }
        case "task.restore":
            if var task = mutation.restoredTask, !tasks.contains(where: { $0.id == id }) {
                task.deletedAt = nil
                tasks.append(task)
            }
        case "comment.upsert":
            guard let body = mutation.body else { break }
            let changedAt = mutation.clientTimestamp ?? timestamp
            if let index = comments?.firstIndex(where: { $0.id == id }) {
                comments?[index].body = body
                comments?[index].updatedAt = changedAt
            } else if let taskID = mutation.taskID {
                comments = (comments ?? []) + [TaskComment(
                    id: id,
                    taskID: taskID,
                    authorUserID: userID ?? "local",
                    body: body,
                    createdAt: changedAt,
                    updatedAt: changedAt
                )]
            }
        case "comment.delete":
            comments?.removeAll { $0.id == id }
        default:
            break
        }
    }
}

private extension FeitinTask {
    mutating func apply(_ mutation: SyncMutation) {
        if let value = mutation.projectID { projectID = value }
        if let value = mutation.sectionID { sectionID = value }
        if mutation.clearSection == true { sectionID = nil }
        if let value = mutation.title { title = value }
        if let value = mutation.description { description = value }
        if let value = mutation.priority { priority = value }
        if let value = mutation.labels { labels = value }
        if let value = mutation.dueDate { dueDate = value }
        if let value = mutation.dueTime { dueTime = value }
        if mutation.clearDue == true {
            dueDate = nil
            dueTime = nil
        }
        if let value = mutation.deadlineDate { deadlineDate = value }
        if mutation.clearDeadline == true { deadlineDate = nil }
        if let value = mutation.recurrence { recurrence = value }
        if mutation.clearRecurrence == true { recurrence = nil }
        if let value = mutation.sortOrder { sortOrder = value }
    }
}
