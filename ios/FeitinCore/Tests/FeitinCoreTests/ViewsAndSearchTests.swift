import Foundation
import Testing
@testable import FeitinCore

@Suite("ViewsAndSearch")
struct ViewsAndSearchTests {
    private let inbox = Project(
        id: "inbox",
        ownerUserID: "u1",
        name: "Inbox",
        isInbox: true,
        createdAt: "2026-01-01T00:00:00Z",
        updatedAt: "2026-01-01T00:00:00Z"
    )

    private let work = Project(
        id: "work",
        ownerUserID: "u1",
        name: "Trabalho",
        createdAt: "2026-01-01T00:00:00Z",
        updatedAt: "2026-01-01T00:00:00Z"
    )

    private let sec1 = Section(
        id: "sec1",
        projectID: "work",
        name: "Revisão",
        sortOrder: 0,
        createdAt: "2026-01-01T00:00:00Z",
        updatedAt: "2026-01-01T00:00:00Z"
    )

    @Test("Today view separates overdue, due today, and completed today")
    func todayView() {
        let tasks = [
            FeitinTask(id: "t1", projectID: "inbox", createdByUserID: "u1", title: "Overdue", dueDate: "2026-06-09", createdAt: "", updatedAt: ""),
            FeitinTask(id: "t2", projectID: "inbox", createdByUserID: "u1", title: "Today", dueDate: "2026-06-10", createdAt: "", updatedAt: ""),
            FeitinTask(id: "t3", projectID: "inbox", createdByUserID: "u1", title: "Done today", dueDate: "2026-06-10", completedAt: "2026-06-10T12:00:00Z", createdAt: "", updatedAt: ""),
        ]

        let view = ViewsFilter.today(tasks: tasks, todayDateString: "2026-06-10")
        #expect(view.overdue.map(\.id) == ["t1"])
        #expect(view.dueToday.map(\.id) == ["t2"])
        #expect(view.completedToday.map(\.id) == ["t3"])
    }

    @Test("Accent-insensitive search across tasks, sections, and projects")
    func accentInsensitiveSearch() {
        let tasks = [
            FeitinTask(id: "t1", projectID: "work", sectionID: "sec1", createdByUserID: "u1", title: "Café com pão", priority: 1, labels: ["casa"], createdAt: "", updatedAt: ""),
            FeitinTask(id: "t2", projectID: "work", createdByUserID: "u1", title: "Done", description: "Relatório final", completedAt: "2026-06-10T10:00:00Z", createdAt: "", updatedAt: ""),
        ]

        let cafe = SearchEngine.search(query: "cafe", projects: [inbox, work], sections: [sec1], tasks: tasks)
        #expect(cafe.openTasks.map(\.id) == ["t1"])

        let rev = SearchEngine.search(query: "revisao", projects: [inbox, work], sections: [sec1], tasks: tasks)
        #expect(rev.sections.map(\.id) == ["sec1"])

        let prio = SearchEngine.search(query: "p1", projects: [inbox, work], sections: [sec1], tasks: tasks)
        #expect(prio.openTasks.map(\.id) == ["t1"])

        let desc = SearchEngine.search(query: "relatorio", projects: [inbox, work], sections: [sec1], tasks: tasks)
        #expect(desc.completedTasks.map(\.id) == ["t2"])
    }
}
