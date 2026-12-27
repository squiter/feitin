package app.feitin

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class SettingsModelsTest {

    @Test
    fun visibleTabsHideAdminForMemberAndShowForAdmin() {
        assertEquals(
            listOf(SettingsTab.GENERAL, SettingsTab.SECURITY, SettingsTab.DATA),
            visibleSettingsTabs("member"),
        )
        assertEquals(
            listOf(SettingsTab.GENERAL, SettingsTab.SECURITY, SettingsTab.DATA, SettingsTab.ADMIN),
            visibleSettingsTabs("admin"),
        )
    }

    @Test
    fun parsePasskeysIgnoresJsonNullLastUsedAt() {
        val raw = JSONObject(
            """
            {
              "passkeys": [
                {
                  "id": "pk-1",
                  "name": "1Password",
                  "created_at": "2026-05-01T10:00:00Z",
                  "last_used_at": null
                },
                {
                  "id": "pk-2",
                  "name": "Pixel 9",
                  "created_at": "2026-05-02T10:00:00Z",
                  "last_used_at": "2026-05-03T12:30:00Z"
                }
              ]
            }
            """.trimIndent(),
        )

        val passkeys = parsePasskeysResponse(raw)
        assertEquals(2, passkeys.size)
        assertNull(passkeys[0].lastUsedAt)
        assertEquals("2026-05-03T12:30:00Z", passkeys[1].lastUsedAt)
    }

    @Test
    fun parseCreatedApiTokenExtractsTokenAndRawSecret() {
        val raw = JSONObject(
            """
            {
              "token": {
                "id": "tok-1",
                "name": "CLI Mac",
                "created_at": "2026-06-01T08:00:00Z",
                "last_used_at": null
              },
              "raw_token": "ftn_secret_123"
            }
            """.trimIndent(),
        )

        val (item, secret) = parseCreatedApiToken(raw)
        assertEquals("tok-1", item.id)
        assertEquals("CLI Mac", item.name)
        assertNull(item.lastUsedAt)
        assertEquals("ftn_secret_123", secret)
    }

    @Test
    fun inviteAndResetUrlsStripTrailingSlash() {
        val invite = parseInviteResponse(
            JSONObject("""{"id":"inv-1","token":"abc123","scope":"household","expires_at":"2026-06-10T00:00:00Z"}"""),
            "https://tasks.example.com/",
        )
        assertEquals("https://tasks.example.com/?invite=abc123", invite.url)
        assertEquals("household", invite.scope)

        val reset = parsePasswordResetResponse(
            JSONObject("""{"id":"rst-1","token":"xyz789","expires_at":"2026-06-10T00:00:00Z"}"""),
            "https://tasks.example.com",
        )
        assertEquals("https://tasks.example.com/?reset=xyz789", reset.url)
    }

    @Test
    fun validateBackupJsonRejectsUnsupportedOrMalformedPayloads() {
        assertThrows(IllegalArgumentException::class.java) {
            validateBackupJson("")
        }
        assertThrows(IllegalArgumentException::class.java) {
            validateBackupJson("{not json")
        }
        assertThrows(IllegalArgumentException::class.java) {
            validateBackupJson("""{"schema_version":2,"projects":[],"sections":[],"tasks":[]}""")
        }
        assertThrows(IllegalArgumentException::class.java) {
            validateBackupJson("""{"schema_version":1,"projects":[]}""")
        }

        val valid = validateBackupJson("""{"schema_version":1,"projects":[],"sections":[],"tasks":[]}""")
        assertEquals(1, valid.getInt("schema_version"))
    }

    @Test
    fun parseAdminVersionAndBackupsAndUsers() {
        val version = parseAdminVersionResponse(
            JSONObject(
                """
                {
                  "current": "v0.10.0",
                  "latest": "v0.11.0",
                  "update_available": true,
                  "release_url": "https://github.com/squiter/feitin/releases/tag/v0.11.0"
                }
                """.trimIndent(),
            ),
        )
        assertTrue(version.updateAvailable)
        assertEquals("v0.11.0", version.latest)

        val noUpdate = parseAdminVersionResponse(JSONObject("""{"current":"dev","latest":"","update_available":false}"""))
        assertFalse(noUpdate.updateAvailable)

        val backups = parseAdminBackupsResponse(
            JSONObject("""{"backups":[{"filename":"feitin-2026-06-01.db","size_bytes":2048,"created_at":"2026-06-01T03:00:00Z"}]}"""),
        )
        assertEquals(1, backups.size)
        assertEquals("2 KB", formatBackupSize(backups[0].sizeBytes))
        assertEquals("01/06/2026", formatIsoDate(backups[0].createdAt))

        val users = parseAdminUsersResponse(
            JSONObject(
                """
                {
                  "users": [
                    {"id":"u1","email":"a@b.c","display_name":"Ana","role":"admin","scope":"household","created_at":"2026-01-01T00:00:00Z"},
                    {"id":"u2","email":"b@b.c","display_name":"Bia","role":"member","scope":"isolated","created_at":"2026-01-02T00:00:00Z"}
                  ]
                }
                """.trimIndent(),
            ),
        )
        assertEquals("Admin", userRoleBadgeLabel(users[0].role, users[0].scope))
        assertEquals("Independente", userRoleBadgeLabel(users[1].role, users[1].scope))
        assertEquals("Colaborador", userRoleBadgeLabel("member", "household"))
    }
}
