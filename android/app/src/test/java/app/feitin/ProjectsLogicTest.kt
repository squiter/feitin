package app.feitin

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ProjectsLogicTest {

    private val householdOwner = User(
        id = "u-owner",
        email = "owner@example.com",
        displayName = "Owner",
        role = "member",
        scope = "household",
    )

    private val householdCollab = User(
        id = "u-collab",
        email = "collab@example.com",
        displayName = "Collab",
        role = "member",
        scope = "household",
    )

    private val isolatedUser = User(
        id = "u-iso",
        email = "iso@example.com",
        displayName = "Isolated",
        role = "member",
        scope = "isolated",
    )

    @Test
    fun `ownership and visibility rules enforce inbox, collaborator, and isolated boundaries`() {
        val inbox = Project(id = "inbox", ownerUserId = "u-owner", name = "Inbox", visibility = "personal", isInbox = true)
        val shared = Project(id = "p1", ownerUserId = "u-owner", name = "Casa", visibility = "shared")
        val isoShared = Project(id = "p2", ownerUserId = "u-iso", name = "Viagem", visibility = "shared")
        val isoPersonal = Project(id = "p3", ownerUserId = "u-iso", name = "Pessoal", visibility = "personal")

        assertTrue(canUseSharedProjects(householdOwner))
        assertFalse(canUseSharedProjects(isolatedUser))

        assertFalse(canManageProject(inbox, householdOwner))
        assertTrue(canManageProject(shared, householdOwner))
        assertFalse(canManageProject(shared, householdCollab))

        assertTrue(canEditProjectVisibility(shared, householdOwner))
        assertFalse(canEditProjectVisibility(shared, householdCollab))
        assertFalse(canEditProjectVisibility(inbox, householdOwner))

        // Isolated owner can still revoke sharing on a list that became shared via per-list invite.
        assertTrue(canEditProjectVisibility(isoShared, isolatedUser))
        assertFalse(canEditProjectVisibility(isoPersonal, isolatedUser))

        assertTrue(isVisibilityRevocation("shared", "personal"))
        assertFalse(isVisibilityRevocation("personal", "shared"))
        assertFalse(isVisibilityRevocation("shared", "shared"))
    }

    @Test
    fun `parseProjectSharesSummary handles owner, members, pending invites, and null display names`() {
        val raw = """
            {
              "owner": {"user_id": "u1", "email": "a@example.com", "display_name": null},
              "members": [
                {"user_id": "u2", "email": "b@example.com", "display_name": "Bia", "role": "editor", "created_at": "2026-06-01T10:00:00Z"}
              ],
              "pending_invites": [
                {"id": "inv1", "invitee_email": "c@example.com", "status": "pending", "created_at": "2026-06-02T10:00:00Z"}
              ]
            }
        """.trimIndent()

        val summary = parseProjectSharesSummary(JSONObject(raw))
        assertEquals("u1", summary.owner.userId)
        assertEquals("", summary.owner.displayName)
        assertEquals(1, summary.members.size)
        assertEquals("Bia", summary.members[0].displayName)
        assertEquals(1, summary.pendingInvites.size)
        assertEquals("c@example.com", summary.pendingInvites[0].inviteeEmail)
    }

    @Test
    fun `parseShareProjectOutcome distinguishes existing project invite and account invite with quota`() {
        val projectInviteJson = JSONObject(
            """
            {
              "kind": "project_invite",
              "invite": {"id": "inv-1", "invitee_email": "friend@example.com", "status": "pending", "created_at": "2026-06-01T00:00:00Z"}
            }
            """.trimIndent(),
        )
        val projectOutcome = parseShareProjectOutcome(projectInviteJson)
        assertEquals("project_invite", projectOutcome.kind)
        assertEquals("inv-1", projectOutcome.invite?.id)
        assertNull(projectOutcome.inviteUrl)
        assertNull(projectOutcome.remainingQuota)

        val accountInviteJson = JSONObject(
            """
            {
              "kind": "account_invite",
              "invite_url": "https://feitin.example/register?invite=tok123",
              "token": "tok123",
              "expires_at": "2026-06-08T00:00:00Z",
              "remaining_quota": 2
            }
            """.trimIndent(),
        )
        val accountOutcome = parseShareProjectOutcome(accountInviteJson)
        assertEquals("account_invite", accountOutcome.kind)
        assertEquals("https://feitin.example/register?invite=tok123", accountOutcome.inviteUrl)
        assertEquals(2, accountOutcome.remainingQuota)

        val adminInviteJson = JSONObject(
            """
            {
              "kind": "account_invite",
              "invite_url": "https://feitin.example/register?invite=tok999",
              "remaining_quota": -1
            }
            """.trimIndent(),
        )
        assertEquals(-1, parseShareProjectOutcome(adminInviteJson).remainingQuota)
    }

    @Test
    fun `parseIncomingProjectInvites falls back to email when inviter name is blank`() {
        val raw = """
            {
              "invites": [
                {
                  "id": "i1",
                  "project_id": "p1",
                  "project_name": "Mercado",
                  "project_color": "",
                  "invited_by_name": "",
                  "invited_by_email": "ana@example.com",
                  "created_at": "2026-06-01T00:00:00Z"
                }
              ]
            }
        """.trimIndent()
        val invites = parseIncomingProjectInvites(JSONObject(raw))
        assertEquals(1, invites.size)
        assertEquals(DEFAULT_PROJECT_COLOR_HEX, invites[0].projectColor)
        assertEquals("ana@example.com", invites[0].inviterLabel())
    }

    @Test
    fun `validateProjectName and color helpers handle edge cases`() {
        assertNull(validateProjectName("   "))
        assertNull(validateProjectName("a".repeat(MAX_PROJECT_NAME_LENGTH + 1)))
        assertEquals("Casa", validateProjectName("  Casa  "))

        assertEquals("#fad000", normalizeProjectColorHex("FAD000"))
        assertEquals(DEFAULT_PROJECT_COLOR_HEX, normalizeProjectColorHex("not-a-color"))
        assertEquals(0xFFFAD000.toInt(), parseProjectColorArgb("#fad000"))
        assertEquals("id%201%2F2", encodePathSegment("id 1/2"))
    }
}
