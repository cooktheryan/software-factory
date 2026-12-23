package graph

import (
	"testing"

	factoryv1alpha1 "github.com/rcook/software-factory/api/v1alpha1"
)

func TestDeriveFromFiles_NoBlueprint(t *testing.T) {
	files := map[string]string{"factory.yaml": "schemaVersion: \"0.2.0\"\nname: x\n"}
	if g := DeriveFromFiles(files); g != nil {
		t.Fatal("expected nil graph when no blueprint")
	}
}

func TestDeriveFromFiles_FactoryYmlAlias(t *testing.T) {
	files := map[string]string{"factory.yml": "blueprint:\n  worker: foreman\n  start: {to: a}\n  stages: {a: {worker: foreman, to: end}}"}
	g := DeriveFromFiles(files)
	if g == nil {
		t.Fatal("expected graph from factory.yml")
	}
}

func TestDeriveFromFiles_Valid(t *testing.T) {
	files := map[string]string{"factory.yaml": `
schemaVersion: "0.2.0"
name: demo
repositories: [{owner: acme, name: demo}]
workerDefaults: {runner: small}
blueprint:
  worker: foreman
  start: {to: triage}
  stages:
    triage: {worker: foreman, prompt: hi, to: implement}
    implement: {worker: implementer, prompt: hi, to: end}
`}
	g := DeriveFromFiles(files)
	if g == nil {
		t.Fatal("nil graph")
	}
	if len(g.Nodes) != 4 { // start, triage, implement, end
		t.Fatalf("nodes len %d", len(g.Nodes))
	}
	if len(g.Edges) != 3 {
		t.Fatalf("edges len %d", len(g.Edges))
	}
	foundStart := false
	for _, n := range g.Nodes {
		if n.ID == "start" {
			foundStart = true
		}
		if n.X == 0 && n.Y == 0 && n.ID != "start" {
			t.Fatalf("node %s missing layout", n.ID)
		}
	}
	if !foundStart {
		t.Fatal("missing start node")
	}
}

func TestDeriveFromFiles_Gates(t *testing.T) {
	files := map[string]string{"factory.yaml": `
schemaVersion: "0.2.0"
name: demo
blueprint:
  worker: foreman
  start: {to: spec}
  stages:
    spec:
      worker: foreman
      prompt: draft
      gates: {review: {prompt: approve, outputs: approved or revise}}
      to: end
`}
	g := DeriveFromFiles(files)
	if g == nil {
		t.Fatal("nil")
	}
	var specNode *factoryv1alpha1.GraphNode
	for i, n := range g.Nodes {
		if n.ID == "spec" {
			specNode = &g.Nodes[i]
			break
		}
	}
	if specNode == nil {
		t.Fatal("missing spec node")
	}
	if len(specNode.Gates) != 1 || specNode.Gates[0] != "review" {
		t.Fatalf("gates %+v", specNode.Gates)
	}
}

func TestDeriveFromFiles_Scope(t *testing.T) {
	files := map[string]string{"factory.yaml": `
schemaVersion: "0.2.0"
name: demo
blueprint:
  worker: foreman
  start: {to: scope}
  stages:
    scope: {worker: foreman, to: end, stages: {inner: {to: end}}}
`}
	g := DeriveFromFiles(files)
	if g == nil {
		t.Fatal("nil")
	}
	for _, n := range g.Nodes {
		if n.ID == "scope" && n.Type != "scope" {
			t.Fatalf("type scope expected got %s", n.Type)
		}
	}
}

func TestDeriveFromFiles_CycleBoundedLayout(t *testing.T) {
	files := map[string]string{"factory.yaml": `
schemaVersion: "0.2.0"
name: demo
blueprint:
  worker: foreman
  start: {to: a}
  stages:
    a: {worker: foreman, to: b}
    b: {worker: foreman, to: a}
`}
	g := DeriveFromFiles(files)
	if g == nil {
		t.Fatal("nil")
	}
	// should not hang, layers capped at maxIter
	for _, n := range g.Nodes {
		if n.X > 100*240+1000 {
			t.Fatalf("layer overflow %s x=%v", n.ID, n.X)
		}
	}
}

func TestDeriveFromFiles_LayoutPositions(t *testing.T) {
	files := map[string]string{"factory.yaml": `
schemaVersion: "0.2.0"
name: demo
blueprint:
  worker: foreman
  start: {to: a}
  stages:
    a: {worker: foreman, to: b}
    b: {worker: foreman, to: end}
`}
	g := DeriveFromFiles(files)
	if g == nil {
		t.Fatal("nil")
	}
	for _, n := range g.Nodes {
		if n.Width == 0 || n.Height == 0 {
			t.Fatalf("zero size %s", n.ID)
		}
	}
}
