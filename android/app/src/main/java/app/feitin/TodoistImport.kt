package app.feitin

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ArrowDropDown
import androidx.compose.material.icons.rounded.FileOpen
import androidx.compose.material.icons.rounded.UploadFile
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.IOException
import java.io.PushbackInputStream
import java.nio.charset.StandardCharsets

private val SAF_TODOIST_MIME_TYPES = arrayOf(
    "application/zip",
    "application/x-zip-compressed",
    "text/csv",
    "text/comma-separated-values",
    "application/csv",
    "application/vnd.ms-excel",
    "text/plain",
    "application/octet-stream",
    "*/*",
)


@Composable
fun TodoistImport(state: Workspace, store: Store) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val canUseShared = remember(state.user) { canUseSharedProjects(state.user) }

    var sheetOpen by remember { mutableStateOf(false) }
    var parsingBusy by remember { mutableStateOf(false) }
    var importError by remember { mutableStateOf<String?>(null) }
    var importPreview by remember { mutableStateOf<List<ImportedTodoistProject>>(emptyList()) }

    val filePickerLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenMultipleDocuments(),
    ) { uris ->
        if (uris.isEmpty()) return@rememberLauncherForActivityResult
        scope.launch {
            parsingBusy = true
            importError = null
            try {
                val parsed = withContext(Dispatchers.IO) {
                    loadTodoistProjectsFromUris(context, uris)
                }
                if (parsed.isEmpty()) {
                    importError = "Nenhuma tarefa ou seção válida encontrada nos arquivos selecionados."
                }
                importPreview = parsed
            } catch (e: CancellationException) {
                throw e
            } catch (e: TodoistImportLimitException) {
                importError = e.message ?: "O arquivo excede o limite de tamanho permitido para importação."
                importPreview = emptyList()
            } catch (_: Exception) {
                importError = "Não foi possível ler o arquivo. Envie o .zip de backup do Todoist ou arquivos .csv."
                importPreview = emptyList()
            } finally {
                parsingBusy = false
            }
        }
    }

    OutlinedButton(
        onClick = {
            importPreview = emptyList()
            importError = null
            sheetOpen = true
        },
        modifier = Modifier.fillMaxWidth(),
    ) {
        Icon(
            imageVector = Icons.Rounded.UploadFile,
            contentDescription = null,
            modifier = Modifier.size(18.dp),
        )
        Spacer(modifier = Modifier.width(8.dp))
        Text("Importar do Todoist (Backup .zip ou .csv)")
    }

    if (sheetOpen) {
        val selectedProjects = remember(importPreview) { importPreview.filter { it.selected } }
        val selectedTaskCount = remember(selectedProjects) { selectedProjects.sumOf { it.tasks.size } }
        val missingAnchorCount = remember(selectedProjects) {
            selectedProjects.sumOf { p -> p.tasks.count { it.missingAnchorDate } }
        }
        val allSelected = importPreview.isNotEmpty() && selectedProjects.size == importPreview.size

        FeitinSheet(
            title = "Importar do Todoist (.zip ou .csv)",
            onDismiss = {
                if (!parsingBusy) {
                    sheetOpen = false
                    importPreview = emptyList()
                    importError = null
                }
            },
        ) {
            Text(
                text = buildAnnotatedString {
                    append("No Todoist: ")
                    withStyle(SpanStyle(fontWeight = FontWeight.SemiBold, color = MaterialTheme.colorScheme.onSurface)) {
                        append("Configurações → Backups → Baixar backup mais recente (.zip)")
                    }
                    append(" para importar todas as listas de uma vez (ou selecione arquivos ")
                    withStyle(SpanStyle(fontFamily = FontFamily.Monospace)) { append(".csv") }
                    append(" individuais).")
                },
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )

            Text(
                text = buildAnnotatedString {
                    append("Nota sobre o CSV do Todoist: tarefas recorrentes anuais salvas apenas como ")
                    withStyle(SpanStyle(fontFamily = FontFamily.Monospace)) { append("every year") }
                    append(" não incluem o dia/mês original no arquivo de backup oficial do Todoist — o Feitin mantém a recorrência e o horário, e você só ajusta a data depois.")
                },
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )

            FilledTonalButton(
                onClick = { filePickerLauncher.launch(SAF_TODOIST_MIME_TYPES) },
                enabled = !parsingBusy,
                modifier = Modifier.fillMaxWidth(),
            ) {
                if (parsingBusy) {
                    CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                } else {
                    Icon(
                        imageVector = Icons.Rounded.FileOpen,
                        contentDescription = null,
                        modifier = Modifier.size(18.dp),
                    )
                }
                Spacer(modifier = Modifier.width(8.dp))
                Text(
                    when {
                        parsingBusy -> "Lendo arquivos…"
                        importPreview.isNotEmpty() -> "Selecionar outros arquivos (.zip ou .csv)"
                        else -> "Selecionar backup (.zip) ou projetos (.csv)"
                    },
                )
            }

            if (importError != null) {
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(12.dp),
                    color = MaterialTheme.colorScheme.error.copy(alpha = 0.14f),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.35f)),
                ) {
                    Text(
                        text = importError!!,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.error,
                        modifier = Modifier.padding(12.dp),
                    )
                }
            }

            if (missingAnchorCount > 0) {
                val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
                val warningColor = if (isDark) Color(0xFFFFB74D) else Color(0xFFB45309)
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(12.dp),
                    color = warningColor.copy(alpha = 0.14f),
                    border = BorderStroke(1.dp, warningColor.copy(alpha = 0.35f)),
                ) {
                    Text(
                        text = "Aviso: $missingAnchorCount tarefa(s) recorrente(s) anual(is) vieram só como \"every year\" no CSV do Todoist (o backup CSV do Todoist não exporta o dia/mês original) — ajuste a data delas após importar.",
                        style = MaterialTheme.typography.bodySmall,
                        color = warningColor,
                        modifier = Modifier.padding(12.dp),
                    )
                }
            }

            if (importPreview.isNotEmpty()) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text(
                        text = "${importPreview.size} lista(s) encontrada(s)",
                        style = MaterialTheme.typography.labelLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    if (importPreview.size > 1) {
                        TextButton(
                            onClick = {
                                val nextSelected = !allSelected
                                importPreview = importPreview.map { it.copy(selected = nextSelected) }
                            },
                            contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp),
                        ) {
                            Text(if (allSelected) "Desmarcar todas" else "Selecionar todas")
                        }
                    }
                }

                Column(
                    modifier = Modifier.fillMaxWidth(),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    importPreview.forEach { projectItem ->
                        TodoistPreviewRow(
                            project = projectItem,
                            canUseShared = canUseShared,
                            onToggleSelected = { checked ->
                                importPreview = importPreview.map { item ->
                                    if (item.key == projectItem.key) item.copy(selected = checked) else item
                                }
                            },
                            onChangeVisibility = { visibility ->
                                importPreview = importPreview.map { item ->
                                    if (item.key == projectItem.key) item.copy(visibility = visibility) else item
                                }
                            },
                        )
                    }
                }
            }

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 4.dp, bottom = 8.dp),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                OutlinedButton(
                    onClick = {
                        sheetOpen = false
                        importPreview = emptyList()
                        importError = null
                    },
                    enabled = !parsingBusy,
                    modifier = Modifier.weight(1f),
                ) {
                    Text("Cancelar")
                }

                Button(
                    onClick = {
                        val plan = buildTodoistImportPlan(importPreview, state)
                        if (plan.selectedProjectCount == 0) return@Button

                        store.importTodoist(plan)
                        sheetOpen = false
                        importPreview = emptyList()
                        importError = null

                        val reminderNotice = if (plan.reminders.isNotEmpty()) {
                            " e ${plan.reminders.size} lembrete(s)"
                        } else {
                            ""
                        }
                        store.message(
                            "Importadas ${plan.tasks.size} tarefas$reminderNotice em ${plan.selectedProjectCount} lista(s)",
                        )

                    },
                    enabled = selectedProjects.isNotEmpty() && !parsingBusy,
                    modifier = Modifier.weight(1f),
                ) {
                    Text("Importar ($selectedTaskCount)")
                }
            }
        }
    }
}

@Composable
private fun TodoistPreviewRow(
    project: ImportedTodoistProject,
    canUseShared: Boolean,
    onToggleSelected: (Boolean) -> Unit,
    onChangeVisibility: (String) -> Unit,
) {
    var visMenuExpanded by remember { mutableStateOf(false) }

    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(12.dp),
        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.8f),
        border = BorderStroke(
            width = 1.dp,
            color = if (project.selected) {
                MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f)
            } else {
                MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f)
            },
        ),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable { onToggleSelected(!project.selected) }
                .padding(start = 4.dp, end = 10.dp, top = 6.dp, bottom = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Checkbox(
                checked = project.selected,
                onCheckedChange = onToggleSelected,
            )
            Column(
                modifier = Modifier
                    .weight(1f)
                    .padding(end = 8.dp),
                verticalArrangement = Arrangement.spacedBy(2.dp),
            ) {
                Text(
                    text = project.name,
                    style = MaterialTheme.typography.bodyMedium,
                    fontWeight = FontWeight.SemiBold,
                    color = if (project.selected) {
                        MaterialTheme.colorScheme.onSurface
                    } else {
                        MaterialTheme.colorScheme.onSurfaceVariant
                    },
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                val sectionSuffix = if (project.sections.isNotEmpty()) {
                    ", ${project.sections.size} seção(ões)"
                } else {
                    ""
                }
                Text(
                    text = "${project.tasks.size} tarefa(s)$sectionSuffix",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }

            if (project.isInbox) {
                Surface(
                    shape = RoundedCornerShape(8.dp),
                    color = MaterialTheme.colorScheme.secondary.copy(alpha = 0.16f),
                ) {
                    Text(
                        text = "→ Caixa de Entrada",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.secondary,
                        fontWeight = FontWeight.Medium,
                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                    )
                }
            } else if (canUseShared) {
                Box {
                    Surface(
                        modifier = Modifier.clickable { visMenuExpanded = true },
                        shape = RoundedCornerShape(8.dp),
                        color = MaterialTheme.colorScheme.surface,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                    ) {
                        Row(
                            modifier = Modifier.padding(start = 8.dp, end = 4.dp, top = 4.dp, bottom = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = if (project.visibility == "shared") "Compart." else "Pessoal",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurface,
                            )
                            Icon(
                                imageVector = Icons.Rounded.ArrowDropDown,
                                contentDescription = "Visibilidade de ${project.name}",
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.size(16.dp),
                            )
                        }
                    }

                    DropdownMenu(
                        expanded = visMenuExpanded,
                        onDismissRequest = { visMenuExpanded = false },
                    ) {
                        DropdownMenuItem(
                            text = { Text("Pessoal") },
                            onClick = {
                                visMenuExpanded = false
                                onChangeVisibility("personal")
                            },
                        )
                        DropdownMenuItem(
                            text = { Text("Compart.") },
                            onClick = {
                                visMenuExpanded = false
                                onChangeVisibility("shared")
                            },
                        )
                    }
                }
            } else {
                Surface(
                    shape = RoundedCornerShape(8.dp),
                    color = MaterialTheme.colorScheme.surface,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f)),
                ) {
                    Text(
                        text = "Pessoal",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                    )
                }
            }
        }
    }
}

private data class SafFileMeta(
    val displayName: String,
    val sizeBytes: Long,
)

private fun querySafFileMeta(context: Context, uri: Uri): SafFileMeta {
    var displayName: String? = null
    var sizeBytes = -1L
    runCatching {
        context.contentResolver.query(
            uri,
            arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE),
            null,
            null,
            null,
        )?.use { cursor ->
            if (cursor.moveToFirst()) {
                val nameCol = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                if (nameCol != -1 && !cursor.isNull(nameCol)) {
                    displayName = cursor.getString(nameCol)
                }
                val sizeCol = cursor.getColumnIndex(OpenableColumns.SIZE)
                if (sizeCol != -1 && !cursor.isNull(sizeCol)) {
                    sizeBytes = cursor.getLong(sizeCol)
                }
            }
        }
    }
    val fallbackName = uri.lastPathSegment
        ?.substringAfterLast('/')
        ?.substringAfterLast(':')
        ?.ifBlank { null }
        ?: "Importado.csv"
    return SafFileMeta(
        displayName = displayName?.ifBlank { null } ?: fallbackName,
        sizeBytes = sizeBytes,
    )
}

private fun loadTodoistProjectsFromUris(
    context: Context,
    uris: List<Uri>,
): List<ImportedTodoistProject> {
    if (uris.size > MAX_SELECTED_FILES) {
        throw TodoistImportLimitException("Selecione no máximo $MAX_SELECTED_FILES arquivos por vez.")
    }

    val parsed = ArrayList<ImportedTodoistProject>()
    val seenKeys = HashSet<String>()

    fun addUnique(project: ImportedTodoistProject) {
        var uniqueKey = project.key
        var suffix = 2
        while (!seenKeys.add(uniqueKey)) {
            uniqueKey = "${project.key}#$suffix"
            suffix++
        }
        parsed.add(if (uniqueKey == project.key) project else project.copy(key = uniqueKey))
    }

    for (uri in uris) {
        val meta = querySafFileMeta(context, uri)
        val mime = context.contentResolver.getType(uri).orEmpty().lowercase()
        val isZipMeta = meta.displayName.endsWith(".zip", ignoreCase = true) ||
            mime == "application/zip" ||
            mime == "application/x-zip-compressed"

        val stream = context.contentResolver.openInputStream(uri)
            ?: throw IOException("Não foi possível abrir o arquivo ${meta.displayName}.")

        stream.use { raw ->
            val pushback = PushbackInputStream(raw, 4)
            val header = ByteArray(4)
            var readCount = 0
            while (readCount < 4) {
                val n = pushback.read(header, readCount, 4 - readCount)
                if (n == -1) break
                readCount += n
            }
            if (readCount > 0) {
                pushback.unread(header, 0, readCount)
            }

            val zipMagic = isZipMagic(header, readCount)
            if (isZipMeta && !zipMagic && readCount > 0) {
                throw IOException("O arquivo ${meta.displayName} não é um .zip válido.")
            }

            if (zipMagic || isZipMeta) {
                if (meta.sizeBytes > MAX_ZIP_FILE_BYTES) {
                    throw TodoistImportLimitException("O arquivo ${meta.displayName} excede o limite de 16 MB.")
                }
                val zipProjects = parseTodoistBackupZip(pushback)
                zipProjects.forEach(::addUnique)
            } else {
                val ext = meta.displayName.substringAfterLast('.', missingDelimiterValue = "")
                if (ext.isNotEmpty() && !ext.equals("csv", ignoreCase = true) && !ext.equals("txt", ignoreCase = true)) {
                    throw IOException("Formato não suportado: ${meta.displayName}")
                }
                if (meta.sizeBytes > MAX_CSV_BYTES) {
                    throw TodoistImportLimitException("O arquivo ${meta.displayName} excede o limite de 8 MB.")
                }
                val bytes = readBytesBounded(
                    input = pushback,
                    maxBytes = MAX_CSV_BYTES,
                    limitMessage = "O arquivo ${meta.displayName} excede o limite de 8 MB.",
                )
                val csvText = String(bytes, StandardCharsets.UTF_8)
                val proj = parseTodoistCsv(csvText, meta.displayName)
                if (proj.tasks.isNotEmpty() || proj.sections.isNotEmpty()) {
                    addUnique(proj)
                }
            }
        }
    }

    return parsed
}
