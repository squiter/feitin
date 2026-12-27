package app.feitin

import android.Manifest
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.AccessTime
import androidx.compose.material.icons.outlined.CalendarToday
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.NotificationsActive
import androidx.compose.material.icons.outlined.NotificationsOff
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DatePicker
import androidx.compose.material3.DatePickerDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TimePicker
import androidx.compose.material3.rememberDatePickerState
import androidx.compose.material3.rememberTimePickerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.IOException
import java.time.LocalDate
import java.time.LocalTime
import java.time.format.DateTimeFormatter

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TaskReminders(task: Task, store: Store) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    var reminders by remember(task.id) {
        mutableStateOf(Reminders.getCachedRemindersForTask(context, task.id))
    }
    var isLoading by remember(task.id) { mutableStateOf(true) }
    var isBusy by remember(task.id) { mutableStateOf(false) }
    var errorMessage by remember(task.id) { mutableStateOf<String?>(null) }

    val initialDate = remember(task.id, task.dueDate) {
        task.dueDate?.let {
            runCatching { LocalDate.parse(it.trim()) }.getOrNull()
        } ?: LocalDate.now()
    }
    val initialTime = remember(task.id, task.dueTime) {
        val raw = task.dueTime?.trim()
        if (!raw.isNullOrEmpty() && raw.contains(":")) {
            val (h, m) = RemindersPlanner.parseDigestTime(raw)
            h to m
        } else {
            val nextHour = LocalTime.now().plusHours(1)
            nextHour.hour to 0
        }
    }

    var selectedDate by remember(task.id) { mutableStateOf(initialDate) }
    var selectedHour by remember(task.id) { mutableIntStateOf(initialTime.first) }
    var selectedMinute by remember(task.id) { mutableIntStateOf(initialTime.second) }
    var showDatePicker by remember { mutableStateOf(false) }
    var showTimePicker by remember { mutableStateOf(false) }

    val dateFormatter = remember { DateTimeFormatter.ofPattern("dd/MM/yyyy") }

    LaunchedEffect(task.id, task.dueDate, task.dueTime) {
        isLoading = reminders.isEmpty()
        errorMessage = null
        suspend fun loadFromServer() {
            val fetched = withContext(Dispatchers.IO) {
                RemindersApi.fetchTaskReminders(store.api, task.id)
            }
            reminders = fetched
            withContext(Dispatchers.IO) {
                Reminders.replaceManualRemindersForTask(context, task.id, fetched)
            }
        }
        runCatching { loadFromServer() }
            .onFailure {
                // Keep cached reminders offline without alarming user unless an explicit action fails.
            }
        isLoading = false

        if (task.dueDate != null && task.dueTime != null) {
            delay(500)
            runCatching { loadFromServer() }
        }
    }

    Column(
        modifier = Modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Icon(
                imageVector = Icons.Outlined.NotificationsActive,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.secondary,
                modifier = Modifier.size(18.dp),
            )
            Text(
                text = "Lembretes",
                style = MaterialTheme.typography.titleSmall,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier.semantics { heading() },
            )
        }

        if (isLoading && reminders.isEmpty()) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier.padding(vertical = 4.dp),
            ) {
                CircularProgressIndicator(
                    modifier = Modifier.size(16.dp),
                    strokeWidth = 2.dp,
                )
                Text(
                    text = "Carregando lembretes…",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        } else if (reminders.isEmpty()) {
            Text(
                text = "Nenhum lembrete agendado",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        } else {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                reminders.forEach { rem ->
                    Surface(
                        shape = RoundedCornerShape(10.dp),
                        color = MaterialTheme.colorScheme.surfaceVariant,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.secondary.copy(alpha = 0.18f)),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 12.dp, vertical = 6.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.NotificationsActive,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.secondary,
                                modifier = Modifier.size(16.dp),
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                            Text(
                                text = buildString {
                                    append(RemindersPlanner.formatReminderDateTime(rem.remindAt))
                                    if (rem.sentAt != null) append(" · enviado")
                                },
                                style = MaterialTheme.typography.bodyMedium,
                                modifier = Modifier.weight(1f),
                            )
                            IconButton(
                                onClick = {
                                    if (isBusy) return@IconButton
                                    isBusy = true
                                    errorMessage = null
                                    scope.launch {
                                        runCatching {
                                            withContext(Dispatchers.IO) {
                                                RemindersApi.deleteTaskReminder(store.api, rem.id)
                                                Reminders.removeManualReminder(context, rem.id)
                                            }
                                        }.onSuccess {
                                            reminders = reminders.filterNot { it.id == rem.id }
                                        }.onFailure { err ->
                                            errorMessage = err.toUserReminderError("Não foi possível remover o lembrete.")
                                        }
                                        isBusy = false
                                    }
                                },
                                enabled = !isBusy,
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.Delete,
                                    contentDescription = "Remover lembrete",
                                    tint = MaterialTheme.colorScheme.error,
                                    modifier = Modifier.size(18.dp),
                                )
                            }
                        }
                    }
                }
            }
        }

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            OutlinedButton(
                onClick = { showDatePicker = true },
                enabled = !isBusy,
                modifier = Modifier.weight(1f),
            ) {
                Icon(
                    imageVector = Icons.Outlined.CalendarToday,
                    contentDescription = null,
                    modifier = Modifier.size(16.dp),
                )
                Spacer(modifier = Modifier.width(6.dp))
                Text(selectedDate.format(dateFormatter))
            }

            OutlinedButton(
                onClick = { showTimePicker = true },
                enabled = !isBusy,
            ) {
                Icon(
                    imageVector = Icons.Outlined.AccessTime,
                    contentDescription = null,
                    modifier = Modifier.size(16.dp),
                )
                Spacer(modifier = Modifier.width(6.dp))
                Text(RemindersPlanner.formatDigestTime(selectedHour, selectedMinute))
            }
        }

        FilledTonalButton(
            onClick = {
                if (isBusy) return@FilledTonalButton
                isBusy = true
                errorMessage = null
                val remindAtRfc3339 = RemindersPlanner.localDateTimeToRfc3339Utc(
                    date = selectedDate,
                    hour = selectedHour,
                    minute = selectedMinute,
                )
                scope.launch {
                    runCatching {
                        withContext(Dispatchers.IO) {
                            RemindersApi.createTaskReminder(store.api, task.id, remindAtRfc3339)
                        }
                    }.onSuccess { created ->
                        if (created != null) {
                            reminders = (reminders.filterNot { it.id == created.id } + created)
                                .sortedBy { it.remindAt }
                            withContext(Dispatchers.IO) {
                                Reminders.upsertManualReminder(context, created)
                            }
                        }
                    }.onFailure { err ->
                        errorMessage = err.toUserReminderError("Não foi possível agendar o lembrete.")
                    }
                    isBusy = false
                }
            },
            enabled = !isBusy,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(if (isBusy) "Agendando…" else "+ Agendar lembrete")
        }

        if (errorMessage != null) {
            Text(
                text = errorMessage!!,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.error,
            )
        }
    }

    if (showDatePicker) {
        val datePickerState = rememberDatePickerState(
            initialSelectedDateMillis = RemindersPlanner.localDateToDatePickerMillis(selectedDate),
        )
        DatePickerDialog(
            onDismissRequest = { showDatePicker = false },
            confirmButton = {
                TextButton(
                    onClick = {
                        datePickerState.selectedDateMillis?.let { millis ->
                            selectedDate = RemindersPlanner.datePickerMillisToLocalDate(millis)
                        }
                        showDatePicker = false
                    },
                ) {
                    Text("Confirmar")
                }
            },
            dismissButton = {
                TextButton(onClick = { showDatePicker = false }) {
                    Text("Cancelar")
                }
            },
        ) {
            DatePicker(state = datePickerState)
        }
    }

    if (showTimePicker) {
        val timePickerState = rememberTimePickerState(
            initialHour = selectedHour,
            initialMinute = selectedMinute,
            is24Hour = true,
        )
        ReminderTimePickerDialog(
            title = "Horário do lembrete",
            state = timePickerState,
            onDismiss = { showTimePicker = false },
            onConfirm = {
                selectedHour = timePickerState.hour
                selectedMinute = timePickerState.minute
                showTimePicker = false
            },
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun NotificationSettings(state: Workspace, store: Store) {
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val scope = rememberCoroutineScope()

    var localEnabled by remember { mutableStateOf(Reminders.isLocalNotificationsEnabled(context)) }
    var digestEnabled by remember { mutableStateOf(Reminders.isDailyDigestEnabled(context)) }
    var digestTime by remember { mutableStateOf(Reminders.getDailyDigestTime(context)) }
    var hasPermission by remember { mutableStateOf(Reminders.hasNotificationPermission(context)) }
    var canExact by remember { mutableStateOf(Reminders.canScheduleExactAlarms(context)) }
    var showTimePicker by remember { mutableStateOf(false) }
    var feedback by remember { mutableStateOf<String?>(null) }

    val permissionLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.RequestPermission(),
    ) { granted ->
        hasPermission = Reminders.hasNotificationPermission(context)
        if (granted || hasPermission) {
            localEnabled = true
            scope.launch(Dispatchers.IO) {
                Reminders.setLocalNotificationsEnabled(context, true)
                Reminders.update(context, state)
            }
            feedback = "Notificações ativadas neste aparelho."
        } else {
            val activity = context.findActivity()
            val canAskAgain = Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
                activity != null &&
                activity.shouldShowRequestPermissionRationale(Manifest.permission.POST_NOTIFICATIONS)
            if (!canAskAgain) {
                launchSettingsSafely(context, Reminders.buildNotificationSettingsIntent(context))
            } else {
                feedback = "Permissão de notificação negada."
            }
        }
    }

    DisposableEffect(lifecycleOwner) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) {
                val nowPermitted = Reminders.hasNotificationPermission(context)
                val nowExact = Reminders.canScheduleExactAlarms(context)
                val changed = nowPermitted != hasPermission || nowExact != canExact
                hasPermission = nowPermitted
                canExact = nowExact
                if (changed && nowPermitted) {
                    scope.launch(Dispatchers.IO) {
                        Reminders.update(context, state)
                    }
                }
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose { lifecycleOwner.lifecycle.removeObserver(observer) }
    }

    LaunchedEffect(state.user.id) {
        runCatching {
            withContext(Dispatchers.IO) {
                RemindersApi.fetchPushPreferences(store.api)
            }
        }.onSuccess { remote ->
            if (remote.dailyDigestEnabled != digestEnabled || remote.dailyDigestTime != digestTime) {
                digestEnabled = remote.dailyDigestEnabled
                digestTime = remote.dailyDigestTime
                withContext(Dispatchers.IO) {
                    Reminders.setDailyDigestPreferences(context, remote.dailyDigestEnabled, remote.dailyDigestTime)
                }
            }
        }
    }

    Surface(
        shape = RoundedCornerShape(14.dp),
        color = MaterialTheme.colorScheme.surfaceVariant,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.secondary.copy(alpha = 0.2f)),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text(
                text = "Notificações",
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier.semantics { heading() },
            )

            if (!hasPermission) {
                Surface(
                    shape = RoundedCornerShape(10.dp),
                    color = MaterialTheme.colorScheme.error.copy(alpha = 0.12f),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.NotificationsOff,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.error,
                            modifier = Modifier.size(20.dp),
                        )
                        Text(
                            text = "Permissão de notificação desativada neste aparelho.",
                            style = MaterialTheme.typography.bodySmall,
                            modifier = Modifier.weight(1f),
                        )
                        TextButton(
                            onClick = {
                                requestOrOpenNotificationSettings(context, permissionLauncher)
                            },
                        ) {
                            Text("Ativar")
                        }
                    }
                }
            } else if (localEnabled && Build.VERSION.SDK_INT >= Build.VERSION_CODES.S && !canExact) {
                Surface(
                    shape = RoundedCornerShape(10.dp),
                    color = MaterialTheme.colorScheme.secondary.copy(alpha = 0.14f),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.AccessTime,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.primary,
                            modifier = Modifier.size(20.dp),
                        )
                        Text(
                            text = "Alarmes exatos desativados — lembretes podem atrasar alguns minutos.",
                            style = MaterialTheme.typography.bodySmall,
                            modifier = Modifier.weight(1f),
                        )
                        TextButton(
                            onClick = {
                                Reminders.buildExactAlarmSettingsIntent(context)?.let { intent ->
                                    launchSettingsSafely(context, intent)
                                }
                            },
                        ) {
                            Text("Permitir")
                        }
                    }
                }
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = "Notificações locais",
                        style = MaterialTheme.typography.bodyLarge,
                    )
                    Text(
                        text = "Lembretes automáticos para tarefas com horário",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                Spacer(modifier = Modifier.width(12.dp))
                Switch(
                    checked = localEnabled,
                    onCheckedChange = { checked ->
                        localEnabled = checked
                        feedback = null
                        if (checked && !hasPermission) {
                            requestOrOpenNotificationSettings(context, permissionLauncher)
                        }
                        scope.launch(Dispatchers.IO) {
                            Reminders.setLocalNotificationsEnabled(context, checked)
                            if (checked) {
                                Reminders.update(context, state)
                            }
                        }
                    },
                )
            }

            if (localEnabled) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = "Resumo diário",
                            style = MaterialTheme.typography.bodyLarge,
                        )
                        Text(
                            text = "\"X tarefas para hoje\"",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    Spacer(modifier = Modifier.width(12.dp))
                    Switch(
                        checked = digestEnabled,
                        onCheckedChange = { checked ->
                            digestEnabled = checked
                            feedback = null
                            scope.launch {
                                withContext(Dispatchers.IO) {
                                    Reminders.setDailyDigestPreferences(context, checked, digestTime)
                                }
                                runCatching {
                                    withContext(Dispatchers.IO) {
                                        RemindersApi.updatePushPreferences(
                                            store.api,
                                            PushPreferences(checked, digestTime),
                                        )
                                    }
                                }.onSuccess { saved ->
                                    digestEnabled = saved.dailyDigestEnabled
                                    digestTime = saved.dailyDigestTime
                                    withContext(Dispatchers.IO) {
                                        Reminders.setDailyDigestPreferences(
                                            context,
                                            saved.dailyDigestEnabled,
                                            saved.dailyDigestTime,
                                        )
                                    }
                                    feedback = if (saved.dailyDigestEnabled) {
                                        "Resumo diário ativado para ${saved.dailyDigestTime}."
                                    } else {
                                        "Resumo diário desativado."
                                    }
                                }
                            }
                        },
                    )
                }

                if (digestEnabled) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable { showTimePicker = true }
                            .padding(vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text(
                            text = "Horário do resumo",
                            style = MaterialTheme.typography.bodyMedium,
                        )
                        OutlinedButton(onClick = { showTimePicker = true }) {
                            Icon(
                                imageVector = Icons.Outlined.AccessTime,
                                contentDescription = null,
                                modifier = Modifier.size(16.dp),
                            )
                            Spacer(modifier = Modifier.width(6.dp))
                            Text(digestTime)
                        }
                    }
                }
            }

            if (feedback != null) {
                Text(
                    text = feedback!!,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.tertiary,
                )
            }
        }
    }

    if (showTimePicker) {
        val (initHour, initMinute) = RemindersPlanner.parseDigestTime(digestTime)
        val timePickerState = rememberTimePickerState(
            initialHour = initHour,
            initialMinute = initMinute,
            is24Hour = true,
        )
        ReminderTimePickerDialog(
            title = "Horário do resumo diário",
            state = timePickerState,
            onDismiss = { showTimePicker = false },
            onConfirm = {
                val formatted = RemindersPlanner.formatDigestTime(timePickerState.hour, timePickerState.minute)
                digestTime = formatted
                showTimePicker = false
                scope.launch {
                    withContext(Dispatchers.IO) {
                        Reminders.setDailyDigestPreferences(context, digestEnabled, formatted)
                    }
                    runCatching {
                        withContext(Dispatchers.IO) {
                            RemindersApi.updatePushPreferences(
                                store.api,
                                PushPreferences(digestEnabled, formatted),
                            )
                        }
                    }.onSuccess { saved ->
                        digestEnabled = saved.dailyDigestEnabled
                        digestTime = saved.dailyDigestTime
                        withContext(Dispatchers.IO) {
                            Reminders.setDailyDigestPreferences(
                                context,
                                saved.dailyDigestEnabled,
                                saved.dailyDigestTime,
                            )
                        }
                        feedback = "Resumo diário atualizado para ${saved.dailyDigestTime}."
                    }
                }
            },
        )
    }
}

@Composable
fun NotificationPrompt(state: Workspace, store: Store) {
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val scope = rememberCoroutineScope()

    var hasPermission by remember { mutableStateOf(Reminders.hasNotificationPermission(context)) }
    var dismissed by remember { mutableStateOf(Reminders.isPromptDismissed(context)) }
    val localEnabled = remember { Reminders.isLocalNotificationsEnabled(context) }

    val permissionLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.RequestPermission(),
    ) { granted ->
        hasPermission = Reminders.hasNotificationPermission(context)
        if (granted || hasPermission) {
            Reminders.setPromptDismissed(context, true)
            dismissed = true
            scope.launch(Dispatchers.IO) {
                Reminders.setLocalNotificationsEnabled(context, true)
                Reminders.update(context, state)
            }
            store.message("Notificações ativadas neste aparelho!")
        } else {
            val activity = context.findActivity()
            val canAskAgain = Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
                activity != null &&
                activity.shouldShowRequestPermissionRationale(Manifest.permission.POST_NOTIFICATIONS)
            if (!canAskAgain) {
                launchSettingsSafely(context, Reminders.buildNotificationSettingsIntent(context))
            } else {
                store.message("Permissão negada. Você pode ativar depois em Ajustes.")
            }
        }
    }

    DisposableEffect(lifecycleOwner) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) {
                val nowPermitted = Reminders.hasNotificationPermission(context)
                if (nowPermitted && !hasPermission) {
                    hasPermission = true
                    Reminders.setPromptDismissed(context, true)
                    dismissed = true
                    scope.launch(Dispatchers.IO) {
                        Reminders.update(context, state)
                    }
                } else {
                    hasPermission = nowPermitted
                }
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose { lifecycleOwner.lifecycle.removeObserver(observer) }
    }

    val visible = !dismissed && localEnabled && !hasPermission

    AnimatedVisibility(visible = visible) {
        Surface(
            shape = RoundedCornerShape(14.dp),
            color = MaterialTheme.colorScheme.surfaceVariant,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 6.dp),
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Icon(
                        imageVector = Icons.Outlined.NotificationsActive,
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.primary,
                        modifier = Modifier.size(22.dp),
                    )
                    Text(
                        text = "Ative as notificações para receber lembretes das suas tarefas com horário.",
                        style = MaterialTheme.typography.bodyMedium,
                        modifier = Modifier.weight(1f),
                    )
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.End,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    TextButton(
                        onClick = {
                            Reminders.setPromptDismissed(context, true)
                            dismissed = true
                        },
                    ) {
                        Text("Agora não")
                    }
                    Spacer(modifier = Modifier.width(8.dp))
                    Button(
                        onClick = {
                            requestOrOpenNotificationSettings(context, permissionLauncher)
                        },
                    ) {
                        Text("Ativar agora")
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ReminderTimePickerDialog(
    title: String,
    state: androidx.compose.material3.TimePickerState,
    onDismiss: () -> Unit,
    onConfirm: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = {
            Text(
                text = title,
                style = MaterialTheme.typography.titleMedium,
            )
        },
        text = {
            Column(
                modifier = Modifier.fillMaxWidth(),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Spacer(modifier = Modifier.height(4.dp))
                TimePicker(state = state)
            }
        },
        confirmButton = {
            TextButton(onClick = onConfirm) {
                Text("Confirmar")
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("Cancelar")
            }
        },
    )
}

private fun requestOrOpenNotificationSettings(
    context: Context,
    launcher: androidx.activity.result.ActivityResultLauncher<String>,
) {
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
        val granted = context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) ==
            android.content.pm.PackageManager.PERMISSION_GRANTED
        if (!granted) {
            launcher.launch(Manifest.permission.POST_NOTIFICATIONS)
            return
        }
    }
    launchSettingsSafely(context, Reminders.buildNotificationSettingsIntent(context))
}

private fun launchSettingsSafely(context: Context, intent: Intent) {
    val prepared = if (context.findActivity() == null) {
        intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    } else {
        intent
    }
    try {
        context.startActivity(prepared)
    } catch (_: ActivityNotFoundException) {
        // Fallback to general application details settings on exotic ROMs.
        val fallback = Intent(android.provider.Settings.ACTION_APPLICATION_DETAILS_SETTINGS).apply {
            data = android.net.Uri.fromParts("package", context.packageName, null)
            if (context.findActivity() == null) addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        runCatching { context.startActivity(fallback) }
    }
}

private fun Throwable.toUserReminderError(fallback: String): String = when (this) {
    is ApiException -> message ?: fallback
    is IOException -> "Sem conexão com o servidor."
    else -> message?.takeIf { it.isNotBlank() } ?: fallback
}
