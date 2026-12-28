package app.feitin

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test

class AuthValidationTest {
    @Test
    fun acceptsWhatTheServerAccepts() {
        listOf(
            "ana@exemplo.com",
            "  Ana.Silva+tag@Exemplo.COM.BR ",
            "\u00A0ana@exemplo.com\u00A0",
            "joão@exemplo.com",
            "o'neil@exemplo.com",
            "ana@[192.168.0.1]",
        ).forEach { assertNull(it, emailError(it)) }
    }

    @Test
    fun rejectsWhatTheServerRejects() {
        listOf(
            "", "   ", "ana", "ana@", "@exemplo.com", "ana@localhost", "a@b@c.com",
            "ana silva@exemplo.com", "ana@exemplo .com", "Ana <ana@exemplo.com>", "<ana@exemplo.com>",
            "ana@exemplo.com (Ana)", "\"ana\"@exemplo.com", ".ana@exemplo.com", "ana.@exemplo.com",
            "an..a@exemplo.com", "ana@exemplo.com.", "ana@exemplo..com", "ana,bia@exemplo.com",
            "ana@[999.1.1.1]", "a".repeat(250) + "@b.com",
        ).forEach { assertNotNull(it, emailError(it)) }
    }

    @Test
    fun translatesServerValidationMessages() {
        assertEquals("Informe um e-mail válido.", authErrorMessage(400, "email must be a valid address"))
        assertEquals("A senha deve ter pelo menos 10 caracteres.",
            authErrorMessage(400, "password must be at least 10 characters"))
        assertEquals("Link de redefinição inválido, expirado ou já usado.",
            authErrorMessage(403, "reset link is invalid, expired, or already used"))
    }

    @Test
    fun unknownInviteCodeIsReportedAsInvalid() {
        assertEquals("Convite inválido, expirado ou já usado.",
            authErrorMessage(403, "an invite token is required"))
    }

    @Test
    fun recognizesAccountAndListShareLinks() {
        val server = "https://feitin.example.com"
        assertEquals(true, isAuthLink("$server/?invite=abc", server))
        assertEquals(true, isAuthLink("$server/register?invite=abc", server))
        assertEquals(false, isAuthLink("abc", server))
    }

    @Test
    fun neverShowsUnknownServerText() {
        val generic = "Não foi possível concluir o pedido. Confira os dados e tente novamente."
        assertEquals(generic, authErrorMessage(400, "invalid JSON request body"))
        assertEquals(generic, authErrorMessage(500, "internal server error"))
        assertEquals(generic, authErrorMessage(502, null))
    }

    @Test
    fun statusMessagesWinOverServerText() {
        assertEquals("Não foi possível entrar. Confira suas credenciais.",
            authErrorMessage(401, "invalid email or password"))
        assertEquals("Muitas tentativas. Aguarde um pouco e tente novamente.",
            authErrorMessage(429, "too many attempts, try again later"))
    }
}
