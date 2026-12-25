package api_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/xjam-byte/erx-platform/backend/api"
	"github.com/xjam-byte/erx-platform/backend/internal/admin"
	"github.com/xjam-byte/erx-platform/backend/internal/cds"
	"github.com/xjam-byte/erx-platform/backend/internal/prescriptions"
)

func TestSchemasMatchRequestStructs(t *testing.T) {
	cases := []struct {
		schema string
		model  any
	}{
		{"CDSCheckRequest", cds.CheckRequest{}},
		{"CDSCheckResult", cds.CheckResult{}},
		{"CreatePrescriptionItem", prescriptions.CreatePrescriptionItemRequest{}},
		{"CreateMedicationRequest", admin.CreateMedicationRequest{}},
		{"UpdateMedicationRequest", admin.UpdateMedicationRequest{}},
		{"MedicationFormInput", admin.MedicationFormInput{}},
		{"MedicationBrandInput", admin.MedicationBrandInput{}},
	}
	for _, tc := range cases {
		t.Run(tc.schema, func(t *testing.T) {
			got := schemaProperties(t, tc.schema)
			want := jsonFields(tc.model)
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Fatalf("schema %s properties %v do not match Go fields %v", tc.schema, got, want)
			}
		})
	}
}

func schemaProperties(t *testing.T, name string) []string {
	t.Helper()
	lines := strings.Split(strings.ReplaceAll(string(api.OpenAPISpec), "\r\n", "\n"), "\n")
	start := slices.Index(lines, "    "+name+":")
	if start < 0 {
		t.Fatalf("schema %s not found", name)
	}
	var props []string
	inProps := false
	for _, line := range lines[start+1:] {
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if strings.TrimSpace(line) == "" {
			continue
		}
		if indent <= 4 {
			break
		}
		if indent == 6 {
			inProps = strings.TrimSpace(line) == "properties:"
			continue
		}
		if inProps && indent == 8 {
			key, _, _ := strings.Cut(strings.TrimSpace(line), ":")
			props = append(props, key)
		}
	}
	return props
}

func jsonFields(model any) []string {
	typ := reflect.TypeOf(model)
	var out []string
	for i := range typ.NumField() {
		name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		if name != "" && name != "-" {
			out = append(out, name)
		}
	}
	return out
}
