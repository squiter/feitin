package app.feitin

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.LocalDate

class TasksDomainTest {

    private fun task(
        id: String,
        projectId: String = "p1",
        sectionId: String? = null,
        title: String = "Task $id",
        description: String = "",
        priority: Int = 4,
        labels: List<String> = emptyList(),
        dueDate: String? = null,
        dueTime: String? = null,
        completedAt: String? = null,
        sortOrder: Int = 0,
        deletedAt: String? = null,
    ) = Task(
        id = id,
        projectId = projectId,
        sectionId = sectionId,
        title = title,
        description = description,
        priority = priority,
        labels = labels,
        dueDate = dueDate,
        dueTime = dueTime,
        completedAt = completedAt,
        sortOrder = sortOrder,
        deletedAt = deletedAt,
    )

    @Test
    fun relativeDateMathAndSaturdayRollover() {
        assertEquals("2026-06-16", TasksDomain.addDaysIso("2026-06-15", 1))
        assertEquals("2026-07-01", TasksDomain.addDaysIso("2026-06-30", 1))
        assertEquals("2027-01-01", TasksDomain.addDaysIso("2026-12-31", 1))
        // Leap year 2028 Feb -> Mar
        assertEquals("2028-02-29", TasksDomain.addDaysIso("2028-02-28", 1))
        assertEquals("2028-03-01", TasksDomain.addDaysIso("2028-02-29", 1))

        // 2026-06-15 is Monday -> Saturday 2026-06-20
        assertEquals("2026-06-20", TasksDomain.nextSaturdayIso("2026-06-15"))
        // On Saturday itself, jump +7 to next Saturday
        assertEquals("2026-06-27", TasksDomain.nextSaturdayIso("2026-06-20"))
        // On Sunday 2026-06-21, jump +6 to Saturday 2026-06-27
        assertEquals("2026-06-27", TasksDomain.nextSaturdayIso("2026-06-21"))
    }

    @Test
    fun formatDueLabelWithinAndBeyondSixDays() {
        val today = "2026-12-23"
        assertEquals("23-12-2026", TasksDomain.formatDateDmy(today))
        assertEquals("Hoje, 18:00", TasksDomain.formatDueLabel("2026-12-23", "18:00", today))
        assertEquals("Hoje", TasksDomain.formatDueLabel("2026-12-23", null, today))
        assertEquals("Amanhã", TasksDomain.formatDueLabel("2026-12-24", null, today))
        assertEquals("Ontem", TasksDomain.formatDueLabel("2026-12-22", null, today))
        assertEquals("Em 2 dias, 09:00", TasksDomain.formatDueLabel("2026-12-25", "09:00", today))
        assertEquals("Em 6 dias", TasksDomain.formatDueLabel("2026-12-29", null, today))
        assertEquals("Há 3 dias", TasksDomain.formatDueLabel("2026-12-20", null, today))
        assertEquals("Há 6 dias", TasksDomain.formatDueLabel("2026-12-17", null, today))
        // ±7 days falls back to DD-MM-YYYY
        assertEquals("30-12-2026", TasksDomain.formatDueLabel("2026-12-30", null, today))
        assertEquals("16-12-2026", TasksDomain.formatDueLabel("2026-12-16", null, today))
        assertEquals("", TasksDomain.formatDueLabel(null, "09:00", today))
        assertNull(TasksDomain.diffDaysIso("invalid", today))
    }

    @Test
    fun splitsTodayViewWithOverdueTodayCompletedAndExcludesDeleted() {
        val tasks = listOf(
            task("overdue", dueDate = "2026-06-14"),
            task("today", dueDate = "2026-06-15", dueTime = "14:00"),
            task("future", dueDate = "2026-06-20"),
            task("done-today", dueDate = "2026-06-15", completedAt = "2026-06-15T12:00:00Z"),
            task("done-yesterday", dueDate = "2026-06-14", completedAt = "2026-06-14T22:00:00Z"),
            task("deleted", dueDate = "2026-06-15", deletedAt = "2026-06-15T11:00:00Z"),
        )
        val split = TasksDomain.splitTodayView(tasks, "2026-06-15")
        assertEquals(listOf("overdue"), split.overdue.map { it.id })
        assertEquals(listOf("today"), split.dueToday.map { it.id })
        assertEquals(listOf("done-today"), split.completedToday.map { it.id })
    }

    @Test
    fun groupsUpcomingViewByAscendingDateStartingAtToday() {
        val tasks = listOf(
            task("t2", dueDate = "2026-06-20", priority = 2),
            task("t1", dueDate = "2026-06-15", priority = 4),
            task("t3", dueDate = "2026-06-20", priority = 1),
            task("past", dueDate = "2026-06-10"),
            task("done", dueDate = "2026-06-15", completedAt = "2026-06-15T10:00:00Z"),
            task("unscheduled", dueDate = null),
        )
        val groups = TasksDomain.groupUpcomingTasks(tasks, "2026-06-15")
        assertEquals(listOf("2026-06-15", "2026-06-20"), groups.map { it.date })
        assertEquals(listOf("t1"), groups[0].tasks.map { it.id })
        // t3 has higher priority (P1) than t2 (P2)
        assertEquals(listOf("t3", "t2"), groups[1].tasks.map { it.id })
    }

    @Test
    fun groupsProjectSectionsAndPlacesOrphanedSectionIdsIntoUnsectioned() {
        val sections = listOf(
            Section(id = "s2", projectId = "p1", name = "Segundo", sortOrder = 2),
            Section(id = "s1", projectId = "p1", name = "Primeiro", sortOrder = 1),
            Section(id = "s-del", projectId = "p1", name = "Apagada", sortOrder = 0, deletedAt = "2026-06-01T00:00:00Z"),
            Section(id = "s-other", projectId = "p2", name = "Outra Lista", sortOrder = 0),
        )
        val tasks = listOf(
            task("u1", projectId = "p1", sectionId = null),
            task("u-orphan", projectId = "p1", sectionId = "s-del"),
            task("in-s1", projectId = "p1", sectionId = "s1"),
            task("in-s2-done", projectId = "p1", sectionId = "s2", completedAt = "2026-06-15T10:00:00Z"),
            task("other-proj", projectId = "p2", sectionId = "s-other"),
        )
        val groups = TasksDomain.groupProjectSections("p1", tasks, sections)
        assertEquals(listOf(null, "s1", "s2"), groups.map { it.section?.id })
        assertEquals(listOf("u-orphan", "u1"), groups[0].tasks.map { it.id })
        assertEquals(listOf("in-s1"), groups[1].tasks.map { it.id })
        assertTrue(groups[2].tasks.isEmpty())
    }

    @Test
    fun sortsAutoAndManualTasksAndComputesReorderedIds() {
        val autoTasks = listOf(
            task("later", dueDate = "2026-12-25", priority = 4, sortOrder = 0),
            task("today-p3", dueDate = "2026-12-23", priority = 3, sortOrder = 0),
            task("today-p1", dueDate = "2026-12-23", priority = 1, sortOrder = 0),
            task("no-date", dueDate = null, priority = 1, sortOrder = 0),
        )
        assertFalse(TasksDomain.hasManualSort(autoTasks))
        assertEquals(
            listOf("today-p1", "today-p3", "later", "no-date"),
            TasksDomain.sortTasks(autoTasks).map { it.id },
        )

        val manualTasks = listOf(
            task("second", dueDate = "2026-12-23", priority = 1, sortOrder = 30),
            task("first", dueDate = "2026-12-23", priority = 4, sortOrder = 10),
            task("middle", dueDate = "2026-12-23", priority = 2, sortOrder = 20),
        )
        assertTrue(TasksDomain.hasManualSort(manualTasks))
        assertEquals(listOf("first", "middle", "second"), TasksDomain.sortTasks(manualTasks).map { it.id })
        assertEquals(31, TasksDomain.nextSortOrder(manualTasks))

        assertEquals(
            listOf("c", "a", "b"),
            TasksDomain.computeReorderedIds(listOf("a", "b", "c"), "c", "a", insertAfter = false),
        )
        assertEquals(
            listOf("b", "c", "a"),
            TasksDomain.computeReorderedIds(listOf("a", "b", "c"), "a", "c", insertAfter = true),
        )
    }

    @Test
    fun accentInsensitiveSearchSupportsPriorityLabelsAndProjectSectionMatching() {
        val projects = listOf(
            Project(id = "p1", ownerUserId = "u1", name = "Mercado", visibility = "shared"),
            Project(id = "p2", ownerUserId = "u1", name = "Finanças", visibility = "personal"),
        )
        val sections = listOf(
            Section(id = "s1", projectId = "p1", name = "Hortifrúti"),
        )
        val tasks = listOf(
            task("t1", projectId = "p2", title = "Pagar IPVA do carro", priority = 1, labels = listOf("urgente", "carro")),
            task("t2", projectId = "p1", sectionId = "s1", title = "Comprar café em grão", priority = 4, labels = listOf("casa")),
            task("t3", projectId = "p2", title = "Revisar fatura cartão", priority = 2, labels = listOf("carro"), completedAt = "2026-12-23T12:00:00Z"),
        )

        val cafe = TasksDomain.searchLocalData("cafe", projects, sections, tasks)
        assertEquals(listOf("t2"), cafe.tasks.map { it.task.id })

        val financas = TasksDomain.searchLocalData("financas", projects, sections, tasks)
        assertEquals(listOf("p2"), financas.projects.map { it.id })

        val hortifruti = TasksDomain.searchLocalData("hortifruti", projects, sections, tasks)
        assertEquals(listOf("s1"), hortifruti.sections.map { it.first.id })

        val p1 = TasksDomain.searchLocalData("p1", projects, sections, tasks)
        assertEquals(listOf("t1"), p1.tasks.map { it.task.id })
        assertTrue(p1.projects.isEmpty())

        val tag = TasksDomain.searchLocalData("@carro", projects, sections, tasks)
        assertEquals(listOf("t1", "t3"), tag.tasks.map { it.task.id })

        val combined = TasksDomain.searchLocalData("p2 @carro fatura", projects, sections, tasks)
        assertEquals(listOf("t3"), combined.tasks.map { it.task.id })
    }

    @Test
    fun searchMatchesTaskCodeIgnoringCase() {
        val projects = listOf(Project("p1", "u", "Casa"))
        val tasks = listOf(task("a").copy(code = "FED-01"), task("b"))

        val hits = TasksDomain.searchLocalData("fed-01", projects, emptyList(), tasks).tasks

        assertEquals(listOf("a"), hits.map { it.task.id })
    }
}
