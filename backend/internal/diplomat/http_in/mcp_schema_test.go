package httpin

import (
	"reflect"
	"strings"
	"testing"

	"github.com/squiter/feitin/backend/internal/diplomat/mcp"
)

func jsonFieldNames(t reflect.Type) []string {
	var names []string
	for i := range t.NumField() {
		tag := t.Field(i).Tag.Get("json")
		if tag == "" || tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}

// TestServerMCPToolsSchemaCoversWireStructs ensures every JSON field accepted by
// task, project, section, and reminder API wire structs is documented in the MCP
// tools/list inputSchema, preventing silent schema drift.
func TestServerMCPToolsSchemaCoversWireStructs(t *testing.T) {
	t.Parallel()

	tools := make(map[string]mcp.Tool)
	for _, tool := range mcp.Tools() {
		tools[tool.Name] = tool
	}

	checks := []struct {
		toolName string
		wireType reflect.Type
	}{
		{"create_project", reflect.TypeOf(createProjectRequestWire{})},
		{"update_project", reflect.TypeOf(updateProjectRequestWire{})},
		{"create_section", reflect.TypeOf(createSectionRequestWire{})},
		{"update_section", reflect.TypeOf(updateSectionRequestWire{})},
		{"create_task", reflect.TypeOf(createTaskRequestWire{})},
		{"update_task", reflect.TypeOf(updateTaskRequestWire{})},
		{"create_task_reminder", reflect.TypeOf(createReminderRequestWire{})},
		{"create_task_comment", reflect.TypeOf(commentRequestWire{})},
		{"update_comment", reflect.TypeOf(commentRequestWire{})},
	}

	for _, tc := range checks {
		tool, ok := tools[tc.toolName]
		if !ok {
			t.Fatalf("missing MCP tool %q", tc.toolName)
		}
		props, ok := tool.InputSchema["properties"].(map[string]any)
		if !ok {
			t.Fatalf("tool %q missing properties map", tc.toolName)
		}
		for _, field := range jsonFieldNames(tc.wireType) {
			if _, exists := props[field]; !exists {
				t.Errorf("tool %q inputSchema.properties missing wire field %q from %s", tc.toolName, field, tc.wireType.Name())
			}
		}
	}

	// Verify nested recurrenceWire fields are all present in RecurrenceInputSchema.
	recProps := mcp.RecurrenceInputSchema()["properties"].(map[string]any)
	for _, field := range jsonFieldNames(reflect.TypeOf(recurrenceWire{})) {
		if _, exists := recProps[field]; !exists {
			t.Errorf("RecurrenceInputSchema missing wire field %q from recurrenceWire", field)
		}
	}
}
