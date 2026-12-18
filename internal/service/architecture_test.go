package service

import (
	"reflect"
	"testing"
)

func TestSubServiceMethodBudgetsUnder45(t *testing.T) {
	subservices := []struct {
		name string
		typ  reflect.Type
	}{
		{"CatalogService", reflect.TypeOf(&CatalogService{})},
		{"RuntimeDataService", reflect.TypeOf(&RuntimeDataService{})},
		{"WorkspaceService", reflect.TypeOf(&WorkspaceService{})},
		{"IdentityQuotaService", reflect.TypeOf(&IdentityQuotaService{})},
		{"OpsWebhookService", reflect.TypeOf(&OpsWebhookService{})},
	}
	for _, tc := range subservices {
		if n := tc.typ.NumMethod(); n >= 45 {
			t.Fatalf("%s exported method count %d exceeds North Star cap of 45", tc.name, n)
		}
	}
}
