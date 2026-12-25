import Foundation
import Testing
@testable import FeitinCore

@Suite("QuickAddParser")
struct QuickAddParserTests {
    private let calendar: Calendar = {
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = TimeZone(secondsFromGMT: 0)!
        return cal
    }()

    private var refDate: Date {
        calendar.date(from: DateComponents(year: 2026, month: 6, day: 10, hour: 9, minute: 0))!
    }

    private let sampleProjects = [
        Project(id: "p1", ownerUserID: "u1", name: "🏠 Casa", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z"),
        Project(id: "p2", ownerUserID: "u1", name: "Work", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z"),
    ]

    private let sampleSections = [
        Section(id: "s1", projectID: "p1", name: "Compras", sortOrder: 0, createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z"),
    ]

    @Test("Parses project with leading emoji and section")
    func projectAndSection() {
        let parsed = QuickAddParser.parse(
            "Buy milk #Casa/Compras p1 @urgent",
            projects: sampleProjects,
            sections: sampleSections,
            referenceDate: refDate,
            calendar: calendar
        )
        #expect(parsed.title == "Buy milk")
        #expect(parsed.projectID == "p1")
        #expect(parsed.sectionID == "s1")
        #expect(parsed.priority == 1)
        #expect(parsed.labels == ["urgent"])
    }

    @Test("Preserves email addresses while extracting @labels")
    func preservesEmails() {
        let parsed = QuickAddParser.parse(
            "Email foo@bar.com @followup",
            referenceDate: refDate,
            calendar: calendar
        )
        #expect(parsed.title == "Email foo@bar.com")
        #expect(parsed.labels == ["followup"])
    }

    @Test("Parses PT-BR and EN dates and times")
    func datesAndTimes() {
        let p1 = QuickAddParser.parse("Call mom amanhã 15h30", referenceDate: refDate, calendar: calendar)
        #expect(p1.title == "Call mom")
        #expect(p1.dueDate == "2026-06-11")
        #expect(p1.dueTime == "15:30")

        let p2 = QuickAddParser.parse("Submit report +3d 6pm", referenceDate: refDate, calendar: calendar)
        #expect(p2.dueDate == "2026-06-13")
        #expect(p2.dueTime == "18:00")

        let p3 = QuickAddParser.parse("Pay rent fim do mês", referenceDate: refDate, calendar: calendar)
        #expect(p3.dueDate == "2026-06-30")
    }

    @Test("Parses recurrence rules")
    func recurrenceRules() {
        let daily = QuickAddParser.parse("Standup dias úteis 09:30", referenceDate: refDate, calendar: calendar)
        #expect(daily.title == "Standup")
        #expect(daily.dueTime == "09:30")
        #expect(daily.recurrence == RecurrenceRule(mode: .fixed, unit: .week, interval: 1, weekdays: [1, 2, 3, 4, 5]))

        let monthly = QuickAddParser.parse("Pay bill todo dia 5", referenceDate: refDate, calendar: calendar)
        #expect(monthly.title == "Pay bill")
        #expect(monthly.recurrence == RecurrenceRule(mode: .fixed, unit: .month, interval: 1, dayOfMonth: 5))
    }
}
