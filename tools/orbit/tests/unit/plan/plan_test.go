package plan_test

import (
	"reflect"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/plan"
)

func TestDecide(t *testing.T) {
	services := []plan.Service{{Name: "svc", Hash: "good"}}
	for _, tc := range []struct {
		name     string
		actual   []plan.ServiceState
		action   plan.Action
		start    []string
		force    bool
		contains bool
		detail   string
	}{
		{"absent", nil, plan.ActionStart, []string{"svc"}, false, false, "svc would create + start"},
		{"created", []plan.ServiceState{{Service: "svc", State: plan.StateCreated, Hash: "good"}}, plan.ActionStart, []string{"svc"}, false, true, "svc would start"},
		{"exited with drift", []plan.ServiceState{{Service: "svc", State: plan.StateExited, Hash: "old"}}, plan.ActionRecreate, nil, true, true, "svc would recreate (config changed)"},
		{"running clean", []plan.ServiceState{{Service: "svc", State: plan.StateRunning, Hash: "good"}}, plan.ActionNone, nil, false, true, "svc running — no action"},
		{"running unhealthy", []plan.ServiceState{{Service: "svc", State: plan.StateRunning, Health: "unhealthy", Hash: "good"}}, plan.ActionNone, nil, false, true, "svc running (unhealthy) — no action"},
		{"running with drift", []plan.ServiceState{{Service: "svc", State: plan.StateRunning, Hash: "old"}}, plan.ActionRecreate, nil, true, true, "svc would recreate (config changed)"},
		{"running without label", []plan.ServiceState{{Service: "svc", State: plan.StateRunning}}, plan.ActionRecreate, nil, true, true, "svc would recreate (config changed)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := plan.Decide(services, tc.actual)
			if len(got.Services) != 1 || got.Services[0].Action != tc.action {
				t.Fatalf("services = %+v", got.Services)
			}
			if !reflect.DeepEqual(got.Start, tc.start) {
				t.Errorf("start = %v, want %v", got.Start, tc.start)
			}
			if got.ForceRecreate != tc.force {
				t.Errorf("force = %v, want %v", got.ForceRecreate, tc.force)
			}
			if got.HasContainers != tc.contains {
				t.Errorf("containers = %v, want %v", got.HasContainers, tc.contains)
			}
			if detail := got.Detail("plan"); detail != tc.detail {
				t.Errorf("detail = %q, want %q", detail, tc.detail)
			}
		})
	}
}

func TestDecideMultipleServices(t *testing.T) {
	services := []plan.Service{{Name: "db", Hash: "a"}, {Name: "cache", Hash: "b"}}
	actual := []plan.ServiceState{
		{Service: "db", State: plan.StateRunning, Hash: "a"},
		{Service: "cache", State: plan.StateExited, Hash: "new"},
	}
	got := plan.Decide(services, actual)
	if !got.ForceRecreate || len(got.Start) != 0 {
		t.Fatalf("decision = %+v", got)
	}
	if detail := got.Detail("plan"); detail != "db would recreate (config changed), cache would recreate (config changed)" {
		t.Errorf("detail = %q", detail)
	}
}

func TestDetailForDestroy(t *testing.T) {
	services := []plan.Service{{Name: "svc", Hash: "good"}}
	got := plan.Decide(services, []plan.ServiceState{{Service: "svc", State: plan.StateRunning, Hash: "good"}}).Detail("destroy")
	if got != "svc running — removed" {
		t.Errorf("detail = %q", got)
	}
}

func TestDetailForApply(t *testing.T) {
	services := []plan.Service{{Name: "svc", Hash: "good"}}
	for _, tc := range []struct {
		actual []plan.ServiceState
		want   string
	}{
		{nil, "svc created + started"},
		{[]plan.ServiceState{{Service: "svc", State: plan.StateExited, Hash: "good"}}, "svc started"},
		{[]plan.ServiceState{{Service: "svc", State: plan.StateRunning, Hash: "old"}}, "svc recreated (config changed)"},
	} {
		got := plan.Decide(services, tc.actual).Detail("apply")
		if got != tc.want {
			t.Errorf("detail = %q, want %q", got, tc.want)
		}
	}
}
