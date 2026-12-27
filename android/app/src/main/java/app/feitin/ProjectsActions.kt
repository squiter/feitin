package app.feitin

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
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
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ExitToApp
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.outlined.DeleteOutline
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.Group
import androidx.compose.material.icons.outlined.PersonAdd
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch

@Composable
fun ProjectActions(
    project: Project,
    state: Workspace,
    store: Store,
    onDeleted: () -> Unit,
) {
    if (project.isInbox) return

    val scope = rememberCoroutineScope()
    val isOwner = isProjectOwner(project, state.user)

    var menuExpanded by remember { mutableStateOf(false) }
    var showShareSheet by remember { mutableStateOf(false) }
    var showEditSheet by remember { mutableStateOf(false) }
    var showDeleteDialog by remember { mutableStateOf(false) }
    var showLeaveDialog by remember { mutableStateOf(false) }
    var leavingBusy by remember { mutableStateOf(false) }

    LaunchedEffect(project.id, state.projects) {
        if (state.projects.isNotEmpty() && state.projects.none { it.id == project.id && it.deletedAt == null }) {
            showShareSheet = false
            showEditSheet = false
            showDeleteDialog = false
            showLeaveDialog = false
        }
    }

    Box {
        IconButton(onClick = { menuExpanded = true }) {
            Icon(
                imageVector = Icons.Default.MoreVert,
                contentDescription = "Ações da lista ${project.name}",
            )
        }

        DropdownMenu(
            expanded = menuExpanded,
            onDismissRequest = { menuExpanded = false },
        ) {
            if (isOwner) {
                DropdownMenuItem(
                    text = { Text("Compartilhar") },
                    leadingIcon = { Icon(Icons.Outlined.PersonAdd, contentDescription = null) },
                    onClick = {
                        menuExpanded = false
                        showShareSheet = true
                    },
                )
                DropdownMenuItem(
                    text = { Text("Editar lista") },
                    leadingIcon = { Icon(Icons.Outlined.Edit, contentDescription = null) },
                    onClick = {
                        menuExpanded = false
                        showEditSheet = true
                    },
                )
                DropdownMenuItem(
                    text = { Text("Excluir lista", color = MaterialTheme.colorScheme.error) },
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.DeleteOutline,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.error,
                        )
                    },
                    onClick = {
                        menuExpanded = false
                        showDeleteDialog = true
                    },
                )
            } else {
                DropdownMenuItem(
                    text = { Text("Membros da lista") },
                    leadingIcon = { Icon(Icons.Outlined.Group, contentDescription = null) },
                    onClick = {
                        menuExpanded = false
                        showShareSheet = true
                    },
                )
                DropdownMenuItem(
                    text = { Text("Sair da lista", color = MaterialTheme.colorScheme.error) },
                    leadingIcon = {
                        Icon(
                            Icons.AutoMirrored.Outlined.ExitToApp,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.error,
                        )
                    },
                    onClick = {
                        menuExpanded = false
                        showLeaveDialog = true
                    },
                )
            }
        }
    }

    if (showShareSheet) {
        ProjectShareSheet(
            project = project,
            state = state,
            store = store,
            onRevokedOrLeft = {
                showShareSheet = false
                onDeleted()
            },
            onDismiss = { showShareSheet = false },
        )
    }

    if (showEditSheet && isOwner) {
        EditProjectSheet(
            project = project,
            state = state,
            store = store,
            onOpenShare = {
                showEditSheet = false
                showShareSheet = true
            },
            onRequestDelete = {
                showEditSheet = false
                showDeleteDialog = true
            },
            onDismiss = { showEditSheet = false },
        )
    }

    if (showDeleteDialog && isOwner) {
        DeleteProjectDialog(
            project = project,
            onConfirm = {
                showDeleteDialog = false
                store.delete(project)
                onDeleted()
            },
            onDismiss = { showDeleteDialog = false },
        )
    }

    if (showLeaveDialog && !isOwner) {
        AlertDialog(
            onDismissRequest = { if (!leavingBusy) showLeaveDialog = false },
            title = { Text("Sair da lista") },
            text = {
                Text("Você deixará de ver a lista \"${project.name}\" e todas as suas tarefas.")
            },
            confirmButton = {
                TextButton(
                    enabled = !leavingBusy,
                    onClick = {
                        scope.launch {
                            leavingBusy = true
                            try {
                                removeProjectCollaborator(store.api, project.id, state.user.id)
                                if (state.pending == 0) store.resync() else store.sync()
                                store.message("Você saiu da lista")
                                showLeaveDialog = false
                                onDeleted()
                            } catch (e: Throwable) {
                                store.message(friendlyShareError(e))
                                showLeaveDialog = false
                            } finally {
                                leavingBusy = false
                            }
                        }
                    },
                    colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
                ) {
                    Text(if (leavingBusy) "Saindo..." else "Sair")
                }
            },
            dismissButton = {
                TextButton(
                    enabled = !leavingBusy,
                    onClick = { showLeaveDialog = false },
                ) {
                    Text("Cancelar")
                }
            },
        )
    }
}

@Composable
fun CreateProjectSheet(
    state: Workspace,
    store: Store,
    onDismiss: () -> Unit,
) {
    val canShare = canUseSharedProjects(state.user)
    var name by remember { mutableStateOf("") }
    var visibility by remember { mutableStateOf("personal") }
    var colorHex by remember { mutableStateOf(DEFAULT_PROJECT_COLOR_HEX) }

    fun submit() {
        val validName = validateProjectName(name) ?: return
        val nextSortOrder = (state.projects.maxOfOrNull { it.sortOrder } ?: 0) + 1
        val finalVisibility = if (canShare) visibility else "personal"
        store.save(
            Project(
                id = newId(),
                ownerUserId = state.user.id,
                name = validName,
                visibility = finalVisibility,
                isInbox = false,
                color = normalizeProjectColorHex(colorHex),
                sortOrder = nextSortOrder,
            ),
        )
        onDismiss()
    }

    FeitinSheet(title = "Nova lista", onDismiss = onDismiss) {
        OutlinedTextField(
            value = name,
            onValueChange = { if (it.length <= MAX_PROJECT_NAME_LENGTH) name = it },
            modifier = Modifier.fillMaxWidth(),
            label = { Text("Nome da lista") },
            placeholder = { Text("Ex: Mercado, Casa, Trabalho") },
            singleLine = true,
            keyboardOptions = KeyboardOptions(
                capitalization = KeyboardCapitalization.Sentences,
                imeAction = ImeAction.Done,
            ),
            keyboardActions = KeyboardActions(onDone = { submit() }),
        )

        if (canShare) {
            Spacer(Modifier.height(16.dp))
            ProjectVisibilitySelector(
                visibility = visibility,
                allowShared = true,
                onSelect = { visibility = it },
            )
        }

        Spacer(Modifier.height(16.dp))
        ProjectColorPicker(
            selectedHex = colorHex,
            onSelect = { colorHex = it },
        )

        Spacer(Modifier.height(20.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            OutlinedButton(
                onClick = onDismiss,
                modifier = Modifier.weight(1f),
            ) {
                Text("Cancelar")
            }
            Button(
                onClick = { submit() },
                enabled = validateProjectName(name) != null,
                modifier = Modifier.weight(1f),
            ) {
                Text("Criar lista")
            }
        }
    }
}

@Composable
fun EditProjectSheet(
    project: Project,
    state: Workspace,
    store: Store,
    onOpenShare: () -> Unit,
    onRequestDelete: () -> Unit,
    onDismiss: () -> Unit,
) {
    val canShare = canUseSharedProjects(state.user)
    val showVisibilitySection = canEditProjectVisibility(project, state.user)

    var name by remember(project.id) { mutableStateOf(project.name) }
    var visibility by remember(project.id) { mutableStateOf(project.visibility) }
    var colorHex by remember(project.id) { mutableStateOf(normalizeProjectColorHex(project.color)) }
    var confirmRevokeVisibility by remember { mutableStateOf(false) }

    fun persistChanges() {
        val validName = validateProjectName(name) ?: return
        val finalVisibility = when {
            !showVisibilitySection -> project.visibility
            !canShare && visibility == "shared" -> project.visibility
            else -> visibility
        }
        val revoked = isVisibilityRevocation(project.visibility, finalVisibility)
        store.save(
            project.copy(
                name = validName,
                visibility = finalVisibility,
                color = normalizeProjectColorHex(colorHex),
            ),
        )
        if (revoked) {
            store.message("Visibilidade alterada para pessoal")
        }
        onDismiss()
    }

    fun submit() {
        if (validateProjectName(name) == null) return
        if (isVisibilityRevocation(project.visibility, visibility)) {
            confirmRevokeVisibility = true
        } else {
            persistChanges()
        }
    }

    FeitinSheet(title = "Editar lista", onDismiss = onDismiss) {
        OutlinedTextField(
            value = name,
            onValueChange = { if (it.length <= MAX_PROJECT_NAME_LENGTH) name = it },
            modifier = Modifier.fillMaxWidth(),
            label = { Text("Nome da lista") },
            placeholder = { Text("Ex: Mercado, Casa, Trabalho") },
            singleLine = true,
            keyboardOptions = KeyboardOptions(
                capitalization = KeyboardCapitalization.Sentences,
                imeAction = ImeAction.Done,
            ),
            keyboardActions = KeyboardActions(onDone = { submit() }),
        )

        if (showVisibilitySection) {
            Spacer(Modifier.height(16.dp))
            ProjectVisibilitySelector(
                visibility = visibility,
                allowShared = canShare || project.visibility == "shared",
                onSelect = { visibility = it },
            )
            if (isVisibilityRevocation(project.visibility, visibility)) {
                Spacer(Modifier.height(10.dp))
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(12.dp),
                    color = MaterialTheme.colorScheme.error.copy(alpha = 0.12f),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.4f)),
                ) {
                    Row(
                        modifier = Modifier.padding(12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.WarningAmber,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.error,
                            modifier = Modifier.size(20.dp),
                        )
                        Text(
                            text = "Ao mudar para Pessoal, todos os colaboradores perderão o acesso a esta lista.",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.error,
                        )
                    }
                }
            }
        }

        Spacer(Modifier.height(16.dp))
        ProjectColorPicker(
            selectedHex = colorHex,
            onSelect = { colorHex = it },
        )

        Spacer(Modifier.height(16.dp))
        OutlinedButton(
            onClick = onOpenShare,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Icon(
                imageVector = Icons.Outlined.PersonAdd,
                contentDescription = null,
                modifier = Modifier.size(18.dp),
            )
            Spacer(Modifier.width(8.dp))
            Text("Gerenciar compartilhamento")
        }

        Spacer(Modifier.height(8.dp))
        OutlinedButton(
            onClick = onRequestDelete,
            modifier = Modifier.fillMaxWidth(),
            colors = ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.error),
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.45f)),
        ) {
            Icon(
                imageVector = Icons.Outlined.DeleteOutline,
                contentDescription = null,
                modifier = Modifier.size(18.dp),
            )
            Spacer(Modifier.width(8.dp))
            Text("Excluir lista")
        }

        Spacer(Modifier.height(20.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            OutlinedButton(
                onClick = onDismiss,
                modifier = Modifier.weight(1f),
            ) {
                Text("Cancelar")
            }
            Button(
                onClick = { submit() },
                enabled = validateProjectName(name) != null,
                modifier = Modifier.weight(1f),
            ) {
                Text("Salvar")
            }
        }
    }

    if (confirmRevokeVisibility) {
        AlertDialog(
            onDismissRequest = { confirmRevokeVisibility = false },
            title = { Text("Revogar compartilhamento?") },
            text = {
                Text(
                    "A lista \"${project.name}\" voltará a ser pessoal e todos os colaboradores perderão acesso a ela na próxima sincronização.",
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        confirmRevokeVisibility = false
                        persistChanges()
                    },
                    colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
                ) {
                    Text("Tornar pessoal")
                }
            },
            dismissButton = {
                TextButton(onClick = { confirmRevokeVisibility = false }) {
                    Text("Cancelar")
                }
            },
        )
    }
}

@Composable
fun DeleteProjectDialog(
    project: Project,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Excluir lista") },
        text = {
            Text("Excluir a lista \"${project.name}\" e todas as suas seções e tarefas?")
        },
        confirmButton = {
            TextButton(
                onClick = onConfirm,
                colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
            ) {
                Text("Excluir")
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("Cancelar")
            }
        },
    )
}

@Composable
private fun ProjectVisibilitySelector(
    visibility: String,
    allowShared: Boolean,
    onSelect: (String) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(
            text = "Visibilidade",
            style = MaterialTheme.typography.labelLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            VisibilityOptionChip(
                label = "Pessoal (só eu)",
                selected = visibility != "shared",
                enabled = true,
                onClick = { onSelect("personal") },
                modifier = Modifier.weight(1f),
            )
            if (allowShared) {
                VisibilityOptionChip(
                    label = "Compartilhada",
                    selected = visibility == "shared",
                    enabled = true,
                    onClick = { onSelect("shared") },
                    modifier = Modifier.weight(1f),
                )
            }
        }
    }
}

@Composable
private fun VisibilityOptionChip(
    label: String,
    selected: Boolean,
    enabled: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val containerColor = if (selected) {
        MaterialTheme.colorScheme.secondary.copy(alpha = 0.2f)
    } else {
        MaterialTheme.colorScheme.surfaceVariant
    }
    val borderColor = if (selected) {
        MaterialTheme.colorScheme.secondary
    } else {
        MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)
    }
    Surface(
        modifier = modifier
            .clip(RoundedCornerShape(12.dp))
            .clickable(enabled = enabled, role = Role.RadioButton, onClick = onClick)
            .semantics { this.selected = selected },
        shape = RoundedCornerShape(12.dp),
        color = containerColor,
        border = BorderStroke(if (selected) 1.5.dp else 1.dp, borderColor),
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.bodySmall,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
            color = if (selected) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 12.dp),
        )
    }
}

@Composable
private fun ProjectColorPicker(
    selectedHex: String,
    onSelect: (String) -> Unit,
) {
    val normalizedSelected = normalizeProjectColorHex(selectedHex)
    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Text(
            text = "Cor",
            style = MaterialTheme.typography.labelLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        PROJECT_COLOR_SWATCHES.chunked(4).forEach { rowSwatches ->
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                rowSwatches.forEach { swatch ->
                    val isSelected = normalizedSelected == swatch.hex
                    val dotColor = projectColor(swatch.hex)
                    Surface(
                        modifier = Modifier
                            .weight(1f)
                            .clip(RoundedCornerShape(12.dp))
                            .clickable(role = Role.RadioButton) { onSelect(swatch.hex) }
                            .semantics {
                                selected = isSelected
                                contentDescription = "Cor ${swatch.label}"
                            },
                        shape = RoundedCornerShape(12.dp),
                        color = if (isSelected) {
                            dotColor.copy(alpha = 0.16f)
                        } else {
                            MaterialTheme.colorScheme.surfaceVariant
                        },
                        border = BorderStroke(
                            width = if (isSelected) 1.5.dp else 1.dp,
                            color = if (isSelected) dotColor else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f),
                        ),
                    ) {
                        Column(
                            modifier = Modifier.padding(vertical = 8.dp, horizontal = 4.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(22.dp)
                                    .clip(CircleShape)
                                    .background(dotColor)
                                    .then(
                                        if (isSelected) {
                                            Modifier.border(1.5.dp, MaterialTheme.colorScheme.onSurface, CircleShape)
                                        } else {
                                            Modifier
                                        },
                                    ),
                                contentAlignment = Alignment.Center,
                            ) {
                                if (isSelected) {
                                    Icon(
                                        imageVector = Icons.Default.Check,
                                        contentDescription = null,
                                        tint = Color(0xFF14132B),
                                        modifier = Modifier.size(14.dp),
                                    )
                                }
                            }
                            Text(
                                text = swatch.label,
                                style = MaterialTheme.typography.labelSmall,
                                maxLines = 1,
                                color = if (isSelected) {
                                    MaterialTheme.colorScheme.onSurface
                                } else {
                                    MaterialTheme.colorScheme.onSurfaceVariant
                                },
                            )
                        }
                    }
                }
            }
        }
    }
}
