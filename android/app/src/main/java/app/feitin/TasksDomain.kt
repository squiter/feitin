package app.feitin

import java.text.Normalizer
import java.time.DayOfWeek
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.TextStyle
import java.time.temporal.ChronoUnit
import java.util.Locale

data class TodayTasksSplit(
    val overdue: List<Task>,
    val dueToday: List<Task>,
    val completedToday: List<Task>,
)

data class UpcomingDateGroup(
    val date: String,
    val tasks: List<Task>,
)

data class ProjectSectionGroup(
    val section: Section?,
    val tasks: List<Task>,
)

data class SearchResults(
    val projects: List<Project> = emptyList(),
    val sections: List<Pair<Section, Project>> = emptyList(),
    val tasks: List<SearchTaskHit> = emptyList(),
)

data class SearchTaskHit(
    val task: Task,
    val project: Project?,
    val section: Section?,
)

object TasksDomain {
    private val PT_BR_LOCALE = Locale("pt", "BR")
    private val ISO_DATE_FMT = DateTimeFormatter.ISO_LOCAL_DATE

    fun todayIso(today: LocalDate = LocalDate.now()): String = today.format(ISO_DATE_FMT)

    fun parseIsoDate(raw: String?): LocalDate? {
        if (raw.isNullOrBlank()) return null
        return runCatching { LocalDate.parse(raw.trim(), ISO_DATE_FMT) }.getOrNull()
    }

    fun addDaysIso(baseIso: String, days: Long): String {
        val dt = parseIsoDate(baseIso) ?: return baseIso
        return dt.plusDays(days).format(ISO_DATE_FMT)
    }

    fun nextSaturdayIso(baseIso: String): String {
        val dt = parseIsoDate(baseIso) ?: return baseIso
        val dow = dt.dayOfWeek.value // 1=Mon..6=Sat, 7=Sun
        val delta = when {
            dow == DayOfWeek.SATURDAY.value -> 7L
            dow == DayOfWeek.SUNDAY.value -> 6L
            else -> (DayOfWeek.SATURDAY.value - dow).toLong()
        }
        return dt.plusDays(delta).format(ISO_DATE_FMT)
    }

    fun formatDateDmy(isoDate: String): String {
        val parts = isoDate.split("-")
        if (parts.size != 3) return isoDate
        return "${parts[2]}-${parts[1]}-${parts[0]}"
    }

    fun diffDaysIso(targetIso: String, baseIso: String): Int? {
        val target = parseIsoDate(targetIso) ?: return null
        val base = parseIsoDate(baseIso) ?: return null
        return ChronoUnit.DAYS.between(base, target).toInt()
    }

    fun formatDueLabel(
        dueDate: String?,
        dueTime: String? = null,
        today: String = todayIso(),
    ): String {
        if (dueDate.isNullOrBlank()) return ""
        val diff = diffDaysIso(dueDate, today)
        val dayPart = when {
            diff == 0 -> "Hoje"
            diff == 1 -> "Amanhã"
            diff == -1 -> "Ontem"
            diff != null && diff in 2..6 -> "Em $diff dias"
            diff != null && diff in -6..-2 -> "Há ${-diff} dias"
            else -> formatDateDmy(dueDate)
        }
        return if (!dueTime.isNullOrBlank()) "$dayPart, $dueTime" else dayPart
    }

    fun formatHeaderDatePt(today: LocalDate = LocalDate.now()): String {
        val weekday = today.dayOfWeek.getDisplayName(TextStyle.FULL, PT_BR_LOCALE)
        val month = today.month.getDisplayName(TextStyle.FULL, PT_BR_LOCALE)
        return "$weekday, ${today.dayOfMonth} de $month"
    }

    fun isOverdue(task: Task, today: String = todayIso()): Boolean {
        val due = task.dueDate
        return task.completedAt == null && !due.isNullOrBlank() && due < today
    }

    fun isDueToday(task: Task, today: String = todayIso()): Boolean {
        return task.completedAt == null && task.dueDate == today
    }

    fun activeProjects(projects: List<Project>): List<Project> {
        return projects
            .filter { it.deletedAt == null }
            .sortedWith(
                compareByDescending<Project> { it.isInbox }
                    .thenBy { it.sortOrder }
                    .thenBy { it.name.lowercase(PT_BR_LOCALE) },
            )
    }

    fun activeSectionsForProject(sections: List<Section>, projectId: String): List<Section> {
        return sections
            .filter { it.deletedAt == null && it.projectId == projectId }
            .sortedWith(
                compareBy<Section> { it.sortOrder }
                    .thenBy { it.name.lowercase(PT_BR_LOCALE) },
            )
    }

    fun activeTasks(tasks: List<Task>): List<Task> = tasks.filter { it.deletedAt == null }

    fun hasManualSort(tasks: List<Task>): Boolean {
        return tasks.any { it.deletedAt == null && it.completedAt == null && it.sortOrder > 0 }
    }

    private fun compareAutoOrder(a: Task, b: Task): Int {
        val aDue = a.dueDate ?: "9999-12-31"
        val bDue = b.dueDate ?: "9999-12-31"
        if (aDue != bDue) return aDue.compareTo(bDue)
        val aTime = a.dueTime ?: "99:99"
        val bTime = b.dueTime ?: "99:99"
        if (aTime != bTime) return aTime.compareTo(bTime)
        val aPrio = a.priority.coerceIn(1, 4)
        val bPrio = b.priority.coerceIn(1, 4)
        if (aPrio != bPrio) return aPrio.compareTo(bPrio)
        return a.id.compareTo(b.id)
    }

    fun sortTasks(tasks: List<Task>): List<Task> {
        return tasks.sortedWith { a, b ->
            val aManual = a.sortOrder > 0
            val bManual = b.sortOrder > 0
            if (aManual && bManual && a.sortOrder != b.sortOrder) {
                return@sortedWith a.sortOrder.compareTo(b.sortOrder)
            }
            if (aManual != bManual) {
                return@sortedWith if (aManual) -1 else 1
            }
            compareAutoOrder(a, b)
        }
    }

    fun sortTasksByDateThenOrder(tasks: List<Task>): List<Task> {
        return tasks.sortedWith { a, b ->
            val aDue = a.dueDate ?: "9999-12-31"
            val bDue = b.dueDate ?: "9999-12-31"
            if (aDue != bDue) return@sortedWith aDue.compareTo(bDue)
            val aManual = a.sortOrder > 0
            val bManual = b.sortOrder > 0
            if (aManual && bManual && a.sortOrder != b.sortOrder) {
                return@sortedWith a.sortOrder.compareTo(b.sortOrder)
            }
            if (aManual != bManual) {
                return@sortedWith if (aManual) -1 else 1
            }
            compareAutoOrder(a, b)
        }
    }

    fun nextSortOrder(tasks: List<Task>): Int {
        var max = -1
        for (t in tasks) {
            if (t.deletedAt == null && t.sortOrder > max) {
                max = t.sortOrder
            }
        }
        return max + 1
    }

    fun computeReorderedIds(
        orderedIds: List<String>,
        draggedId: String,
        targetId: String,
        insertAfter: Boolean = false,
    ): List<String> {
        val without = orderedIds.filter { it != draggedId }
        val targetIdx = without.indexOf(targetId)
        if (targetIdx == -1) return without + draggedId
        val insertIdx = if (insertAfter) targetIdx + 1 else targetIdx
        val next = without.toMutableList()
        next.add(insertIdx, draggedId)
        return next
    }

    fun splitTodayView(tasks: List<Task>, today: String = todayIso()): TodayTasksSplit {
        val active = activeTasks(tasks)
        val open = active.filter { it.completedAt == null }
        val completed = active.filter { it.completedAt?.startsWith(today) == true }
        return TodayTasksSplit(
            overdue = sortTasksByDateThenOrder(open.filter { !it.dueDate.isNullOrBlank() && it.dueDate < today }),
            dueToday = sortTasks(open.filter { it.dueDate == today }),
            completedToday = sortTasks(completed),
        )
    }

    fun groupUpcomingTasks(tasks: List<Task>, today: String = todayIso()): List<UpcomingDateGroup> {
        val scheduled = sortTasksByDateThenOrder(
            activeTasks(tasks).filter { it.completedAt == null && !it.dueDate.isNullOrBlank() && it.dueDate >= today },
        )
        val map = LinkedHashMap<String, MutableList<Task>>()
        for (t in scheduled) {
            val key = t.dueDate ?: continue
            map.getOrPut(key) { mutableListOf() }.add(t)
        }
        return map.entries.map { (date, list) -> UpcomingDateGroup(date = date, tasks = list) }
    }

    fun groupProjectSections(
        projectId: String,
        tasks: List<Task>,
        sections: List<Section>,
    ): List<ProjectSectionGroup> {
        val openTasks = sortTasks(
            activeTasks(tasks).filter { it.projectId == projectId && it.completedAt == null },
        )
        val projSections = activeSectionsForProject(sections, projectId)
        val validSectionIds = projSections.mapTo(HashSet()) { it.id }

        val groups = mutableListOf<ProjectSectionGroup>()
        val unsectioned = openTasks.filter { it.sectionId == null || it.sectionId !in validSectionIds }
        groups.add(ProjectSectionGroup(section = null, tasks = unsectioned))
        for (sec in projSections) {
            groups.add(ProjectSectionGroup(section = sec, tasks = openTasks.filter { it.sectionId == sec.id }))
        }
        return groups
    }

    fun stripAccentsLower(raw: String): String {
        val normalized = Normalizer.normalize(raw, Normalizer.Form.NFD)
        val sb = StringBuilder(normalized.length)
        for (ch in normalized) {
            if (Character.getType(ch) != Character.NON_SPACING_MARK.toInt()) {
                sb.append(ch.lowercaseChar())
            }
        }
        return sb.toString()
    }

    private val PRIORITY_TOKEN_RE = Regex("^p([1-4])$", RegexOption.IGNORE_CASE)
    private val COMMENT_TIME = DateTimeFormatter.ofPattern("dd/MM/yyyy HH:mm")

    fun searchLocalData(
        rawQuery: String,
        projects: List<Project>,
        sections: List<Section>,
        tasks: List<Task>,
    ): SearchResults {
        val trimmed = rawQuery.trim()
        if (trimmed.isEmpty()) return SearchResults()

        val activeProjs = activeProjects(projects)
        val activeSecs = sections.filter { it.deletedAt == null }
        val activeTks = activeTasks(tasks)
        val projectById = activeProjs.associateBy { it.id }
        val sectionById = activeSecs.associateBy { it.id }

        var priorityFilter: Int? = null
        val labelFilters = mutableListOf<String>()
        val textTerms = mutableListOf<String>()

        for (token in trimmed.split(Regex("\\s+"))) {
            val pMatch = PRIORITY_TOKEN_RE.matchEntire(token)
            if (pMatch != null) {
                priorityFilter = pMatch.groupValues[1].toInt()
                continue
            }
            if (token.startsWith("@") && token.length > 1) {
                labelFilters.add(stripAccentsLower(token.substring(1)))
                continue
            }
            textTerms.add(stripAccentsLower(token))
        }

        fun matchesText(haystack: String): Boolean {
            if (textTerms.isEmpty()) return true
            val norm = stripAccentsLower(haystack)
            return textTerms.all { term -> norm.contains(term) }
        }

        val matchedProjects = if (priorityFilter == null && labelFilters.isEmpty()) {
            activeProjs.filter { matchesText(it.name) }.take(6)
        } else {
            emptyList()
        }

        val matchedSections = if (priorityFilter == null && labelFilters.isEmpty()) {
            activeSecs
                .mapNotNull { sec -> projectById[sec.projectId]?.let { proj -> sec to proj } }
                .filter { (sec, proj) -> matchesText("${sec.name} ${proj.name}") }
                .take(6)
        } else {
            emptyList()
        }

        val matchedTasks = activeTks
            .filter { task ->
                val taskPrio = task.priority.coerceIn(1, 4)
                if (priorityFilter != null && taskPrio != priorityFilter) return@filter false
                val taskLabels = task.labels.map { stripAccentsLower(it) }
                if (labelFilters.isNotEmpty() && !labelFilters.all { lf -> taskLabels.any { tl -> tl.contains(lf) } }) {
                    return@filter false
                }
                if (textTerms.isEmpty()) return@filter true
                val proj = projectById[task.projectId]
                val sec = task.sectionId?.let { sectionById[it] }
                val blob = "${task.title} ${task.description} ${proj?.name.orEmpty()} ${sec?.name.orEmpty()} ${task.labels.joinToString(" ")} ${task.code.orEmpty()}"
                matchesText(blob)
            }
            .sortedWith(
                compareBy<Task> { if (it.completedAt != null) 1 else 0 }
                    .thenBy { it.priority.coerceIn(1, 4) }
                    .thenBy { it.dueDate ?: "9999-12-31" }
                    .thenByDescending { it.completedAt ?: "" },
            )
            .take(30)
            .map { task ->
                SearchTaskHit(
                    task = task,
                    project = projectById[task.projectId],
                    section = task.sectionId?.let { sectionById[it] },
                )
            }

        return SearchResults(
            projects = matchedProjects,
            sections = matchedSections,
            tasks = matchedTasks,
        )
    }

    /** The trimmed comment body, or null when the server would refuse it (blank or over 4000 characters). */
    fun commentBody(raw: String): String? = raw.trim()
        .takeIf { it.isNotEmpty() && it.codePointCount(0, it.length) <= 4000 }

    /** Comments of one task, oldest first. */
    fun commentsFor(comments: List<Comment>, taskId: String): List<Comment> =
        comments.filter { it.taskId == taskId }.sortedBy { Instant.parse(it.createdAt) }

    fun formatCommentTime(iso: String, zone: ZoneId = ZoneId.systemDefault()): String =
        COMMENT_TIME.format(Instant.parse(iso).atZone(zone))

    fun normalizeLabelInput(raw: String): String {
        return raw.trim()
            .replace(Regex("^@+"), "")
            .replace(Regex("\\s+"), "-")
            .lowercase(PT_BR_LOCALE)
            .take(32)
    }
}
