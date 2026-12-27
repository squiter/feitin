package app.feitin

import org.json.JSONArray
import org.json.JSONObject
import java.time.Instant
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.ZoneId
import java.time.ZoneOffset
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter
import java.time.format.DateTimeParseException

data class TaskReminder(
    val id: String,
    val taskId: String,
    val remindAt: String,
    val sentAt: String? = null,
    val createdAt: String = "",
)

data class PushPreferences(
    val dailyDigestEnabled: Boolean = false,
    val dailyDigestTime: String = "08:00",
)

data class PlannedNotification(
    val id: String,
    val taskId: String? = null,
    val title: String,
    val body: String,
    val fireAtMillis: Long,
    val isDailyDigest: Boolean = false,
    val isManual: Boolean = false,
)

data class DigestCounts(
    val todayCount: Int,
    val overdueCount: Int,
) {
    val total: Int get() = todayCount + overdueCount
}

data class ReminderSnapshotTask(
    val id: String,
    val title: String,
    val dueDate: String? = null,
    val dueTime: String? = null,
)

object RemindersPlanner {
    const val MAX_SCHEDULED_TASKS = 60
    const val DEFAULT_DIGEST_TIME = "08:00"
    const val DAILY_DIGEST_ID = "daily-digest"
    private const val AUTO_DEDUP_WINDOW_MILLIS = 60_000L

    private val dateFormatter: DateTimeFormatter = DateTimeFormatter.ISO_LOCAL_DATE
    private val timeFormatter: DateTimeFormatter = DateTimeFormatter.ofPattern("HH:mm")
    private val displayFormatter: DateTimeFormatter = DateTimeFormatter.ofPattern("dd/MM/yyyy HH:mm")

    fun plan(
        tasks: List<Task>,
        manualReminders: List<TaskReminder> = emptyList(),
        nowMillis: Long = System.currentTimeMillis(),
        zoneId: ZoneId = ZoneId.systemDefault(),
        dailyDigestTime: Pair<Int, Int>? = null,
    ): List<PlannedNotification> {
        val activeTasksById = LinkedHashMap<String, Task>()
        for (task in tasks) {
            if (task.deletedAt == null && task.completedAt == null) {
                activeTasksById[task.id] = task
            }
        }

        val candidates = ArrayList<PlannedNotification>()
        val autoFireByTaskId = HashMap<String, Long>()

        for (task in activeTasksById.values) {
            val dueDate = task.dueDate ?: continue
            val dueTime = task.dueTime ?: continue
            val fireAtMillis = parseTaskFireMillis(dueDate, dueTime, zoneId) ?: continue
            if (fireAtMillis <= nowMillis) continue

            autoFireByTaskId[task.id] = fireAtMillis
            val cleanTime = formatLocalTimeFromMillis(fireAtMillis, zoneId)
            candidates.add(
                PlannedNotification(
                    id = "task-${task.id}",
                    taskId = task.id,
                    title = task.title.ifBlank { "Tarefa sem título" },
                    body = "Horário: $cleanTime",
                    fireAtMillis = fireAtMillis,
                    isDailyDigest = false,
                    isManual = false,
                ),
            )
        }

        for (rem in manualReminders) {
            val task = activeTasksById[rem.taskId] ?: continue
            if (rem.sentAt != null) continue
            val fireAtMillis = parseRfc3339Millis(rem.remindAt) ?: continue
            if (fireAtMillis <= nowMillis) continue

            val autoMillis = autoFireByTaskId[task.id]
            if (autoMillis != null && kotlin.math.abs(autoMillis - fireAtMillis) < AUTO_DEDUP_WINDOW_MILLIS) {
                continue
            }

            val cleanTime = formatLocalTimeFromMillis(fireAtMillis, zoneId)
            candidates.add(
                PlannedNotification(
                    id = "manual-${rem.id}",
                    taskId = task.id,
                    title = task.title.ifBlank { "Lembrete" },
                    body = "Lembrete · $cleanTime",
                    fireAtMillis = fireAtMillis,
                    isDailyDigest = false,
                    isManual = true,
                ),
            )
        }

        candidates.sortWith(compareBy<PlannedNotification> { it.fireAtMillis }.thenBy { it.id })
        val result = candidates.take(MAX_SCHEDULED_TASKS).toMutableList()

        if (dailyDigestTime != null) {
            val digestMillis = nextDigestFireMillis(
                hour = dailyDigestTime.first,
                minute = dailyDigestTime.second,
                nowMillis = nowMillis,
                zoneId = zoneId,
            )
            val digestTimeText = formatDigestTime(dailyDigestTime.first, dailyDigestTime.second)
            result.add(
                PlannedNotification(
                    id = DAILY_DIGEST_ID,
                    taskId = null,
                    title = "Resumo do dia · Feitin",
                    body = "Resumo diário às $digestTimeText",
                    fireAtMillis = digestMillis,
                    isDailyDigest = true,
                    isManual = false,
                ),
            )
        }

        return result
    }

    fun nextDigestFireMillis(
        hour: Int,
        minute: Int,
        nowMillis: Long = System.currentTimeMillis(),
        zoneId: ZoneId = ZoneId.systemDefault(),
    ): Long {
        val safeHour = hour.coerceIn(0, 23)
        val safeMinute = minute.coerceIn(0, 59)
        val nowZoned = Instant.ofEpochMilli(nowMillis).atZone(zoneId)
        val targetTime = LocalTime.of(safeHour, safeMinute)
        var candidate = ZonedDateTime.of(nowZoned.toLocalDate(), targetTime, zoneId)
        if (!candidate.toInstant().toEpochMilli().let { it > nowMillis }) {
            candidate = ZonedDateTime.of(nowZoned.toLocalDate().plusDays(1), targetTime, zoneId)
        }
        return candidate.toInstant().toEpochMilli()
    }

    fun parseTaskFireMillis(dueDate: String, dueTime: String, zoneId: ZoneId = ZoneId.systemDefault()): Long? {
        val trimmedDate = dueDate.trim()
        val trimmedTime = dueTime.trim()
        if (trimmedDate.isEmpty() || trimmedTime.isEmpty()) return null
        return try {
            val date = LocalDate.parse(trimmedDate, dateFormatter)
            val timeParts = trimmedTime.split(":")
            if (timeParts.size < 2 || timeParts.size > 3) return null
            val hour = timeParts[0].toIntOrNull() ?: return null
            val minute = timeParts[1].toIntOrNull() ?: return null
            if (hour !in 0..23 || minute !in 0..59) return null
            val time = LocalTime.of(hour, minute)
            ZonedDateTime.of(LocalDateTime.of(date, time), zoneId).toInstant().toEpochMilli()
        } catch (_: DateTimeParseException) {
            null
        } catch (_: IllegalArgumentException) {
            null
        }
    }

    fun parseRfc3339Millis(raw: String): Long? {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return null
        return try {
            Instant.parse(trimmed).toEpochMilli()
        } catch (_: DateTimeParseException) {
            try {
                ZonedDateTime.parse(trimmed, DateTimeFormatter.ISO_OFFSET_DATE_TIME).toInstant().toEpochMilli()
            } catch (_: DateTimeParseException) {
                null
            }
        }
    }

    fun parseDigestTime(raw: String): Pair<Int, Int> {
        val trimmed = raw.trim()
        val parts = trimmed.split(":")
        if (parts.size != 2) return 8 to 0
        val hour = parts[0].toIntOrNull() ?: return 8 to 0
        val minute = parts[1].toIntOrNull() ?: return 8 to 0
        if (hour !in 0..23 || minute !in 0..59) return 8 to 0
        return hour to minute
    }

    fun formatDigestTime(hour: Int, minute: Int): String =
        "%02d:%02d".format(hour.coerceIn(0, 23), minute.coerceIn(0, 59))

    fun countDigestTasks(
        tasks: List<ReminderSnapshotTask>,
        today: LocalDate = LocalDate.now(),
    ): DigestCounts {
        val todayIso = today.format(dateFormatter)
        var todayCount = 0
        var overdueCount = 0
        for (task in tasks) {
            val due = task.dueDate?.trim().orEmpty()
            if (due.length != 10) continue
            // Validate ISO date format before comparing.
            val parsed = try {
                LocalDate.parse(due, dateFormatter)
            } catch (_: DateTimeParseException) {
                null
            } ?: continue
            val normalized = parsed.format(dateFormatter)
            if (normalized == todayIso) {
                todayCount++
            } else if (normalized < todayIso) {
                overdueCount++
            }
        }
        return DigestCounts(todayCount = todayCount, overdueCount = overdueCount)
    }

    fun formatDailyDigestBody(todayCount: Int, overdueCount: Int): String? {
        val safeToday = todayCount.coerceAtLeast(0)
        val safeOverdue = overdueCount.coerceAtLeast(0)
        val total = safeToday + safeOverdue
        if (total == 0) return null
        if (total == 1) {
            return if (safeOverdue == 1) {
                "Você tem 1 tarefa atrasada para resolver hoje."
            } else {
                "Você tem 1 tarefa para hoje."
            }
        }
        return if (safeOverdue > 0) {
            "Você tem $total tarefas para hoje ($safeOverdue atrasadas)."
        } else {
            "Você tem $total tarefas para hoje."
        }
    }

    fun diffNotificationIds(previousIds: Set<String>, plannedIds: Set<String>): Set<String> =
        previousIds.filterTo(LinkedHashSet()) { it !in plannedIds }

    fun formatReminderDateTime(isoRfc3339: String, zoneId: ZoneId = ZoneId.systemDefault()): String {
        val millis = parseRfc3339Millis(isoRfc3339) ?: return isoRfc3339
        return Instant.ofEpochMilli(millis).atZone(zoneId).format(displayFormatter)
    }

    fun datePickerMillisToLocalDate(utcMillis: Long): LocalDate =
        Instant.ofEpochMilli(utcMillis).atZone(ZoneOffset.UTC).toLocalDate()

    fun localDateToDatePickerMillis(date: LocalDate): Long =
        date.atStartOfDay(ZoneOffset.UTC).toInstant().toEpochMilli()

    fun localDateTimeToRfc3339Utc(date: LocalDate, hour: Int, minute: Int, zoneId: ZoneId = ZoneId.systemDefault()): String {
        val zdt = ZonedDateTime.of(date, LocalTime.of(hour.coerceIn(0, 23), minute.coerceIn(0, 59)), zoneId)
        return DateTimeFormatter.ISO_INSTANT.format(zdt.toInstant())
    }

    private fun formatLocalTimeFromMillis(millis: Long, zoneId: ZoneId): String =
        Instant.ofEpochMilli(millis).atZone(zoneId).toLocalTime().format(timeFormatter)
}

object ReminderJson {
    fun parseReminder(obj: JSONObject): TaskReminder? {
        val id = obj.optString("id", "").trim()
        val taskId = obj.optString("task_id", "").trim()
        val remindAt = obj.optString("remind_at", "").trim()
        if (id.isEmpty() || taskId.isEmpty() || remindAt.isEmpty()) return null
        val sentAt = if (obj.isNull("sent_at")) null else obj.optString("sent_at", "").trim().ifEmpty { null }
        val createdAt = obj.optString("created_at", "").trim()
        return TaskReminder(
            id = id,
            taskId = taskId,
            remindAt = remindAt,
            sentAt = sentAt,
            createdAt = createdAt,
        )
    }

    fun parseRemindersList(obj: JSONObject): List<TaskReminder> {
        val arr = obj.optJSONArray("reminders") ?: return emptyList()
        val out = ArrayList<TaskReminder>(arr.length())
        for (i in 0 until arr.length()) {
            val item = arr.optJSONObject(i) ?: continue
            parseReminder(item)?.let(out::add)
        }
        return out.sortedBy { it.remindAt }
    }

    fun parsePushPreferences(obj: JSONObject): PushPreferences {
        val enabled = obj.optBoolean("daily_digest_enabled", false)
        val rawTime = obj.optString("daily_digest_time", RemindersPlanner.DEFAULT_DIGEST_TIME)
        val (h, m) = RemindersPlanner.parseDigestTime(rawTime)
        return PushPreferences(
            dailyDigestEnabled = enabled,
            dailyDigestTime = RemindersPlanner.formatDigestTime(h, m),
        )
    }

    fun encodeSnapshotTasks(tasks: List<Task>): String {
        val arr = JSONArray()
        for (task in tasks) {
            if (task.deletedAt != null || task.completedAt != null) continue
            val item = JSONObject()
                .put("id", task.id)
                .put("title", task.title)
            if (task.dueDate != null) item.put("due_date", task.dueDate)
            if (task.dueTime != null) item.put("due_time", task.dueTime)
            arr.put(item)
        }
        return arr.toString()
    }

    fun decodeSnapshotTasks(raw: String?): List<ReminderSnapshotTask> {
        if (raw.isNullOrBlank()) return emptyList()
        return try {
            val arr = JSONArray(raw)
            val out = ArrayList<ReminderSnapshotTask>(arr.length())
            for (i in 0 until arr.length()) {
                val item = arr.optJSONObject(i) ?: continue
                val id = item.optString("id", "").trim()
                if (id.isEmpty()) continue
                out.add(
                    ReminderSnapshotTask(
                        id = id,
                        title = item.optString("title", ""),
                        dueDate = if (item.isNull("due_date")) null else item.optString("due_date", "").ifBlank { null },
                        dueTime = if (item.isNull("due_time")) null else item.optString("due_time", "").ifBlank { null },
                    ),
                )
            }
            out
        } catch (_: Exception) {
            emptyList()
        }
    }

    fun encodeManualReminders(reminders: List<TaskReminder>): String {
        val arr = JSONArray()
        for (rem in reminders) {
            val item = JSONObject()
                .put("id", rem.id)
                .put("task_id", rem.taskId)
                .put("remind_at", rem.remindAt)
            if (rem.sentAt != null) item.put("sent_at", rem.sentAt)
            if (rem.createdAt.isNotEmpty()) item.put("created_at", rem.createdAt)
            arr.put(item)
        }
        return arr.toString()
    }

    fun decodeManualReminders(raw: String?): List<TaskReminder> {
        if (raw.isNullOrBlank()) return emptyList()
        return try {
            val arr = JSONArray(raw)
            val out = ArrayList<TaskReminder>(arr.length())
            for (i in 0 until arr.length()) {
                val item = arr.optJSONObject(i) ?: continue
                parseReminder(item)?.let(out::add)
            }
            out
        } catch (_: Exception) {
            emptyList()
        }
    }

    fun snapshotToTasks(snapshot: List<ReminderSnapshotTask>): List<Task> =
        snapshot.map { s ->
            Task(
                id = s.id,
                projectId = "",
                title = s.title,
                dueDate = s.dueDate,
                dueTime = s.dueTime,
            )
        }
}
