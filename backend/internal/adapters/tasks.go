package adapters

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	tasksdb "github.com/squiter/feitin/backend/internal/db/tasks"
	"github.com/squiter/feitin/backend/internal/logic"
	"github.com/squiter/feitin/backend/internal/models"
)

// ProjectRowToModel converts a SQLite ProjectRow to a domain Project.
func ProjectRowToModel(row tasksdb.ProjectRow) (models.Project, error) {
	createdAt, err := time.Parse(time.RFC3339, row.CreatedAt)
	if err != nil {
		return models.Project{}, fmt.Errorf("parse project created_at: %w", err)
	}
	updatedAt, err := time.Parse(time.RFC3339, row.UpdatedAt)
	if err != nil {
		return models.Project{}, fmt.Errorf("parse project updated_at: %w", err)
	}
	maybeDeletedAt, err := parseOptionalRFC3339(row.MaybeDeletedAt)
	if err != nil {
		return models.Project{}, fmt.Errorf("parse project deleted_at: %w", err)
	}
	return models.Project{
		ID:             row.ID,
		OwnerUserID:    row.OwnerUserID,
		Name:           row.Name,
		Visibility:     models.ProjectVisibility(row.Visibility),
		IsInbox:        row.IsInbox == 1,
		Color:          row.Color,
		SortOrder:      row.SortOrder,
		CreatedAt:      createdAt.UTC(),
		UpdatedAt:      updatedAt.UTC(),
		MaybeDeletedAt: maybeDeletedAt,
	}, nil
}

// ProjectModelToRow converts a domain Project to a SQLite ProjectRow.
func ProjectModelToRow(p models.Project) tasksdb.ProjectRow {
	isInbox := 0
	if p.IsInbox {
		isInbox = 1
	}
	return tasksdb.ProjectRow{
		ID:             p.ID,
		OwnerUserID:    p.OwnerUserID,
		Name:           p.Name,
		Visibility:     string(p.Visibility),
		IsInbox:        isInbox,
		Color:          p.Color,
		SortOrder:      p.SortOrder,
		CreatedAt:      p.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:      p.UpdatedAt.UTC().Format(time.RFC3339),
		MaybeDeletedAt: formatOptionalRFC3339(p.MaybeDeletedAt),
	}
}

// SectionRowToModel converts a SQLite SectionRow to a domain Section.
func SectionRowToModel(row tasksdb.SectionRow) (models.Section, error) {
	createdAt, err := time.Parse(time.RFC3339, row.CreatedAt)
	if err != nil {
		return models.Section{}, fmt.Errorf("parse section created_at: %w", err)
	}
	updatedAt, err := time.Parse(time.RFC3339, row.UpdatedAt)
	if err != nil {
		return models.Section{}, fmt.Errorf("parse section updated_at: %w", err)
	}
	maybeDeletedAt, err := parseOptionalRFC3339(row.MaybeDeletedAt)
	if err != nil {
		return models.Section{}, fmt.Errorf("parse section deleted_at: %w", err)
	}
	return models.Section{
		ID:             row.ID,
		ProjectID:      row.ProjectID,
		Name:           row.Name,
		SortOrder:      row.SortOrder,
		CreatedAt:      createdAt.UTC(),
		UpdatedAt:      updatedAt.UTC(),
		MaybeDeletedAt: maybeDeletedAt,
	}, nil
}

// SectionModelToRow converts a domain Section to a SQLite SectionRow.
func SectionModelToRow(s models.Section) tasksdb.SectionRow {
	return tasksdb.SectionRow{
		ID:             s.ID,
		ProjectID:      s.ProjectID,
		Name:           s.Name,
		SortOrder:      s.SortOrder,
		CreatedAt:      s.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:      s.UpdatedAt.UTC().Format(time.RFC3339),
		MaybeDeletedAt: formatOptionalRFC3339(s.MaybeDeletedAt),
	}
}

// TaskRowToModel converts a SQLite TaskRow to a domain Task.
func TaskRowToModel(row tasksdb.TaskRow) (models.Task, error) {
	createdAt, err := time.Parse(time.RFC3339, row.CreatedAt)
	if err != nil {
		return models.Task{}, fmt.Errorf("parse task created_at: %w", err)
	}
	updatedAt, err := time.Parse(time.RFC3339, row.UpdatedAt)
	if err != nil {
		return models.Task{}, fmt.Errorf("parse task updated_at: %w", err)
	}
	maybeCompletedAt, err := parseOptionalRFC3339(row.MaybeCompletedAt)
	if err != nil {
		return models.Task{}, fmt.Errorf("parse task completed_at: %w", err)
	}
	maybeDeletedAt, err := parseOptionalRFC3339(row.MaybeDeletedAt)
	if err != nil {
		return models.Task{}, fmt.Errorf("parse task deleted_at: %w", err)
	}

	var maybeRecurrence *models.RecurrenceRule
	if row.MaybeRecurrenceMode != nil && row.MaybeRecurrenceUnit != nil && row.MaybeRecurrenceInterval != nil {
		weekdays, err := parseWeekdaysCSV(row.MaybeRecurrenceWeekdays)
		if err != nil {
			return models.Task{}, err
		}
		rule := models.RecurrenceRule{
			Mode:            models.RecurrenceMode(*row.MaybeRecurrenceMode),
			Unit:            models.RecurrenceUnit(*row.MaybeRecurrenceUnit),
			Interval:        *row.MaybeRecurrenceInterval,
			MaybeDayOfMonth: cloneIntPtr(row.MaybeRecurrenceDay),
			Weekdays:        weekdays,
		}
		maybeRecurrence = &rule
	}

	priority := row.Priority
	if priority < 1 || priority > 4 {
		priority = logic.DefaultTaskPriority
	}
	labels := parseLabelsJSON(row.LabelsJSON)

	return models.Task{
		ID:               row.ID,
		Code:             row.Code,
		ProjectID:        row.ProjectID,
		MaybeSectionID:   cloneStringPtr(row.MaybeSectionID),
		CreatedByUserID:  row.CreatedByUserID,
		Title:            row.Title,
		Description:      row.Description,
		Priority:         priority,
		Labels:           labels,
		MaybeDueDate:     cloneStringPtr(row.MaybeDueDate),
		MaybeDueTime:     cloneStringPtr(row.MaybeDueTime),
		MaybeDeadline:    cloneStringPtr(row.MaybeDeadline),
		MaybeRecurrence:  maybeRecurrence,
		MaybeCompletedAt: maybeCompletedAt,
		SortOrder:        row.SortOrder,
		CreatedAt:        createdAt.UTC(),
		UpdatedAt:        updatedAt.UTC(),
		MaybeDeletedAt:   maybeDeletedAt,
	}, nil
}

// TaskModelToRow converts a domain Task to a SQLite TaskRow.
func TaskModelToRow(t models.Task) tasksdb.TaskRow {
	priority := t.Priority
	if priority < 1 || priority > 4 {
		priority = logic.DefaultTaskPriority
	}
	labelsJSON := "[]"
	if len(t.Labels) > 0 {
		if encoded, err := json.Marshal(t.Labels); err == nil {
			labelsJSON = string(encoded)
		}
	}
	row := tasksdb.TaskRow{
		ID:               t.ID,
		Code:             t.Code,
		ProjectID:        t.ProjectID,
		MaybeSectionID:   cloneStringPtr(t.MaybeSectionID),
		CreatedByUserID:  t.CreatedByUserID,
		Title:            t.Title,
		Description:      t.Description,
		Priority:         priority,
		LabelsJSON:       labelsJSON,
		MaybeDueDate:     cloneStringPtr(t.MaybeDueDate),
		MaybeDueTime:     cloneStringPtr(t.MaybeDueTime),
		MaybeDeadline:    cloneStringPtr(t.MaybeDeadline),
		MaybeCompletedAt: formatOptionalRFC3339(t.MaybeCompletedAt),
		SortOrder:        t.SortOrder,
		CreatedAt:        t.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:        t.UpdatedAt.UTC().Format(time.RFC3339),
		MaybeDeletedAt:   formatOptionalRFC3339(t.MaybeDeletedAt),
	}

	if t.MaybeRecurrence != nil {
		mode := string(t.MaybeRecurrence.Mode)
		unit := string(t.MaybeRecurrence.Unit)
		interval := t.MaybeRecurrence.Interval
		row.MaybeRecurrenceMode = &mode
		row.MaybeRecurrenceUnit = &unit
		row.MaybeRecurrenceInterval = &interval
		row.MaybeRecurrenceDay = cloneIntPtr(t.MaybeRecurrence.MaybeDayOfMonth)
		if csv := logic.FormatWeekdaysCSV(t.MaybeRecurrence.Weekdays); csv != "" {
			row.MaybeRecurrenceWeekdays = &csv
		}
	}

	return row
}

// CommentRowToModel converts a SQLite CommentRow to a domain Comment.
func CommentRowToModel(row tasksdb.CommentRow) (models.Comment, error) {
	createdAt, err := time.Parse(time.RFC3339, row.CreatedAt)
	if err != nil {
		return models.Comment{}, fmt.Errorf("parse comment created_at: %w", err)
	}
	updatedAt, err := time.Parse(time.RFC3339, row.UpdatedAt)
	if err != nil {
		return models.Comment{}, fmt.Errorf("parse comment updated_at: %w", err)
	}
	maybeDeletedAt, err := parseOptionalRFC3339(row.MaybeDeletedAt)
	if err != nil {
		return models.Comment{}, fmt.Errorf("parse comment deleted_at: %w", err)
	}
	return models.Comment{
		ID:                row.ID,
		TaskID:            row.TaskID,
		MaybeAuthorUserID: cloneStringPtr(row.MaybeAuthorUserID),
		AuthorName:        row.AuthorName,
		Body:              row.Body,
		CreatedAt:         createdAt.UTC(),
		UpdatedAt:         updatedAt.UTC(),
		MaybeDeletedAt:    maybeDeletedAt,
	}, nil
}

// CommentModelToRow converts a domain Comment to a SQLite CommentRow.
func CommentModelToRow(c models.Comment) tasksdb.CommentRow {
	return tasksdb.CommentRow{
		ID:                c.ID,
		TaskID:            c.TaskID,
		MaybeAuthorUserID: cloneStringPtr(c.MaybeAuthorUserID),
		AuthorName:        c.AuthorName,
		Body:              c.Body,
		CreatedAt:         c.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:         c.UpdatedAt.UTC().Format(time.RFC3339),
		MaybeDeletedAt:    formatOptionalRFC3339(c.MaybeDeletedAt),
	}
}

func parseOptionalRFC3339(maybe *string) (*time.Time, error) {
	if maybe == nil || *maybe == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, *maybe)
	if err != nil {
		return nil, err
	}
	utc := parsed.UTC()
	return &utc, nil
}

func formatOptionalRFC3339(maybe *time.Time) *string {
	if maybe == nil {
		return nil
	}
	formatted := maybe.UTC().Format(time.RFC3339)
	return &formatted
}

func parseLabelsJSON(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "[]" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

func parseWeekdaysCSV(maybeCSV *string) ([]time.Weekday, error) {
	if maybeCSV == nil || strings.TrimSpace(*maybeCSV) == "" {
		return nil, nil
	}
	parts := strings.Split(*maybeCSV, ",")
	out := make([]time.Weekday, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < int(time.Sunday) || n > int(time.Saturday) {
			return nil, fmt.Errorf("invalid weekday value %q", p)
		}
		out = append(out, time.Weekday(n))
	}
	return out, nil
}

func cloneStringPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneIntPtr(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// ProjectOwnerFromRow converts a ProjectOwnerRow to a domain ProjectOwnerSummary.
func ProjectOwnerFromRow(row tasksdb.ProjectOwnerRow) models.ProjectOwnerSummary {
	return models.ProjectOwnerSummary{
		UserID:      row.UserID,
		Email:       row.Email,
		DisplayName: row.DisplayName,
	}
}

// ProjectMemberFromRow converts a ProjectMemberRow to a domain ProjectMember.
func ProjectMemberFromRow(row tasksdb.ProjectMemberRow) (models.ProjectMember, error) {
	createdAt, err := time.Parse(time.RFC3339, row.CreatedAt)
	if err != nil {
		return models.ProjectMember{}, fmt.Errorf("parse project member created_at: %w", err)
	}
	return models.ProjectMember{
		ProjectID:   row.ProjectID,
		UserID:      row.UserID,
		Email:       row.Email,
		DisplayName: row.DisplayName,
		Role:        models.ProjectMemberRole(row.Role),
		CreatedAt:   createdAt.UTC(),
	}, nil
}

// ProjectShareInviteFromRow converts a ProjectShareInviteRow to a domain ProjectShareInvite.
func ProjectShareInviteFromRow(row tasksdb.ProjectShareInviteRow) (models.ProjectShareInvite, error) {
	createdAt, err := time.Parse(time.RFC3339, row.CreatedAt)
	if err != nil {
		return models.ProjectShareInvite{}, fmt.Errorf("parse project share invite created_at: %w", err)
	}
	var respondedAt *time.Time
	if row.MaybeRespondedAt != nil {
		t, err := time.Parse(time.RFC3339, *row.MaybeRespondedAt)
		if err != nil {
			return models.ProjectShareInvite{}, fmt.Errorf("parse project share invite responded_at: %w", err)
		}
		u := t.UTC()
		respondedAt = &u
	}
	return models.ProjectShareInvite{
		ID:               row.ID,
		ProjectID:        row.ProjectID,
		ProjectName:      row.ProjectName,
		ProjectColor:     row.ProjectColor,
		InvitedByUserID:  row.InvitedByUserID,
		InvitedByName:    row.InvitedByName,
		InvitedByEmail:   row.InvitedByEmail,
		InviteeEmail:     row.InviteeEmail,
		Status:           models.ProjectShareInviteStatus(row.Status),
		CreatedAt:        createdAt.UTC(),
		MaybeRespondedAt: respondedAt,
	}, nil
}
