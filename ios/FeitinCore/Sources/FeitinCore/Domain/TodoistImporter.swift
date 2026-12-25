import Foundation

public struct ImportedTodoistTask: Sendable, Equatable {
    public var title: String
    public var description: String?
    public var sectionName: String?
    public var priority: Int?
    public var labels: [String]?
    public var dueDate: String?
    public var dueTime: String?
    public var deadlineDate: String?
    public var recurrence: RecurrenceRule?

    public init(
        title: String,
        description: String? = nil,
        sectionName: String? = nil,
        priority: Int? = nil,
        labels: [String]? = nil,
        dueDate: String? = nil,
        dueTime: String? = nil,
        deadlineDate: String? = nil,
        recurrence: RecurrenceRule? = nil
    ) {
        self.title = title
        self.description = description
        self.sectionName = sectionName
        self.priority = priority
        self.labels = labels
        self.dueDate = dueDate
        self.dueTime = dueTime
        self.deadlineDate = deadlineDate
        self.recurrence = recurrence
    }
}

public struct ImportedTodoistProject: Sendable, Equatable {
    public var name: String
    public var isInbox: Bool
    public var sections: [String]
    public var tasks: [ImportedTodoistTask]

    public init(
        name: String,
        isInbox: Bool,
        sections: [String],
        tasks: [ImportedTodoistTask]
    ) {
        self.name = name
        self.isInbox = isInbox
        self.sections = sections
        self.tasks = tasks
    }
}

public enum TodoistImporter {
    public static func parseCSV(
        _ text: String,
        filename: String,
        now: Date = Date()
    ) -> ImportedTodoistProject {
        let projectName = cleanProjectName(from: filename)
        let isInbox = projectName.caseInsensitiveCompare("Inbox") == .orderedSame

        let cleaned = text.hasPrefix("\u{FEFF}") ? String(text.dropFirst()) : text
        let rows = parseCSVRows(cleaned)
        guard let header = rows.first else {
            return ImportedTodoistProject(name: projectName, isInbox: isInbox, sections: [], tasks: [])
        }

        var colIndex: [String: Int] = [:]
        for (idx, col) in header.enumerated() {
            colIndex[col.trimmingCharacters(in: .whitespacesAndNewlines).uppercased()] = idx
        }

        func value(_ row: [String], _ key: String) -> String {
            guard let idx = colIndex[key], idx < row.count else { return "" }
            return row[idx].trimmingCharacters(in: .whitespacesAndNewlines)
        }

        var sections: [String] = []
        var seenSections: Set<String> = []
        var tasks: [ImportedTodoistTask] = []
        var currentSection: String?

        for row in rows.dropFirst() {
            let rowType = value(row, "TYPE").lowercased()
            let content = value(row, "CONTENT")

            if rowType == "section" {
                if !content.isEmpty {
                    currentSection = content
                    if seenSections.insert(content).inserted {
                        sections.append(content)
                    }
                }
                continue
            }

            guard rowType == "task" || rowType.isEmpty else { continue }
            guard !content.isEmpty else { continue }

            let descriptionRaw = value(row, "DESCRIPTION")
            let description = descriptionRaw.isEmpty ? nil : descriptionRaw

            let priorityRaw = value(row, "PRIORITY")
            let priority = Int(priorityRaw).map { min(max($0, 1), 4) }

            let dateRaw = value(row, "DATE")
            var dueDate: String?
            var dueTime: String?
            var recurrence: RecurrenceRule?

            if !dateRaw.isEmpty {
                if let iso = parseISODateAndTime(dateRaw) {
                    dueDate = iso.date
                    dueTime = iso.time
                } else {
                    let parsed = QuickAddParser.parse(dateRaw, referenceDate: now)
                    dueDate = parsed.dueDate
                    dueTime = parsed.dueTime
                    recurrence = parsed.recurrence
                }
            }

            let deadlineRaw = value(row, "DEADLINE")
            let deadlineDate = deadlineRaw.isEmpty ? nil : parseISODateAndTime(deadlineRaw)?.date

            tasks.append(ImportedTodoistTask(
                title: content,
                description: description,
                sectionName: currentSection,
                priority: priority,
                labels: nil,
                dueDate: dueDate,
                dueTime: dueTime,
                deadlineDate: deadlineDate,
                recurrence: recurrence
            ))
        }

        return ImportedTodoistProject(
            name: projectName,
            isInbox: isInbox,
            sections: sections,
            tasks: tasks
        )
    }

    private static func cleanProjectName(from filename: String) -> String {
        let base = URL(fileURLWithPath: filename).deletingPathExtension().lastPathComponent
        let trimmed = base.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? "Imported" : trimmed
    }

    private static func parseISODateAndTime(_ raw: String) -> (date: String, time: String?)? {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard trimmed.count >= 10 else { return nil }
        let prefix = String(trimmed.prefix(10))
        let parts = prefix.split(separator: "-")
        guard parts.count == 3,
              parts[0].count == 4, Int(parts[0]) != nil,
              parts[1].count == 2, Int(parts[1]) != nil,
              parts[2].count == 2, Int(parts[2]) != nil else {
            return nil
        }

        var time: String?
        if trimmed.count >= 16 {
            let sep = trimmed[trimmed.index(trimmed.startIndex, offsetBy: 10)]
            if sep == "T" || sep == " " {
                let start = trimmed.index(trimmed.startIndex, offsetBy: 11)
                let end = trimmed.index(start, offsetBy: 5)
                let candidate = String(trimmed[start..<end])
                let timeParts = candidate.split(separator: ":")
                if timeParts.count == 2, Int(timeParts[0]) != nil, Int(timeParts[1]) != nil {
                    time = candidate
                }
            }
        }
        return (prefix, time)
    }

    private static func parseCSVRows(_ text: String) -> [[String]] {
        var rows: [[String]] = []
        var currentRow: [String] = []
        var currentField = ""
        var inQuotes = false

        var i = text.startIndex
        while i < text.endIndex {
            let ch = text[i]
            if inQuotes {
                if ch == "\"" {
                    let next = text.index(after: i)
                    if next < text.endIndex && text[next] == "\"" {
                        currentField.append("\"")
                        i = text.index(after: next)
                        continue
                    } else {
                        inQuotes = false
                    }
                } else {
                    currentField.append(ch)
                }
            } else {
                if ch == "\"" {
                    inQuotes = true
                } else if ch == "," {
                    currentRow.append(currentField)
                    currentField = ""
                } else if ch == "\r" {
                    let next = text.index(after: i)
                    if next < text.endIndex && text[next] == "\n" {
                        i = next
                    }
                    currentRow.append(currentField)
                    rows.append(currentRow)
                    currentRow = []
                    currentField = ""
                } else if ch == "\n" {
                    currentRow.append(currentField)
                    rows.append(currentRow)
                    currentRow = []
                    currentField = ""
                } else {
                    currentField.append(ch)
                }
            }
            i = text.index(after: i)
        }

        if !currentField.isEmpty || !currentRow.isEmpty {
            currentRow.append(currentField)
            rows.append(currentRow)
        }
        return rows
    }
}
