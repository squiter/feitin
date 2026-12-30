package app.feitin

import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.material.icons.filled.CalendarMonth
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.WbSunny
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle

private val tabs = listOf(
    Triple("today", "Hoje", Icons.Default.WbSunny),
    Triple("upcoming", "Em breve", Icons.Default.CalendarMonth),
    Triple("projects", "Listas", Icons.AutoMirrored.Filled.List),
    Triple("settings", "Ajustes", Icons.Default.Settings),
)

class MainActivity : ComponentActivity() {
    private val account by viewModels<AccountModel>()
    private var taskId by mutableStateOf<String?>(null)

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        taskId = intent.getStringExtra("task_id")
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (savedInstanceState == null) taskId = intent.getStringExtra("task_id")
        setContent {
            val preferences by account.preferences.collectAsStateWithLifecycle()
            val store by account.store.collectAsStateWithLifecycle()
            val loading by account.loading.collectAsStateWithLifecycle()
            FeitinTheme(preferences.theme) {
                val dark = MaterialTheme.colorScheme.background.luminance() < 0.5f
                LaunchedEffect(dark) {
                    val style = if (dark) SystemBarStyle.dark(0) else SystemBarStyle.light(0, 0)
                    enableEdgeToEdge(style, style)
                }
                val active = store
                when {
                    loading -> Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
                    active == null -> LoginScreen(account)
                    else -> key(active) {
                        LaunchedEffect(active) {
                            lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) { active.observe() }
                        }
                        val state by active.state.collectAsStateWithLifecycle()
                        WorkspaceScreen(active, state, preferences) { taskId = it }
                        // Outside the list screen, so unsaved text survives when a sync removes the open list.
                        state.tasks.firstOrNull { it.id == taskId && it.deletedAt == null }?.let {
                            TaskEditor(it, state, active) { taskId = null }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun WorkspaceScreen(store: Store, state: Workspace, preferences: Preferences, onEditTask: (String) -> Unit) {
    var tab by rememberSaveable { mutableStateOf("today") }
    var projectId by rememberSaveable { mutableStateOf<String?>(null) }
    val selected = state.projects.firstOrNull { it.id == projectId }
    val host = remember { SnackbarHostState() }
    LaunchedEffect(store) {
        for (notice in store.notices) {
            val result = host.showSnackbar(notice.text, if (notice.undo != null) "Desfazer" else null,
                duration = SnackbarDuration.Short)
            if (result == SnackbarResult.ActionPerformed) notice.undo?.invoke()
        }
    }
    BackHandler(tab != "today") {
        if (selected != null) projectId = null else tab = "today"
    }
    Scaffold(
        containerColor = Color.Transparent, contentColor = MaterialTheme.colorScheme.onBackground,
        snackbarHost = { SnackbarHost(host) },
        bottomBar = {
            NavigationBar(containerColor = MaterialTheme.colorScheme.surface, tonalElevation = 0.dp) {
                for ((id, title, icon) in tabs) {
                    NavigationBarItem(tab == id, onClick = { projectId = null; tab = id },
                        icon = { Icon(icon, null) }, label = { Text(title, maxLines = 1) },
                        colors = NavigationBarItemDefaults.colors(
                            selectedIconColor = MaterialTheme.colorScheme.primary,
                            selectedTextColor = MaterialTheme.colorScheme.primary,
                        ))
                }
            }
        },
    ) { padding ->
        Column(Modifier.fillMaxSize().padding(padding).consumeWindowInsets(padding).imePadding()) {
            NotificationPrompt(state, store)
            when (tab) {
                "projects" -> if (selected == null) ProjectsScreen(state, store) { projectId = it.id }
                    else TasksScreen(state, store, "project", selected, onEditTask) { projectId = null }
                "settings" -> SettingsScreen(state, store, preferences)
                else -> TasksScreen(state, store, tab, null, onEditTask) { tab = "today" }
            }
        }
    }
}
