package app.feitin

import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectDragGesturesAfterLongPress
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.DragIndicator
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Repeat
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Sync
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.SwipeToDismissBox
import androidx.compose.material3.SwipeToDismissBoxValue
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.rememberSwipeToDismissBoxState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInWindow
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.zIndex
import java.time.LocalDate

private data class RowBounds(
    val task: Task,
    val topY: Float,
    val bottomY: Float,
)

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun TasksScreen(
    state: Workspace,
    store: Store,
    view: String,
    project: Project?,
    onBack: () -> Unit,
) {
    val currentDate = LocalDate.now()
    val today = remember(currentDate) { TasksDomain.todayIso(currentDate) }
    val todayHeaderSubtitle = remember(currentDate) { TasksDomain.formatHeaderDatePt(currentDate) }
    val liveProject = remember(state.projects, project) {
        project?.id?.let { id -> state.projects.firstOrNull { it.id == id && it.deletedAt == null } } ?: project
    }
    val projectById = remember(state.projects) {
        TasksDomain.activeProjects(state.projects).associateBy { it.id }
    }

    val commentCounts = remember(state.comments) { state.comments.groupingBy { it.taskId }.eachCount() }

    var selectedTaskId by remember { mutableStateOf<String?>(null) }
    var searchOpen by remember { mutableStateOf(false) }
    var searchQuery by remember { mutableStateOf("") }
    var searchOverrideProject by remember { mutableStateOf<Project?>(null) }
    var showCompleted by remember { mutableStateOf(false) }

    val collapsedSections = remember { mutableStateMapOf<String, Boolean>() }
    var inlineSectionAddId by remember { mutableStateOf<String?>(null) }
    var inlineSectionTaskTitle by remember { mutableStateOf("") }
    var sectionToDelete by remember { mutableStateOf<Section?>(null) }

    // Drag-to-reorder state across visible task groups
    var draggingTask by remember { mutableStateOf<Task?>(null) }
    var dragTranslationY by remember { mutableFloatStateOf(0f) }
    var dropTargetTaskId by remember { mutableStateOf<String?>(null) }
    var dropInsertAfter by remember { mutableStateOf(false) }
    val rowBoundsMap = remember { mutableMapOf<String, RowBounds>() }

    val searchProject = searchOverrideProject?.let { projectById[it.id] }
    val effectiveView = if (searchProject != null) "project" else view
    val activeProject = searchProject ?: liveProject

    LaunchedEffect(view, project?.id) {
        searchOverrideProject = null
        draggingTask = null
        dropTargetTaskId = null
        rowBoundsMap.clear()
    }

    if (searchOverrideProject != null) {
        BackHandler { searchOverrideProject = null }
    } else if (view == "project") {
        BackHandler { onBack() }
    }

    val headerTitle = when (effectiveView) {
        "today" -> "Hoje"
        "upcoming" -> "Em breve"
        "project" -> if (activeProject?.isInbox == true) "Caixa de Entrada" else activeProject?.name ?: "Lista"
        else -> "Tarefas"
    }
    val headerSubtitle = when {
        state.pending > 0 -> "${state.status} · ${state.pending} na fila"
        state.status != "Ao vivo" && state.status != "Sincronizando…" -> state.status
        effectiveView == "today" -> todayHeaderSubtitle
        effectiveView == "project" && activeProject?.visibility == "shared" -> "Compartilhado · ao vivo"
        else -> null
    }

    val todaySplit = remember(state.tasks, today, effectiveView) {
        if (effectiveView == "today") TasksDomain.splitTodayView(state.tasks, today) else null
    }
    val upcomingGroups = remember(state.tasks, today, effectiveView) {
        if (effectiveView == "upcoming") TasksDomain.groupUpcomingTasks(state.tasks, today) else emptyList()
    }
    val projectGroups = remember(state.tasks, state.sections, activeProject?.id, effectiveView) {
        val pid = activeProject?.id
        if (effectiveView == "project" && pid != null) {
            TasksDomain.groupProjectSections(pid, state.tasks, state.sections)
        } else {
            emptyList()
        }
    }
    val projectCompleted = remember(state.tasks, activeProject?.id, effectiveView) {
        val pid = activeProject?.id
        if (effectiveView == "project" && pid != null) {
            TasksDomain.sortTasks(
                TasksDomain.activeTasks(state.tasks).filter { it.projectId == pid && it.completedAt != null },
            )
        } else {
            emptyList()
        }
    }

    val visibleOpenTasks = remember(todaySplit, upcomingGroups, projectGroups, effectiveView) {
        when (effectiveView) {
            "today" -> (todaySplit?.overdue.orEmpty()) + (todaySplit?.dueToday.orEmpty())
            "upcoming" -> upcomingGroups.flatMap { it.tasks }
            "project" -> projectGroups.flatMap { it.tasks }
            else -> emptyList()
        }
    }
    val hasManualSort = remember(visibleOpenTasks) { TasksDomain.hasManualSort(visibleOpenTasks) }
    val isDark = MaterialTheme.colorScheme.background.red < 0.3f

    fun commitDropReorder() {
        val dragged = draggingTask ?: return
        val targetId = dropTargetTaskId
        val targetBounds = targetId?.let { rowBoundsMap[it] }
        draggingTask = null
        dragTranslationY = 0f
        dropTargetTaskId = null

        if (targetId == null || targetBounds == null || targetId == dragged.id) return

        val targetTask = targetBounds.task
        val groupTasks = when {
            effectiveView == "today" && todaySplit != null -> {
                if (todaySplit.overdue.any { it.id == targetTask.id }) todaySplit.overdue else todaySplit.dueToday
            }
            effectiveView == "upcoming" -> {
                upcomingGroups.firstOrNull { g -> g.tasks.any { it.id == targetTask.id } }?.tasks ?: listOf(targetTask)
            }
            effectiveView == "project" -> {
                projectGroups.firstOrNull { g -> g.tasks.any { it.id == targetTask.id } }?.tasks ?: listOf(targetTask)
            }
            else -> listOf(targetTask)
        }

        val groupIds = groupTasks.map { it.id }
        val reorderedIds = TasksDomain.computeReorderedIds(
            orderedIds = groupIds,
            draggedId = dragged.id,
            targetId = targetTask.id,
            insertAfter = dropInsertAfter,
        )
        val sectionChanged = effectiveView == "project" &&
            dragged.projectId == targetTask.projectId &&
            dragged.sectionId != targetTask.sectionId
        val dueDateChanged = effectiveView == "upcoming" &&
            !targetTask.dueDate.isNullOrBlank() &&
            dragged.dueDate != targetTask.dueDate

        val orderMap = reorderedIds.withIndex().associate { (idx, id) -> id to ((idx + 1) * 10) }
        val updatedTasks = mutableListOf<Task>()

        for ((id, nextOrder) in orderMap) {
            val existing = state.tasks.firstOrNull { it.id == id && it.deletedAt == null } ?: continue
            val isDragged = id == dragged.id
            if (!isDragged && existing.sortOrder == nextOrder) continue
            updatedTasks.add(
                existing.copy(
                    sortOrder = nextOrder,
                    sectionId = if (isDragged && sectionChanged) targetTask.sectionId else existing.sectionId,
                    dueDate = if (isDragged && dueDateChanged) targetTask.dueDate else existing.dueDate,
                ),
            )
        }
        if (updatedTasks.isNotEmpty()) {
            store.saveAll(emptyList(), emptyList(), updatedTasks)
        }
    }

    fun updateDropHover(dragged: Task, currentBounds: RowBounds) {
        val centerY = (currentBounds.topY + currentBounds.bottomY) / 2f + dragTranslationY
        val candidates = rowBoundsMap.values
            .filter { it.task.completedAt == null }
            .sortedBy { it.topY }
        val target = candidates.firstOrNull { centerY in it.topY..it.bottomY }
            ?: candidates.minByOrNull { kotlin.math.abs(((it.topY + it.bottomY) / 2f) - centerY) }
        if (target == null || target.task.id == dragged.id) {
            dropTargetTaskId = null
            return
        }
        val mid = (target.topY + target.bottomY) / 2f
        dropTargetTaskId = target.task.id
        dropInsertAfter = centerY > mid
    }

    fun resetManualOrder() {
        val toReset = visibleOpenTasks
            .filter { it.sortOrder > 0 }
            .map { it.copy(sortOrder = 0) }
        if (toReset.isNotEmpty()) {
            store.saveAll(emptyList(), emptyList(), toReset)
            store.message("Ordenação restaurada")
        }
    }

    fun rescheduleOverdueToToday() {
        val overdue = todaySplit?.overdue.orEmpty()
        if (overdue.isEmpty()) return
        store.saveAll(
            emptyList(),
            emptyList(),
            overdue.map { it.copy(dueDate = today) },
        )
        store.message("${overdue.size} tarefa(s) reagendada(s) para hoje")
    }

    fun moveTaskToSection(task: Task, targetSectionId: String?) {
        if (task.sectionId == targetSectionId) return
        store.save(task.copy(sectionId = targetSectionId))
    }

    val isSyncing = state.status == "Sincronizando…"

    Column(modifier = Modifier.fillMaxSize()) {
        // Header
        Surface(
            color = MaterialTheme.colorScheme.surface.copy(alpha = 0.58f),
            tonalElevation = 0.dp,
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (effectiveView == "project") {
                    IconButton(
                        onClick = {
                            if (searchOverrideProject != null) searchOverrideProject = null else onBack()
                        },
                    ) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                            contentDescription = "Voltar",
                        )
                    }
                }

                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = headerTitle,
                        style = MaterialTheme.typography.titleLarge,
                        fontWeight = FontWeight.Bold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    if (!headerSubtitle.isNullOrBlank()) {
                        Text(
                            text = headerSubtitle,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }

                if (effectiveView == "project" && activeProject != null) {
                    ProjectActions(
                        project = activeProject,
                        state = state,
                        store = store,
                        onDeleted = {
                            if (searchOverrideProject != null) searchOverrideProject = null else onBack()
                        },
                    )
                }

                IconButton(
                    onClick = {
                        searchQuery = ""
                        searchOpen = true
                    },
                ) {
                    Icon(Icons.Default.Search, contentDescription = "Buscar tarefas")
                }

                if (isSyncing) {
                    Box(
                        modifier = Modifier.size(40.dp),
                        contentAlignment = Alignment.Center,
                    ) {
                        CircularProgressIndicator(modifier = Modifier.size(20.dp), strokeWidth = 2.dp)
                    }
                } else {
                    IconButton(onClick = { store.sync() }) {
                        Icon(Icons.Default.Sync, contentDescription = "Sincronizar agora")
                    }
                }
            }
        }

        // Quick Add bar
        Box(modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp)) {
            QuickAdd(
                state = state,
                store = store,
                project = if (effectiveView == "project") activeProject else null,
                section = null,
                today = effectiveView == "today",
            )
        }

        PullToRefreshBox(
            isRefreshing = isSyncing,
            onRefresh = { store.sync() },
            modifier = Modifier.weight(1f).fillMaxWidth(),
        ) {
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 4.dp, bottom = 96.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (hasManualSort) {
                    item(key = "reset-sort") {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.End,
                        ) {
                            TextButton(onClick = { resetManualOrder() }) {
                                Text("Resetar ordenação", style = MaterialTheme.typography.labelMedium)
                            }
                        }
                    }
                }

                if (effectiveView == "today" && todaySplit != null) {
                    if (todaySplit.overdue.isNotEmpty()) {
                        item(key = "overdue-head") {
                            Row(
                                modifier = Modifier.fillMaxWidth().padding(vertical = 4.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.Warning,
                                        contentDescription = null,
                                        tint = MaterialTheme.colorScheme.error,
                                        modifier = Modifier.size(16.dp),
                                    )
                                    Text(
                                        text = "ATRASADAS · ${todaySplit.overdue.size}",
                                        style = MaterialTheme.typography.labelMedium,
                                        fontWeight = FontWeight.Bold,
                                        color = MaterialTheme.colorScheme.error,
                                    )
                                }
                                Button(
                                    onClick = { rescheduleOverdueToToday() },
                                    contentPadding = PaddingValues(horizontal = 12.dp, vertical = 4.dp),
                                    colors = ButtonDefaults.buttonColors(
                                        containerColor = MaterialTheme.colorScheme.primary,
                                        contentColor = MaterialTheme.colorScheme.onPrimary,
                                    ),
                                ) {
                                    Text("Reagendar para hoje", style = MaterialTheme.typography.labelMedium)
                                }
                            }
                        }

                        items(todaySplit.overdue, key = { "overdue_${it.id}" }) { task ->
                            TaskCardSlot(
                                task = task,
                                project = projectById[task.projectId],
                                showProjectBadge = true,
                                commentCount = commentCounts[task.id] ?: 0,
                                today = today,
                                isDark = isDark,
                                isDragging = draggingTask?.id == task.id,
                                dragOffsetY = if (draggingTask?.id == task.id) dragTranslationY else 0f,
                                dropIndicatorBefore = dropTargetTaskId == task.id && !dropInsertAfter,
                                dropIndicatorAfter = dropTargetTaskId == task.id && dropInsertAfter,
                                onBoundsChanged = { bounds -> rowBoundsMap[task.id] = bounds },
                                onToggle = { store.toggle(task) },
                                onDelete = { store.delete(task) },
                                onClick = { selectedTaskId = task.id },
                                onLabelClick = { tag ->
                                    searchQuery = "@$tag"
                                    searchOpen = true
                                },
                                onDragStart = {
                                    draggingTask = task
                                    dragTranslationY = 0f
                                },
                                onDragDelta = { dy ->
                                    dragTranslationY += dy
                                    rowBoundsMap[task.id]?.let { updateDropHover(task, it) }
                                },
                                onDragEnd = { commitDropReorder() },
                            )
                        }
                    }

                    item(key = "today-head") {
                        Text(
                            text = "HOJE · ${todaySplit.dueToday.size}",
                            style = MaterialTheme.typography.labelMedium,
                            fontWeight = FontWeight.Bold,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(top = 6.dp, bottom = 2.dp),
                        )
                    }

                    if (todaySplit.dueToday.isEmpty() && todaySplit.overdue.isEmpty()) {
                        item(key = "today-empty") {
                            EmptyTasksState("Tudo feitin por hoje!")
                        }
                    } else if (todaySplit.dueToday.isEmpty()) {
                        item(key = "today-only-overdue-empty") {
                            EmptyTasksState("Nenhuma tarefa restante para hoje.")
                        }
                    } else {
                        items(todaySplit.dueToday, key = { "today_${it.id}" }) { task ->
                            TaskCardSlot(
                                task = task,
                                project = projectById[task.projectId],
                                showProjectBadge = true,
                                commentCount = commentCounts[task.id] ?: 0,
                                today = today,
                                isDark = isDark,
                                isDragging = draggingTask?.id == task.id,
                                dragOffsetY = if (draggingTask?.id == task.id) dragTranslationY else 0f,
                                dropIndicatorBefore = dropTargetTaskId == task.id && !dropInsertAfter,
                                dropIndicatorAfter = dropTargetTaskId == task.id && dropInsertAfter,
                                onBoundsChanged = { bounds -> rowBoundsMap[task.id] = bounds },
                                onToggle = { store.toggle(task) },
                                onDelete = { store.delete(task) },
                                onClick = { selectedTaskId = task.id },
                                onLabelClick = { tag ->
                                    searchQuery = "@$tag"
                                    searchOpen = true
                                },
                                onDragStart = {
                                    draggingTask = task
                                    dragTranslationY = 0f
                                },
                                onDragDelta = { dy ->
                                    dragTranslationY += dy
                                    rowBoundsMap[task.id]?.let { updateDropHover(task, it) }
                                },
                                onDragEnd = { commitDropReorder() },
                            )
                        }
                    }

                    if (todaySplit.completedToday.isNotEmpty()) {
                        item(key = "today-completed-toggle") {
                            CompletedTogglePill(
                                count = todaySplit.completedToday.size,
                                expanded = showCompleted,
                                suffix = "hoje",
                                onClick = { showCompleted = !showCompleted },
                            )
                        }
                        if (showCompleted) {
                            items(todaySplit.completedToday, key = { "done_${it.id}" }) { task ->
                                TaskCardSlot(
                                    task = task,
                                    project = projectById[task.projectId],
                                    showProjectBadge = true,
                                    commentCount = commentCounts[task.id] ?: 0,
                                    today = today,
                                    isDark = isDark,
                                    isDragging = false,
                                    dragOffsetY = 0f,
                                    dropIndicatorBefore = false,
                                    dropIndicatorAfter = false,
                                    onBoundsChanged = {},
                                    onToggle = { store.toggle(task) },
                                    onDelete = { store.delete(task) },
                                    onClick = { selectedTaskId = task.id },
                                    onLabelClick = { tag ->
                                        searchQuery = "@$tag"
                                        searchOpen = true
                                    },
                                    onDragStart = {},
                                    onDragDelta = {},
                                    onDragEnd = {},
                                )
                            }
                        }
                    }
                } else if (effectiveView == "upcoming") {
                    if (upcomingGroups.isEmpty()) {
                        item(key = "upcoming-empty") {
                            EmptyTasksState("Nenhuma tarefa agendada nos próximos dias.")
                        }
                    } else {
                        upcomingGroups.forEach { group ->
                            item(key = "up_head_${group.date}") {
                                Text(
                                    text = TasksDomain.formatDueLabel(group.date, null, today).uppercase(),
                                    style = MaterialTheme.typography.labelMedium,
                                    fontWeight = FontWeight.Bold,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier.padding(top = 8.dp, bottom = 2.dp),
                                )
                            }
                            items(group.tasks, key = { "up_${group.date}_${it.id}" }) { task ->
                                TaskCardSlot(
                                    task = task,
                                    project = projectById[task.projectId],
                                    showProjectBadge = true,
                                    commentCount = commentCounts[task.id] ?: 0,
                                    today = today,
                                    isDark = isDark,
                                    isDragging = draggingTask?.id == task.id,
                                    dragOffsetY = if (draggingTask?.id == task.id) dragTranslationY else 0f,
                                    dropIndicatorBefore = dropTargetTaskId == task.id && !dropInsertAfter,
                                    dropIndicatorAfter = dropTargetTaskId == task.id && dropInsertAfter,
                                    onBoundsChanged = { bounds -> rowBoundsMap[task.id] = bounds },
                                    onToggle = { store.toggle(task) },
                                    onDelete = { store.delete(task) },
                                    onClick = { selectedTaskId = task.id },
                                    onLabelClick = { tag ->
                                        searchQuery = "@$tag"
                                        searchOpen = true
                                    },
                                    onDragStart = {
                                        draggingTask = task
                                        dragTranslationY = 0f
                                    },
                                    onDragDelta = { dy ->
                                        dragTranslationY += dy
                                        rowBoundsMap[task.id]?.let { updateDropHover(task, it) }
                                    },
                                    onDragEnd = { commitDropReorder() },
                                )
                            }
                        }
                    }
                } else if (effectiveView == "project" && activeProject != null) {
                    val unsectioned = projectGroups.firstOrNull { it.section == null }?.tasks.orEmpty()
                    val sectionsOnly = projectGroups.filter { it.section != null }

                    items(unsectioned, key = { "proj_unsec_${it.id}" }) { task ->
                        TaskCardSlot(
                            task = task,
                            project = activeProject,
                            showProjectBadge = false,
                            commentCount = commentCounts[task.id] ?: 0,
                            today = today,
                            isDark = isDark,
                            isDragging = draggingTask?.id == task.id,
                            dragOffsetY = if (draggingTask?.id == task.id) dragTranslationY else 0f,
                            dropIndicatorBefore = dropTargetTaskId == task.id && !dropInsertAfter,
                            dropIndicatorAfter = dropTargetTaskId == task.id && dropInsertAfter,
                            onBoundsChanged = { bounds -> rowBoundsMap[task.id] = bounds },
                            onToggle = { store.toggle(task) },
                            onDelete = { store.delete(task) },
                            onClick = { selectedTaskId = task.id },
                            onLabelClick = { tag ->
                                searchQuery = "@$tag"
                                searchOpen = true
                            },
                            onDragStart = {
                                draggingTask = task
                                dragTranslationY = 0f
                            },
                            onDragDelta = { dy ->
                                dragTranslationY += dy
                                rowBoundsMap[task.id]?.let { updateDropHover(task, it) }
                            },
                            onDragEnd = { commitDropReorder() },
                        )
                    }

                    if (draggingTask != null && draggingTask?.sectionId != null && sectionsOnly.isNotEmpty()) {
                        item(key = "drop-unsectioned") {
                            Surface(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable {
                                        draggingTask?.let { moveTaskToSection(it, null) }
                                        draggingTask = null
                                    },
                                shape = RoundedCornerShape(10.dp),
                                color = MaterialTheme.colorScheme.primary.copy(alpha = 0.1f),
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.5f)),
                            ) {
                                Text(
                                    text = "Toque para mover para Sem seção",
                                    modifier = Modifier.padding(12.dp),
                                    style = MaterialTheme.typography.labelMedium,
                                )
                            }
                        }
                    }

                    sectionsOnly.forEach { group ->
                        val sec = group.section ?: return@forEach
                        val isCollapsed = collapsedSections[sec.id] == true
                        item(key = "sec_head_${sec.id}") {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(top = 10.dp, bottom = 2.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Row(
                                    modifier = Modifier
                                        .weight(1f)
                                        .clip(RoundedCornerShape(8.dp))
                                        .clickable { collapsedSections[sec.id] = !isCollapsed }
                                        .padding(vertical = 4.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                ) {
                                    Icon(
                                        imageVector = if (isCollapsed) {
                                            Icons.AutoMirrored.Filled.KeyboardArrowRight
                                        } else {
                                            Icons.Default.KeyboardArrowDown
                                        },
                                        contentDescription = if (isCollapsed) "Expandir seção" else "Recolher seção",
                                        modifier = Modifier.size(18.dp),
                                    )
                                    Text(
                                        text = sec.name,
                                        style = MaterialTheme.typography.titleSmall,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    Surface(
                                        shape = RoundedCornerShape(999.dp),
                                        color = MaterialTheme.colorScheme.secondary.copy(alpha = 0.2f),
                                    ) {
                                        Text(
                                            text = group.tasks.size.toString(),
                                            modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp),
                                            style = MaterialTheme.typography.labelSmall,
                                            fontWeight = FontWeight.Bold,
                                        )
                                    }
                                }
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    TextButton(
                                        onClick = {
                                            collapsedSections[sec.id] = false
                                            inlineSectionAddId = sec.id
                                            inlineSectionTaskTitle = ""
                                        },
                                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp),
                                    ) {
                                        Text("+ Tarefa", style = MaterialTheme.typography.labelMedium)
                                    }
                                    IconButton(
                                        onClick = { sectionToDelete = sec },
                                        modifier = Modifier.size(32.dp),
                                    ) {
                                        Icon(
                                            imageVector = Icons.Default.Delete,
                                            contentDescription = "Excluir seção ${sec.name}",
                                            tint = MaterialTheme.colorScheme.error,
                                            modifier = Modifier.size(16.dp),
                                        )
                                    }
                                }
                            }
                        }

                        if (!isCollapsed) {
                            if (group.tasks.isEmpty() && inlineSectionAddId != sec.id) {
                                item(key = "sec_empty_${sec.id}") {
                                    Surface(
                                        modifier = Modifier.fillMaxWidth(),
                                        shape = RoundedCornerShape(10.dp),
                                        color = Color.Transparent,
                                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline.copy(alpha = 0.25f)),
                                    ) {
                                        Text(
                                            text = "Sem tarefas nesta seção",
                                            modifier = Modifier.padding(12.dp),
                                            style = MaterialTheme.typography.bodySmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                    }
                                }
                            } else {
                                items(group.tasks, key = { "sec_${sec.id}_${it.id}" }) { task ->
                                    TaskCardSlot(
                                        task = task,
                                        project = activeProject,
                                        showProjectBadge = false,
                                        commentCount = commentCounts[task.id] ?: 0,
                                        today = today,
                                        isDark = isDark,
                                        isDragging = draggingTask?.id == task.id,
                                        dragOffsetY = if (draggingTask?.id == task.id) dragTranslationY else 0f,
                                        dropIndicatorBefore = dropTargetTaskId == task.id && !dropInsertAfter,
                                        dropIndicatorAfter = dropTargetTaskId == task.id && dropInsertAfter,
                                        onBoundsChanged = { bounds -> rowBoundsMap[task.id] = bounds },
                                        onToggle = { store.toggle(task) },
                                        onDelete = { store.delete(task) },
                                        onClick = { selectedTaskId = task.id },
                                        onLabelClick = { tag ->
                                            searchQuery = "@$tag"
                                            searchOpen = true
                                        },
                                        onDragStart = {
                                            draggingTask = task
                                            dragTranslationY = 0f
                                        },
                                        onDragDelta = { dy ->
                                            dragTranslationY += dy
                                            rowBoundsMap[task.id]?.let { updateDropHover(task, it) }
                                        },
                                        onDragEnd = { commitDropReorder() },
                                    )
                                }
                            }

                            if (inlineSectionAddId == sec.id) {
                                item(key = "sec_inline_${sec.id}") {
                                    InlineSectionQuickAdd(
                                        section = sec,
                                        project = activeProject,
                                        state = state,
                                        store = store,
                                        value = inlineSectionTaskTitle,
                                        onValueChange = { inlineSectionTaskTitle = it },
                                        onDone = {
                                            inlineSectionTaskTitle = ""
                                            inlineSectionAddId = null
                                        },
                                    )
                                }
                            }
                        }
                    }

                    if (visibleOpenTasks.isEmpty() && sectionsOnly.isEmpty() && projectCompleted.isEmpty()) {
                        item(key = "proj-empty") {
                            EmptyTasksState("Lista vazia. Adicione a primeira tarefa acima.")
                        }
                    }

                    if (projectCompleted.isNotEmpty()) {
                        item(key = "proj-completed-toggle") {
                            CompletedTogglePill(
                                count = projectCompleted.size,
                                expanded = showCompleted,
                                suffix = null,
                                onClick = { showCompleted = !showCompleted },
                            )
                        }
                        if (showCompleted) {
                            items(projectCompleted, key = { "proj_done_${it.id}" }) { task ->
                                TaskCardSlot(
                                    task = task,
                                    project = activeProject,
                                    showProjectBadge = false,
                                    commentCount = commentCounts[task.id] ?: 0,
                                    today = today,
                                    isDark = isDark,
                                    isDragging = false,
                                    dragOffsetY = 0f,
                                    dropIndicatorBefore = false,
                                    dropIndicatorAfter = false,
                                    onBoundsChanged = {},
                                    onToggle = { store.toggle(task) },
                                    onDelete = { store.delete(task) },
                                    onClick = { selectedTaskId = task.id },
                                    onLabelClick = { tag ->
                                        searchQuery = "@$tag"
                                        searchOpen = true
                                    },
                                    onDragStart = {},
                                    onDragDelta = {},
                                    onDragEnd = {},
                                )
                            }
                        }
                    }

                    item(key = "new-section-row") {
                        NewSectionRow(project = activeProject, state = state, store = store)
                    }
                }
            }
        }
    }

    val editingTask = selectedTaskId?.let { id ->
        state.tasks.firstOrNull { it.id == id && it.deletedAt == null }
    }
    if (editingTask != null) {
        TaskEditor(
            task = editingTask,
            state = state,
            store = store,
            onDismiss = { selectedTaskId = null },
        )
    }

    if (searchOpen) {
        SearchSheetDialog(
            query = searchQuery,
            onQueryChange = { searchQuery = it },
            state = state,
            onOpenProject = { proj ->
                searchOpen = false
                searchOverrideProject = proj
            },
            onOpenTask = { task, proj ->
                searchOpen = false
                if (proj != null && effectiveView != "project") {
                    searchOverrideProject = proj
                }
                selectedTaskId = task.id
            },
            onDismiss = { searchOpen = false },
        )
    }

    val pendingDeleteSection = sectionToDelete
    if (pendingDeleteSection != null) {
        AlertDialog(
            onDismissRequest = { sectionToDelete = null },
            title = { Text("Excluir seção") },
            text = { Text("Excluir a seção \"${pendingDeleteSection.name}\"? As tarefas continuarão na lista.") },
            confirmButton = {
                Button(
                    onClick = {
                        store.delete(pendingDeleteSection)
                        sectionToDelete = null
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.error),
                ) {
                    Text("Excluir")
                }
            },
            dismissButton = {
                TextButton(onClick = { sectionToDelete = null }) {
                    Text("Cancelar")
                }
            },
        )
    }
}

@Composable
private fun InlineSectionQuickAdd(
    section: Section,
    project: Project,
    state: Workspace,
    store: Store,
    value: String,
    onValueChange: (String) -> Unit,
    onDone: () -> Unit,
) {
    val todayDate = LocalDate.now()

    fun submit() {
        val raw = value.trim()
        if (raw.isEmpty()) return
        val parsed = parseQuickAdd(raw, state.projects, state.sections, todayDate)
        val cleanTitle = parsed.title.trim().ifEmpty { raw }
        val targetProjectId = parsed.projectId ?: project.id
        val targetSectionId = if (parsed.projectId == null) section.id else parsed.sectionId
        store.save(
            Task(
                projectId = targetProjectId,
                sectionId = targetSectionId,
                title = cleanTitle,
                priority = parsed.priority.coerceIn(1, 4),
                labels = parsed.labels,
                dueDate = parsed.dueDate,
                dueTime = parsed.dueTime,
                recurrence = parsed.recurrence,
                sortOrder = TasksDomain.nextSortOrder(state.tasks),
            ),
        )
        onDone()
    }

    Surface(
        shape = RoundedCornerShape(12.dp),
        color = MaterialTheme.colorScheme.surfaceVariant,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.5f)),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            OutlinedTextField(
                value = value,
                onValueChange = onValueChange,
                placeholder = { Text("Nova tarefa em ${section.name}…") },
                singleLine = true,
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                keyboardActions = KeyboardActions(onDone = { submit() }),
                modifier = Modifier.weight(1f),
            )
            Button(
                onClick = { submit() },
                enabled = value.trim().isNotEmpty(),
                contentPadding = PaddingValues(horizontal = 12.dp, vertical = 8.dp),
            ) {
                Text("Salvar")
            }
            IconButton(onClick = onDone) {
                Icon(Icons.Default.Close, contentDescription = "Cancelar")
            }
        }
    }
}

/** A quiet "+ Nova seção" action that becomes a name field when tapped. */
@Composable
private fun NewSectionRow(project: Project, state: Workspace, store: Store) {
    var editing by rememberSaveable(project.id) { mutableStateOf(false) }
    var name by rememberSaveable(project.id) { mutableStateOf("") }
    val colors = MaterialTheme.colorScheme

    fun close() {
        editing = false
        name = ""
    }

    fun submit() {
        val clean = name.trim()
        if (clean.isEmpty()) return
        val order = (state.sections.filter { it.projectId == project.id && it.deletedAt == null }
            .maxOfOrNull { it.sortOrder } ?: -1) + 1
        store.save(Section(projectId = project.id, name = clean, sortOrder = order))
        close()
    }

    if (!editing) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(top = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            TextButton(
                onClick = { editing = true },
                contentPadding = PaddingValues(horizontal = 8.dp, vertical = 8.dp),
            ) {
                Icon(Icons.Default.Add, contentDescription = null, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(6.dp))
                Text("Nova seção", style = MaterialTheme.typography.labelLarge)
            }
            HorizontalDivider(modifier = Modifier.weight(1f), color = colors.outline.copy(alpha = 0.25f))
        }
        return
    }

    val focus = remember { FocusRequester() }
    LaunchedEffect(Unit) { focus.requestFocus() }
    BackHandler { close() }
    Surface(
        modifier = Modifier.fillMaxWidth().padding(top = 6.dp),
        shape = RoundedCornerShape(12.dp),
        color = colors.surfaceVariant,
        border = BorderStroke(1.dp, colors.primary.copy(alpha = 0.5f)),
    ) {
        Row(
            modifier = Modifier.padding(start = 14.dp, end = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            BasicTextField(
                value = name,
                onValueChange = { name = it },
                singleLine = true,
                textStyle = MaterialTheme.typography.bodyLarge.copy(color = colors.onSurface),
                cursorBrush = SolidColor(colors.primary),
                keyboardOptions = KeyboardOptions(
                    capitalization = KeyboardCapitalization.Sentences,
                    imeAction = ImeAction.Done,
                ),
                keyboardActions = KeyboardActions(onDone = { submit() }),
                modifier = Modifier.weight(1f).padding(vertical = 14.dp).focusRequester(focus)
                    .semantics { contentDescription = "Nome da seção" },
                decorationBox = { field ->
                    Box {
                        if (name.isEmpty()) {
                            Text("Nome da seção", color = colors.onSurfaceVariant, style = MaterialTheme.typography.bodyLarge)
                        }
                        field()
                    }
                },
            )
            IconButton(onClick = { close() }) {
                Icon(Icons.Default.Close, contentDescription = "Cancelar", modifier = Modifier.size(18.dp))
            }
            TextButton(onClick = { submit() }, enabled = name.isNotBlank()) {
                Text("Criar")
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TaskCardSlot(
    task: Task,
    project: Project?,
    showProjectBadge: Boolean,
    commentCount: Int,
    today: String,
    isDark: Boolean,
    isDragging: Boolean,
    dragOffsetY: Float,
    dropIndicatorBefore: Boolean,
    dropIndicatorAfter: Boolean,
    onBoundsChanged: (RowBounds) -> Unit,
    onToggle: () -> Unit,
    onDelete: () -> Unit,
    onClick: () -> Unit,
    onLabelClick: (String) -> Unit,
    onDragStart: () -> Unit,
    onDragDelta: (Float) -> Unit,
    onDragEnd: () -> Unit,
) {
    val isDone = task.completedAt != null
    val dismissState = rememberSwipeToDismissBoxState(
        confirmValueChange = { value ->
            when (value) {
                SwipeToDismissBoxValue.StartToEnd -> {
                    onToggle()
                    false
                }
                SwipeToDismissBoxValue.EndToStart -> {
                    onDelete()
                    true
                }
                SwipeToDismissBoxValue.Settled -> false
            }
        },
    )

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .zIndex(if (isDragging) 10f else 0f)
            .onGloballyPositioned { coords ->
                val y = coords.positionInWindow().y
                onBoundsChanged(RowBounds(task, y, y + coords.size.height.toFloat()))
            },
    ) {
        if (dropIndicatorBefore) {
            DropLineIndicator()
        }

        SwipeToDismissBox(
            state = dismissState,
            enableDismissFromStartToEnd = !isDragging,
            enableDismissFromEndToStart = !isDragging,
            backgroundContent = {
                val direction = dismissState.dismissDirection
                val bgColor = when (direction) {
                    SwipeToDismissBoxValue.StartToEnd -> MaterialTheme.colorScheme.tertiary.copy(alpha = 0.25f)
                    SwipeToDismissBoxValue.EndToStart -> MaterialTheme.colorScheme.error.copy(alpha = 0.25f)
                    SwipeToDismissBoxValue.Settled -> Color.Transparent
                }
                Row(
                    modifier = Modifier
                        .fillMaxSize()
                        .clip(RoundedCornerShape(12.dp))
                        .background(bgColor)
                        .padding(horizontal = 16.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = if (direction == SwipeToDismissBoxValue.StartToEnd) {
                        Arrangement.Start
                    } else {
                        Arrangement.End
                    },
                ) {
                    if (direction == SwipeToDismissBoxValue.StartToEnd) {
                        Icon(
                            imageVector = Icons.Default.Check,
                            contentDescription = "Concluir",
                            tint = MaterialTheme.colorScheme.tertiary,
                        )
                    } else if (direction == SwipeToDismissBoxValue.EndToStart) {
                        Icon(
                            imageVector = Icons.Default.Delete,
                            contentDescription = "Excluir",
                            tint = MaterialTheme.colorScheme.error,
                        )
                    }
                }
            },
            content = {
                TaskCardContent(
                    task = task,
                    project = project,
                    showProjectBadge = showProjectBadge,
                    commentCount = commentCount,
                    today = today,
                    isDark = isDark,
                    isDragging = isDragging,
                    dragOffsetY = dragOffsetY,
                    onToggle = onToggle,
                    onClick = onClick,
                    onLabelClick = onLabelClick,
                    onDragStart = onDragStart,
                    onDragDelta = onDragDelta,
                    onDragEnd = onDragEnd,
                )
            },
        )

        if (dropIndicatorAfter) {
            DropLineIndicator()
        }
    }
}

@Composable
private fun DropLineIndicator() {
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 3.dp, horizontal = 6.dp)
            .height(3.dp)
            .clip(RoundedCornerShape(999.dp))
            .background(MaterialTheme.colorScheme.primary),
    )
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TaskCardContent(
    task: Task,
    project: Project?,
    showProjectBadge: Boolean,
    commentCount: Int,
    today: String,
    isDark: Boolean,
    isDragging: Boolean,
    dragOffsetY: Float,
    onToggle: () -> Unit,
    onClick: () -> Unit,
    onLabelClick: (String) -> Unit,
    onDragStart: () -> Unit,
    onDragDelta: (Float) -> Unit,
    onDragEnd: () -> Unit,
) {
    val isDone = task.completedAt != null
    val overdue = TasksDomain.isOverdue(task, today)
    val dueToday = TasksDomain.isDueToday(task, today)
    val dueLabel = TasksDomain.formatDueLabel(task.dueDate, task.dueTime, today)
    val recText = task.recurrence?.let { recurrenceLabel(it) }.orEmpty()
    val prioColor = priorityColor(task.priority.coerceIn(1, 4), isDark)

    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .graphicsLayer {
                translationY = dragOffsetY
                if (isDragging) {
                    scaleX = 1.02f
                    scaleY = 1.02f
                }
            }
            .alpha(if (isDone) 0.66f else 1f)
            .clip(RoundedCornerShape(12.dp))
            .clickable(onClick = onClick),
        shape = RoundedCornerShape(12.dp),
        color = MaterialTheme.colorScheme.surfaceVariant,
        border = BorderStroke(
            width = if (isDragging) 1.5.dp else 1.dp,
            color = if (isDragging) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline.copy(alpha = 0.18f),
        ),
    ) {
        Column {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    // The code line takes the place of the bottom padding.
                    .padding(start = 12.dp, end = 12.dp, top = 12.dp, bottom = if (task.code == null) 12.dp else 1.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                if (!isDone) {
                    Icon(
                        imageVector = Icons.Default.DragIndicator,
                        contentDescription = "Arrastar para reordenar",
                        tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.55f),
                        modifier = Modifier
                            .size(20.dp)
                            .pointerInput(task.id) {
                                detectDragGesturesAfterLongPress(
                                    onDragStart = { onDragStart() },
                                    onDragEnd = { onDragEnd() },
                                    onDragCancel = { onDragEnd() },
                                    onDrag = { change, dragAmount ->
                                        change.consume()
                                        onDragDelta(dragAmount.y)
                                    },
                                )
                            },
                    )
                }

                // Priority / completion checkbox
                Box(
                    modifier = Modifier
                        .size(22.dp)
                        .clip(RoundedCornerShape(6.dp))
                        .background(if (isDone) MaterialTheme.colorScheme.tertiary else Color.Transparent)
                        .border(
                            width = 2.dp,
                            color = when {
                                isDone -> MaterialTheme.colorScheme.tertiary
                                overdue -> MaterialTheme.colorScheme.error
                                else -> prioColor
                            },
                            shape = RoundedCornerShape(6.dp),
                        )
                        .semantics {
                            contentDescription = if (isDone) "Reabrir tarefa ${task.title}" else "Concluir tarefa ${task.title}"
                        }
                        .clickable(onClick = onToggle),
                    contentAlignment = Alignment.Center,
                ) {
                    if (isDone) {
                        Icon(
                            imageVector = Icons.Default.Check,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.onTertiary,
                            modifier = Modifier.size(14.dp),
                        )
                    }
                }

                Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text(
                        text = task.title,
                        style = MaterialTheme.typography.bodyLarge,
                        fontWeight = FontWeight.Medium,
                        textDecoration = if (isDone) TextDecoration.LineThrough else TextDecoration.None,
                        color = if (isDone) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.onSurface,
                    )

                    val hasMeta = task.priority in 1..3 ||
                        dueLabel.isNotEmpty() ||
                        !task.deadlineDate.isNullOrBlank() ||
                        task.description.isNotBlank() ||
                        recText.isNotEmpty() ||
                        task.labels.isNotEmpty() ||
                        commentCount > 0

                    if (hasMeta) {
                        FlowRow(
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            if (task.priority in 1..3) {
                                Surface(
                                    shape = RoundedCornerShape(5.dp),
                                    color = prioColor.copy(alpha = 0.2f),
                                ) {
                                    Text(
                                        text = "P${task.priority}",
                                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 1.dp),
                                        style = MaterialTheme.typography.labelSmall,
                                        fontWeight = FontWeight.Bold,
                                        color = prioColor,
                                    )
                                }
                            }

                            if (dueLabel.isNotEmpty()) {
                                Text(
                                    text = dueLabel,
                                    style = MaterialTheme.typography.labelSmall,
                                    fontWeight = if (overdue || dueToday) FontWeight.SemiBold else FontWeight.Normal,
                                    color = when {
                                        overdue -> MaterialTheme.colorScheme.error
                                        dueToday -> MaterialTheme.colorScheme.tertiary
                                        else -> MaterialTheme.colorScheme.onSurfaceVariant
                                    },
                                )
                            }

                            if (!task.deadlineDate.isNullOrBlank()) {
                                val deadlineOverdue = task.deadlineDate < today && !isDone
                                Text(
                                    text = "🎯 ${TasksDomain.formatDueLabel(task.deadlineDate, null, today)}",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = if (deadlineOverdue) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }

                            if (task.description.isNotBlank()) {
                                Text(
                                    text = "📝",
                                    style = MaterialTheme.typography.labelSmall,
                                )
                            }

                            if (recText.isNotEmpty()) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(2.dp),
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.Repeat,
                                        contentDescription = null,
                                        modifier = Modifier.size(12.dp),
                                        tint = MaterialTheme.colorScheme.secondary,
                                    )
                                    Text(
                                        text = recText,
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.secondary,
                                    )
                                }
                            }

                            if (commentCount > 0) {
                                Text(
                                    text = if (commentCount == 1) "1 comentário" else "$commentCount comentários",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }

                            task.labels.forEach { tag ->
                                Surface(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(5.dp))
                                        .clickable { onLabelClick(tag) },
                                    shape = RoundedCornerShape(5.dp),
                                    color = MaterialTheme.colorScheme.secondary.copy(alpha = 0.16f),
                                ) {
                                    Text(
                                        text = "@$tag",
                                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 1.dp),
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.secondary,
                                    )
                                }
                            }
                        }
                    }
                }

                if (showProjectBadge && project != null && !project.isInbox) {
                    Surface(
                        shape = RoundedCornerShape(6.dp),
                        color = MaterialTheme.colorScheme.surface.copy(alpha = 0.5f),
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp),
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(7.dp)
                                    .clip(CircleShape)
                                    .background(parseHexColor(project.color)),
                            )
                            Text(
                                text = project.name,
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                }
            }
            task.code?.let {
                Text(
                    text = it,
                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 9.sp, lineHeight = 11.sp),
                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f),
                    maxLines = 1,
                    softWrap = false,
                    modifier = Modifier.align(Alignment.End).padding(end = 10.dp, bottom = 1.dp),
                )
            }
        }
    }
}

@Composable
private fun CompletedTogglePill(
    count: Int,
    expanded: Boolean,
    suffix: String?,
    onClick: () -> Unit,
) {
    Spacer(Modifier.height(4.dp))
    OutlinedButton(
        onClick = onClick,
        shape = RoundedCornerShape(999.dp),
        contentPadding = PaddingValues(horizontal = 14.dp, vertical = 6.dp),
    ) {
        val action = if (expanded) "Ocultar" else "Mostrar"
        val completed = if (count == 1) "concluída" else "concluídas"
        val label = "✓ $action $count $completed" + (suffix?.let { " $it" } ?: "")
        Text(label, style = MaterialTheme.typography.labelMedium)
    }
}

@Composable
private fun EmptyTasksState(message: String) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 44.dp, horizontal = 20.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Icon(
            imageVector = Icons.Default.CheckCircle,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.tertiary,
            modifier = Modifier.size(40.dp),
        )
        Text(
            text = message,
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.SemiBold,
            color = MaterialTheme.colorScheme.onSurface,
        )
    }
}

@Composable
private fun SearchSheetDialog(
    query: String,
    onQueryChange: (String) -> Unit,
    state: Workspace,
    onOpenProject: (Project) -> Unit,
    onOpenTask: (Task, Project?) -> Unit,
    onDismiss: () -> Unit,
) {
    val results = remember(query, state.projects, state.sections, state.tasks) {
        TasksDomain.searchLocalData(query, state.projects, state.sections, state.tasks)
    }

    FeitinSheet(
        title = "Buscar",
        onDismiss = onDismiss,
    ) {
        OutlinedTextField(
            value = query,
            onValueChange = onQueryChange,
            placeholder = { Text("Buscar tarefas, listas, @etiqueta ou p1..p4…") },
            leadingIcon = { Icon(Icons.Default.Search, contentDescription = null) },
            trailingIcon = {
                if (query.isNotEmpty()) {
                    IconButton(onClick = { onQueryChange("") }) {
                        Icon(Icons.Default.Close, contentDescription = "Limpar busca")
                    }
                }
            },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )

        Spacer(Modifier.height(12.dp))

        if (query.trim().isEmpty()) {
            Text(
                text = "Busca offline instantânea em tarefas abertas e concluídas, descrições, listas e seções. Filtre com p1–p4 ou @etiqueta.",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        } else if (results.projects.isEmpty() && results.sections.isEmpty() && results.tasks.isEmpty()) {
            Text(
                text = "Nenhum resultado para \"${query.trim()}\".",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        } else {
            if (results.projects.isNotEmpty()) {
                Text(
                    text = "LISTAS",
                    style = MaterialTheme.typography.labelSmall,
                    fontWeight = FontWeight.Bold,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(bottom = 4.dp),
                )
                results.projects.forEach { proj ->
                    Surface(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = 2.dp)
                            .clip(RoundedCornerShape(8.dp))
                            .clickable { onOpenProject(proj) },
                        shape = RoundedCornerShape(8.dp),
                        color = MaterialTheme.colorScheme.surfaceVariant,
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(9.dp)
                                    .clip(CircleShape)
                                    .background(parseHexColor(proj.color)),
                            )
                            Text(proj.name, style = MaterialTheme.typography.bodyMedium)
                        }
                    }
                }
                Spacer(Modifier.height(10.dp))
            }

            if (results.sections.isNotEmpty()) {
                Text(
                    text = "SEÇÕES",
                    style = MaterialTheme.typography.labelSmall,
                    fontWeight = FontWeight.Bold,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(bottom = 4.dp),
                )
                results.sections.forEach { (sec, proj) ->
                    Surface(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = 2.dp)
                            .clip(RoundedCornerShape(8.dp))
                            .clickable { onOpenProject(proj) },
                        shape = RoundedCornerShape(8.dp),
                        color = MaterialTheme.colorScheme.surfaceVariant,
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Text(sec.name, style = MaterialTheme.typography.bodyMedium)
                            Text(
                                proj.name,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
                Spacer(Modifier.height(10.dp))
            }

            if (results.tasks.isNotEmpty()) {
                Text(
                    text = "TAREFAS (${results.tasks.size})",
                    style = MaterialTheme.typography.labelSmall,
                    fontWeight = FontWeight.Bold,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(bottom = 4.dp),
                )
                results.tasks.forEach { hit ->
                    val isDone = hit.task.completedAt != null
                    Surface(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = 2.dp)
                            .alpha(if (isDone) 0.65f else 1f)
                            .clip(RoundedCornerShape(8.dp))
                            .clickable { onOpenTask(hit.task, hit.project) },
                        shape = RoundedCornerShape(8.dp),
                        color = MaterialTheme.colorScheme.surfaceVariant,
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                ) {
                                    if (hit.task.priority in 1..3) {
                                        val isDark = MaterialTheme.colorScheme.background.red < 0.3f
                                        val pColor = priorityColor(hit.task.priority, isDark)
                                        Surface(
                                            shape = RoundedCornerShape(5.dp),
                                            color = pColor.copy(alpha = 0.2f),
                                        ) {
                                            Text(
                                                text = "P${hit.task.priority}",
                                                modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.dp),
                                                style = MaterialTheme.typography.labelSmall,
                                                fontWeight = FontWeight.Bold,
                                                color = pColor,
                                            )
                                        }
                                    }
                                    Text(
                                        text = hit.task.title,
                                        style = MaterialTheme.typography.bodyMedium,
                                        textDecoration = if (isDone) TextDecoration.LineThrough else TextDecoration.None,
                                    )
                                }
                                if (!hit.task.dueDate.isNullOrBlank()) {
                                    Text(
                                        text = TasksDomain.formatDueLabel(hit.task.dueDate, hit.task.dueTime),
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                            }
                            Spacer(Modifier.width(8.dp))
                            Text(
                                text = if (isDone) "Concluída" else hit.project?.name.orEmpty(),
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }
        }
    }
}
