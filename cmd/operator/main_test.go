package main

import (
	"context"
	"strings"
	"testing"

	factoryv1alpha1 "github.com/rcook/software-factory/api/v1alpha1"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
)

const validFiles = "schemaVersion: \"0.2.0\"\n" +
	"name: demo\n" +
	"repositories: [{owner: acme, name: demo}]\n" +
	"workerDefaults: {runner: small}\n" +
	"blueprint:\n" +
	"  worker: foreman\n" +
	"  start: {to: spec}\n" +
	"  stages:\n" +
	"    spec:\n" +
	"      worker: foreman\n" +
	"      prompt: draft the plan\n" +
	"      to: end\n"

const workerMd = "---\nworkerRole: foreman\n---\nforeman prompt\n"
const runnerYaml = "platform:\n  os: linux\n  linux:\n    dockerImage: quay.io/example/sandbox:latest\n"

func newTestFactory(files map[string]string, mutate func(*factoryv1alpha1.Factory)) *factoryv1alpha1.Factory {
	f := &factoryv1alpha1.Factory{
		ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "software-factory", Generation: 1},
		Spec: factoryv1alpha1.FactorySpec{
			Source: factoryv1alpha1.FactorySource{Inline: &factoryv1alpha1.InlineSource{Files: files}},
			Space:  "team-a",
			Intent: &factoryv1alpha1.FactoryIntent{UUID: "intent-1", DirName: "001-demo", Scope: "blueprint"},
		},
	}
	if mutate != nil {
		mutate(f)
	}
	return f
}

func reconcile(t *testing.T, f *factoryv1alpha1.Factory) factoryv1alpha1.Factory {
	t.Helper()
	c := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&factoryv1alpha1.Factory{}).
		WithObjects(f).
		Build()
	r := &FactoryReconciler{Client: c, Scheme: scheme}
	req := ctrl.Request{NamespacedName: types.NamespacedName{Name: f.Name, Namespace: f.Namespace}}
	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	var out factoryv1alpha1.Factory
	if err := c.Get(context.Background(), req.NamespacedName, &out); err != nil {
		t.Fatalf("Get after reconcile: %v", err)
	}
	return out
}

func TestReconcileValidFactoryReady(t *testing.T) {
	files := map[string]string{
		"factory.yaml":              validFiles,
		"workers/foreman/worker.md": workerMd,
		"runners/small.yaml":        runnerYaml,
	}
	out := reconcile(t, newTestFactory(files, nil))

	if out.Status.Phase != string(factoryv1alpha1.FactoryPhaseReady) {
		t.Errorf("phase = %q, want Ready (errors: %+v)", out.Status.Phase, out.Status.ValidationErrors)
	}
	if out.Status.ObservedGeneration != 1 {
		t.Errorf("observedGeneration = %d, want 1", out.Status.ObservedGeneration)
	}
	if out.Status.Space != "team-a" {
		t.Errorf("space = %q, want team-a", out.Status.Space)
	}
	if out.Status.Intent == nil || out.Status.Intent.UUID != "intent-1" {
		t.Errorf("intent = %+v, want uuid intent-1", out.Status.Intent)
	}
	gates := out.Status.VerificationGates
	if gates == nil {
		t.Fatal("verificationGates missing")
	}
	for _, g := range []factoryv1alpha1.GateStatus{gates.Gate1, gates.Gate2, gates.Gate3} {
		if g.State != "passed" {
			t.Errorf("gate %+v state = %q, want passed", g, g.State)
		}
	}
	if out.Status.BlueprintGraph == nil || len(out.Status.BlueprintGraph.Nodes) == 0 {
		t.Error("blueprintGraph not populated")
	}
	valid := false
	for _, c := range out.Status.Conditions {
		if c.Type == "Valid" && c.Status == metav1.ConditionTrue {
			valid = true
		}
	}
	if !valid {
		t.Errorf("Valid condition not true: %+v", out.Status.Conditions)
	}
}

func TestReconcileInvalidFactoryFailed(t *testing.T) {
	files := map[string]string{
		"factory.yaml": "schemaVersion: \"0.2.0\"\nname: demo\n", // no repositories/blueprint
	}
	out := reconcile(t, newTestFactory(files, nil))

	if out.Status.Phase != string(factoryv1alpha1.FactoryPhaseFailed) {
		t.Errorf("phase = %q, want Failed", out.Status.Phase)
	}
	if len(out.Status.ValidationErrors) == 0 {
		t.Error("validation errors not surfaced in status")
	}
	gates := out.Status.VerificationGates
	if gates == nil || gates.Gate1.State != "failed" {
		t.Errorf("gate1 = %+v, want failed", gates)
	}
}

func TestReconcileSensorsPendingGating(t *testing.T) {
	files := map[string]string{
		"factory.yaml":              validFiles,
		"workers/foreman/worker.md": workerMd,
		"runners/small.yaml":        runnerYaml,
	}
	out := reconcile(t, newTestFactory(files, func(f *factoryv1alpha1.Factory) {
		f.Spec.Sensors = []factoryv1alpha1.SensorConfig{{Stage: "spec", Sensor: "lint", Blocking: true}}
	}))

	if out.Status.Phase != string(factoryv1alpha1.FactoryPhaseGating) {
		t.Errorf("phase = %q, want Gating", out.Status.Phase)
	}
	gates := out.Status.VerificationGates
	if gates == nil || gates.Gate3.State != "pending" {
		t.Errorf("gate3 = %+v, want pending", gates)
	}
	sensorCheck := false
	for _, c := range out.Status.Conditions {
		if c.Type == "SensorCheck" && c.Status == metav1.ConditionUnknown && strings.Contains(c.Message, "sensor") {
			sensorCheck = true
		}
	}
	if !sensorCheck {
		t.Errorf("SensorCheck condition not unknown: %+v", out.Status.Conditions)
	}
}

func TestReconcileMissingFactoryNoError(t *testing.T) {
	c := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&factoryv1alpha1.Factory{}).Build()
	r := &FactoryReconciler{Client: c, Scheme: scheme}
	req := ctrl.Request{NamespacedName: types.NamespacedName{Name: "ghost", Namespace: "software-factory"}}
	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatalf("Reconcile for missing factory should be a no-op, got %v", err)
	}
}

func TestSetupWithManager(t *testing.T) {
	// A manager can be constructed from an unreachable rest.Config — nothing
	// connects until Start, so controller wiring is unit-testable.
	cfg := &rest.Config{Host: "localhost:1"}
	mgr, err := ctrl.NewManager(cfg, ctrl.Options{
		Scheme:                 scheme,
		Metrics:                metricsserver.Options{BindAddress: "0"},
		HealthProbeBindAddress: "0",
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	r := &FactoryReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme()}
	if err := r.SetupWithManager(mgr); err != nil {
		t.Fatalf("SetupWithManager: %v", err)
	}
}
