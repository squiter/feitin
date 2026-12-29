package logic_test

import (
	"testing"

	"github.com/squiter/feitin/backend/internal/logic"
)

func TestTaskCodePrefix(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"Feitin Dev":         "FED",
		"Mercado":            "MER",
		"Inbox":              "INB",
		"Casa de Praia Nova": "CDP",
		"Ação Única":         "ACU",
		"Eu":                 "EU",
		"A b":                "AB",
		"  compras/semana ":  "COS",
		"2026":               "202",
		"🛒":                  "TSK",
		"🛒 Feira":            "FEI",
		"東京":                 "TSK",
	}
	for name, want := range cases {
		if got := logic.TaskCodePrefix(name); got != want {
			t.Errorf("TaskCodePrefix(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestMaybeNormalizeTaskCode(t *testing.T) {
	t.Parallel()
	valid := map[string]string{
		"FED-01":   "FED-01",
		" fed-1 ":  "FED-01",
		"FED2-007": "FED2-07",
		"fed-120":  "FED-120",
	}
	for raw, want := range valid {
		if got := logic.MaybeNormalizeTaskCode(raw); got == nil || *got != want {
			t.Errorf("MaybeNormalizeTaskCode(%q) = %v, want %q", raw, got, want)
		}
	}
	for _, raw := range []string{"", "FED", "FED-", "-01", "FED 01", "FED-1a", "f1e22c30-70e5-4017-b276-1f2210926001", "FED-1234567890"} {
		if got := logic.MaybeNormalizeTaskCode(raw); got != nil {
			t.Errorf("MaybeNormalizeTaskCode(%q) = %q, want nil", raw, *got)
		}
	}
}
