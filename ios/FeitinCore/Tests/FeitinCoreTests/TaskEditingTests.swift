import Foundation
import Testing
@testable import FeitinCore

@Suite struct TaskEditingTests {
    private let projects = [
        Project(id: "p1", ownerUserID: "u", name: "Casa", createdAt: "", updatedAt: ""),
        Project(id: "p2", ownerUserID: "u", name: "Trabalho", createdAt: "", updatedAt: ""),
    ]
    private let sections = [
        Section(id: "s1", projectID: "p1", name: "Cozinha", createdAt: "", updatedAt: ""),
        Section(id: "s2", projectID: "p2", name: "Reuniões", createdAt: "", updatedAt: ""),
    ]

    private func parse(_ input: String) -> ParsedQuickAdd {
        QuickAddParser.parse(input, projects: projects, sections: sections)
    }

    @Test func undatedTextTakesTheViewsDueDate() {
        #expect(parse("Pagar luz").applyingDefaults(dueDate: "2030-01-05").dueDate == "2030-01-05")
        #expect(parse("Pagar luz").applyingDefaults().dueDate == nil)
    }

    @Test func timeWithoutDateMeansToday() {
        #expect(parse("Pagar luz 15h").dueDate == ViewsFilter.todayISO())
    }

    @Test func dateInTheTextWins() {
        #expect(parse("Pagar luz 2031-02-03").applyingDefaults(dueDate: "2030-01-05").dueDate == "2031-02-03")
        #expect(parse("Regar toda semana 2031-02-03").dueDate == "2031-02-03")
    }

    @Test func typedPathWinsOverTheSectionDefault() {
        let typed = parse("Ata #Trabalho/Reuniões").applyingDefaults(projectID: "p1", sectionID: "s1")
        #expect(typed.projectID == "p2")
        #expect(typed.sectionID == "s2")

        let otherList = parse("Ata #Trabalho").applyingDefaults(projectID: "p1", sectionID: "s1")
        #expect(otherList.projectID == "p2")
        #expect(otherList.sectionID == nil)

        let sameList = parse("Louça #Casa").applyingDefaults(projectID: "p1", sectionID: "s1")
        #expect(sameList.sectionID == "s1")
    }

    @Test func changingListDropsAForeignSection() {
        #expect(Section.retainedID("s1", inProject: "p2", sections: sections) == nil)
        #expect(Section.retainedID("s2", inProject: "p2", sections: sections) == "s2")
    }

    @Test func untouchedRecurrenceSurvivesASave() {
        let weekly = RecurrenceRule(mode: .afterCompletion, unit: .week, interval: 2, weekdays: [1, 3])
        #expect(RecurrenceRule.edited(weekly, unit: .week, interval: 2) == weekly)
        let monthly = RecurrenceRule(mode: .fixed, unit: .month, interval: 1, dayOfMonth: 5)
        #expect(RecurrenceRule.edited(monthly, unit: .month, interval: 1) == monthly)
    }

    @Test func editingRecurrenceKeepsWhatStaysValid() {
        let weekly = RecurrenceRule(mode: .afterCompletion, unit: .week, interval: 2, weekdays: [1, 3])
        #expect(RecurrenceRule.edited(weekly, unit: .week, interval: 3)
            == RecurrenceRule(mode: .afterCompletion, unit: .week, interval: 3, weekdays: [1, 3]))
        #expect(RecurrenceRule.edited(weekly, unit: .day, interval: 2)
            == RecurrenceRule(mode: .afterCompletion, unit: .day, interval: 2))
        #expect(RecurrenceRule.edited(weekly, unit: nil, interval: 2) == nil)
    }

    private func wire(_ task: FeitinTask) throws -> [String: Any] {
        let data = try JSONEncoder().encode(SyncMutation.taskUpsert(task, mutationID: "m"))
        return try #require(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }

    @Test func removingTheSectionIsSentAsAClear() throws {
        var task = FeitinTask(id: "t", projectID: "p1", createdByUserID: "u", title: "x", createdAt: "", updatedAt: "")
        let cleared = try wire(task)
        #expect(cleared["clear_section"] as? Bool == true)
        #expect(cleared["description"] as? String == "")
        #expect((cleared["labels"] as? [String])?.isEmpty == true)

        task.sectionID = "s1"
        let moved = try wire(task)
        #expect(moved["clear_section"] as? Bool == false)
        #expect(moved["section_id"] as? String == "s1")
        #expect(moved["project_id"] as? String == "p1")
    }
}
