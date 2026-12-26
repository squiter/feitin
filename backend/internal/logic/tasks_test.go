package logic_test

import (
	"errors"
	"testing"
	"time"

	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/logic"
	"github.com/squiter/feitin/backend/internal/models"
)

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }

func TestComputeNextDueDate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		rule        models.RecurrenceRule
		currentDue  *string
		completedOn time.Time
		want        string
		wantErr     error
	}{
		{
			name:        "fixed daily on time",
			rule:        models.RecurrenceRule{Mode: models.RecurrenceModeFixed, Unit: models.RecurrenceUnitDay, Interval: 1},
			currentDue:  strPtr("2026-06-15"),
			completedOn: time.Date(2026, 6, 15, 14, 0, 0, 0, time.UTC),
			want:        "2026-06-16",
		},
		{
			name:        "fixed daily catches up when overdue",
			rule:        models.RecurrenceRule{Mode: models.RecurrenceModeFixed, Unit: models.RecurrenceUnitDay, Interval: 2},
			currentDue:  strPtr("2026-06-10"),
			completedOn: time.Date(2026, 6, 15, 14, 0, 0, 0, time.UTC),
			want:        "2026-06-16",
		},
		{
			name:        "after_completion every 2 weeks anchors on completion date",
			rule:        models.RecurrenceRule{Mode: models.RecurrenceModeAfterCompletion, Unit: models.RecurrenceUnitWeek, Interval: 2},
			currentDue:  strPtr("2026-06-01"),
			completedOn: time.Date(2026, 6, 15, 14, 0, 0, 0, time.UTC),
			want:        "2026-06-29",
		},
		{
			name:        "fixed monthly day 31 clamps to Feb 28 on non-leap year",
			rule:        models.RecurrenceRule{Mode: models.RecurrenceModeFixed, Unit: models.RecurrenceUnitMonth, Interval: 1, MaybeDayOfMonth: intPtr(31)},
			currentDue:  strPtr("2026-01-31"),
			completedOn: time.Date(2026, 1, 31, 9, 0, 0, 0, time.UTC),
			want:        "2026-02-28",
		},
		{
			name:        "fixed monthly day 31 clamps to Feb 29 on leap year",
			rule:        models.RecurrenceRule{Mode: models.RecurrenceModeFixed, Unit: models.RecurrenceUnitMonth, Interval: 1, MaybeDayOfMonth: intPtr(31)},
			currentDue:  strPtr("2028-01-31"),
			completedOn: time.Date(2028, 1, 31, 9, 0, 0, 0, time.UTC),
			want:        "2028-02-29",
		},
		{
			name:        "fixed monthly day 31 recovers to Mar 31 from Feb 28",
			rule:        models.RecurrenceRule{Mode: models.RecurrenceModeFixed, Unit: models.RecurrenceUnitMonth, Interval: 1, MaybeDayOfMonth: intPtr(31)},
			currentDue:  strPtr("2026-02-28"),
			completedOn: time.Date(2026, 2, 28, 9, 0, 0, 0, time.UTC),
			want:        "2026-03-31",
		},
		{
			name:        "fixed yearly leap day clamps to Feb 28 next year",
			rule:        models.RecurrenceRule{Mode: models.RecurrenceModeFixed, Unit: models.RecurrenceUnitYear, Interval: 1},
			currentDue:  strPtr("2028-02-29"),
			completedOn: time.Date(2028, 2, 29, 9, 0, 0, 0, time.UTC),
			want:        "2029-02-28",
		},
		{
			name: "fixed weekly specific weekdays (Mon/Wed/Fri) advances within same week",
			rule: models.RecurrenceRule{
				Mode:     models.RecurrenceModeFixed,
				Unit:     models.RecurrenceUnitWeek,
				Interval: 1,
				Weekdays: []time.Weekday{time.Friday, time.Monday, time.Wednesday},
			},
			currentDue:  strPtr("2026-06-15"), // Monday
			completedOn: time.Date(2026, 6, 15, 9, 0, 0, 0, time.UTC),
			want:        "2026-06-17", // Wednesday
		},
		{
			name: "fixed weekly specific weekdays wraps to next interval week",
			rule: models.RecurrenceRule{
				Mode:     models.RecurrenceModeFixed,
				Unit:     models.RecurrenceUnitWeek,
				Interval: 2,
				Weekdays: []time.Weekday{time.Monday, time.Friday},
			},
			currentDue:  strPtr("2026-06-19"), // Friday
			completedOn: time.Date(2026, 6, 19, 9, 0, 0, 0, time.UTC),
			want:        "2026-06-29", // Monday two weeks after week of Jun 14
		},
		{
			name:        "invalid interval rejected",
			rule:        models.RecurrenceRule{Mode: models.RecurrenceModeFixed, Unit: models.RecurrenceUnitDay, Interval: 0},
			completedOn: time.Date(2026, 6, 15, 9, 0, 0, 0, time.UTC),
			wantErr:     domainerrors.ErrInvalidInput,
		},
		{
			name:        "day_of_month on weekly unit rejected",
			rule:        models.RecurrenceRule{Mode: models.RecurrenceModeFixed, Unit: models.RecurrenceUnitWeek, Interval: 1, MaybeDayOfMonth: intPtr(10)},
			completedOn: time.Date(2026, 6, 15, 9, 0, 0, 0, time.UTC),
			wantErr:     domainerrors.ErrInvalidInput,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := logic.ComputeNextDueDate(tc.rule, tc.currentDue, tc.completedOn)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("ComputeNextDueDate err = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ComputeNextDueDate unexpected err: %v", err)
			}
			if got != tc.want {
				t.Fatalf("ComputeNextDueDate = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestValidateDueDateAndTime(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		date    *string
		timeStr *string
		wantErr error
	}{
		{name: "both nil allowed"},
		{name: "date only allowed", date: strPtr("2026-06-15")},
		{name: "date and time allowed", date: strPtr("2026-06-15"), timeStr: strPtr("14:30")},
		{name: "time without date rejected", timeStr: strPtr("14:30"), wantErr: domainerrors.ErrInvalidInput},
		{name: "invalid date format rejected", date: strPtr("15/06/2026"), wantErr: domainerrors.ErrInvalidInput},
		{name: "invalid calendar date rejected", date: strPtr("2026-02-30"), wantErr: domainerrors.ErrInvalidInput},
		{name: "invalid time format rejected", date: strPtr("2026-06-15"), timeStr: strPtr("25:00"), wantErr: domainerrors.ErrInvalidInput},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := logic.ValidateDueDateAndTime(tc.date, tc.timeStr)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ValidateDueDateAndTime err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestCanAccessAndDeleteProject(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	owner := models.User{ID: "u1", Scope: models.AccountScopeHousehold}
	collaborator := models.User{ID: "u2", Scope: models.AccountScopeHousehold}
	isolated := models.User{ID: "u3", Scope: models.AccountScopeIsolated}

	personal := models.Project{ID: "p1", OwnerUserID: "u1", Visibility: models.ProjectVisibilityPersonal}
	inbox := models.Project{ID: "p2", OwnerUserID: "u1", Visibility: models.ProjectVisibilityPersonal, IsInbox: true}
	shared := models.Project{ID: "p3", OwnerUserID: "u1", Visibility: models.ProjectVisibilityShared}
	deleted := models.Project{ID: "p4", OwnerUserID: "u1", Visibility: models.ProjectVisibilityShared, MaybeDeletedAt: &now}

	if !logic.CanAccessProject(personal, owner) {
		t.Fatal("owner should access personal project")
	}
	if logic.CanAccessProject(personal, collaborator) {
		t.Fatal("other user must not access personal project")
	}
	if !logic.CanAccessProject(shared, collaborator) {
		t.Fatal("household member should access shared project")
	}
	if logic.CanAccessProject(shared, isolated) {
		t.Fatal("isolated user must not access household shared project")
	}
	if logic.CanAccessProject(deleted, owner) {
		t.Fatal("deleted project must not be accessible")
	}
	if err := logic.CanCreateProjectWithVisibility(isolated, models.ProjectVisibilityShared); !errors.Is(err, domainerrors.ErrForbidden) {
		t.Fatalf("isolated creating shared project err = %v, want ErrForbidden", err)
	}
	if err := logic.CanCreateProjectWithVisibility(isolated, models.ProjectVisibilityPersonal); err != nil {
		t.Fatalf("isolated creating personal project unexpected err: %v", err)
	}
	if err := logic.CanDeleteProject(inbox, owner); !errors.Is(err, domainerrors.ErrForbidden) {
		t.Fatalf("deleting inbox err = %v, want ErrForbidden", err)
	}
	if err := logic.CanDeleteProject(personal, collaborator); !errors.Is(err, domainerrors.ErrNotFound) {
		t.Fatalf("deleting other user's personal project err = %v, want ErrNotFound", err)
	}
	if err := logic.CanDeleteProject(personal, owner); err != nil {
		t.Fatalf("owner deleting personal project unexpected err: %v", err)
	}
}

func TestValidatePriorityAndNormalizeLabels(t *testing.T) {
	t.Parallel()

	if got, err := logic.ValidatePriority(0); err != nil || got != 4 {
		t.Fatalf("ValidatePriority(0) = %d, %v; want 4, nil", got, err)
	}
	for _, valid := range []int{1, 2, 3, 4} {
		if got, err := logic.ValidatePriority(valid); err != nil || got != valid {
			t.Fatalf("ValidatePriority(%d) = %d, %v; want %d, nil", valid, got, err, valid)
		}
	}
	for _, bad := range []int{-1, 5, 99} {
		if _, err := logic.ValidatePriority(bad); !errors.Is(err, domainerrors.ErrInvalidInput) {
			t.Fatalf("ValidatePriority(%d) err = %v, want ErrInvalidInput", bad, err)
		}
	}

	got, err := logic.NormalizeLabels([]string{"@Casa", " urgente ", "casa", "", "@"})
	if err != nil {
		t.Fatalf("NormalizeLabels unexpected err: %v", err)
	}
	if len(got) != 2 || got[0] != "casa" || got[1] != "urgente" {
		t.Fatalf("NormalizeLabels = %v, want [casa urgente]", got)
	}
	if _, err := logic.NormalizeLabels([]string{"has space"}); !errors.Is(err, domainerrors.ErrInvalidInput) {
		t.Fatalf("NormalizeLabels whitespace err = %v, want ErrInvalidInput", err)
	}
}

func TestProjectSharingPermissionsAndQuota(t *testing.T) {
	owner := models.User{ID: "u1", Role: models.UserRoleMember, InviteQuota: 3}
	collab := models.User{ID: "u2", Role: models.UserRoleMember, InviteQuota: 3}
	admin := models.User{ID: "u3", Role: models.UserRoleAdmin, InviteQuota: 3}

	proj := models.Project{ID: "p1", OwnerUserID: "u1"}
	inbox := models.Project{ID: "p2", OwnerUserID: "u1", IsInbox: true}

	if err := logic.CanShareProject(proj, owner); err != nil {
		t.Fatalf("owner should be able to share project: %v", err)
	}
	if err := logic.CanShareProject(proj, collab); !errors.Is(err, domainerrors.ErrForbidden) {
		t.Fatalf("collaborator share err = %v, want ErrForbidden", err)
	}
	if err := logic.CanShareProject(inbox, owner); !errors.Is(err, domainerrors.ErrForbidden) {
		t.Fatalf("inbox share err = %v, want ErrForbidden", err)
	}

	if err := logic.CanManageProjectMetadata(proj, owner); err != nil {
		t.Fatalf("owner should manage metadata: %v", err)
	}
	if err := logic.CanManageProjectMetadata(proj, collab); !errors.Is(err, domainerrors.ErrForbidden) {
		t.Fatalf("collaborator manage metadata err = %v, want ErrForbidden", err)
	}

	if err := logic.CanRemoveProjectMember(proj, owner, "u2"); err != nil {
		t.Fatalf("owner should remove member: %v", err)
	}
	if err := logic.CanRemoveProjectMember(proj, collab, "u2"); err != nil {
		t.Fatalf("member should be able to leave: %v", err)
	}
	if err := logic.CanRemoveProjectMember(proj, collab, "u3"); !errors.Is(err, domainerrors.ErrForbidden) {
		t.Fatalf("collaborator removing other err = %v, want ErrForbidden", err)
	}

	if rem, err := logic.CanCreateAccountInvite(owner, 0); err != nil || rem != 2 {
		t.Fatalf("CanCreateAccountInvite(0) = %d, %v; want 2, nil", rem, err)
	}
	if rem, err := logic.CanCreateAccountInvite(owner, 2); err != nil || rem != 0 {
		t.Fatalf("CanCreateAccountInvite(2) = %d, %v; want 0, nil", rem, err)
	}
	if _, err := logic.CanCreateAccountInvite(owner, 3); !errors.Is(err, domainerrors.ErrForbidden) {
		t.Fatalf("CanCreateAccountInvite(3) err = %v, want ErrForbidden", err)
	}
	if rem, err := logic.CanCreateAccountInvite(admin, 100); err != nil || rem != -1 {
		t.Fatalf("admin CanCreateAccountInvite(100) = %d, %v; want -1, nil", rem, err)
	}
}
