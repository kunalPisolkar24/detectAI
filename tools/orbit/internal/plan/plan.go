package plan

import "strings"

const (
	StateAbsent  = "absent"
	StateCreated = "created"
	StateExited  = "exited"
	StatePaused  = "paused"
	StateRunning = "running"
	StateDead    = "dead"
)

type Action string

const (
	ActionNone     Action = "none"
	ActionStart    Action = "start"
	ActionRecreate Action = "recreate"
)

type Service struct {
	Name string
	Hash string
}

type ServiceState struct {
	Service string
	State   string
	Health  string
	Hash    string
}

type Snapshot struct {
	Services []Service
	Actual   []ServiceState
}

type ServicePlan struct {
	Service string
	State   string
	Health  string
	Action  Action
	Reason  string
}

type ComponentPlan struct {
	Services      []ServicePlan
	Start         []string
	ForceRecreate bool
	HasContainers bool
}

func Decide(services []Service, actual []ServiceState) ComponentPlan {
	byService := make(map[string]ServiceState, len(actual))
	counts := map[string]int{}
	for _, state := range actual {
		byService[state.Service] = state
		counts[state.Service]++
	}
	decision := ComponentPlan{HasContainers: len(actual) > 0}
	for _, service := range services {
		state, found := byService[service.Name]
		item := ServicePlan{Service: service.Name, State: StateAbsent}
		switch {
		case !found:
			item.Action = ActionStart
			decision.Start = append(decision.Start, service.Name)
		case counts[service.Name] > 1:
			item.State = state.State
			item.Health = state.Health
			item.Action = ActionRecreate
			item.Reason = "duplicate containers"
			decision.ForceRecreate = true
		case state.Hash == "" || state.Hash != service.Hash:
			item.State = state.State
			item.Health = state.Health
			item.Action = ActionRecreate
			item.Reason = "config changed"
			decision.ForceRecreate = true
		case state.State == StateRunning && state.Health == "unhealthy":
			item.State = state.State
			item.Health = state.Health
			item.Action = ActionRecreate
			item.Reason = "unhealthy"
			decision.ForceRecreate = true
		case state.State != StateRunning:
			item.State = state.State
			item.Health = state.Health
			item.Action = ActionStart
			decision.Start = append(decision.Start, service.Name)
		default:
			item.State = state.State
			item.Health = state.Health
			item.Action = ActionNone
		}
		decision.Services = append(decision.Services, item)
	}
	if decision.ForceRecreate {
		decision.Start = nil
		for i := range decision.Services {
			decision.Services[i].Action = ActionRecreate
		}
	}
	return decision
}

func (p ComponentPlan) Detail(verb string) string {
	parts := make([]string, 0, len(p.Services))
	for _, service := range p.Services {
		parts = append(parts, service.Service+" "+service.Detail(verb))
	}
	return strings.Join(parts, ", ")
}

func (s ServicePlan) Detail(verb string) string {
	if verb == "destroy" {
		if s.State == StateAbsent {
			return "not running"
		}
		return s.State + " — removed"
	}
	planning := verb == "plan"
	switch s.Action {
	case ActionRecreate:
		reason := s.Reason
		if reason == "" {
			reason = "config changed"
		}
		if planning {
			return "would recreate (" + reason + ")"
		}
		return "recreated (" + reason + ")"
	case ActionStart:
		if planning {
			if s.State == StateAbsent {
				return "would create + start"
			}
			return "would start"
		}
		if s.State == StateAbsent {
			return "created + started"
		}
		return "started"
	default:
		if s.Health != "" && s.Health != "healthy" {
			return s.State + " (" + s.Health + ") — no action"
		}
		return s.State + " — no action"
	}
}
