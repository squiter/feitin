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
    val completedAt: String? = null, val comment: Comment? = null,
    // Local copies that let task.restore show the task again after the mirror has evicted it; never sent.
    val restored: Task? = null, val restoredComments: List<Comment> = emptyList(),
) {
    fun wire() = JSONObject().apply {
        put("mutation_id", mutationId)
        put("entity_id", entityId)
        put("type", type)
        project?.let {
            put("name", it.name).put("visibility", it.visibility).put("color", it.color).put("sort_order", it.sortOrder)
        }
        section?.let { put("name", it.name).put("project_id", it.projectId).put("sort_order", it.sortOrder) }
        comment?.let { put("task_id", it.taskId).put("body", it.body) }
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
    // Null until a server response carries comments, which an older server never does.
    val comments: List<Comment>? = null,
)

internal data class Pull(val delta: Delta, val full: Boolean)

// Keep the last acknowledged mirror separate. A rejected edit must not stick in the UI,
// and a pull completing mid-edit must not overwrite anything still in the outbox.
@Serializable
internal data class Snapshot(
    val mirror: Delta = Delta(), val outbox: List<Mutation> = emptyList(),
    val reminders: List<PendingTodoistReminder> = emptyList(),
) {
    // A full pull replaces the mirror; any other one is merged into it.
    suspend fun pull(user: User, fetch: suspend (Long) -> Delta): Pull {
        // The server omits revocation deltas for isolated collaborators.
        val cursor = if (user.scope == "isolated" && mirror.projects.any { it.ownerUserId != user.id }) 0L
            else mirror.cursor
        // A mirror without comments predates them (and may have dropped task codes) although its
        // cursor is already past them, so it backfills from zero. That is not a cursor regression.
        val since = if (mirror.comments == null) 0L else cursor
        var delta = fetch(since)
        val reset = delta.cursor < cursor
        if (reset && since > 0) delta = fetch(0)
        return Pull(delta, reset || cursor == 0L)
    }

    fun reconcile(delta: Delta, acknowledged: Int, full: Boolean): Snapshot {
        val base = if (full) Delta() else mirror
        return copy(mirror = base.overlay(delta, emptyList()), outbox = outbox.drop(acknowledged))
    }

    fun workspace(user: User, status: String): Workspace {
        val view = if (outbox.isEmpty()) mirror else mirror.overlay(Delta(), outbox)
        return Workspace(user, view.projects, view.sections, view.tasks, outbox.size + reminders.size, status,
            view.comments.orEmpty())
    }
}

private fun Delta.overlay(delta: Delta, pending: List<Mutation>): Delta {
    val lists = projects.associateByTo(linkedMapOf()) { it.id }
    val groups = sections.associateByTo(linkedMapOf()) { it.id }
    val items = tasks.associateByTo(linkedMapOf()) { it.id }
    for (p in delta.projects) if (p.deletedAt == null) lists[p.id] = p else lists.remove(p.id)
    for (s in delta.sections) if (s.deletedAt == null) groups[s.id] = s else groups.remove(s.id)
    for (t in delta.tasks) if (t.deletedAt == null) items[t.id] = t else items.remove(t.id)
    val notes = comments.orEmpty().associateByTo(linkedMapOf()) { it.id }
    for (c in delta.comments.orEmpty()) if (c.deletedAt == null) notes[c.id] = c else notes.remove(c.id)
    delta.revokedProjectIds.forEach(lists::remove)
    for (edit in pending) {
        val id = edit.entityId
        when (edit.type) {
            "project.upsert" -> lists[id] = requireNotNull(edit.project)
            "project.delete" -> lists.remove(id)
            "section.upsert" -> groups[id] = requireNotNull(edit.section)
            "section.delete" -> groups.remove(id)
            // The code is server-owned: an edit queued before it arrived must not hide it.
            "task.upsert" -> requireNotNull(edit.task).let { items[id] = it.copy(code = items[id]?.code ?: it.code) }
            "task.delete" -> items.remove(id)
            "task.restore" -> {
                if (id !in items) items[id] = requireNotNull(edit.restored).copy(deletedAt = null)
                for (note in edit.restoredComments) notes.getOrPut(note.id) { note }
            }
            "task.complete" -> items[id]?.let { items[id] = it.complete(requireNotNull(edit.completedAt)) }
            "task.reopen" -> items[id]?.let { items[id] = it.copy(completedAt = null) }
            "comment.upsert" -> requireNotNull(edit.comment).let {
                notes[id] = notes[id]?.copy(body = it.body, updatedAt = it.updatedAt) ?: it
            }
            "comment.delete" -> notes.remove(id)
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
    if (notes.isNotEmpty()) {
        val taskIds = visible.mapTo(hashSetOf()) { it.id }
        notes.values.removeAll { it.taskId !in taskIds }
    }
    val loaded = comments != null || delta.comments != null || notes.isNotEmpty()
    return Delta(delta.cursor, lists.values.toList(), groups.values.toList(), visible,
        comments = if (loaded) notes.values.toList() else null)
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
