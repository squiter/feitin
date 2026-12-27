package app.feitin

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.CalendarToday
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Group
import androidx.compose.material.icons.rounded.Repeat
import androidx.compose.material.icons.rounded.Tag
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.time.LocalDate
import java.time.LocalTime
import java.time.temporal.ChronoUnit
import java.util.Locale

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun QuickAdd(
    state: Workspace,
    store: Store,
    project: Project? = null,
    section: Section? = null,
    today: Boolean = false,
) {
    var textFieldValue by remember { mutableStateOf(TextFieldValue("")) }
    var ignore by remember { mutableStateOf(QuickAddIgnore()) }
    var hashMenuDismissed by remember { mutableStateOf(false) }

    val currentDate = LocalDate.now()
    val parsed = remember(textFieldValue.text, state.projects, state.sections, ignore, currentDate) {
        parseQuickAdd(
            input = textFieldValue.text,
            projects = state.projects,
            sections = state.sections,
            today = currentDate,
            nowTime = LocalTime.now(),
            ignore = ignore,
        )
    }

    val activeTrigger = remember(textFieldValue, hashMenuDismissed) {
        if (hashMenuDismissed) null else findActiveHashTrigger(textFieldValue.text, textFieldValue.selection.start)
    }
    val hashSuggestions = remember(activeTrigger, state.projects, state.sections) {
        activeTrigger?.let { getHashSuggestions(it.query, state.projects, state.sections) } ?: emptyList()
    }

    val colorScheme = MaterialTheme.colorScheme
    val isDark = colorScheme.surface.luminance() < 0.5f
    val cyanColor = if (isDark) Color(0xFF9EFFFF) else Color(0xFF0B7A8C)
    val amberColor = if (isDark) Color(0xFFFF9D00) else Color(0xFFC2410C)

    val resolvedProject = remember(parsed.projectId, state.projects) {
        parsed.projectId?.let { id -> state.projects.firstOrNull { it.id == id && it.deletedAt == null } }
    }
    val resolvedSection = remember(parsed.sectionId, state.sections) {
        parsed.sectionId?.let { id -> state.sections.firstOrNull { it.id == id && it.deletedAt == null } }
    }

    val placeholder = remember(project, section, today) {
        when {
            project != null && section != null -> "Adicionar em ${project.name} / ${section.name}…"
            project?.isInbox == true -> "Adicionar na Caixa de Entrada…"
            project != null -> "Adicionar em ${project.name}…"
            today -> "Adicionar em Hoje…"
            else -> "Adicionar tarefa…"
        }
    }

    fun applySuggestion(suggestion: QuickAddHashSuggestion) {
        val trigger = activeTrigger ?: return
        val raw = textFieldValue.text
        val before = raw.substring(0, trigger.start)
        val after = raw.substring(trigger.end).trimStart()
        val inserted = "${suggestion.insertText} "
        val nextText = "$before$inserted$after"
        val nextCaret = before.length + inserted.length
        textFieldValue = TextFieldValue(text = nextText, selection = TextRange(nextCaret))
        hashMenuDismissed = true
        ignore = ignore.copy(project = false)
    }

    fun submit() {
        val raw = textFieldValue.text
        if (raw.isBlank()) return
        val submitDate = LocalDate.now()
        val finalParsed = parseQuickAdd(
            input = raw,
            projects = state.projects,
            sections = state.sections,
            today = submitDate,
            nowTime = LocalTime.now(),
            ignore = ignore,
        )
        if (finalParsed.title.isBlank()) return

        val targetProjectId = finalParsed.projectId
            ?: project?.id
            ?: state.projects.firstOrNull { it.deletedAt == null && it.isInbox }?.id

        if (targetProjectId == null) {
            store.message("Nenhuma lista disponível para criar a tarefa.")
            return
        }

        val targetSectionId = finalParsed.sectionId
            ?: if (finalParsed.projectId == null || finalParsed.projectId == project?.id) {
                section?.id
            } else {
                null
            }

        val targetDueDate = finalParsed.dueDate ?: if (today) submitDate.toString() else null

        store.save(
            Task(
                id = newId(),
                projectId = targetProjectId,
                title = finalParsed.title,
                sectionId = targetSectionId,
                description = "",
                priority = finalParsed.priority,
                labels = finalParsed.labels,
                dueDate = targetDueDate,
                dueTime = finalParsed.dueTime,
                deadlineDate = null,
                recurrence = finalParsed.recurrence,
                completedAt = null,
                sortOrder = 0,
                deletedAt = null,
            ),
        )

        textFieldValue = TextFieldValue("")
        ignore = QuickAddIgnore()
        hashMenuDismissed = false
    }

    val hasChips = textFieldValue.text.isNotBlank() && (
        parsed.priority in 1..3 ||
            parsed.labels.isNotEmpty() ||
            parsed.dueDate != null ||
            parsed.recurrence != null ||
            resolvedProject != null
        )

    Column(
        modifier = Modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Surface(
            modifier = Modifier.fillMaxWidth(),
            shape = RoundedCornerShape(14.dp),
            color = colorScheme.surfaceVariant.copy(alpha = 0.94f),
            border = BorderStroke(1.5.dp, colorScheme.primary.copy(alpha = 0.55f)),
            shadowElevation = 6.dp,
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 12.dp, vertical = 10.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Icon(
                        imageVector = Icons.Rounded.Add,
                        contentDescription = null,
                        tint = colorScheme.primary,
                        modifier = Modifier.size(22.dp),
                    )

                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .defaultMinSize(minHeight = 28.dp),
                        contentAlignment = Alignment.CenterStart,
                    ) {
                        if (textFieldValue.text.isEmpty()) {
                            Text(
                                text = placeholder,
                                style = MaterialTheme.typography.bodyMedium,
                                color = colorScheme.onSurfaceVariant.copy(alpha = 0.72f),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        BasicTextField(
                            value = textFieldValue,
                            onValueChange = { next ->
                                val textChanged = next.text != textFieldValue.text
                                textFieldValue = next
                                if (textChanged) {
                                    hashMenuDismissed = false
                                    if (next.text.isBlank()) {
                                        ignore = QuickAddIgnore()
                                    }
                                }
                            },
                            modifier = Modifier
                                .fillMaxWidth()
                                .semantics { contentDescription = "Adicionar tarefa" },
                            textStyle = TextStyle(
                                color = colorScheme.onSurface,
                                fontSize = 15.sp,
                                lineHeight = 20.sp,
                            ),
                            singleLine = true,
                            cursorBrush = SolidColor(colorScheme.primary),
                            keyboardOptions = KeyboardOptions(
                                capitalization = KeyboardCapitalization.Sentences,
                                imeAction = ImeAction.Done,
                            ),
                            keyboardActions = KeyboardActions(onDone = { submit() }),
                        )
                    }

                    AnimatedVisibility(visible = textFieldValue.text.isNotBlank()) {
                        TextButton(
                            onClick = { submit() },
                            shape = RoundedCornerShape(8.dp),
                            colors = ButtonDefaults.textButtonColors(
                                containerColor = colorScheme.primary,
                                contentColor = colorScheme.onPrimary,
                            ),
                            contentPadding = PaddingValues(horizontal = 12.dp, vertical = 6.dp),
                            modifier = Modifier.defaultMinSize(minHeight = 32.dp),
                        ) {
                            Text(
                                text = "Adicionar",
                                style = MaterialTheme.typography.labelMedium,
                                fontWeight = FontWeight.Bold,
                            )
                        }
                    }
                }

                AnimatedVisibility(
                    visible = hasChips,
                    enter = fadeIn() + expandVertically(),
                    exit = fadeOut() + shrinkVertically(),
                ) {
                    FlowRow(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(start = 30.dp),
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        if (parsed.priority in 1..3) {
                            val prioColor = when (parsed.priority) {
                                1 -> colorScheme.error
                                2 -> amberColor
                                else -> cyanColor
                            }
                            QuickAddChip(
                                label = "P${parsed.priority}",
                                tint = prioColor,
                                dismissDescription = "Manter prioridade como texto",
                                onDismiss = { ignore = ignore.copy(priority = true) },
                            )
                        }

                        if (parsed.labels.isNotEmpty()) {
                            QuickAddChip(
                                label = parsed.labels.joinToString(" ") { "@$it" },
                                tint = colorScheme.secondary,
                                dismissDescription = "Manter etiquetas como texto",
                                onDismiss = { ignore = ignore.copy(labels = true) },
                            )
                        }

                        parsed.dueDate?.let { due ->
                            QuickAddChip(
                                icon = Icons.Rounded.CalendarToday,
                                label = formatQuickDueLabel(due, parsed.dueTime, currentDate),
                                tint = cyanColor,
                                dismissDescription = "Ignorar data",
                                onDismiss = { ignore = ignore.copy(date = true) },
                            )
                        }

                        parsed.recurrence?.let { rec ->
                            QuickAddChip(
                                icon = Icons.Rounded.Repeat,
                                label = recurrenceLabel(rec),
                                tint = colorScheme.secondary,
                                dismissDescription = "Ignorar recorrência",
                                onDismiss = { ignore = ignore.copy(recurrence = true) },
                            )
                        }

                        resolvedProject?.let { proj ->
                            val labelText = buildString {
                                append('#')
                                append(proj.name)
                                if (resolvedSection != null) {
                                    append('/')
                                    append(resolvedSection.name)
                                }
                            }
                            QuickAddChip(
                                icon = Icons.Rounded.Tag,
                                label = labelText,
                                tint = colorScheme.primary,
                                dismissDescription = "Ignorar lista",
                                onDismiss = { ignore = ignore.copy(project = true) },
                            )
                        }
                    }
                }
            }
        }

        AnimatedVisibility(
            visible = hashSuggestions.isNotEmpty(),
            enter = fadeIn() + expandVertically(),
            exit = fadeOut() + shrinkVertically(),
        ) {
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(12.dp),
                color = colorScheme.surfaceVariant,
                border = BorderStroke(1.dp, colorScheme.outline.copy(alpha = 0.4f)),
                shadowElevation = 10.dp,
            ) {
                Column(modifier = Modifier.fillMaxWidth()) {
                    hashSuggestions.forEachIndexed { index, suggestion ->
                        val dotColor = remember(suggestion.projectColor, colorScheme.secondary) {
                            parseHexColorSafe(suggestion.projectColor, colorScheme.secondary)
                        }
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable(
                                    role = Role.Button,
                                    onClickLabel = "Selecionar ${suggestion.projectName}",
                                    onClick = { applySuggestion(suggestion) },
                                )
                                .padding(horizontal = 14.dp, vertical = 11.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(10.dp)
                                    .clip(CircleShape)
                                    .background(dotColor),
                            )
                            Text(
                                text = buildAnnotatedString {
                                    withStyle(SpanStyle(fontWeight = FontWeight.SemiBold, color = colorScheme.onSurface)) {
                                        append(suggestion.projectName)
                                    }
                                    if (suggestion.sectionName != null) {
                                        withStyle(SpanStyle(fontWeight = FontWeight.Normal, color = colorScheme.onSurfaceVariant)) {
                                            append(" / ${suggestion.sectionName}")
                                        }
                                    }
                                },
                                style = MaterialTheme.typography.bodyMedium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f),
                            )
                            if (suggestion.isShared) {
                                Icon(
                                    imageVector = Icons.Rounded.Group,
                                    contentDescription = "Lista compartilhada",
                                    tint = colorScheme.onSurfaceVariant,
                                    modifier = Modifier.size(16.dp),
                                )
                            }
                        }
                        if (index < hashSuggestions.lastIndex) {
                            HorizontalDivider(color = colorScheme.outline.copy(alpha = 0.18f))
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun QuickAddChip(
    label: String,
    tint: Color,
    dismissDescription: String,
    onDismiss: () -> Unit,
    icon: ImageVector? = null,
) {
    Surface(
        shape = RoundedCornerShape(7.dp),
        color = tint.copy(alpha = 0.18f),
        border = BorderStroke(0.5.dp, tint.copy(alpha = 0.35f)),
    ) {
        Row(
            modifier = Modifier.padding(start = 8.dp, end = 4.dp, top = 4.dp, bottom = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            if (icon != null) {
                Icon(
                    imageVector = icon,
                    contentDescription = null,
                    tint = tint,
                    modifier = Modifier.size(12.dp),
                )
            }
            Text(
                text = label,
                style = MaterialTheme.typography.labelSmall,
                fontWeight = FontWeight.SemiBold,
                color = tint,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Spacer(modifier = Modifier.width(1.dp))
            Box(
                modifier = Modifier
                    .clip(CircleShape)
                    .clickable(
                        role = Role.Button,
                        onClickLabel = dismissDescription,
                        onClick = onDismiss,
                    )
                    .padding(2.dp)
                    .semantics { contentDescription = dismissDescription },
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    imageVector = Icons.Rounded.Close,
                    contentDescription = null,
                    tint = tint.copy(alpha = 0.85f),
                    modifier = Modifier.size(13.dp),
                )
            }
        }
    }
}

private fun formatQuickDueLabel(dueDate: String, dueTime: String?, today: LocalDate): String {
    val parsed = try {
        LocalDate.parse(dueDate)
    } catch (_: Exception) {
        return if (dueTime != null) "$dueDate, $dueTime" else dueDate
    }
    val diff = ChronoUnit.DAYS.between(today, parsed).toInt()
    val dayPart = when {
        diff == 0 -> "Hoje"
        diff == 1 -> "Amanhã"
        diff == -1 -> "Ontem"
        diff in 2..6 -> "Em $diff dias"
        diff in -6..-2 -> "Há ${-diff} dias"
        else -> String.format(Locale.ROOT, "%02d-%02d-%04d", parsed.dayOfMonth, parsed.monthValue, parsed.year)
    }
    return if (dueTime != null) "$dayPart, $dueTime" else dayPart
}

private fun parseHexColorSafe(hex: String, fallback: Color): Color {
    val cleaned = hex.trim().removePrefix("#")
    val parsed = cleaned.toLongOrNull(16) ?: return fallback
    return when (cleaned.length) {
        6 -> Color(0xFF000000L or parsed)
        8 -> Color(parsed)
        else -> fallback
    }
}
