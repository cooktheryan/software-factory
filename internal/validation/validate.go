package validation

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

type Result struct {
	Valid      bool              `json:"valid"`
	Errors     []ValidationError `json:"errors"`
	Components Components        `json:"components"`
	Hash       string            `json:"hash"`
}

type ValidationError struct {
	Path      string `json:"path"`
	Message   string `json:"message"`
	SchemaRef string `json:"schemaRef,omitempty"`
}

type Components struct {
	Workers     int `json:"workers"`
	Runners     int `json:"runners"`
	Automations int `json:"automations"`
	Webhooks    int `json:"webhooks"`
	Stages      int `json:"stages"`
}

// ValidateTree validates an Open Factory Spec tree represented as path→content.
func ValidateTree(files map[string]string) Result {
	var errs []ValidationError
	raw, ok := files["factory.yaml"]
	if !ok {
		raw, ok = files["factory.yml"]
		if !ok {
			return Result{Valid: false, Errors: []ValidationError{{Path: "factory.yaml", Message: "missing factory.yaml (required at factory root)"}}}
		}
	}
	var specRaw interface{}
	if err := yaml.Unmarshal([]byte(raw), &specRaw); err != nil {
		return Result{Valid: false, Errors: []ValidationError{{Path: "factory.yaml", Message: fmt.Sprintf("YAML parse: %v", err)}}}
	}
	spec, ok := specRaw.(map[string]interface{})
	if !ok || spec == nil {
		return Result{Valid: false, Errors: []ValidationError{{Path: "factory.yaml", Message: "factory.yaml must be a YAML mapping (object) at root"}}}
	}
	_ = specRaw
	if sv, _ := spec["schemaVersion"].(string); sv != "0.2.0" {
		errs = append(errs, ValidationError{Path: "factory.yaml#schemaVersion", Message: `schemaVersion must be "0.2.0"`})
	}
	if n, _ := spec["name"].(string); strings.TrimSpace(n) == "" {
		errs = append(errs, ValidationError{Path: "factory.yaml#name", Message: "name is required"})
	}
	if repos, ok := spec["repositories"].([]interface{}); !ok || len(repos) == 0 {
		errs = append(errs, ValidationError{Path: "factory.yaml#repositories", Message: "at least one repository required"})
	}
	if _, hasWD := spec["workerDefaults"]; !hasWD {
		if _, hasAD := spec["agentDefaults"]; !hasAD {
			if _, hasExt := spec["extends"]; !hasExt {
				errs = append(errs, ValidationError{Path: "factory.yaml", Message: "one of workerDefaults/agentDefaults/extends required"})
			}
		}
	}
	if wd, hasWD := spec["workerDefaults"]; hasWD {
		if ad, hasAD := spec["agentDefaults"]; hasAD && wd != nil && ad != nil {
			errs = append(errs, ValidationError{Path: "factory.yaml#workerDefaults", Message: "workerDefaults and agentDefaults mutually exclusive"})
		}
	}
	// Blueprint invariants (subset)
	if bpRaw, ok := spec["blueprint"]; ok {
		if bp, ok := bpRaw.(map[string]interface{}); ok {
			if w, _ := bp["worker"].(string); strings.TrimSpace(w) == "" {
				errs = append(errs, ValidationError{Path: "factory.yaml#blueprint.worker", Message: "blueprint.worker required (must be foreman)"})
			}
			if start, ok := bp["start"].(map[string]interface{}); !ok || start["to"] == nil {
				errs = append(errs, ValidationError{Path: "factory.yaml#blueprint.start.to", Message: "start.to required"})
			}
			if stages, ok := bp["stages"].(map[string]interface{}); ok {
				for name := range stages {
					if name == "start" || name == "end" || name == "foreman" {
						errs = append(errs, ValidationError{Path: fmt.Sprintf("factory.yaml#blueprint.stages.%s", name), Message: fmt.Sprintf(`stage name "%s" reserved`, name)})
					}
					if strings.Contains(name, "/") {
						errs = append(errs, ValidationError{Path: fmt.Sprintf("factory.yaml#blueprint.stages.%s", name), Message: `stage name must not contain "/"`})
					}
				}
			} else {
				errs = append(errs, ValidationError{Path: "factory.yaml#blueprint.stages", Message: "stages required"})
			}
		}
	}
	// Count components
	comps := Components{}
	for p := range files {
		switch {
		case strings.HasPrefix(p, "workers/") && strings.HasSuffix(p, "/worker.md"):
			comps.Workers++
		case strings.HasPrefix(p, "runners/") && strings.HasSuffix(p, ".yaml"):
			comps.Runners++
		case strings.HasPrefix(p, "automations/") && strings.HasSuffix(p, "/automation.md"):
			comps.Automations++
		case strings.HasPrefix(p, "webhooks/") && strings.HasSuffix(p, ".yaml"):
			comps.Webhooks++
		}
	}
	if bpRaw, ok := spec["blueprint"]; ok {
		if bp, ok := bpRaw.(map[string]interface{}); ok {
			if stages, ok := bp["stages"].(map[string]interface{}); ok {
				comps.Stages = len(stages)
			}
		}
	}
	h := sha256.Sum256([]byte(raw))
	return Result{Valid: len(errs) == 0, Errors: errs, Components: comps, Hash: fmt.Sprintf("%x", h[:6])}
}
