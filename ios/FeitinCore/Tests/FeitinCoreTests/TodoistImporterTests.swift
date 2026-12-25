import Foundation
import Testing
@testable import FeitinCore

@Suite("TodoistImporterTests")
struct TodoistImporterTests {
    @Test("Parses sections, tasks, quoted fields, and dates")
    func parsesTodoistCSV() {
        let csv = """
        TYPE,CONTENT,DESCRIPTION,PRIORITY,INDENT,AUTHOR,RESPONSIBLE,DATE,DATE_LANG,TIMEZONE,DURATION,DURATION_UNIT,DEADLINE,DEADLINE_LANG
        section,Groceries,,,,,,,,,,,,
        task,"Buy ""fresh"" milk",From the market,2,1,,,2026-04-01 09:30,,,,,2026-04-05,
        task,Call dentist,,1,1,,,every day,,,,,,
        """

        let result = TodoistImporter.parseCSV(csv, filename: "Personal.csv")
        #expect(result.name == "Personal")
        #expect(result.isInbox == false)
        #expect(result.sections == ["Groceries"])
        #expect(result.tasks.count == 2)

        #expect(result.tasks[0].title == "Buy \"fresh\" milk")
        #expect(result.tasks[0].description == "From the market")
        #expect(result.tasks[0].sectionName == "Groceries")
        #expect(result.tasks[0].priority == 2)
        #expect(result.tasks[0].dueDate == "2026-04-01")
        #expect(result.tasks[0].dueTime == "09:30")
        #expect(result.tasks[0].deadlineDate == "2026-04-05")

        #expect(result.tasks[1].title == "Call dentist")
        #expect(result.tasks[1].recurrence == RecurrenceRule(mode: .fixed, unit: .day, interval: 1))
    }

    @Test("Detects Inbox project from filename")
    func detectsInbox() {
        let csv = "TYPE,CONTENT\ntask,Quick note\n"
        let result = TodoistImporter.parseCSV(csv, filename: "Inbox.csv")
        #expect(result.name == "Inbox")
        #expect(result.isInbox == true)
        #expect(result.tasks.count == 1)
    }

    @Test("HashSuggestions filters projects and sections")
    func hashSuggestions() {
        let projects = [
            Project(id: "p1", ownerUserID: "u1", name: "Work", color: "blue", sortOrder: 1, createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z"),
            Project(id: "p2", ownerUserID: "u1", name: "Personal", color: "green", sortOrder: 2, createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z")
        ]
        let sections = [
            FeitinSection(id: "s1", projectID: "p1", name: "Backend", sortOrder: 1, createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z"),
            FeitinSection(id: "s2", projectID: "p2", name: "Errands", sortOrder: 1, createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z")
        ]

        let all = QuickAddParser.hashSuggestions(for: "", projects: projects, sections: sections)
        #expect(all.count == 2)
        #expect(all.map(\.insertText) == ["#Work", "#Personal"])

        let slash = QuickAddParser.hashSuggestions(for: "Work/Back", projects: projects, sections: sections)
        #expect(slash.count == 1)
        #expect(slash[0].display == "Work/Backend")
        #expect(slash[0].insertText == "#Work/Backend")
    }
}
