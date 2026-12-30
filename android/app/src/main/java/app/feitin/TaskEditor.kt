package app.feitin

import android.content.ClipData
import android.content.ClipboardManager
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowLeft
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.CalendarToday
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Event
import androidx.compose.material.icons.filled.Repeat
import androidx.compose.material.icons.filled.Schedule
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TimePicker
import androidx.compose.material3.rememberTimePickerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import java.time.LocalDate
import java.time.YearMonth
import kotlinx.coroutines.delay

@OptIn(ExperimentalLayoutApi::class, ExperimentalMaterial3Api::class)
@Composable
fun TaskEditor(
    task: Task,
    state: Workspace,
    store: Store,
    onDismiss: () -> Unit,
) {
    val liveTask = remember(state.tasks, task.id) {
        state.tasks.firstOrNull { it.id == task.id && it.deletedAt == null } ?: task
    }

    var title by remember(liveTask.id) { mutableStateOf(liveTask.title) }
    var description by remember(liveTask.id) { mutableStateOf(liveTask.description) }
    var priority by remember(liveTask.id) { mutableIntStateOf(liveTask.priority.coerceIn(1, 4)) }
    var labels by remember(liveTask.id) { mutableStateOf(liveTask.labels) }
    var newLabelInput by remember { mutableStateOf("") }
    // A sync can move the task to another list while the editor is open.
    var projectId by remember(liveTask.id, liveTask.projectId) { mutableStateOf(liveTask.projectId) }
    var sectionId by remember(liveTask.id, liveTask.projectId) { mutableStateOf(liveTask.sectionId) }
    var dueDate by remember(liveTask.id) { mutableStateOf(liveTask.dueDate) }
    var dueTime by remember(liveTask.id) { mutableStateOf(liveTask.dueTime) }
    var deadlineDate by remember(liveTask.id) { mutableStateOf(liveTask.deadlineDate) }
    var recurrence by remember(liveTask.id) { mutableStateOf(liveTask.recurrence) }
    var intervalText by remember(liveTask.id, liveTask.recurrence) {
        mutableStateOf((liveTask.recurrence?.interval ?: 1).toString())
    }

    var showDueCalendar by remember { mutableStateOf(false) }
    var showDeadlineCalendar by remember { mutableStateOf(false) }
    var showTimePicker by remember { mutableStateOf(false) }
    var showProjectMenu by remember { mutableStateOf(false) }
    var showSectionMenu by remember { mutableStateOf(false) }
    var showRecurrenceUnitMenu by remember { mutableStateOf(false) }
    var showRecurrenceModeMenu by remember { mutableStateOf(false) }
    var confirmDelete by remember { mutableStateOf(false) }

    val activeProjects = remember(state.projects) { TasksDomain.activeProjects(state.projects) }
    val selectedProject = activeProjects.firstOrNull { it.id == projectId }
    val projectSections = remember(state.sections, projectId) {
        TasksDomain.activeSectionsForProject(state.sections, projectId)
    }
    val selectedSection = projectSections.firstOrNull { it.id == sectionId }
    val today = TasksDomain.todayIso(LocalDate.now())
    val isDark = MaterialTheme.colorScheme.background.red < 0.3f

    fun persist(
        nextTitle: String = title,
        nextDescription: String = description,
        nextPriority: Int = priority,
        nextLabels: List<String> = labels,
        nextProjectId: String = projectId,
        nextSectionId: String? = sectionId,
        nextDueDate: String? = dueDate,
        nextDueTime: String? = dueTime,
        nextDeadlineDate: String? = deadlineDate,
        nextRecurrence: Recurrence? = recurrence,
    ) {
        val cleanTitle = nextTitle.trim().ifEmpty { liveTask.title }
        val sanitizedDueDate = nextDueDate?.takeIf { it.isNotBlank() }
        val sanitizedDueTime = if (sanitizedDueDate != null) nextDueTime?.takeIf { it.isNotBlank() } else null
        store.save(
            liveTask.copy(
                title = cleanTitle,
                description = nextDescription.trimEnd(),
                priority = nextPriority.coerceIn(1, 4),
                labels = nextLabels,
                projectId = nextProjectId,
                sectionId = nextSectionId,
                dueDate = sanitizedDueDate,
                dueTime = sanitizedDueTime,
                deadlineDate = nextDeadlineDate?.takeIf { it.isNotBlank() },
                recurrence = nextRecurrence,
            ),
        )
    }

    fun applyDue(nextDate: String?, nextTime: String?) {
        val cleanDate = nextDate?.takeIf { it.isNotBlank() }
        val cleanTime = if (cleanDate != null) nextTime?.takeIf { it.isNotBlank() } else null
        dueDate = cleanDate
        dueTime = cleanTime
        persist(nextDueDate = cleanDate, nextDueTime = cleanTime)
    }

    fun addLabel() {
        val clean = TasksDomain.normalizeLabelInput(newLabelInput)
        newLabelInput = ""
        if (clean.isEmpty() || clean in labels || labels.size >= 10) return
        val next = labels + clean
        labels = next
        persist(nextLabels = next)
    }

    val context = LocalContext.current

    FeitinSheet(
        title = "Detalhes da tarefa",
        spacing = 2.dp,
        onDismiss = {
            if (title.trim().isNotEmpty() && (title.trim() != liveTask.title || description.trimEnd() != liveTask.description)) {
                persist()
            }
            onDismiss()
        },
    ) {
        liveTask.code?.let { code ->
            // The snackbar would be hidden behind this sheet.
            var copied by remember { mutableStateOf(false) }
            LaunchedEffect(copied) {
                if (copied) {
                    delay(2_000)
                    copied = false
                }
            }
            Text(
                text = if (copied) "Copiado!" else code,
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                softWrap = false,
                modifier = Modifier
                    .clickable(onClickLabel = "Copiar código") {
                        context.getSystemService(ClipboardManager::class.java)
                            .setPrimaryClip(ClipData.newPlainText("Código da tarefa", code))
                        copied = true
                    }
                    .padding(vertical = 4.dp),
            )
        }

        OutlinedTextField(
            value = title,
            onValueChange = { title = it },
            label = { Text("Título") },
            singleLine = false,
            maxLines = 3,
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
            keyboardActions = KeyboardActions(onDone = { persist() }),
            modifier = Modifier.fillMaxWidth(),
        )

        Spacer(Modifier.height(10.dp))

        OutlinedTextField(
            value = description,
            onValueChange = { description = it },
            label = { Text("Descrição") },
            placeholder = { Text("Notas, links, detalhes…") },
            minLines = 2,
            maxLines = 5,
            modifier = Modifier.fillMaxWidth(),
        )

        if (title.trim() != liveTask.title || description.trimEnd() != liveTask.description) {
            Spacer(Modifier.height(6.dp))
            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                TextButton(
                    onClick = { persist() },
                    enabled = title.trim().isNotEmpty(),
                ) {
                    Text("Salvar texto")
                }
            }
        }

        Spacer(Modifier.height(12.dp))
        SectionFieldLabel("Prioridade")
        Spacer(Modifier.height(6.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            (1..4).forEach { p ->
                val selected = priority == p
                val accent = priorityColor(p, isDark)
                Surface(
                    modifier = Modifier
                        .weight(1f)
                        .clip(RoundedCornerShape(10.dp))
                        .clickable {
                            priority = p
                            persist(nextPriority = p)
                        },
                    shape = RoundedCornerShape(10.dp),
                    color = if (selected) accent.copy(alpha = 0.22f) else MaterialTheme.colorScheme.surfaceVariant,
                    border = BorderStroke(
                        1.dp,
                        if (selected) accent else MaterialTheme.colorScheme.outline.copy(alpha = 0.25f),
                    ),
                ) {
                    Text(
                        text = "P$p",
                        modifier = Modifier.padding(vertical = 9.dp),
                        textAlign = TextAlign.Center,
                        fontWeight = FontWeight.Bold,
                        color = if (selected) accent else MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }

        Spacer(Modifier.height(14.dp))
        SectionFieldLabel("Etiquetas (@tags)")
        Spacer(Modifier.height(6.dp))
        if (labels.isNotEmpty()) {
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
                modifier = Modifier.padding(bottom = 8.dp),
            ) {
                labels.forEach { tag ->
                    Surface(
                        shape = RoundedCornerShape(999.dp),
                        color = MaterialTheme.colorScheme.secondary.copy(alpha = 0.18f),
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            modifier = Modifier.padding(start = 10.dp, end = 4.dp, top = 4.dp, bottom = 4.dp),
                        ) {
                            Text(
                                text = "@$tag",
                                style = MaterialTheme.typography.labelMedium,
                                color = MaterialTheme.colorScheme.secondary,
                            )
                            IconButton(
                                onClick = {
                                    val next = labels.filterNot { it == tag }
                                    labels = next
                                    persist(nextLabels = next)
                                },
                                modifier = Modifier.size(22.dp),
                            ) {
                                Icon(
                                    imageVector = Icons.Default.Close,
                                    contentDescription = "Remover etiqueta $tag",
                                    modifier = Modifier.size(14.dp),
                                )
                            }
                        }
                    }
                }
            }
        }
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            OutlinedTextField(
                value = newLabelInput,
                onValueChange = { raw ->
                    if (raw.contains(",")) {
                        newLabelInput = raw.substringBefore(",")
                        addLabel()
                    } else {
                        newLabelInput = raw
                    }
                },
                placeholder = { Text("Adicionar @etiqueta…") },
                singleLine = true,
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                keyboardActions = KeyboardActions(onDone = { addLabel() }),
                modifier = Modifier.weight(1f),
            )
            OutlinedButton(
                onClick = { addLabel() },
                enabled = newLabelInput.trim().isNotEmpty(),
            ) {
                Icon(Icons.Default.Add, contentDescription = "Adicionar etiqueta", modifier = Modifier.size(18.dp))
            }
        }

        Spacer(Modifier.height(14.dp))
        SectionFieldLabel("Lista")
        Spacer(Modifier.height(6.dp))
        Box {
            SelectorTile(
                label = selectedProject?.let {
                    if (it.visibility == "shared") "${it.name} (Compartilhada)" else it.name
                } ?: "Selecionar lista",
                leadingDotColor = selectedProject?.color?.let { parseHexColor(it) },
                onClick = { showProjectMenu = true },
            )
            DropdownMenu(expanded = showProjectMenu, onDismissRequest = { showProjectMenu = false }) {
                activeProjects.forEach { proj ->
                    DropdownMenuItem(
                        text = {
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                Box(
                                    modifier = Modifier
                                        .size(10.dp)
                                        .clip(CircleShape)
                                        .background(parseHexColor(proj.color)),
                                )
                                Text(if (proj.visibility == "shared") "${proj.name} (Compart.)" else proj.name)
                            }
                        },
                        onClick = {
                            showProjectMenu = false
                            if (proj.id != projectId) {
                                projectId = proj.id
                                sectionId = null
                                persist(nextProjectId = proj.id, nextSectionId = null)
                            }
                        },
                    )
                }
            }
        }

        if (projectSections.isNotEmpty()) {
            Spacer(Modifier.height(12.dp))
            SectionFieldLabel("Seção")
            Spacer(Modifier.height(6.dp))
            Box {
                SelectorTile(
                    label = selectedSection?.name ?: "Sem seção",
                    onClick = { showSectionMenu = true },
                )
                DropdownMenu(expanded = showSectionMenu, onDismissRequest = { showSectionMenu = false }) {
                    DropdownMenuItem(
                        text = { Text("Sem seção") },
                        onClick = {
                            showSectionMenu = false
                            sectionId = null
                            persist(nextSectionId = null)
                        },
                    )
                    projectSections.forEach { sec ->
                        DropdownMenuItem(
                            text = { Text(sec.name) },
                            onClick = {
                                showSectionMenu = false
                                sectionId = sec.id
                                persist(nextSectionId = sec.id)
                            },
                        )
                    }
                }
            }
        }

        Spacer(Modifier.height(14.dp))
        SectionFieldLabel("Vencimento")
        Spacer(Modifier.height(6.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            SelectorTile(
                modifier = Modifier.weight(1f),
                label = dueDate?.let { TasksDomain.formatDueLabel(it, null, today) + " (${TasksDomain.formatDateDmy(it)})" }
                    ?: "Sem data",
                leadingIcon = Icons.Default.CalendarToday,
                onClick = { showDueCalendar = true },
            )
            if (dueDate != null) {
                IconButton(onClick = { applyDue(null, null) }) {
                    Icon(Icons.Default.Close, contentDescription = "Limpar data")
                }
            }
        }

        if (dueDate != null) {
            Spacer(Modifier.height(8.dp))
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                SelectorTile(
                    modifier = Modifier.weight(1f),
                    label = dueTime ?: "Sem horário (definir HH:MM)",
                    leadingIcon = Icons.Default.Schedule,
                    onClick = { showTimePicker = true },
                )
                if (dueTime != null) {
                    IconButton(onClick = { applyDue(dueDate, null) }) {
                        Icon(Icons.Default.Close, contentDescription = "Limpar horário")
                    }
                }
            }
        }

        Spacer(Modifier.height(8.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            QuickRescheduleButton("Hoje", Modifier.weight(1f)) { applyDue(today, dueTime) }
            QuickRescheduleButton("Amanhã", Modifier.weight(1f)) { applyDue(TasksDomain.addDaysIso(today, 1), dueTime) }
            QuickRescheduleButton("Sábado", Modifier.weight(1f)) { applyDue(TasksDomain.nextSaturdayIso(today), dueTime) }
            QuickRescheduleButton("+1 sem", Modifier.weight(1f)) { applyDue(TasksDomain.addDaysIso(today, 7), dueTime) }
        }

        Spacer(Modifier.height(14.dp))
        SectionFieldLabel("Prazo final (Deadline)")
        Spacer(Modifier.height(6.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            SelectorTile(
                modifier = Modifier.weight(1f),
                label = deadlineDate?.let { "🎯 ${TasksDomain.formatDateDmy(it)}" } ?: "Sem prazo final",
                leadingIcon = Icons.Default.Event,
                onClick = { showDeadlineCalendar = true },
            )
            if (deadlineDate != null) {
                IconButton(
                    onClick = {
                        deadlineDate = null
                        persist(nextDeadlineDate = null)
                    },
                ) {
                    Icon(Icons.Default.Close, contentDescription = "Limpar prazo final")
                }
            }
        }

        Spacer(Modifier.height(14.dp))
        SectionFieldLabel("Recorrência")
        Spacer(Modifier.height(6.dp))
        val unitLabel = when (recurrence?.unit) {
            "day" -> "A cada dia(s)"
            "week" -> "A cada semana(s)"
            "month" -> "A cada mês(es)"
            "year" -> "A cada ano(s)"
            else -> "Não repetir"
        }
        Box {
            SelectorTile(
                label = recurrence?.let { "${recurrenceLabel(it)} ($unitLabel)" } ?: unitLabel,
                leadingIcon = Icons.Default.Repeat,
                onClick = { showRecurrenceUnitMenu = true },
            )
            DropdownMenu(expanded = showRecurrenceUnitMenu, onDismissRequest = { showRecurrenceUnitMenu = false }) {
                listOf(
                    null to "Não repetir",
                    "day" to "A cada dia(s)",
                    "week" to "A cada semana(s)",
                    "month" to "A cada mês(es)",
                    "year" to "A cada ano(s)",
                ).forEach { (unit, label) ->
                    DropdownMenuItem(
                        text = { Text(label) },
                        onClick = {
                            showRecurrenceUnitMenu = false
                            if (unit == null) {
                                recurrence = null
                                persist(nextRecurrence = null)
                            } else {
                                val nextDue = dueDate ?: today
                                val nextRec = Recurrence(
                                    mode = recurrence?.mode ?: "fixed",
                                    unit = unit,
                                    interval = (recurrence?.interval ?: 1).coerceIn(1, 365),
                                    dayOfMonth = if (unit == "month") recurrence?.dayOfMonth else null,
                                    weekdays = if (unit == "week") recurrence?.weekdays else null,
                                )
                                dueDate = nextDue
                                recurrence = nextRec
                                intervalText = nextRec.interval.toString()
                                persist(nextDueDate = nextDue, nextRecurrence = nextRec)
                            }
                        },
                    )
                }
            }
        }

        val currentRecurrence = recurrence
        if (currentRecurrence != null) {
            Spacer(Modifier.height(8.dp))
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                OutlinedTextField(
                    value = intervalText,
                    onValueChange = { raw ->
                        val digits = raw.filter { it.isDigit() }.take(3)
                        intervalText = digits
                        val parsed = digits.toIntOrNull()?.coerceIn(1, 365)
                        if (parsed != null) {
                            val nextRec = currentRecurrence.copy(interval = parsed)
                            recurrence = nextRec
                            persist(nextRecurrence = nextRec)
                        }
                    },
                    label = { Text("Intervalo") },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = ImeAction.Done),
                    modifier = Modifier.width(108.dp),
                )

                Box(modifier = Modifier.weight(1f)) {
                    val modeLabel = if (currentRecurrence.mode == "after_completion") {
                        "Após concluir (todo! …)"
                    } else {
                        "Data fixa (todo …)"
                    }
                    SelectorTile(
                        label = modeLabel,
                        onClick = { showRecurrenceModeMenu = true },
                    )
                    DropdownMenu(expanded = showRecurrenceModeMenu, onDismissRequest = { showRecurrenceModeMenu = false }) {
                        DropdownMenuItem(
                            text = { Text("Data fixa (todo …)") },
                            onClick = {
                                showRecurrenceModeMenu = false
                                val nextRec = currentRecurrence.copy(mode = "fixed")
                                recurrence = nextRec
                                persist(nextRecurrence = nextRec)
                            },
                        )
                        DropdownMenuItem(
                            text = { Text("Após concluir (todo! …)") },
                            onClick = {
                                showRecurrenceModeMenu = false
                                val nextRec = currentRecurrence.copy(mode = "after_completion")
                                recurrence = nextRec
                                persist(nextRecurrence = nextRec)
                            },
                        )
                    }
                }
            }

            if (currentRecurrence.unit == "week") {
                Spacer(Modifier.height(8.dp))
                SectionFieldLabel("Dias da semana (opcional)")
                Spacer(Modifier.height(4.dp))
                val weekdayOptions = listOf(
                    0 to "D",
                    1 to "S",
                    2 to "T",
                    3 to "Q",
                    4 to "Q",
                    5 to "S",
                    6 to "S",
                )
                val selectedDays = currentRecurrence.weekdays.orEmpty().toSet()
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    weekdayOptions.forEach { (dow, short) ->
                        val active = dow in selectedDays
                        Surface(
                            modifier = Modifier
                                .weight(1f)
                                .clip(RoundedCornerShape(8.dp))
                                .clickable {
                                    val nextDays = if (active) selectedDays - dow else selectedDays + dow
                                    val sorted = nextDays.sorted().takeIf { it.isNotEmpty() }
                                    val nextRec = currentRecurrence.copy(weekdays = sorted)
                                    recurrence = nextRec
                                    persist(nextRecurrence = nextRec)
                                },
                            shape = RoundedCornerShape(8.dp),
                            color = if (active) {
                                MaterialTheme.colorScheme.primary.copy(alpha = 0.24f)
                            } else {
                                MaterialTheme.colorScheme.surfaceVariant
                            },
                            border = BorderStroke(
                                1.dp,
                                if (active) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline.copy(alpha = 0.25f),
                            ),
                        ) {
                            Text(
                                text = short,
                                modifier = Modifier.padding(vertical = 8.dp),
                                textAlign = TextAlign.Center,
                                style = MaterialTheme.typography.labelMedium,
                                fontWeight = FontWeight.Bold,
                                color = if (active) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }
        }

        Spacer(Modifier.height(16.dp))
        HorizontalDivider(color = MaterialTheme.colorScheme.outline.copy(alpha = 0.2f))
        Spacer(Modifier.height(12.dp))

        TaskReminders(task = liveTask, store = store)

        Spacer(Modifier.height(16.dp))
        HorizontalDivider(color = MaterialTheme.colorScheme.outline.copy(alpha = 0.2f))
        Spacer(Modifier.height(12.dp))

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = if (state.pending > 0) "Pendente (${state.pending})" else "Sincronizado",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            TextButton(
                onClick = { confirmDelete = true },
                colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
            ) {
                Icon(Icons.Default.Delete, contentDescription = null, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(4.dp))
                Text("Excluir tarefa")
            }
        }

        Spacer(Modifier.height(16.dp))
        HorizontalDivider(color = MaterialTheme.colorScheme.outline.copy(alpha = 0.2f))
        Spacer(Modifier.height(12.dp))

        TaskComments(task = liveTask, state = state, store = store)
    }

    if (showDueCalendar) {
        FeitinDatePickerDialog(
            title = "Selecionar vencimento",
            initialIso = dueDate,
            onSelect = { selected ->
                showDueCalendar = false
                applyDue(selected, dueTime)
            },
            onDismiss = { showDueCalendar = false },
        )
    }

    if (showDeadlineCalendar) {
        FeitinDatePickerDialog(
            title = "Selecionar prazo final",
            initialIso = deadlineDate,
            onSelect = { selected ->
                showDeadlineCalendar = false
                deadlineDate = selected
                persist(nextDeadlineDate = selected)
            },
            onDismiss = { showDeadlineCalendar = false },
        )
    }

    if (showTimePicker) {
        val parts = dueTime?.split(":")?.mapNotNull { it.toIntOrNull() }
        val initHour = parts?.getOrNull(0)?.coerceIn(0, 23) ?: 9
        val initMin = parts?.getOrNull(1)?.coerceIn(0, 59) ?: 0
        val timeState = rememberTimePickerState(initialHour = initHour, initialMinute = initMin, is24Hour = true)
        AlertDialog(
            onDismissRequest = { showTimePicker = false },
            title = { Text("Selecionar horário") },
            text = { TimePicker(state = timeState) },
            confirmButton = {
                Button(
                    onClick = {
                        showTimePicker = false
                        val formatted = "%02d:%02d".format(timeState.hour, timeState.minute)
                        applyDue(dueDate ?: today, formatted)
                    },
                ) {
                    Text("Aplicar")
                }
            },
            dismissButton = {
                TextButton(onClick = { showTimePicker = false }) {
                    Text("Cancelar")
                }
            },
        )
    }

    if (confirmDelete) {
        AlertDialog(
            onDismissRequest = { confirmDelete = false },
            title = { Text("Excluir tarefa") },
            text = { Text("Excluir \"${liveTask.title}\"?") },
            confirmButton = {
                Button(
                    onClick = {
                        confirmDelete = false
                        store.delete(liveTask)
                        onDismiss()
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.error),
                ) {
                    Text("Excluir")
                }
            },
            dismissButton = {
                TextButton(onClick = { confirmDelete = false }) {
                    Text("Cancelar")
                }
            },
        )
    }
}

@Composable
private fun TaskComments(task: Task, state: Workspace, store: Store) {
    val comments = remember(state.comments, task.id) { TasksDomain.commentsFor(state.comments, task.id) }
    var draft by remember(task.id) { mutableStateOf("") }
    var editingId by remember(task.id) { mutableStateOf<String?>(null) }
    var editDraft by remember(task.id) { mutableStateOf("") }
    var deleting by remember(task.id) { mutableStateOf<Comment?>(null) }
    val muted = MaterialTheme.colorScheme.onSurfaceVariant

    SectionFieldLabel("Comentários")
    Spacer(Modifier.height(6.dp))
    comments.forEach { comment ->
        key(comment.id) {
            Column(Modifier.fillMaxWidth().padding(vertical = 6.dp)) {
                val edited = if (comment.updatedAt != comment.createdAt) " · editado" else ""
                Text(
                    text = "${comment.authorName} · ${TasksDomain.formatCommentTime(comment.createdAt)}$edited",
                    style = MaterialTheme.typography.labelSmall,
                    color = muted,
                )
                if (editingId == comment.id) {
                    val body = TasksDomain.commentBody(editDraft)
                    CommentField(editDraft, { editDraft = it }, "Editar comentário")
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                        TextButton(onClick = { editingId = null }) { Text("Cancelar") }
                        TextButton(
                            onClick = {
                                if (body != null && body != comment.body) store.editComment(comment, body)
                                editingId = null
                            },
                            enabled = body != null,
                        ) { Text("Salvar") }
                    }
                } else {
                    SelectionContainer {
                        Text(comment.body, style = MaterialTheme.typography.bodyMedium)
                    }
                    if (comment.authorUserId == state.user.id) {
                        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                            val colors = ButtonDefaults.textButtonColors(contentColor = muted)
                            TextButton(
                                onClick = {
                                    editDraft = comment.body
                                    editingId = comment.id
                                },
                                colors = colors,
                            ) { Text("Editar", style = MaterialTheme.typography.labelMedium) }
                            TextButton(onClick = { deleting = comment }, colors = colors) {
                                Text("Excluir", style = MaterialTheme.typography.labelMedium)
                            }
                        }
                    }
                }
            }
        }
    }

    val body = TasksDomain.commentBody(draft)
    CommentField(draft, { draft = it }, "Escreva um comentário…")
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
        TextButton(
            onClick = {
                if (body != null) {
                    store.addComment(task, body)
                    draft = ""
                }
            },
            enabled = body != null,
        ) { Text("Comentar") }
    }

    deleting?.let { comment ->
        AlertDialog(
            onDismissRequest = { deleting = null },
            title = { Text("Excluir comentário") },
            text = { Text("Excluir este comentário?") },
            confirmButton = {
                Button(
                    onClick = {
                        deleting = null
                        store.delete(comment)
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.error),
                ) { Text("Excluir") }
            },
            dismissButton = {
                TextButton(onClick = { deleting = null }) { Text("Cancelar") }
            },
        )
    }
}

@Composable
private fun CommentField(value: String, onValueChange: (String) -> Unit, placeholder: String) {
    val tooLong = value.isNotBlank() && TasksDomain.commentBody(value) == null
    OutlinedTextField(
        value = value,
        onValueChange = onValueChange,
        placeholder = { Text(placeholder) },
        isError = tooLong,
        supportingText = if (tooLong) {
            { Text("Máximo de 4000 caracteres.") }
        } else {
            null
        },
        minLines = 2,
        maxLines = 6,
        modifier = Modifier.fillMaxWidth(),
    )
}

@Composable
private fun SectionFieldLabel(text: String) {
    Text(
        text = text,
        style = MaterialTheme.typography.labelMedium,
        fontWeight = FontWeight.SemiBold,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

@Composable
private fun SelectorTile(
    label: String,
    modifier: Modifier = Modifier,
    leadingDotColor: Color? = null,
    leadingIcon: androidx.compose.ui.graphics.vector.ImageVector? = null,
    onClick: () -> Unit,
) {
    Surface(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .clickable(onClick = onClick),
        shape = RoundedCornerShape(10.dp),
        color = MaterialTheme.colorScheme.surfaceVariant,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline.copy(alpha = 0.25f)),
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            if (leadingDotColor != null) {
                Box(
                    modifier = Modifier
                        .size(10.dp)
                        .clip(CircleShape)
                        .background(leadingDotColor),
                )
            }
            if (leadingIcon != null) {
                Icon(
                    imageVector = leadingIcon,
                    contentDescription = null,
                    modifier = Modifier.size(16.dp),
                    tint = MaterialTheme.colorScheme.primary,
                )
            }
            Text(
                text = label,
                style = MaterialTheme.typography.bodyMedium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@Composable
private fun QuickRescheduleButton(
    label: String,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    Surface(
        modifier = modifier
            .clip(RoundedCornerShape(8.dp))
            .clickable(onClick = onClick),
        shape = RoundedCornerShape(8.dp),
        color = MaterialTheme.colorScheme.secondary.copy(alpha = 0.16f),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.secondary.copy(alpha = 0.3f)),
    ) {
        Text(
            text = label,
            modifier = Modifier.padding(vertical = 8.dp, horizontal = 4.dp),
            textAlign = TextAlign.Center,
            style = MaterialTheme.typography.labelMedium,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
        )
    }
}

private val MONTHS_PT = listOf(
    "Janeiro", "Fevereiro", "Março", "Abril", "Maio", "Junho",
    "Julho", "Agosto", "Setembro", "Outubro", "Novembro", "Dezembro",
)
private val WEEKDAYS_SHORT_PT = listOf("D", "S", "T", "Q", "Q", "S", "S")

@Composable
fun FeitinDatePickerDialog(
    title: String,
    initialIso: String?,
    onSelect: (String?) -> Unit,
    onDismiss: () -> Unit,
) {
    val today = remember { LocalDate.now() }
    val todayIso = remember { TasksDomain.todayIso(today) }
    val initDate = remember(initialIso) { TasksDomain.parseIsoDate(initialIso) ?: today }
    var visibleMonth by remember(initDate) { mutableStateOf(YearMonth.from(initDate)) }

    val gridCells = remember(visibleMonth) {
        val first = visibleMonth.atDay(1)
        val offset = first.dayOfWeek.value % 7 // Sunday = 0 .. Saturday = 6
        val daysInMonth = visibleMonth.lengthOfMonth()
        val prevMonth = visibleMonth.minusMonths(1)
        val prevDays = prevMonth.lengthOfMonth()
        val cells = mutableListOf<Pair<LocalDate, Boolean>>()
        for (i in offset - 1 downTo 0) {
            cells.add(prevMonth.atDay(prevDays - i) to false)
        }
        for (d in 1..daysInMonth) {
            cells.add(visibleMonth.atDay(d) to true)
        }
        val nextMonth = visibleMonth.plusMonths(1)
        var nextDay = 1
        while (cells.size % 7 != 0) {
            cells.add(nextMonth.atDay(nextDay++) to false)
        }
        cells
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    IconButton(onClick = { visibleMonth = visibleMonth.minusMonths(1) }) {
                        Icon(Icons.AutoMirrored.Filled.KeyboardArrowLeft, contentDescription = "Mês anterior")
                    }
                    Text(
                        text = "${MONTHS_PT[visibleMonth.monthValue - 1]} ${visibleMonth.year}",
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = FontWeight.Bold,
                    )
                    IconButton(onClick = { visibleMonth = visibleMonth.plusMonths(1) }) {
                        Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = "Próximo mês")
                    }
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    QuickRescheduleButton("Hoje", Modifier.weight(1f)) { onSelect(todayIso) }
                    QuickRescheduleButton("Amanhã", Modifier.weight(1f)) { onSelect(TasksDomain.addDaysIso(todayIso, 1)) }
                    Surface(
                        modifier = Modifier
                            .weight(1f)
                            .clip(RoundedCornerShape(8.dp))
                            .clickable { onSelect(null) },
                        shape = RoundedCornerShape(8.dp),
                        color = MaterialTheme.colorScheme.error.copy(alpha = 0.14f),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.3f)),
                    ) {
                        Text(
                            text = "Sem data",
                            modifier = Modifier.padding(vertical = 8.dp, horizontal = 4.dp),
                            textAlign = TextAlign.Center,
                            style = MaterialTheme.typography.labelMedium,
                            fontWeight = FontWeight.SemiBold,
                            color = MaterialTheme.colorScheme.error,
                        )
                    }
                }

                Row(modifier = Modifier.fillMaxWidth()) {
                    WEEKDAYS_SHORT_PT.forEach { wd ->
                        Text(
                            text = wd,
                            modifier = Modifier.weight(1f),
                            textAlign = TextAlign.Center,
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }

                gridCells.chunked(7).forEach { week ->
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        week.forEach { (date, inMonth) ->
                            val iso = TasksDomain.todayIso(date)
                            val isSelected = iso == initialIso
                            val isToday = iso == todayIso
                            Box(
                                modifier = Modifier
                                    .weight(1f)
                                    .height(38.dp)
                                    .clip(RoundedCornerShape(8.dp))
                                    .background(
                                        when {
                                            isSelected -> MaterialTheme.colorScheme.primary
                                            else -> Color.Transparent
                                        },
                                    )
                                    .then(
                                        if (isToday && !isSelected) {
                                            Modifier.border(
                                                1.5.dp,
                                                MaterialTheme.colorScheme.tertiary,
                                                RoundedCornerShape(8.dp),
                                            )
                                        } else {
                                            Modifier
                                        },
                                    )
                                    .clickable { onSelect(iso) },
                                contentAlignment = Alignment.Center,
                            ) {
                                Text(
                                    text = date.dayOfMonth.toString(),
                                    style = MaterialTheme.typography.bodySmall,
                                    fontWeight = if (isSelected || isToday) FontWeight.Bold else FontWeight.Normal,
                                    color = when {
                                        isSelected -> MaterialTheme.colorScheme.onPrimary
                                        isToday -> MaterialTheme.colorScheme.tertiary
                                        inMonth -> MaterialTheme.colorScheme.onSurface
                                        else -> MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.45f)
                                    },
                                )
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {},
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("Fechar")
            }
        },
    )
}

internal fun priorityColor(priority: Int, isDark: Boolean): Color {
    return when (priority) {
        1 -> if (isDark) Color(0xFFFF628C) else Color(0xFFBE123C)
        2 -> if (isDark) Color(0xFFFF9D00) else Color(0xFFC2410C)
        3 -> if (isDark) Color(0xFF9EFFFF) else Color(0xFF0E7490)
        else -> if (isDark) Color(0xFFA599E9) else Color(0xFF6E68A1)
    }
}

internal fun parseHexColor(hex: String?): Color = projectColor(hex ?: DEFAULT_PROJECT_COLOR_HEX)
