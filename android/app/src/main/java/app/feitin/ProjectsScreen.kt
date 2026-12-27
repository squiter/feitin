package app.feitin

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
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
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Sync
import androidx.compose.material.icons.outlined.Group
import androidx.compose.material.icons.outlined.Inbox
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ProjectsScreen(
    state: Workspace,
    store: Store,
    onOpen: (Project) -> Unit,
) {
    val scope = rememberCoroutineScope()
    val canShare = canUseSharedProjects(state.user)

    var showCreateSheet by remember { mutableStateOf(false) }
    var pendingInvites by remember(state.user.id) { mutableStateOf<List<IncomingProjectInvite>>(emptyList()) }
    var busyInviteId by remember { mutableStateOf<String?>(null) }
    var isRefreshing by remember { mutableStateOf(false) }

    val activeProjects = remember(state.projects) {
        state.projects
            .filter { it.deletedAt == null }
            .sortedWith(compareBy<Project> { it.sortOrder }.thenBy { it.name.lowercase() })
    }
    val inboxProject = remember(activeProjects) {
        activeProjects.firstOrNull { it.isInbox }
    }
    val sharedProjects = remember(activeProjects) {
        activeProjects.filter { !it.isInbox && it.visibility == "shared" }
    }
    val personalProjects = remember(activeProjects) {
        activeProjects.filter { !it.isInbox && it.visibility != "shared" }
    }
    val openCounts = remember(state.tasks) {
        buildMap<String, Int> {
            for (task in state.tasks) {
                if (task.deletedAt == null && task.completedAt == null) {
                    put(task.projectId, (get(task.projectId) ?: 0) + 1)
                }
            }
        }
    }

    suspend fun loadInvites(reportError: Boolean) {
        try {
            pendingInvites = fetchIncomingProjectInvites(store.api)
        } catch (e: Throwable) {
            if (reportError) {
                store.message(friendlyShareError(e))
            }
        }
    }

    fun triggerRefresh() {
        scope.launch {
            isRefreshing = true
            store.sync()
            loadInvites(reportError = false)
            isRefreshing = false
        }
    }

    LaunchedEffect(state.user.id) {
        loadInvites(reportError = false)
    }

    Scaffold(
        containerColor = Color.Transparent,
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        topBar = {
            TopAppBar(
                colors = TopAppBarDefaults.topAppBarColors(
                    containerColor = Color.Transparent,
                ),
                title = {
                    Text(
                        text = "Listas",
                        style = MaterialTheme.typography.headlineSmall,
                        fontWeight = FontWeight.Bold,
                    )
                },
                actions = {
                    if (state.pending > 0) {
                        Surface(
                            shape = RoundedCornerShape(999.dp),
                            color = MaterialTheme.colorScheme.secondary.copy(alpha = 0.2f),
                        ) {
                            Text(
                                text = "${state.pending} pendente(s)",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.secondary,
                                modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                            )
                        }
                        Spacer(Modifier.width(4.dp))
                    }
                    IconButton(onClick = { triggerRefresh() }) {
                        Icon(
                            imageVector = Icons.Default.Sync,
                            contentDescription = "Sincronizar listas",
                        )
                    }
                },
            )
        },
        floatingActionButton = {
            FloatingActionButton(
                onClick = { showCreateSheet = true },
                containerColor = MaterialTheme.colorScheme.primary,
                contentColor = MaterialTheme.colorScheme.onPrimary,
            ) {
                Icon(
                    imageVector = Icons.Default.Add,
                    contentDescription = "Nova lista",
                )
            }
        },
    ) { innerPadding ->
        PullToRefreshBox(
            isRefreshing = isRefreshing,
            onRefresh = { triggerRefresh() },
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding),
        ) {
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 88.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                if (pendingInvites.isNotEmpty()) {
                    item(key = "header-invites") {
                        SectionHeading(title = "Convites de listas")
                    }
                    items(pendingInvites, key = { "invite-${it.id}" }) { invite ->
                        IncomingInviteCard(
                            invite = invite,
                            busy = busyInviteId == invite.id,
                            onAccept = {
                                scope.launch {
                                    busyInviteId = invite.id
                                    try {
                                        acceptIncomingProjectInvite(store.api, invite.id)
                                        pendingInvites = pendingInvites.filterNot { it.id == invite.id }
                                        store.sync()
                                        store.message("Lista \"${invite.projectName}\" adicionada")
                                    } catch (e: Throwable) {
                                        store.message(friendlyShareError(e))
                                        loadInvites(reportError = false)
                                    } finally {
                                        busyInviteId = null
                                    }
                                }
                            },
                            onDecline = {
                                scope.launch {
                                    busyInviteId = invite.id
                                    try {
                                        declineIncomingProjectInvite(store.api, invite.id)
                                        pendingInvites = pendingInvites.filterNot { it.id == invite.id }
                                        store.message("Convite recusado")
                                    } catch (e: Throwable) {
                                        store.message(friendlyShareError(e))
                                        loadInvites(reportError = false)
                                    } finally {
                                        busyInviteId = null
                                    }
                                }
                            },
                        )
                    }
                    item(key = "spacer-invites") {
                        Spacer(Modifier.height(4.dp))
                    }
                }

                if (inboxProject != null) {
                    item(key = "inbox-${inboxProject.id}") {
                        InboxRowCard(
                            openCount = openCounts[inboxProject.id] ?: 0,
                            onClick = { onOpen(inboxProject) },
                        )
                    }
                }

                if (canShare || sharedProjects.isNotEmpty()) {
                    item(key = "header-shared") {
                        Spacer(Modifier.height(4.dp))
                        SectionHeading(title = "Compartilhados")
                    }
                    if (sharedProjects.isEmpty()) {
                        item(key = "empty-shared") {
                            EmptySectionCard(text = "Nenhuma lista compartilhada")
                        }
                    } else {
                        items(sharedProjects, key = { it.id }) { project ->
                            ProjectRowCard(
                                project = project,
                                state = state,
                                store = store,
                                openCount = openCounts[project.id] ?: 0,
                                onClick = { onOpen(project) },
                            )
                        }
                    }
                }

                item(key = "header-personal") {
                    Spacer(Modifier.height(4.dp))
                    SectionHeading(title = "Pessoais")
                }
                if (personalProjects.isEmpty()) {
                    item(key = "empty-personal") {
                        EmptySectionCard(text = "Nenhuma lista pessoal")
                    }
                } else {
                    items(personalProjects, key = { it.id }) { project ->
                        ProjectRowCard(
                            project = project,
                            state = state,
                            store = store,
                            openCount = openCounts[project.id] ?: 0,
                            onClick = { onOpen(project) },
                        )
                    }
                }
            }
        }
    }

    if (showCreateSheet) {
        CreateProjectSheet(
            state = state,
            store = store,
            onDismiss = { showCreateSheet = false },
        )
    }
}

@Composable
private fun SectionHeading(title: String) {
    Text(
        text = title,
        style = MaterialTheme.typography.labelLarge,
        fontWeight = FontWeight.SemiBold,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        modifier = Modifier.padding(horizontal = 4.dp, vertical = 2.dp),
    )
}

@Composable
private fun EmptySectionCard(text: String) {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(14.dp),
        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.65f),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)),
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp),
        )
    }
}

@Composable
private fun InboxRowCard(
    openCount: Int,
    onClick: () -> Unit,
) {
    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(14.dp))
            .clickable(onClick = onClick),
        shape = RoundedCornerShape(14.dp),
        color = MaterialTheme.colorScheme.surfaceVariant,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)),
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Icon(
                imageVector = Icons.Outlined.Inbox,
                contentDescription = null,
                tint = Color(0xFF06B6D4),
                modifier = Modifier.size(20.dp),
            )
            Text(
                text = "Caixa de Entrada",
                style = MaterialTheme.typography.bodyLarge,
                fontWeight = FontWeight.Medium,
                modifier = Modifier.weight(1f),
            )
            Text(
                text = "$openCount",
                style = MaterialTheme.typography.labelLarge,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
private fun ProjectRowCard(
    project: Project,
    state: Workspace,
    store: Store,
    openCount: Int,
    onClick: () -> Unit,
) {
    val isShared = project.visibility == "shared"
    val isOwner = isProjectOwner(project, state.user)

    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(14.dp))
            .clickable(onClick = onClick),
        shape = RoundedCornerShape(14.dp),
        color = MaterialTheme.colorScheme.surfaceVariant,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)),
    ) {
        Row(
            modifier = Modifier.padding(start = 16.dp, end = 6.dp, top = 8.dp, bottom = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Box(
                modifier = Modifier
                    .size(12.dp)
                    .clip(CircleShape)
                    .background(projectColor(project.color)),
            )
            Column(modifier = Modifier.weight(1f)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Text(
                        text = project.name,
                        style = MaterialTheme.typography.bodyLarge,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                    if (isShared) {
                        Icon(
                            imageVector = Icons.Outlined.Group,
                            contentDescription = "Lista compartilhada",
                            tint = MaterialTheme.colorScheme.secondary,
                            modifier = Modifier.size(16.dp),
                        )
                    }
                }
                if (isShared && !isOwner) {
                    Text(
                        text = "Colaborador",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            Text(
                text = "$openCount",
                style = MaterialTheme.typography.labelLarge,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            ProjectActions(
                project = project,
                state = state,
                store = store,
                onDeleted = {},
            )
        }
    }
}

@Composable
private fun IncomingInviteCard(
    invite: IncomingProjectInvite,
    busy: Boolean,
    onAccept: () -> Unit,
    onDecline: () -> Unit,
) {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(14.dp),
        color = MaterialTheme.colorScheme.surfaceVariant,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.secondary.copy(alpha = 0.35f)),
    ) {
        Column(
            modifier = Modifier.padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Box(
                    modifier = Modifier
                        .size(12.dp)
                        .clip(CircleShape)
                        .background(projectColor(invite.projectColor)),
                )
                Text(
                    text = invite.projectName,
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            Text(
                text = "Convidado por ${invite.inviterLabel()}",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Button(
                    onClick = onAccept,
                    enabled = !busy,
                    colors = ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.secondary,
                        contentColor = MaterialTheme.colorScheme.onSecondary,
                    ),
                ) {
                    if (busy) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            strokeWidth = 2.dp,
                            color = MaterialTheme.colorScheme.onSecondary,
                        )
                    } else {
                        Text("Aceitar")
                    }
                }
                OutlinedButton(
                    onClick = onDecline,
                    enabled = !busy,
                    colors = ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.error),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.45f)),
                ) {
                    Text("Recusar")
                }
            }
        }
    }
}
