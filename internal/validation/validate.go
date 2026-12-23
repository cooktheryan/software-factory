package validation

import (
	"crypto/sha256"
	"fmt"
	"regexp"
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

var dns1123Re = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)
var repoRe = regexp.MustCompile(`^[a-zA-Z0-9_./\-]+$`)

// edge is a directed blueprint transition used by reachability and cycle checks.
type edge struct{ from, to string }

// validBlueprintRef reports whether blueprint.extends holds a usable
// shared-blueprint reference (warp/<name>@<selector> string, or a non-empty
// mapping). Null/empty values are not valid references.
func validBlueprintRef(v interface{}) bool {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t) != ""
	case map[string]interface{}:
		return len(t) > 0
	}
	return false
}

// ValidateTree validates an Open Factory Spec tree represented as path→content.
// Mirrors TS src/lib/factory/invariants.ts (SPEC §5 + fullsend 6-dim review).
func ValidateTree(files map[string]string) Result {
	var errs []ValidationError
	raw, ok := files["factory.yaml"]
	if !ok {
		raw, ok = files["factory.yml"]
		if !ok {
			return Result{Valid: false, Errors: []ValidationError{{Path: "factory.yaml", Message: "missing factory.yaml (required at factory root)"}}}
		}
	}
	var spec map[string]interface{}
	// Surface any embedded-schema compile problems so schema validation can
	// never be silently unavailable.
	for _, p := range schemaCompileProblems {
		errs = append(errs, ValidationError{Path: "schemas", Message: fmt.Sprintf("embedded %s — schema validation unavailable", p)})
	}
	var specRaw interface{}
	if err := yaml.Unmarshal([]byte(raw), &specRaw); err != nil {
		return Result{Valid: false, Errors: append(errs, ValidationError{Path: "factory.yaml", Message: fmt.Sprintf("YAML parse: %v", err)})}
	}
	spec, ok = specRaw.(map[string]interface{})
	if !ok || spec == nil {
		return Result{Valid: false, Errors: append(errs, ValidationError{Path: "factory.yaml", Message: "factory.yaml must be a YAML mapping (object) at root"})}
	}
	if sv, _ := spec["schemaVersion"].(string); sv != "0.2.0" {
		errs = append(errs, ValidationError{Path: "factory.yaml#schemaVersion", Message: `schemaVersion must be "0.2.0"`})
	}
	if n, _ := spec["name"].(string); strings.TrimSpace(n) == "" {
		errs = append(errs, ValidationError{Path: "factory.yaml#name", Message: "name is required"})
	}

	// repositories thorough
	if repos, ok := spec["repositories"].([]interface{}); !ok || len(repos) == 0 {
		errs = append(errs, ValidationError{Path: "factory.yaml#repositories", Message: "at least one repository required"})
	} else {
		for i, r := range repos {
			m, _ := r.(map[string]interface{})
			if m == nil {
				errs = append(errs, ValidationError{Path: fmt.Sprintf("factory.yaml#repositories[%d]", i), Message: "repository entry must be a mapping with owner + name"})
				continue
			}
			owner, _ := m["owner"].(string)
			name, _ := m["name"].(string)
			if strings.TrimSpace(owner) == "" || !repoRe.MatchString(owner) {
				errs = append(errs, ValidationError{Path: fmt.Sprintf("factory.yaml#repositories[%d].owner", i), Message: "repository owner required (alphanum, ., _, -, / for nested namespaces)"})
			}
			if strings.TrimSpace(name) == "" || !repoRe.MatchString(name) {
				errs = append(errs, ValidationError{Path: fmt.Sprintf("factory.yaml#repositories[%d].name", i), Message: "repository name required (alphanum, ., _, -)"})
			}
		}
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

	// JSON Schema validation (embedded schemas) — mirrors TS AJV path
	if compiledFactory != nil {
		for _, se := range validateWithSchema(compiledFactory, spec) {
			p := se.Path
			if p == "" {
				p = "factory.yaml"
			} else {
				p = "factory.yaml#" + p
			}
			errs = append(errs, ValidationError{Path: p, Message: se.Message, SchemaRef: se.SchemaRef})
		}
	}
	// Companion files: workers/*/worker.md frontmatter and runners/*.yaml
	for p, content := range files {
		if strings.HasPrefix(p, "workers/") && strings.HasSuffix(p, "/worker.md") {
			fm, fmErr := parseFrontmatterStrict(content)
			if fmErr != nil {
				errs = append(errs, ValidationError{Path: p, Message: fmt.Sprintf("worker.md missing or invalid frontmatter: %v", fmErr)})
			} else if compiledWorker != nil {
				for _, se := range validateWithSchema(compiledWorker, fm) {
					pp := p
					if se.Path != "" {
						pp = p + "#" + se.Path
					}
					errs = append(errs, ValidationError{Path: pp, Message: se.Message, SchemaRef: se.SchemaRef})
				}
			}
		} else if strings.HasPrefix(p, "runners/") && (strings.HasSuffix(p, ".yaml") || strings.HasSuffix(p, ".yml")) {
			var rRaw interface{}
			if err := yaml.Unmarshal([]byte(content), &rRaw); err != nil {
				errs = append(errs, ValidationError{Path: p, Message: fmt.Sprintf("runner YAML parse error: %v", err)})
			} else if rRaw == nil {
				errs = append(errs, ValidationError{Path: p, Message: "runner file must contain a mapping document, not empty"})
			} else if compiledRunner != nil {
				for _, se := range validateWithSchema(compiledRunner, rRaw) {
					pp := p
					if se.Path != "" {
						pp = p + "#" + se.Path
					}
					errs = append(errs, ValidationError{Path: pp, Message: se.Message, SchemaRef: se.SchemaRef})
				}
			}
		}
	}

	// Build runner catalogue and worker roles from files
	runnerNames := map[string]bool{}
	for p := range files {
		if strings.HasPrefix(p, "runners/") && (strings.HasSuffix(p, ".yaml") || strings.HasSuffix(p, ".yml")) {
			base := strings.TrimPrefix(p, "runners/")
			base = strings.TrimSuffix(strings.TrimSuffix(base, ".yaml"), ".yml")
			runnerNames[base] = true
		}
	}
	workerPaths := []string{}
	workerRoles := map[string]map[string]interface{}{} // name -> frontmatter
	for p, content := range files {
		if strings.HasPrefix(p, "workers/") && strings.HasSuffix(p, "/worker.md") {
			workerPaths = append(workerPaths, p)
			fm := parseFrontmatter(content)
			name := strings.TrimPrefix(p, "workers/")
			name = strings.TrimSuffix(name, "/worker.md")
			workerRoles[name] = fm
			if r, ok := fm["runner"].(string); ok && r != "" && !runnerNames[r] {
				errs = append(errs, ValidationError{Path: p + "#runner", Message: fmt.Sprintf(`runner "%s" not found in runners/`, r)})
			}
		}
	}

	// workerDefaults.runner check
	if wd, ok := spec["workerDefaults"].(map[string]interface{}); ok {
		if r, _ := wd["runner"].(string); r != "" && !runnerNames[r] {
			errs = append(errs, ValidationError{Path: "factory.yaml#workerDefaults.runner", Message: fmt.Sprintf(`runner "%s" not found in runners/`, r)})
		}
	}
	if ad, ok := spec["agentDefaults"].(map[string]interface{}); ok {
		if r, _ := ad["runner"].(string); r != "" && !runnerNames[r] {
			errs = append(errs, ValidationError{Path: "factory.yaml#agentDefaults.runner", Message: fmt.Sprintf(`runner "%s" not found in runners/`, r)})
		}
	}

	// Foreman uniqueness: exactly one workerRole: foreman
	foremen := []string{}
	for n, fm := range workerRoles {
		if role, _ := fm["workerRole"].(string); role == "foreman" {
			foremen = append(foremen, n)
		}
	}
	if len(workerPaths) > 0 && len(foremen) == 0 {
		errs = append(errs, ValidationError{Path: "workers", Message: "exactly one worker must have workerRole: foreman (none found)"})
	}
	if len(foremen) > 1 {
		errs = append(errs, ValidationError{Path: "workers", Message: fmt.Sprintf("exactly one worker must have workerRole: foreman (found %d: %s)", len(foremen), strings.Join(foremen, ", "))})
	}

	// Blueprint invariants — full
	if bpRaw, ok := spec["blueprint"]; ok {
		if bp, ok := bpRaw.(map[string]interface{}); ok {
			// Import case: upstream schema forbids inline worker/start/stages when
			// blueprint.extends holds a valid shared-blueprint reference — inline-graph
			// invariants do not apply. A null/empty extends is not a valid reference,
			// so fall through to inline checks (which then report missing worker/stages).
			if ext, hasExtends := bp["extends"]; hasExtends && validBlueprintRef(ext) {
				// extends is schema-validated via sharedBlueprintRef; nothing to check inline
			} else {
				bpWorker, _ := bp["worker"].(string)
				if strings.TrimSpace(bpWorker) == "" {
					errs = append(errs, ValidationError{Path: "factory.yaml#blueprint.worker", Message: "blueprint.worker required (must be foreman)"})
				} else if len(foremen) > 0 && bpWorker != "foreman" {
					isForeman := false
					for _, f := range foremen {
						if f == bpWorker {
							isForeman = true
						}
					}
					if !isForeman {
						if _, has := workerRoles[bpWorker]; !has {
							errs = append(errs, ValidationError{Path: "factory.yaml#blueprint.worker", Message: fmt.Sprintf(`blueprint.worker "%s" must be the foreman (found foreman: %s)`, bpWorker, strings.Join(foremen, ", "))})
						} else if m, ok := workerRoles[bpWorker]; ok {
							if role, _ := m["workerRole"].(string); role != "foreman" {
								errs = append(errs, ValidationError{Path: "factory.yaml#blueprint.worker", Message: fmt.Sprintf(`blueprint.worker "%s" must have workerRole: foreman`, bpWorker)})
							}
						}
					}
				}

				stagesRaw, hasStages := bp["stages"]
				stages, _ := stagesRaw.(map[string]interface{})
				if !hasStages || stages == nil {
					errs = append(errs, ValidationError{Path: "factory.yaml#blueprint.stages", Message: "stages required"})
				} else {
					if len(stages) == 0 {
						errs = append(errs, ValidationError{Path: "factory.yaml#blueprint.stages", Message: "blueprint.stages must have at least one stage when blueprint present"})
					}
					for name := range stages {
						if name == "start" || name == "end" || name == "foreman" {
							errs = append(errs, ValidationError{Path: fmt.Sprintf("factory.yaml#blueprint.stages.%s", name), Message: fmt.Sprintf(`stage name "%s" reserved`, name)})
						}
						// Upstream factory.schema.json pattern forbids "/" in stage names — mirror for friendly errors.
						if strings.Contains(name, "/") {
							errs = append(errs, ValidationError{Path: fmt.Sprintf("factory.yaml#blueprint.stages.%s", name), Message: `stage name must not contain "/" (use the x-phase extension field for phase grouping)`})
						}
						if !dns1123Re.MatchString(name) {
							errs = append(errs, ValidationError{Path: fmt.Sprintf("factory.yaml#blueprint.stages.%s", name), Message: `stage name must be DNS-1123 (lowercase alphanum + -, start/end alphanum)`})
						}
					}

					// Collect edges for reachability/cycle
					var edges []edge

					// start.to
					if start, ok := bp["start"].(map[string]interface{}); !ok || start["to"] == nil {
						errs = append(errs, ValidationError{Path: "factory.yaml#blueprint.start.to", Message: "start.to required"})
					} else {
						if s, ok := start["to"].(string); ok && s == "end" {
							errs = append(errs, ValidationError{Path: "factory.yaml#blueprint.start.to", Message: `start.to must not be "end" directly (use at least one stage)`})
						}
						checkEdges(start["to"], collectStageNames(stages), "factory.yaml#blueprint.start.to", &errs, &edges, "start")
					}

					for name, v := range stages {
						st, _ := v.(map[string]interface{})
						if st == nil {
							// Don't silently skip malformed stage values — the schema may be
							// unavailable, so report the shape error here too (parity with TS).
							errs = append(errs, ValidationError{Path: fmt.Sprintf("factory.yaml#blueprint.stages.%s", name), Message: "stage must be a mapping (worker, prompt, to, gates)"})
							continue
						}
						if worker, ok := st["worker"].(string); ok && worker != "" {
							if _, exists := workerRoles[worker]; !exists && worker != "foreman" {
								errs = append(errs, ValidationError{Path: fmt.Sprintf("factory.yaml#blueprint.stages.%s.worker", name), Message: fmt.Sprintf(`worker "%s" not found in workers/`, worker)})
							}
						}
						// x-phase extension: optional 5-phase grouping (aidlc init/idea/inception/construction/operation).
						// Allowed by upstream patternProperties ^x-; validate non-empty when present.
						if xp, ok := st["x-phase"].(string); ok && strings.TrimSpace(xp) == "" {
							errs = append(errs, ValidationError{Path: fmt.Sprintf("factory.yaml#blueprint.stages.%s.x-phase", name), Message: `x-phase must be a non-empty string when present (e.g. "construction")`})
						}
						if t, ok := st["to"]; ok {
							allowed := append(collectStageNames(stages), "end")
							checkEdges(t, allowed, fmt.Sprintf("factory.yaml#blueprint.stages.%s.to", name), &errs, &edges, name)
						} else {
							errs = append(errs, ValidationError{Path: fmt.Sprintf("factory.yaml#blueprint.stages.%s.to", name), Message: "stage.to required"})
						}
						// gates
						if gRaw, ok := st["gates"]; ok {
							if gm, ok := gRaw.(map[string]interface{}); ok {
								for gName, gVal := range gm {
									g, _ := gVal.(map[string]interface{})
									if g == nil {
										continue
									}
									if p, _ := g["prompt"].(string); strings.TrimSpace(p) == "" {
										errs = append(errs, ValidationError{Path: fmt.Sprintf("factory.yaml#blueprint.stages.%s.gates.%s.prompt", name, gName), Message: "gate.prompt required"})
									}
									if o, _ := g["outputs"].(string); strings.TrimSpace(o) == "" {
										errs = append(errs, ValidationError{Path: fmt.Sprintf("factory.yaml#blueprint.stages.%s.gates.%s.outputs", name, gName), Message: "gate.outputs required"})
									}
								}
							}
						}
					}

					// Reachability + cycle + termination. Run whenever stages exist —
					// with zero validated edges, report the graph-level condition once
					// instead of per-stage noise (local field errors already fired).
					if len(edges) == 0 && len(stages) > 0 {
						errs = append(errs, ValidationError{Path: "factory.yaml#blueprint", Message: "blueprint has no valid transitions (start.to/stage.to missing or invalid)"})
					}
					if len(edges) > 0 {
						stageNames := collectStageNames(stages)
						reachable := bfs(edges, "start")
						for _, s := range stageNames {
							if !reachable[s] {
								errs = append(errs, ValidationError{Path: fmt.Sprintf("factory.yaml#blueprint.stages.%s", s), Message: fmt.Sprintf(`stage "%s" not reachable from start`, s)})
							}
						}
						hasEnd := false
						for _, e := range edges {
							if e.to == "end" {
								hasEnd = true
								break
							}
						}
						if !hasEnd {
							errs = append(errs, ValidationError{Path: "factory.yaml#blueprint", Message: `no stage transitions to "end" (blueprint must terminate)`})
						}
						if cyc := findCycle(edges, append(stageNames, "start", "end")); cyc != nil {
							errs = append(errs, ValidationError{Path: "factory.yaml#blueprint", Message: fmt.Sprintf("cycle detected: %s (blueprint must be DAG)", strings.Join(cyc, " → "))})
						}
					}
				}
			}
		}
	}
	// Count components
	comps := Components{}
	for p := range files {
		switch {
		case strings.HasPrefix(p, "workers/") && strings.HasSuffix(p, "/worker.md"):
			comps.Workers++
		case strings.HasPrefix(p, "runners/") && (strings.HasSuffix(p, ".yaml") || strings.HasSuffix(p, ".yml")):
			comps.Runners++
		case strings.HasPrefix(p, "automations/") && strings.HasSuffix(p, "/automation.md"):
			comps.Automations++
		case strings.HasPrefix(p, "webhooks/") && (strings.HasSuffix(p, ".yaml") || strings.HasSuffix(p, ".yml")):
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

func collectStageNames(stages map[string]interface{}) []string {
	out := make([]string, 0, len(stages))
	for k := range stages {
		out = append(out, k)
	}
	return out
}

func checkEdges(to interface{}, allowed []string, path string, errs *[]ValidationError, edges *[]edge, from string) {
	allowedSet := map[string]bool{}
	for _, a := range allowed {
		allowedSet[a] = true
	}
	switch v := to.(type) {
	case string:
		if !allowedSet[v] && v != "end" {
			*errs = append(*errs, ValidationError{Path: path, Message: fmt.Sprintf(`Target "%s" not found in allowed stages [%s]`, v, strings.Join(allowed, ", "))})
		} else {
			// Only validated edges participate in reachability/cycle/termination checks.
			*edges = append(*edges, edge{from, v})
		}
	case []interface{}:
		if len(v) == 0 {
			*errs = append(*errs, ValidationError{Path: path, Message: `conditional "to" array must have at least one edge with stage + when`})
		}
		for i, e := range v {
			m, _ := e.(map[string]interface{})
			if m == nil {
				*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s[%d]", path, i), Message: "Each conditional edge needs non-empty stage + when"})
				continue
			}
			stage, _ := m["stage"].(string)
			when, _ := m["when"].(string)
			if strings.TrimSpace(stage) == "" || strings.TrimSpace(when) == "" {
				*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s[%d]", path, i), Message: "Each conditional edge needs non-empty stage + when"})
			} else if !allowedSet[stage] && stage != "end" {
				*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s[%d].stage", path, i), Message: fmt.Sprintf(`Edge target "%s" not found in [%s, end]`, stage, strings.Join(allowed, ", "))})
			} else {
				*edges = append(*edges, edge{from, stage})
			}
		}
	default:
		*errs = append(*errs, ValidationError{Path: path, Message: `to must be string or array of {stage, when}`})
	}
}

func bfs(edges []edge, start string) map[string]bool {
	adj := map[string][]string{}
	for _, e := range edges {
		adj[e.from] = append(adj[e.from], e.to)
	}
	seen := map[string]bool{start: true}
	queue := []string{start}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, nb := range adj[cur] {
			if !seen[nb] {
				seen[nb] = true
				queue = append(queue, nb)
			}
		}
	}
	return seen
}

func findCycle(edges []edge, nodes []string) []string {
	adj := map[string][]string{}
	for _, e := range edges {
		adj[e.from] = append(adj[e.from], e.to)
	}
	state := map[string]int{} // 0 unvisited, 1 visiting, 2 done
	var cycle []string
	var dfs func(u string, stack []string) bool
	dfs = func(u string, stack []string) bool {
		state[u] = 1
		stack = append(stack, u)
		for _, v := range adj[u] {
			if state[v] == 1 {
				idx := -1
				for i, s := range stack {
					if s == v {
						idx = i
						break
					}
				}
				if idx >= 0 {
					cycle = append(append([]string{}, stack[idx:]...), v)
				} else {
					cycle = []string{v, u, v}
				}
				return true
			}
			if state[v] == 0 {
				if dfs(v, stack) {
					return true
				}
			}
		}
		state[u] = 2
		return false
	}
	for _, n := range nodes {
		if state[n] == 0 {
			if dfs(n, nil) {
				break
			}
		}
	}
	return cycle
}

func parseFrontmatter(md string) map[string]interface{} {
	fm, _ := parseFrontmatterStrict(md)
	if fm == nil {
		return map[string]interface{}{}
	}
	return fm
}

// parseFrontmatterStrict reports why a worker.md has no usable frontmatter
// instead of silently degrading to an empty map.
func parseFrontmatterStrict(md string) (map[string]interface{}, error) {
	// --- yaml frontmatter --- body
	if !strings.HasPrefix(md, "---") {
		return nil, fmt.Errorf("missing opening '---' fence")
	}
	rest := strings.TrimPrefix(md, "---")
	// find closing ---
	idx := strings.Index(rest, "\n---")
	if idx == -1 {
		return nil, fmt.Errorf("missing closing '---' fence")
	}
	fmRaw := rest[:idx]
	var out map[string]interface{}
	if err := yaml.Unmarshal([]byte(fmRaw), &out); err != nil {
		return nil, fmt.Errorf("frontmatter is not valid YAML: %w", err)
	}
	if out == nil {
		return nil, fmt.Errorf("frontmatter must be a mapping (e.g. workerRole: foreman)")
	}
	return out, nil
}
