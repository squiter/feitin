package app.feitin

import android.app.Activity
import android.os.Build
import androidx.core.net.toUri
import androidx.activity.compose.BackHandler
import androidx.activity.compose.LocalActivity
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Key
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.contentType
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import androidx.credentials.*
import androidx.credentials.exceptions.GetCredentialException
import androidx.credentials.exceptions.NoCredentialException
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch
import org.json.JSONObject

private suspend fun passkey(activity: Activity, api: Api, name: String? = null): JSONObject {
    if (Build.VERSION.SDK_INT < 28) error("Chaves de acesso exigem Android 9 ou mais recente.")
    val manager = CredentialManager.create(activity)
    val path = "/api/v1/auth/passkeys/" + if (name == null) "login" else "register"
    val challenge = api.request("$path/begin", "POST")
    val options = challenge.getJSONObject("options").getJSONObject("publicKey").toString()
    val credential = if (name == null) {
        val request = GetCredentialRequest(listOf(GetPublicKeyCredentialOption(options)))
        (manager.getCredential(activity, request).credential as PublicKeyCredential).authenticationResponseJson
    } else {
        val result = manager.createCredential(activity, CreatePublicKeyCredentialRequest(options))
        (result as CreatePublicKeyCredentialResponse).registrationResponseJson
    }
    return api.request("$path/finish", "POST", JSONObject()
        .put("challenge_id", challenge.getString("challenge_id"))
        .put("credential", JSONObject(credential)).put("name", name))
}

suspend fun registerPasskey(activity: Activity, api: Api, name: String) {
    passkey(activity, api, name)
}

private enum class Mode(val title: String) {
    Login("Entrar"), Register("Criar conta"), Request("Pedir convite"), Reset("Redefinir senha"),
}

@Composable
fun LoginScreen(account: AccountModel) {
    val api = remember { Api() }
    val activity = requireNotNull(LocalActivity.current)
    val scope = rememberCoroutineScope()
    val warning by account.warning.collectAsStateWithLifecycle()
    var mode by remember { mutableStateOf(Mode.Login) }
    var bootstrap by remember { mutableStateOf(false) }
    var name by remember { mutableStateOf("") }
    var email by remember { mutableStateOf("") }
    var password by remember { mutableStateOf("") }
    var reveal by remember { mutableStateOf(false) }
    var code by remember { mutableStateOf("") }
    var note by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    var sent by remember { mutableStateOf(false) }
    var invalidEmail by remember { mutableStateOf<String?>(null) }
    fun switch(next: Mode) {
        mode = next
        code = ""; password = ""; reveal = false; error = null; invalidEmail = null; sent = false
    }
    BackHandler(mode != Mode.Login && !busy) { switch(Mode.Login) }
    LaunchedEffect(api) {
        try {
            bootstrap = api.request("/api/v1/auth/status").getBoolean("needs_bootstrap")
            if (bootstrap && mode == Mode.Login && !busy) switch(Mode.Register)
        } catch (_: java.io.IOException) {
            error = "Não foi possível conectar ao servidor. Confira sua conexão."
        }
    }

    fun submit(usePasskey: Boolean = false) {
        if (!usePasskey && mode != Mode.Reset) {
            invalidEmail = emailError(email)
            if (invalidEmail != null) return
        }
        busy = true
        error = null
        account.warning.value = null
        scope.launch {
            try {
                if (usePasskey) {
                    account.login(passkey(activity, api))
                    return@launch
                }
                val body = JSONObject()
                if (mode != Mode.Reset) body.put("email", email.trim())
                if (mode != Mode.Request) body.put("password", password)
                if (mode == Mode.Register || mode == Mode.Request) body.put("display_name", name.trim())
                val endpoint = when (mode) {
                    Mode.Login -> "login"
                    Mode.Request -> {
                        body.put("note", note.trim())
                        "invite-requests"
                    }
                    Mode.Register, Mode.Reset -> {
                        val reset = mode == Mode.Reset
                        val raw = code.trim()
                        val token = if (isAuthLink(raw, BuildConfig.SERVER_URL)) {
                            raw.toUri().getQueryParameter(if (reset) "reset" else "invite")
                        } else raw
                        if (reset || !bootstrap) body.put(if (reset) "token" else "invite_token", token)
                        if (reset) "reset-password" else "register"
                    }
                }
                val response = api.request("/api/v1/auth/$endpoint", "POST", body)
                if (mode == Mode.Request) {
                    switch(Mode.Login)
                    sent = true
                } else account.login(response)
            } catch (_: NoCredentialException) {
                error = "Nenhuma chave de acesso encontrada para este servidor. Entre com e-mail e senha."
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                error = when (e) {
                    is GetCredentialException -> "Nenhuma chave de acesso foi selecionada."
                    is ApiException -> authErrorMessage(e.status, e.message)
                    else -> "Não foi possível acessar o Feitin. Confira sua conexão e tente novamente."
                }
            } finally { busy = false }
        }
    }

    val canSubmit = !busy && (mode == Mode.Reset || email.isNotBlank()) &&
        (mode == Mode.Request || password.isNotEmpty()) &&
        ((mode != Mode.Register && mode != Mode.Request) || name.isNotBlank()) &&
        (mode != Mode.Reset && (mode != Mode.Register || bootstrap) || code.isNotBlank())
    val colors = MaterialTheme.colorScheme
    val shape = RoundedCornerShape(14.dp)
    Column(Modifier.fillMaxSize().safeDrawingPadding().imePadding().verticalScroll(rememberScrollState())
        .padding(horizontal = 24.dp, vertical = 32.dp), horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(14.dp, Alignment.CenterVertically)) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(14.dp)) {
            Image(painterResource(R.drawable.ic_feitin), null, Modifier.size(56.dp))
            Column {
                Text("Feitin", color = colors.onBackground, style = MaterialTheme.typography.headlineLarge, fontWeight = FontWeight.Bold)
                Text("Suas tarefas, no seu servidor.", color = colors.onSurfaceVariant, style = MaterialTheme.typography.bodyMedium)
            }
        }
        Spacer(Modifier.height(8.dp))
        if (mode == Mode.Register && bootstrap) Text("Crie a primeira conta de administrador.", color = colors.onBackground)
        if (mode == Mode.Request || mode == Mode.Register) {
            OutlinedTextField(name, { name = it }, Modifier.fillMaxWidth(), label = { Text("Nome") }, singleLine = true, shape = shape)
        }
        if (mode != Mode.Reset) {
            OutlinedTextField(email, { email = it; invalidEmail = null }, Modifier.fillMaxWidth().semantics {
                contentType = ContentType.Username + ContentType.EmailAddress
            }, label = { Text("E-mail") }, singleLine = true, shape = shape,
                isError = invalidEmail != null, supportingText = invalidEmail?.let { { Text(it) } },
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email))
        }
        if (mode == Mode.Reset || (mode == Mode.Register && !bootstrap)) {
            OutlinedTextField(code, { code = it }, Modifier.fillMaxWidth(), singleLine = true, shape = shape,
                label = { Text(if (mode == Mode.Reset) "Link ou código de redefinição" else "Link ou código de convite") })
        }
        if (mode == Mode.Request) {
            OutlinedTextField(note, { note = it }, Modifier.fillMaxWidth(), label = { Text("Mensagem (opcional)") }, shape = shape)
        } else {
            OutlinedTextField(password, { password = it }, Modifier.fillMaxWidth().semantics {
                contentType = if (mode == Mode.Login) ContentType.Password else ContentType.NewPassword
            }, singleLine = true, shape = shape, label = { Text(if (mode == Mode.Reset) "Nova senha" else "Senha") },
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                visualTransformation = if (reveal) VisualTransformation.None else PasswordVisualTransformation(),
                trailingIcon = {
                    IconButton(onClick = { reveal = !reveal }) {
                        Icon(if (reveal) Icons.Default.VisibilityOff else Icons.Default.Visibility,
                            if (reveal) "Ocultar senha" else "Mostrar senha")
                    }
                })
        }
        (error ?: warning)?.let { Text(it, color = colors.error) }
        if (sent) Text("Pedido de convite enviado.", color = colors.tertiary)
        Button(onClick = { submit() }, enabled = canSubmit, shape = shape, modifier = Modifier.fillMaxWidth().heightIn(min = 54.dp)) {
            if (busy) CircularProgressIndicator(Modifier.size(22.dp), strokeWidth = 2.dp)
            else Text(mode.title, fontWeight = FontWeight.Bold)
        }
        if (mode == Mode.Login) {
            if (Build.VERSION.SDK_INT >= 28) FilledTonalButton(onClick = { submit(true) }, enabled = !busy, shape = shape,
                modifier = Modifier.fillMaxWidth().heightIn(min = 50.dp)) {
                Icon(Icons.Default.Key, null); Spacer(Modifier.width(10.dp)); Text("Entrar com chave de acesso")
            }
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                TextButton({ switch(Mode.Register) }, enabled = !busy) { Text("Tenho convite") }
                TextButton({ switch(Mode.Request) }, enabled = !busy) { Text("Pedir convite") }
            }
            TextButton({ switch(Mode.Reset) }, enabled = !busy) { Text("Redefinir senha", color = colors.onSurfaceVariant) }
        } else TextButton({ switch(Mode.Login) }, enabled = !busy) { Text("Voltar para o login") }
    }
}
