package graph

import (
	"fmt"
	"strings"

	factoryv1alpha1 "github.com/rcook/software-factory/api/v1alpha1"
	"gopkg.in/yaml.v3"
)

func DeriveFromFiles(files map[string]string) *factoryv1alpha1.BlueprintGraph {
	raw, ok := files["factory.yaml"]
	if !ok {
		raw, ok = files["factory.yml"]
		if !ok {
			return nil
		}
	}
	var spec map[string]interface{}
	if err := yaml.Unmarshal([]byte(raw), &spec); err != nil {
		return nil
	}
	bpRaw, ok := spec["blueprint"]
	if !ok {
		return nil
	}
	bp, ok := bpRaw.(map[string]interface{})
	if !ok {
		return nil
	}
	stages, _ := bp["stages"].(map[string]interface{})
	start, _ := bp["start"].(map[string]interface{})

	nodes := []factoryv1alpha1.GraphNode{{ID: "start", Label: "Start", Type: "start"}}
	for name, v := range stages {
		st, ok := v.(map[string]interface{})
		if !ok {
			// skip malformed stage (e.g. null/scalar) — validation will report it
			continue
		}
		worker, _ := st["worker"].(string)
		var gates []string
		if gm, ok := st["gates"].(map[string]interface{}); ok {
			for g := range gm {
				gates = append(gates, g)
			}
		}
		label := name
		if dn, ok := st["displayName"].(string); ok && strings.TrimSpace(dn) != "" {
			label = dn
		}
		typ := "stage"
		if _, hasNested := st["stages"]; hasNested {
			typ = "scope"
		}
		// Aidlc 5-phase grouping: stages may declare x-phase (spec-compliant ^x- extension)
		// for lane coloring — e.g. x-phase: construction → label "construction: <name>".
		if xp, ok := st["x-phase"].(string); ok && strings.TrimSpace(xp) != "" && label == name {
			label = fmt.Sprintf("%s: %s", xp, name)
		}
		nodes = append(nodes, factoryv1alpha1.GraphNode{ID: name, Label: label, Type: typ, Worker: worker, Gates: gates})
	}
	nodes = append(nodes, factoryv1alpha1.GraphNode{ID: "end", Label: "End", Type: "end"})

	var edges []factoryv1alpha1.GraphEdge
	addEdges := func(from string, to interface{}) {
		switch v := to.(type) {
		case string:
			edges = append(edges, factoryv1alpha1.GraphEdge{ID: fmt.Sprintf("%s->%s", from, v), Source: from, Target: v, IsConditional: false})
		case []interface{}:
			for _, e := range v {
				if m, ok := e.(map[string]interface{}); ok {
					stage, _ := m["stage"].(string)
					when, _ := m["when"].(string)
					edges = append(edges, factoryv1alpha1.GraphEdge{ID: fmt.Sprintf("%s->%s", from, stage), Source: from, Target: stage, When: when, IsConditional: true})
				}
			}
		}
	}
	if start != nil {
		addEdges("start", start["to"])
	}
	for name, v := range stages {
		if st, ok := v.(map[string]interface{}); ok {
			if t, ok := st["to"]; ok {
				addEdges(name, t)
			}
		}
	}

	// Topological-ish layout with cycle detection and iteration bound
	layers := map[string]int{"start": 0}
	const maxIter = 100
	for iter := 0; iter < maxIter; iter++ {
		progress := false
		for _, e := range edges {
			sl := layers[e.Source]
			if tl, ok := layers[e.Target]; !ok || tl <= sl {
				// cap at maxIter to avoid infinite growth on cycles
				if sl+1 < maxIter {
					layers[e.Target] = sl + 1
					progress = true
				}
			}
		}
		if !progress {
			break
		}
	}
	maxLayer := 0
	for _, l := range layers {
		if l > maxLayer {
			maxLayer = l
		}
	}
	for i := range nodes {
		layer := layers[nodes[i].ID]
		if _, ok := layers[nodes[i].ID]; !ok {
			layer = maxLayer
		}
		// bucket count for centering (simplified)
		nodes[i].X = float64(40 + layer*240)
		// y stacked by name order within layer (deterministic)
		nodes[i].Y = float64(60 + i*20%80)
		if nodes[i].Type == "start" || nodes[i].Type == "end" {
			nodes[i].Width = 48
			nodes[i].Height = 48
		} else {
			nodes[i].Width = 160
			nodes[i].Height = 56
		}
	}

	return &factoryv1alpha1.BlueprintGraph{Nodes: nodes, Edges: edges}
}
