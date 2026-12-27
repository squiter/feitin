package app.feitin

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.ZonedDateTime

class RemindersPlannerTest {
    private val utc: ZoneId = ZoneId.of("UTC")
    private val saoPaulo: ZoneId = ZoneId.of("America/Sao_Paulo")

    private fun utcMillis(year: Int, month: Int, day: Int, hour: Int, minute: Int): Long =
        ZonedDateTime.of(year, month, day, hour, minute, 0, 0, utc).toInstant().toEpochMilli()

    @Test
    fun `caps task notifications at 60 chronologically and appends daily digest`() {
        val now = utcMillis(2026, 6, 10, 8, 0)
        val tasks = (1..70).map { i ->
            val day = 10 + (i / 10)
            val hour = 9 + (i % 10)
            Task(
                id = "t%02d".format(i),
                projectId = "p1",
                title = "Task $i",
                dueDate = "2026-06-%02d".format(day),
                dueTime = "%02d:00".format(hour),
            )
        }

        val planned = RemindersPlanner.plan(
            tasks = tasks,
            nowMillis = now,
            zoneId = utc,
            dailyDigestTime = 9 to 0,
        )

        assertEquals(61, planned.size)
        val taskItems = planned.filter { !it.isDailyDigest }
        assertEquals(60, taskItems.size)
        assertTrue(planned.last().isDailyDigest)
        assertEquals(RemindersPlanner.DAILY_DIGEST_ID, planned.last().id)
        // Verify chronological ordering.
        for (i in 1 until taskItems.size) {
            assertTrue(taskItems[i - 1].fireAtMillis <= taskItems[i].fireAtMillis)
        }
    }

    @Test
    fun `skips past, exactly now, completed, deleted, undated, untimed, and invalid tasks`() {
        val now = utcMillis(2026, 6, 10, 12, 0)
        val tasks = listOf(
            Task(id = "past", projectId = "p1", title = "Past", dueDate = "2026-06-10", dueTime = "10:00"),
            Task(id = "exact-now", projectId = "p1", title = "Now", dueDate = "2026-06-10", dueTime = "12:00"),
            Task(id = "done", projectId = "p1", title = "Done", dueDate = "2026-06-10", dueTime = "15:00", completedAt = "2026-06-10T11:00:00Z"),
            Task(id = "deleted", projectId = "p1", title = "Deleted", dueDate = "2026-06-10", dueTime = "15:00", deletedAt = "2026-06-10T11:00:00Z"),
            Task(id = "no-time", projectId = "p1", title = "No time", dueDate = "2026-06-10", dueTime = null),
            Task(id = "no-date", projectId = "p1", title = "No date", dueDate = null, dueTime = "15:00"),
            Task(id = "bad-date", projectId = "p1", title = "Bad date", dueDate = "2026-02-30", dueTime = "15:00"),
            Task(id = "bad-time", projectId = "p1", title = "Bad time", dueDate = "2026-06-10", dueTime = "25:99"),
            Task(id = "future", projectId = "p1", title = "Future", dueDate = "2026-06-10", dueTime = "15:00"),
        )

        val planned = RemindersPlanner.plan(tasks = tasks, nowMillis = now, zoneId = utc)
        assertEquals(listOf("future"), planned.map { it.taskId })
        assertEquals("task-future", planned.single().id)
        assertEquals("Horário: 15:00", planned.single().body)
    }

    @Test
    fun `rescheduling and clearing time produces accurate cancel diffs`() {
        val now = utcMillis(2026, 6, 10, 8, 0)
        val initial = listOf(
            Task(id = "a", projectId = "p1", title = "A", dueDate = "2026-06-10", dueTime = "10:00"),
            Task(id = "b", projectId = "p1", title = "B", dueDate = "2026-06-10", dueTime = "11:00"),
        )
        val plan1 = RemindersPlanner.plan(initial, nowMillis = now, zoneId = utc, dailyDigestTime = 8 to 30)
        val ids1 = plan1.mapTo(LinkedHashSet()) { it.id }

        // Reschedule A to 14:00, complete B.
        val updated = listOf(
            Task(id = "a", projectId = "p1", title = "A", dueDate = "2026-06-10", dueTime = "14:00"),
            Task(id = "b", projectId = "p1", title = "B", dueDate = "2026-06-10", dueTime = "11:00", completedAt = "2026-06-10T08:01:00Z"),
        )
        val plan2 = RemindersPlanner.plan(updated, nowMillis = now, zoneId = utc, dailyDigestTime = 8 to 30)
        val ids2 = plan2.mapTo(LinkedHashSet()) { it.id }

        assertEquals(setOf("task-b"), RemindersPlanner.diffNotificationIds(ids1, ids2))
        val taskA = plan2.first { it.taskId == "a" }
        assertEquals(utcMillis(2026, 6, 10, 14, 0), taskA.fireAtMillis)
    }

    @Test
    fun `manual reminders schedule extras, deduplicate auto time, and skip sent or inactive tasks`() {
        val now = utcMillis(2026, 6, 10, 8, 0)
        val tasks = listOf(
            Task(id = "t1", projectId = "p1", title = "Com horário", dueDate = "2026-06-10", dueTime = "15:00"),
            Task(id = "t2", projectId = "p1", title = "Sem horário", dueDate = "2026-06-10", dueTime = null),
            Task(id = "t3", projectId = "p1", title = "Concluída", dueDate = "2026-06-10", dueTime = "16:00", completedAt = "2026-06-10T07:00:00Z"),
        )
        val manual = listOf(
            // Duplicate within 60s of t1 auto reminder -> suppressed
            TaskReminder(id = "m-dup", taskId = "t1", remindAt = "2026-06-10T15:00:00Z"),
            // Distinct 15 min earlier -> kept
            TaskReminder(id = "m-early", taskId = "t1", remindAt = "2026-06-10T14:45:00Z"),
            // Task without dueTime -> kept, supports RFC3339 offset
            TaskReminder(id = "m-notime", taskId = "t2", remindAt = "2026-06-10T10:30:00-03:00"),
            // Already sent -> skipped
            TaskReminder(id = "m-sent", taskId = "t2", remindAt = "2026-06-10T16:00:00Z", sentAt = "2026-06-10T16:00:05Z"),
            // Past -> skipped
            TaskReminder(id = "m-past", taskId = "t2", remindAt = "2026-06-10T07:30:00Z"),
            // Completed task -> skipped
            TaskReminder(id = "m-done", taskId = "t3", remindAt = "2026-06-10T17:00:00Z"),
            // Missing task -> skipped
            TaskReminder(id = "m-missing", taskId = "unknown", remindAt = "2026-06-10T17:00:00Z"),
        )

        val planned = RemindersPlanner.plan(tasks = tasks, manualReminders = manual, nowMillis = now, zoneId = utc)
        assertEquals(listOf("manual-m-notime", "manual-m-early", "task-t1"), planned.map { it.id })
        assertTrue(planned[0].isManual)
        assertTrue(planned[1].isManual)
        assertFalse(planned[2].isManual)
        assertEquals(utcMillis(2026, 6, 10, 13, 30), planned[0].fireAtMillis)
    }

    @Test
    fun `daily digest rolls over to next day when target time already passed`() {
        val morningBefore = utcMillis(2026, 6, 10, 7, 59)
        val morningAt = utcMillis(2026, 6, 10, 8, 0)
        val morningAfter = utcMillis(2026, 6, 10, 8, 1)

        assertEquals(
            utcMillis(2026, 6, 10, 8, 0),
            RemindersPlanner.nextDigestFireMillis(8, 0, morningBefore, utc),
        )
        assertEquals(
            utcMillis(2026, 6, 11, 8, 0),
            RemindersPlanner.nextDigestFireMillis(8, 0, morningAt, utc),
        )
        assertEquals(
            utcMillis(2026, 6, 11, 8, 0),
            RemindersPlanner.nextDigestFireMillis(8, 0, morningAfter, utc),
        )
    }

    @Test
    fun `counts and formats daily digest body in PT-BR matching backend`() {
        val today = LocalDate.of(2026, 12, 27)
        val snapshot = listOf(
            ReminderSnapshotTask(id = "1", title = "Overdue", dueDate = "2026-12-25"),
            ReminderSnapshotTask(id = "2", title = "Today 1", dueDate = "2026-12-27"),
            ReminderSnapshotTask(id = "3", title = "Future", dueDate = "2026-12-29"),
            ReminderSnapshotTask(id = "4", title = "No date", dueDate = null),
            ReminderSnapshotTask(id = "5", title = "Bad date", dueDate = "2026-99-99"),
        )

        val counts = RemindersPlanner.countDigestTasks(snapshot, today)
        assertEquals(1, counts.todayCount)
        assertEquals(1, counts.overdueCount)
        assertEquals(2, counts.total)

        assertNull(RemindersPlanner.formatDailyDigestBody(0, 0))
        assertEquals("Você tem 1 tarefa para hoje.", RemindersPlanner.formatDailyDigestBody(1, 0))
        assertEquals("Você tem 1 tarefa atrasada para resolver hoje.", RemindersPlanner.formatDailyDigestBody(0, 1))
        assertEquals("Você tem 3 tarefas para hoje.", RemindersPlanner.formatDailyDigestBody(3, 0))
        assertEquals("Você tem 4 tarefas para hoje (2 atrasadas).", RemindersPlanner.formatDailyDigestBody(2, 2))
    }

    @Test
    fun `timezone and datepicker conversions avoid off-by-one drift`() {
        val fireMillis = RemindersPlanner.parseTaskFireMillis("2026-12-27", "14:30", saoPaulo)
        assertNotNull(fireMillis)
        assertEquals("2026-12-27T17:30:00Z", Instant.ofEpochMilli(fireMillis!!).toString())

        val rfc = RemindersPlanner.localDateTimeToRfc3339Utc(LocalDate.of(2026, 12, 27), 14, 30, saoPaulo)
        assertEquals("2026-12-27T17:30:00Z", rfc)

        val picked = LocalDate.of(2026, 12, 27)
        val utcPickerMillis = RemindersPlanner.localDateToDatePickerMillis(picked)
        assertEquals(picked, RemindersPlanner.datePickerMillisToLocalDate(utcPickerMillis))
    }

    @Test
    fun `parses digest times and falls back cleanly on invalid input`() {
        assertEquals(8 to 0, RemindersPlanner.parseDigestTime(""))
        assertEquals(8 to 0, RemindersPlanner.parseDigestTime("invalid"))
        assertEquals(8 to 0, RemindersPlanner.parseDigestTime("24:00"))
        assertEquals(8 to 0, RemindersPlanner.parseDigestTime("12:60"))
        assertEquals(19 to 45, RemindersPlanner.parseDigestTime("19:45"))
        assertEquals("07:05", RemindersPlanner.formatDigestTime(7, 5))
    }

    @Test
    fun `json codecs parse API payloads and round-trip active snapshot safely`() {
        val listPayload = JSONObject(
            """
            {
              "reminders": [
                {"id": "r2", "task_id": "t1", "remind_at": "2026-12-27T18:00:00Z", "sent_at": null, "created_at": "2026-12-27T10:00:00Z"},
                {"id": "r1", "task_id": "t1", "remind_at": "2026-12-27T15:00:00Z", "sent_at": "2026-12-27T15:00:01Z"}
              ]
            }
            """.trimIndent(),
        )
        val parsedList = ReminderJson.parseRemindersList(listPayload)
        assertEquals(listOf("r1", "r2"), parsedList.map { it.id })
        assertEquals("2026-12-27T15:00:01Z", parsedList[0].sentAt)
        assertNull(parsedList[1].sentAt)

        val prefsPayload = JSONObject("""{"daily_digest_enabled": false, "daily_digest_time": "9:5"}""")
        val prefs = ReminderJson.parsePushPreferences(prefsPayload)
        assertFalse(prefs.dailyDigestEnabled)
        assertEquals("09:05", prefs.dailyDigestTime)

        val tasks = listOf(
            Task(id = "active", projectId = "p1", title = "Active", dueDate = "2026-12-27", dueTime = "10:00"),
            Task(id = "done", projectId = "p1", title = "Done", dueDate = "2026-12-27", completedAt = "2026-12-27T09:00:00Z"),
            Task(id = "deleted", projectId = "p1", title = "Deleted", dueDate = "2026-12-27", deletedAt = "2026-12-27T09:00:00Z"),
        )
        val decodedSnapshot = ReminderJson.decodeSnapshotTasks(ReminderJson.encodeSnapshotTasks(tasks))
        assertEquals(1, decodedSnapshot.size)
        assertEquals("active", decodedSnapshot[0].id)
        assertEquals("10:00", decodedSnapshot[0].dueTime)

        val roundTrippedManual = ReminderJson.decodeManualReminders(ReminderJson.encodeManualReminders(parsedList))
        assertEquals(parsedList, roundTrippedManual)
    }

    @Test
    fun `combined auto and manual reminders never exceed 60 plus digest on large imports`() {
        val now = utcMillis(2026, 6, 10, 6, 0)
        val tasks = (1..250).map { i ->
            val day = 10 + (i / 20)
            val hour = 7 + (i % 15)
            Task(
                id = "imp-$i",
                projectId = "p1",
                title = "Imported $i",
                dueDate = "2026-06-%02d".format(day),
                dueTime = "%02d:00".format(hour),
            )
        }
        val manual = (1..30).map { i ->
            TaskReminder(
                id = "man-$i",
                taskId = "imp-$i",
                remindAt = "2026-06-10T06:%02d:00Z".format(i),
            )
        }

        val planned = RemindersPlanner.plan(
            tasks = tasks,
            manualReminders = manual,
            nowMillis = now,
            zoneId = utc,
            dailyDigestTime = 8 to 0,
        )

        assertEquals(61, planned.size)
        assertEquals(60, planned.count { !it.isDailyDigest })
        assertEquals(1, planned.count { it.isDailyDigest })
    }
}
