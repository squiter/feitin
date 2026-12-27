package app.feitin

import java.time.Instant
import java.time.LocalDate
import java.time.ZoneOffset
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import org.json.JSONArray
import org.json.JSONObject

@Serializable
internal data class Mutation(
    val type: String, val entityId: String, val mutationId: String = newId(),
    val project: Project? = null, val section: Section? = null, val task: Task? = null,
    val completedAt: String? = null,
) {
    fun wire() = JSONObject().apply {
        put("mutation_id", mutationId)
        put("entity_id", entityId)
        put("type", type)
        project?.let {
            put("name", it.name).put("visibility", it.visibility).put("color", it.color).put("sort_order", it.sortOrder)
        }
        section?.let { put("name", it.name).put("project_id", it.projectId).put("sort_order", it.sortOrder) }
        task?.let {
            put("project_id", it.projectId).put("sort_order", it.sortOrder)
            put("title", it.title).put("description", it.description)
            put("priority", it.priority).put("labels", JSONArray(it.labels))
            if (it.sectionId == null) put("clear_section", true) else put("section_id", it.sectionId)
            if (it.dueDate == null) put("clear_due", true)
            else put("due_date", it.dueDate).put("due_time", it.dueTime.orEmpty())
            if (it.deadlineDate == null) put("clear_deadline", true) else put("deadline_date", it.deadlineDate)
            if (it.recurrence == null) put("clear_recurrence", true)
            else put("recurrence", JSONObject(codec.encodeToString(it.recurrence)))
        }
    }
}

@Serializable
internal data class Delta(
    val cursor: Long = 0,
    val projects: List<Project> = emptyList(), val sections: List<Section> = emptyList(),
    val tasks: List<Task> = emptyList(), val revokedProjectIds: List<String> = emptyList(),
)

// Keep the last acknowledged mirror separate. A rejected edit must not stick in the UI,
// and a pull completing mid-edit must not overwrite anything still in the outbox.
@Serializable
internal data class Snapshot(
    val mirror: Delta = Delta(), val outbox: List<Mutation> = emptyList(),
    val reminders: List<PendingTodoistReminder> = emptyList(),
) {
    fun reconcile(delta: Delta, acknowledged: Int, full: Boolean): Snapshot {
        val base = if (full) Delta() else mirror
        return copy(mirror = base.overlay(delta, emptyList()), outbox = outbox.drop(acknowledged))
    }

    fun workspace(user: User, status: String): Workspace {
        val view = if (outbox.isEmpty()) mirror else mirror.overlay(Delta(), outbox)
        return Workspace(user, view.projects, view.sections, view.tasks, outbox.size + reminders.size, status)
    }
}

private fun Delta.overlay(delta: Delta, pending: List<Mutation>): Delta {
    val lists = projects.associateByTo(linkedMapOf()) { it.id }
    val groups = sections.associateByTo(linkedMapOf()) { it.id }
    val items = tasks.associateByTo(linkedMapOf()) { it.id }
    for (p in delta.projects) if (p.deletedAt == null) lists[p.id] = p else lists.remove(p.id)
    for (s in delta.sections) if (s.deletedAt == null) groups[s.id] = s else groups.remove(s.id)
    for (t in delta.tasks) if (t.deletedAt == null) items[t.id] = t else items.remove(t.id)
    delta.revokedProjectIds.forEach(lists::remove)
    for (edit in pending) {
        val id = edit.entityId
        when (edit.type) {
            "project.upsert" -> lists[id] = requireNotNull(edit.project)
            "project.delete" -> lists.remove(id)
            "section.upsert" -> groups[id] = requireNotNull(edit.section)
            "section.delete" -> groups.remove(id)
            "task.upsert" -> items[id] = requireNotNull(edit.task)
            "task.delete" -> items.remove(id)
            "task.complete" -> items[id]?.let { items[id] = it.complete(requireNotNull(edit.completedAt)) }
            "task.reopen" -> items[id]?.let { items[id] = it.copy(completedAt = null) }
        }
    }
    groups.values.removeAll { it.projectId !in lists }
    val visible = items.values.mapNotNull { task ->
        when {
            task.projectId !in lists -> null
            task.sectionId != null && groups[task.sectionId]?.projectId != task.projectId -> task.copy(sectionId = null)
            else -> task
        }
    }
    return Delta(delta.cursor, lists.values.toList(), groups.values.toList(), visible)
}

// Mirror the server's UTC calendar and Sunday-based week until it acknowledges completion.
internal fun Task.complete(at: String): Task {
    val rule = recurrence ?: return copy(completedAt = at)
    val today = Instant.parse(at).atOffset(ZoneOffset.UTC).toLocalDate()
    var date = if (rule.mode == "after_completion" || dueDate == null) today else LocalDate.parse(dueDate)
    val step = rule.interval.toLong().coerceAtLeast(1)
    do {
        date = when (rule.unit) {
            "week" -> {
                val days = rule.weekdays.orEmpty()
                val current = date.dayOfWeek.value % 7
                val next = days.filter { it > current }.minOrNull()
                when {
                    days.isEmpty() -> date.plusWeeks(step)
                    next != null -> date.plusDays((next - current).toLong())
                    else -> date.plusDays(7 * step + days.min() - current)
                }
            }
            "month" -> date.plusMonths(step).let { it.withDayOfMonth(minOf(rule.dayOfMonth ?: date.dayOfMonth, it.lengthOfMonth())) }
            "year" -> date.plusYears(step)
            else -> date.plusDays(step)
        }
    } while (!date.isAfter(today))
    return copy(dueDate = date.toString(), completedAt = null)
}
