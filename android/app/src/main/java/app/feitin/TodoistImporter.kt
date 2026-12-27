package app.feitin

import java.io.BufferedInputStream
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.FilterInputStream
import java.io.IOException
import java.io.InputStream
import java.nio.charset.StandardCharsets
import java.text.Collator
import java.text.Normalizer
import java.time.LocalDate
import java.time.LocalTime
import java.time.ZoneId
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter
import java.util.Locale
import java.util.zip.ZipInputStream

internal const val MAX_CSV_BYTES: Long = 8L * 1024L * 1024L
internal const val MAX_ZIP_FILE_BYTES: Long = 16L * 1024L * 1024L
internal const val MAX_ZIP_UNCOMPRESSED_BYTES: Long = 32L * 1024L * 1024L
internal const val MAX_ZIP_ENTRIES: Int = 500
internal const val MAX_SELECTED_FILES: Int = 100
private const val MAX_REMINDER_OFFSET_MINUTES: Int = 60 * 24 * 30

class TodoistImportLimitException(message: String) : IOException(message)

data class ImportedTodoistTask(
    val title: String,
    val description: String? = null,
    val sectionName: String? = null,
    val priority: Int? = null,
    val labels: List<String>? = null,
    val dueDate: String? = null,
    val dueTime: String? = null,
    val deadlineDate: String? = null,
    val recurrence: Recurrence? = null,
    val reminders: List<String>? = null,
    val missingAnchorDate: Boolean = false,
)

data class ImportedTodoistProject(
    val key: String,
    val name: String,
    val isInbox: Boolean,
    val selected: Boolean = true,
    val visibility: String = "personal",
    val sections: List<String> = emptyList(),
    val tasks: List<ImportedTodoistTask> = emptyList(),
)

@kotlinx.serialization.Serializable
data class PendingTodoistReminder(
    val taskId: String,
    val remindAt: String,
)

data class TodoistImportPlan(
    val projects: List<Project>,
    val sections: List<Section>,
    val tasks: List<Task>,
    val reminders: List<PendingTodoistReminder>,
    val selectedProjectCount: Int,
)

private val COMBINING_DIACRITICS_RE = Regex("[\\u0300-\\u036f]")
private val CSV_EXT_RE = Regex("\\.csv$", RegexOption.IGNORE_CASE)
private val BACKUP_ID_SUFFIX_RE = Regex("\\s*\\[(?:\\d+|[A-Za-z0-9_-]{6,})\\]\\s*$")
private val ISO_DATE_TIME_RE = Regex("^(\\d{4}-\\d{2}-\\d{2})(?:[T\\s](\\d{2}:\\d{2})(?::\\d{2})?(?:Z|[+-]\\d{2}:?\\d{2})?)?$")
private val LEADING_ISO_DATE_RE = Regex("^(\\d{4}-\\d{2}-\\d{2})")
private val INLINE_LABEL_RE = Regex("(^|\\s)@([^\\s@#]{1,32})(?=\\s|$)")
private val TRAILING_LABEL_PUNCT_RE = Regex("[.,;:!?]+$")
private val WHITESPACE_RUN_RE = Regex("\\s+")
private val MISSING_ANCHOR_YEAR_RE = Regex(
    "^(?:(?:every!?|ev!?|todo!?)\\s+year|(?:todo!?\\s+ano|anualmente|yearly|annually))\\b",
    RegexOption.IGNORE_CASE,
)

private fun stripAccentsLower(raw: String): String {
    val normalized = Normalizer.normalize(raw, Normalizer.Form.NFD)
    return COMBINING_DIACRITICS_RE.replace(normalized, "").lowercase(Locale.ROOT)
}

fun cleanTodoistProjectName(filename: String): String {
    val base = filename.substringAfterLast('/').substringAfterLast('\\')
    val noExt = CSV_EXT_RE.replace(base, "")
    val noId = BACKUP_ID_SUFFIX_RE.replace(noExt, "")
    return noId.trim().ifEmpty { "Importado do Todoist" }
}

fun isTodoistInboxName(name: String): Boolean {
    val norm = stripAccentsLower(name.trim())
    return norm == "inbox" || norm == "caixa de entrada"
}

/**
 * RFC-4180 CSV parser supporting UTF-8 BOM, quoted fields, embedded commas/newlines,
 * escaped quotes (""), and CRLF/CR/LF newlines.
 */
fun parseTodoistCsvRows(text: String): List<List<String>> {
    val clean = if (text.startsWith("\uFEFF")) text.substring(1) else text
    if (clean.isEmpty()) return emptyList()

    val rows = ArrayList<List<String>>()
    var row = ArrayList<String>()
    val field = StringBuilder()
    var inQuotes = false
    var i = 0

    while (i < clean.length) {
        val ch = clean[i]
        if (inQuotes) {
            if (ch == '"') {
                if (i + 1 < clean.length && clean[i + 1] == '"') {
                    field.append('"')
                    i += 2
                    continue
                } else {
                    inQuotes = false
                }
            } else {
                field.append(ch)
            }
            i++
            continue
        }

        when (ch) {
            '"' -> inQuotes = true
            ',' -> {
                row.add(field.toString())
                field.setLength(0)
            }
            '\r' -> {
                if (i + 1 < clean.length && clean[i + 1] == '\n') i++
                row.add(field.toString())
                rows.add(row)
                row = ArrayList()
                field.setLength(0)
            }
            '\n' -> {
                row.add(field.toString())
                rows.add(row)
                row = ArrayList()
                field.setLength(0)
            }
            else -> field.append(ch)
        }
        i++
    }

    if (field.isNotEmpty() || row.isNotEmpty()) {
        row.add(field.toString())
        rows.add(row)
    }

    return rows
}

private fun parseIsoDate(raw: String): LocalDate? =
    runCatching { LocalDate.parse(raw) }.getOrNull()

private fun parseIsoTime(raw: String): LocalTime? {
    val parts = raw.split(':')
    if (parts.size != 2) return null
    val hh = parts[0].toIntOrNull() ?: return null
    val mm = parts[1].toIntOrNull() ?: return null
    if (hh !in 0..23 || mm !in 0..59) return null
    return LocalTime.of(hh, mm)
}

private fun computeRelativeReminderIso(
    dueDate: String,
    dueTime: String,
    offsetMinutes: Int,
    zoneId: ZoneId,
): String? {
    val date = parseIsoDate(dueDate) ?: return null
    val time = parseIsoTime(dueTime) ?: return null
    val instant = ZonedDateTime.of(date, time, zoneId)
        .minusMinutes(offsetMinutes.toLong())
        .toInstant()
    return DateTimeFormatter.ISO_INSTANT.format(instant)
}

/**
 * Parses a Todoist exported project CSV file into Feitin sections, tasks, and reminders.
 */
fun parseTodoistCsv(
    csvText: String,
    filename: String,
    today: LocalDate = LocalDate.now(),
    zoneId: ZoneId = ZoneId.systemDefault(),
): ImportedTodoistProject {
    val name = cleanTodoistProjectName(filename)
    val inbox = isTodoistInboxName(name)
    val rows = parseTodoistCsvRows(csvText)
    if (rows.size < 2) {
        return ImportedTodoistProject(
            key = filename,
            name = name,
            isInbox = inbox,
        )
    }

    val header = rows[0].map { it.trim().uppercase(Locale.ROOT) }
    val typeIdx = header.indexOf("TYPE")
    val contentIdx = header.indexOf("CONTENT")
    val descriptionIdx = header.indexOf("DESCRIPTION")
    val priorityIdx = header.indexOf("PRIORITY")
    val dateIdx = header.indexOf("DATE")
    val deadlineIdx = header.indexOf("DEADLINE")
    val remTypeIdx = header.indexOf("REMINDER_TYPE")
    val remOffsetIdx = header.indexOf("REMINDER_OFFSET")
    val remDateIdx = header.indexOf("REMINDER_DATE")

    if (typeIdx == -1 || contentIdx == -1) {
        return ImportedTodoistProject(
            key = filename,
            name = name,
            isInbox = inbox,
        )
    }

    val sections = ArrayList<String>()
    val sectionSet = HashSet<String>()
    val tasks = ArrayList<ImportedTodoistTask>()
    var currentSection: String? = null

    for (i in 1 until rows.size) {
        val r = rows[i]
        val rowType = r.getOrNull(typeIdx).orEmpty().trim().lowercase(Locale.ROOT)
        val content = r.getOrNull(contentIdx).orEmpty().trim()

        if (rowType == "reminder" && tasks.isNotEmpty()) {
            val parentIdx = tasks.lastIndex
            val parentTask = tasks[parentIdx]
            val remType = if (remTypeIdx != -1) r.getOrNull(remTypeIdx).orEmpty().trim().lowercase(Locale.ROOT) else ""
            var remindAt: String? = null

            if (remType == "relative" && parentTask.dueDate != null && parentTask.dueTime != null) {
                val offsetRaw = if (remOffsetIdx != -1) r.getOrNull(remOffsetIdx).orEmpty().trim() else "0"
                val offsetMin = offsetRaw.ifEmpty { "0" }.toIntOrNull()
                if (offsetMin != null && offsetMin in 0..MAX_REMINDER_OFFSET_MINUTES) {
                    remindAt = computeRelativeReminderIso(parentTask.dueDate, parentTask.dueTime, offsetMin, zoneId)
                }
            } else if (remType == "absolute" && remDateIdx != -1) {
                val rawRem = r.getOrNull(remDateIdx).orEmpty().trim()
                if (rawRem.isNotEmpty()) {
                    val isoRem = ISO_DATE_TIME_RE.matchEntire(rawRem)
                    if (isoRem != null) {
                        val remDate = isoRem.groupValues[1].takeIf { parseIsoDate(it) != null }
                        val remTime = isoRem.groupValues[2].takeIf { it.isNotEmpty() && parseIsoTime(it) != null } ?: "09:00"
                        if (remDate != null) {
                            remindAt = computeRelativeReminderIso(remDate, remTime, 0, zoneId)
                        }
                    } else {
                        val parsedRem = parseQuickAdd("placeholder $rawRem", emptyList(), emptyList(), today)
                        if (parsedRem.dueDate != null) {
                            remindAt = computeRelativeReminderIso(
                                parsedRem.dueDate,
                                parsedRem.dueTime ?: "09:00",
                                0,
                                zoneId,
                            )
                        }
                    }
                }
            }

            if (remindAt != null) {
                val updatedReminders = (parentTask.reminders ?: emptyList()) + remindAt
                tasks[parentIdx] = parentTask.copy(reminders = updatedReminders)
            }
            continue
        }

        if (content.isEmpty()) continue

        if (rowType == "section") {
            currentSection = content
            if (sectionSet.add(content)) {
                sections.add(content)
            }
            continue
        }

        if (rowType == "task") {
            val rawDate = if (dateIdx != -1) r.getOrNull(dateIdx).orEmpty().trim() else ""
            val rawDescription = if (descriptionIdx != -1) r.getOrNull(descriptionIdx).orEmpty().trim() else ""
            val rawDeadline = if (deadlineIdx != -1) r.getOrNull(deadlineIdx).orEmpty().trim() else ""
            val deadlineDate = LEADING_ISO_DATE_RE.find(rawDeadline)?.groupValues?.get(1)
                ?.takeIf { parseIsoDate(it) != null }
            val rawPriority = if (priorityIdx != -1) r.getOrNull(priorityIdx).orEmpty().trim().toIntOrNull() else null
            val priority = if (rawPriority != null && rawPriority in 1..3) rawPriority else null

            val labels = ArrayList<String>()
            val seenLabels = HashSet<String>()
            val withoutLabels = INLINE_LABEL_RE.replace(content) { match ->
                val lead = match.groupValues[1]
                val rawTag = match.groupValues[2]
                val clean = TRAILING_LABEL_PUNCT_RE.replace(rawTag, "").lowercase(Locale.ROOT)
                if (clean.isEmpty()) {
                    match.value
                } else {
                    if (seenLabels.add(clean) && labels.size < 10) {
                        labels.add(clean)
                    }
                    lead
                }
            }
            val cleanedTitle = WHITESPACE_RUN_RE.replace(withoutLabels, " ").trim()

            var dueDate: String? = null
            var dueTime: String? = null
            var recurrence: Recurrence? = null
            var missingAnchorDate = false

            if (rawDate.isNotEmpty()) {
                val isoMatch = ISO_DATE_TIME_RE.matchEntire(rawDate)
                if (isoMatch != null && parseIsoDate(isoMatch.groupValues[1]) != null) {
                    dueDate = isoMatch.groupValues[1]
                    val timeCandidate = isoMatch.groupValues[2]
                    if (timeCandidate.isNotEmpty() && parseIsoTime(timeCandidate) != null) {
                        dueTime = timeCandidate
                    }
                } else {
                    val parsed = parseQuickAdd("placeholder $rawDate", emptyList(), emptyList(), today)
                    dueDate = parsed.dueDate
                    dueTime = parsed.dueTime
                    recurrence = parsed.recurrence
                    if (recurrence?.unit == "year" && MISSING_ANCHOR_YEAR_RE.containsMatchIn(rawDate)) {
                        missingAnchorDate = true
                    }
                }
            }

            tasks.add(
                ImportedTodoistTask(
                    title = cleanedTitle.ifEmpty { content },
                    description = rawDescription.ifEmpty { null },
                    sectionName = currentSection,
                    priority = priority,
                    labels = labels.ifEmpty { null },
                    dueDate = dueDate,
                    dueTime = dueTime,
                    deadlineDate = deadlineDate,
                    recurrence = recurrence,
                    missingAnchorDate = missingAnchorDate,
                ),
            )
        }
    }

    return ImportedTodoistProject(
        key = filename,
        name = name,
        isInbox = inbox,
        selected = true,
        visibility = "personal",
        sections = sections,
        tasks = tasks,
    )
}

fun isZipMagic(header: ByteArray, length: Int): Boolean {
    if (length < 4) return false
    return header[0] == 0x50.toByte() &&
        header[1] == 0x4B.toByte() &&
        ((header[2] == 0x03.toByte() && header[3] == 0x04.toByte()) ||
            (header[2] == 0x05.toByte() && header[3] == 0x06.toByte()))
}

fun readBytesBounded(
    input: InputStream,
    maxBytes: Long,
    limitMessage: String = "O arquivo excede o limite de tamanho permitido para importação.",
): ByteArray {
    val buffer = ByteArray(8192)
    val out = ByteArrayOutputStream()
    var total = 0L
    while (true) {
        val read = input.read(buffer)
        if (read == -1) break
        total += read
        if (total > maxBytes) {
            throw TodoistImportLimitException(limitMessage)
        }
        out.write(buffer, 0, read)
    }
    return out.toByteArray()
}

private class BoundedInputStream(
    delegate: InputStream,
    private val maxBytes: Long,
    private val limitMessage: String,
) : FilterInputStream(delegate) {
    private var readBytes = 0L

    override fun read(): Int {
        val b = super.read()
        if (b != -1) {
            readBytes++
            if (readBytes > maxBytes) throw TodoistImportLimitException(limitMessage)
        }
        return b
    }

    override fun read(b: ByteArray, off: Int, len: Int): Int {
        val n = super.read(b, off, len)
        if (n > 0) {
            readBytes += n
            if (readBytes > maxBytes) throw TodoistImportLimitException(limitMessage)
        }
        return n
    }
}

fun parseTodoistBackupZip(
    zipBytes: ByteArray,
    today: LocalDate = LocalDate.now(),
    zoneId: ZoneId = ZoneId.systemDefault(),
): List<ImportedTodoistProject> {
    if (zipBytes.size.toLong() > MAX_ZIP_FILE_BYTES) {
        throw TodoistImportLimitException("O arquivo .zip excede o limite de 16 MB.")
    }
    return parseTodoistBackupZip(ByteArrayInputStream(zipBytes), today, zoneId)
}

/**
 * Unpacks an official Todoist Backup `.zip` archive using bounded reads and parses every project CSV inside it.
 */
fun parseTodoistBackupZip(
    zipInput: InputStream,
    today: LocalDate = LocalDate.now(),
    zoneId: ZoneId = ZoneId.systemDefault(),
): List<ImportedTodoistProject> {
    val boundedZip = BufferedInputStream(
        BoundedInputStream(
            delegate = zipInput,
            maxBytes = MAX_ZIP_FILE_BYTES,
            limitMessage = "O arquivo .zip excede o limite de 16 MB.",
        ),
    )
    val zis = ZipInputStream(boundedZip, StandardCharsets.UTF_8)
    val imported = ArrayList<ImportedTodoistProject>()
    var entryCount = 0
    var totalUncompressedBytes = 0L

    while (true) {
        val entry = zis.nextEntry ?: break
        entryCount++
        if (entryCount > MAX_ZIP_ENTRIES) {
            throw TodoistImportLimitException("O arquivo .zip possui mais entradas que o limite permitido ($MAX_ZIP_ENTRIES).")
        }

        val entryPath = entry.name
        val base = entryPath.substringAfterLast('/').substringAfterLast('\\')
        val skip = entry.isDirectory ||
            base.isEmpty() ||
            base.startsWith(".") ||
            entryPath.contains("__MACOSX/") ||
            !base.endsWith(".csv", ignoreCase = true)

        if (!skip) {
            val remainingGlobal = MAX_ZIP_UNCOMPRESSED_BYTES - totalUncompressedBytes
            val entryLimit = minOf(MAX_CSV_BYTES, remainingGlobal)
            val entryBytes = readBytesBounded(
                input = zis,
                maxBytes = entryLimit,
                limitMessage = "O conteúdo do backup .zip excede o limite de tamanho permitido para importação.",
            )
            totalUncompressedBytes += entryBytes.size
            val csvText = String(entryBytes, StandardCharsets.UTF_8)
            val proj = parseTodoistCsv(csvText, entryPath, today, zoneId)
            if (proj.tasks.isNotEmpty() || proj.sections.isNotEmpty()) {
                imported.add(proj)
            }
        }

        zis.closeEntry()
    }

    val collator = Collator.getInstance(Locale("pt", "BR")).apply {
        strength = Collator.SECONDARY
    }
    return imported.sortedWith(
        compareByDescending<ImportedTodoistProject> { it.isInbox }
            .thenComparator { a, b -> collator.compare(a.name, b.name) },
    )
}

fun buildTodoistImportPlan(
    previewProjects: List<ImportedTodoistProject>,
    state: Workspace,
    idGenerator: () -> String = ::newId,
): TodoistImportPlan {
    val selected = previewProjects.filter { it.selected }
    if (selected.isEmpty()) {
        return TodoistImportPlan(
            projects = emptyList(),
            sections = emptyList(),
            tasks = emptyList(),
            reminders = emptyList(),
            selectedProjectCount = 0,
        )
    }

    val activeProjects = state.projects.filter { it.deletedAt == null }
    val inboxProject = activeProjects.firstOrNull { it.isInbox }
    val activeSections = state.sections.filter { it.deletedAt == null }
    val canUseShared = canUseSharedProjects(state.user)

    val newProjects = ArrayList<Project>()
    val newSections = ArrayList<Section>()
    val newTasks = ArrayList<Task>()
    val pendingReminders = ArrayList<PendingTodoistReminder>()

    var taskOrder = TasksDomain.nextSortOrder(state.tasks)
    var createdIdx = 0
    val baseProjectOrder = maxOf(
        activeProjects.size,
        (activeProjects.maxOfOrNull { it.sortOrder } ?: -1) + 1,
    )

    for (imp in selected) {
        val useExistingInbox = imp.isInbox && inboxProject != null
        val projId = if (useExistingInbox) inboxProject!!.id else idGenerator()

        if (!useExistingInbox) {
            val color = PROJECT_COLOR_SWATCHES[createdIdx % PROJECT_COLOR_SWATCHES.size].hex
            val sortOrder = baseProjectOrder + createdIdx
            val visibility = if (!imp.isInbox && canUseShared && imp.visibility == "shared") "shared" else "personal"
            createdIdx++

            newProjects.add(
                Project(
                    id = projId,
                    ownerUserId = state.user.id,
                    name = imp.name,
                    visibility = visibility,
                    isInbox = false,
                    color = color,
                    sortOrder = sortOrder,
                ),
            )
        }

        val secIdByName = LinkedHashMap<String, String>()
        val existingSectionIdByLower = HashMap<String, String>()
        var nextSecOrder = 0
        if (useExistingInbox) {
            val inboxSections = activeSections.filter { it.projectId == projId } +
                newSections.filter { it.projectId == projId }
            for (sec in inboxSections) {
                existingSectionIdByLower[sec.name.trim().lowercase(Locale.ROOT)] = sec.id
            }
            nextSecOrder = maxOf(
                inboxSections.size,
                (inboxSections.maxOfOrNull { it.sortOrder } ?: -1) + 1,
            )
        }

        for (secName in imp.sections) {
            val normSec = secName.trim().lowercase(Locale.ROOT)
            val existingId = if (useExistingInbox) existingSectionIdByLower[normSec] else null
            if (existingId != null) {
                secIdByName[secName] = existingId
            } else {
                val secId = idGenerator()
                secIdByName[secName] = secId
                existingSectionIdByLower[normSec] = secId
                newSections.add(
                    Section(
                        id = secId,
                        projectId = projId,
                        name = secName,
                        sortOrder = nextSecOrder++,
                    ),
                )
            }
        }

        for (t in imp.tasks) {
            val taskId = idGenerator()
            val sectionId = t.sectionName?.let { secIdByName[it] }
            val order = taskOrder++
            newTasks.add(
                Task(
                    id = taskId,
                    projectId = projId,
                    title = t.title,
                    sectionId = sectionId,
                    description = t.description.orEmpty(),
                    priority = t.priority ?: 4,
                    labels = t.labels ?: emptyList(),
                    dueDate = t.dueDate,
                    dueTime = t.dueTime,
                    deadlineDate = t.deadlineDate,
                    recurrence = t.recurrence,
                    sortOrder = order,
                ),
            )
            t.reminders?.forEach { remindAt ->
                pendingReminders.add(PendingTodoistReminder(taskId = taskId, remindAt = remindAt))
            }
        }
    }

    return TodoistImportPlan(
        projects = newProjects,
        sections = newSections,
        tasks = newTasks,
        reminders = pendingReminders,
        selectedProjectCount = selected.size,
    )
}
