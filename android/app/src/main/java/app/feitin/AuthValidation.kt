package app.feitin

// Mirrors NormalizeEmail in backend/internal/logic/auth.go: a bare RFC 5322 addr-spec
// (dot-atom local part; dot-atom or IPv4 literal domain) whose domain contains a dot.
private const val ATOM = """[^\x00-\x20\x7F()<>\[\]:;@\\,."]+"""
private const val DOT_ATOM = """$ATOM(?:\.$ATOM)*"""
private const val OCTET = """(?:25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9]?[0-9])"""
private val ADDRESS = Regex("""$DOT_ATOM@(?:$DOT_ATOM|\[(?:$OCTET\.){3}$OCTET])""")

private const val EMAIL_REQUIRED = "Informe o e-mail."
private const val EMAIL_TOO_LONG = "O e-mail é longo demais."
private const val EMAIL_INVALID = "Informe um e-mail válido."
private const val EMAIL_DOMAIN = "Informe um e-mail com domínio válido, como nome@exemplo.com."

/** The Portuguese problem with [raw] as an e-mail address, or null when the server would accept it. */
internal fun emailError(raw: String): String? {
    // Go's unicode.IsSpace, which differs from Kotlin's trim() on non-breaking spaces.
    val email = raw.trim {
        it in '\t'..'\r' || it == '\u0085' || Character.isSpaceChar(it)
    }.lowercase()
    return when {
        email.isEmpty() -> EMAIL_REQUIRED
        email.toByteArray().size > 254 -> EMAIL_TOO_LONG
        !ADDRESS.matches(email) -> EMAIL_INVALID
        '.' !in email.substringAfter('@') -> EMAIL_DOMAIN
        else -> null
    }
}

/** Whether [raw] is a link this server issues: account links use `/?`, list-share invites `/register?`. */
internal fun isAuthLink(raw: String, serverUrl: String): Boolean =
    raw.startsWith("$serverUrl/?") || raw.startsWith("$serverUrl/register?")

/** Portuguese text for a failed auth request; server text is never shown as is. */
internal fun authErrorMessage(status: Int, serverMessage: String?): String = when (status) {
    401 -> "Não foi possível entrar. Confira suas credenciais."
    429 -> "Muitas tentativas. Aguarde um pouco e tente novamente."
    else -> when (serverMessage) {
        "email is required" -> EMAIL_REQUIRED
        "email is too long" -> EMAIL_TOO_LONG
        "email must be a valid address" -> EMAIL_INVALID
        "email must include a valid domain" -> EMAIL_DOMAIN
        "display name is required" -> "Informe o nome."
        "display name must be at most 80 characters" -> "O nome deve ter no máximo 80 caracteres."
        "password must be at least 10 characters" -> "A senha deve ter pelo menos 10 caracteres."
        "password must be at most 128 characters" -> "A senha deve ter no máximo 128 caracteres."
        "invite has already been used" -> "Este convite já foi usado."
        "invite has expired" -> "Este convite expirou."
        // The form requires a code, and the server also answers "required" for one it does not know.
        "an invite token is required", "invite is invalid, expired, or already used" ->
            "Convite inválido, expirado ou já usado."
        "reset token is required" -> "Informe o link ou código de redefinição."
        "reset link is invalid, expired, or already used" ->
            "Link de redefinição inválido, expirado ou já usado."
        "registration is closed" -> "O cadastro de novas contas está fechado."
        "an account with this email already exists" -> "Já existe uma conta com este e-mail."
        "passkey login session expired" -> "O login com chave de acesso expirou. Tente novamente."
        "invalid request origin" -> "O servidor recusou a origem deste aplicativo."
        else -> "Não foi possível concluir o pedido. Confira os dados e tente novamente."
    }
}
