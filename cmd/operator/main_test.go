package main

import (
	"context"
	"strings"
	"testing"

	factoryv1alpha1 "github.com/rcook/software-factory/api/v1alpha1"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	ctrlclient "sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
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

func reconcileFactory(t *testing.T, f *factoryv1alpha1.Factory) factoryv1alpha1.Factory {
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
		t.Fatalf("Get after reconcileFactory: %v", err)
	}
	return out
}

func TestReconcileValidFactoryReady(t *testing.T) {
	files := map[string]string{
		"factory.yaml":              validFiles,
		"workers/foreman/worker.md": workerMd,
		"runners/small.yaml":        runnerYaml,
	}
	out := reconcileFactory(t, newTestFactory(files, nil))

	if out.Status.Phase != factoryv1alpha1.FactoryPhaseReady {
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
	out := reconcileFactory(t, newTestFactory(files, nil))

	if out.Status.Phase != factoryv1alpha1.FactoryPhaseFailed {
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

func TestReconcileNoSourceFails(t *testing.T) {
	// A factory with no source configured must fail fast with an explicit
	// NoSource condition, not validate an empty tree.
	f := newTestFactory(nil, func(f *factoryv1alpha1.Factory) {
		f.Spec.Source.Inline = nil
	})
	out := reconcileFactory(t, f)

	if out.Status.Phase != factoryv1alpha1.FactoryPhaseFailed {
		t.Errorf("phase = %q, want Failed", out.Status.Phase)
	}
	if len(out.Status.Conditions) == 0 || out.Status.Conditions[0].Reason != "NoSource" {
		t.Errorf("conditions = %+v, want NoSource", out.Status.Conditions)
	}
}

func TestReconcileMultipleSourcesRejected(t *testing.T) {
	// More than one configured source must fail fast rather than silently
	// preferring inline.
	out := reconcileFactory(t, newTestFactory(map[string]string{"factory.yaml": "x"}, func(f *factoryv1alpha1.Factory) {
		f.Spec.Source.ConfigMapRef = &factoryv1alpha1.ConfigMapRef{Name: "cm"}
	}))

	if out.Status.Phase != factoryv1alpha1.FactoryPhaseFailed {
		t.Errorf("phase = %q, want Failed", out.Status.Phase)
	}
	if len(out.Status.Conditions) == 0 || out.Status.Conditions[0].Reason != "MultipleSources" {
		t.Errorf("conditions = %+v, want MultipleSources", out.Status.Conditions)
	}
}

func TestReconcileSensorsPendingGating(t *testing.T) {
	files := map[string]string{
		"factory.yaml":              validFiles,
		"workers/foreman/worker.md": workerMd,
		"runners/small.yaml":        runnerYaml,
	}
	out := reconcileFactory(t, newTestFactory(files, func(f *factoryv1alpha1.Factory) {
		f.Spec.Sensors = []factoryv1alpha1.SensorConfig{{Stage: "spec", Sensor: "lint", Blocking: true}}
	}))

	if out.Status.Phase != factoryv1alpha1.FactoryPhaseGating {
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
	rr := &FactoryRunReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme()}
	if err := rr.SetupWithManager(mgr); err != nil {
		t.Fatalf("FactoryRun SetupWithManager: %v", err)
	}
}

func reconcileRun(t *testing.T, objs ...ctrlclient.Object) ctrlclient.Client {
	t.Helper()
	c := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&factoryv1alpha1.Factory{}, &factoryv1alpha1.FactoryRun{}).
		WithObjects(objs...).
		Build()
	r := &FactoryRunReconciler{Client: c, Scheme: scheme}
	run := objs[len(objs)-1].(*factoryv1alpha1.FactoryRun)
	req := ctrl.Request{NamespacedName: types.NamespacedName{Name: run.Name, Namespace: run.Namespace}}
	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	return c
}

func newTestRun(pvc string) *factoryv1alpha1.FactoryRun {
	return &factoryv1alpha1.FactoryRun{
		// The API server always assigns a UID; tests set one explicitly so the
		// strict ownedByRun UID check mirrors production behavior.
		ObjectMeta: metav1.ObjectMeta{Name: "run-1", Namespace: "software-factory", UID: "run-uid-1"},
		Spec:       factoryv1alpha1.FactoryRunSpec{FactoryRef: "demo", PVC: pvc},
	}
}

func TestFactoryRunReconcileIsIdempotent(t *testing.T) {
	// A second reconcile with unchanged state must not rewrite status — an
	// unconditional write with a fresh LastTransitionTime hot-loops the watch.
	runFactory := newTestFactory(map[string]string{"factory.yaml": validFiles}, func(f *factoryv1alpha1.Factory) {
		f.Status.Phase = factoryv1alpha1.FactoryPhaseReady
	})
	updates := 0
	c := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&factoryv1alpha1.Factory{}, &factoryv1alpha1.FactoryRun{}).
		WithObjects(runFactory, newTestRun("run-1-workdir")).
		WithInterceptorFuncs(interceptor.Funcs{
			SubResourceUpdate: func(ctx context.Context, cl ctrlclient.Client, subResourceName string, obj ctrlclient.Object, opts ...ctrlclient.SubResourceUpdateOption) error {
				updates++
				return cl.SubResource(subResourceName).Update(ctx, obj, opts...)
			},
		}).
		Build()
	r := &FactoryRunReconciler{Client: c, Scheme: scheme}
	req := ctrl.Request{NamespacedName: types.NamespacedName{Name: "run-1", Namespace: "software-factory"}}
	for i := 0; i < 2; i++ {
		if _, err := r.Reconcile(context.Background(), req); err != nil {
			t.Fatalf("Reconcile %d: %v", i+1, err)
		}
	}
	if updates != 1 {
		t.Errorf("status writes = %d, want 1 (second reconcile must be a no-op)", updates)
	}
	var out factoryv1alpha1.FactoryRun
	if err := c.Get(context.Background(), req.NamespacedName, &out); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if out.Status.Conditions[0].Reason != "ExecutionNotImplemented" {
		t.Fatalf("conditions = %+v", out.Status.Conditions)
	}
}

func TestFactoryRunReconcileInvalidPVCNameFails(t *testing.T) {
	// An invalid PVC name must fail fast instead of wedging the run in a
	// permanent create-retry loop.
	runFactory := newTestFactory(map[string]string{"factory.yaml": validFiles}, func(f *factoryv1alpha1.Factory) {
		f.Status.Phase = factoryv1alpha1.FactoryPhaseReady
	})
	out := factoryv1alpha1.FactoryRun{}
	c := reconcileRun(t, runFactory, newTestRun("Bad_Name!"))
	if err := c.Get(context.Background(), types.NamespacedName{Name: "run-1", Namespace: "software-factory"}, &out); err != nil {
		t.Fatalf("Get: %v", err)
	}

	if out.Status.Phase != factoryv1alpha1.FactoryRunPhaseFailed {
		t.Errorf("phase = %q, want Failed", out.Status.Phase)
	}
	if len(out.Status.Conditions) == 0 || out.Status.Conditions[0].Reason != "InvalidPVCName" {
		t.Errorf("conditions = %+v, want InvalidPVCName", out.Status.Conditions)
	}
}

func TestRunsForFactoryMapsReferencingRuns(t *testing.T) {
	runA := newTestRun("")
	runA.Spec.FactoryRef = "demo"
	runB := newTestRun("")
	runB.Name = "run-2"
	runB.Spec.FactoryRef = "other"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(runA, runB).Build()
	r := &FactoryRunReconciler{Client: c, Scheme: scheme}
	reqs := r.runsForFactory(context.Background(), &factoryv1alpha1.Factory{
		ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "software-factory"},
	})
	if len(reqs) != 1 || reqs[0].Name != "run-1" {
		t.Fatalf("reqs = %+v, want exactly run-1", reqs)
	}
}

func TestFactoryRunReconcileNotReadyFactoryWaits(t *testing.T) {
	// A factory still Validating/Gating must not provision a workspace — the
	// run waits in Pending with an explicit condition.
	gatingFactory := newTestFactory(map[string]string{"factory.yaml": validFiles}, func(f *factoryv1alpha1.Factory) {
		f.Status.Phase = factoryv1alpha1.FactoryPhaseGating
	})
	c := reconcileRun(t, gatingFactory, newTestRun("run-1-workdir"))
	var out factoryv1alpha1.FactoryRun
	_ = c.Get(context.Background(), types.NamespacedName{Name: "run-1", Namespace: "software-factory"}, &out)
	if out.Status.Phase != factoryv1alpha1.FactoryRunPhasePending {
		t.Errorf("phase = %q, want Pending", out.Status.Phase)
	}
	if len(out.Status.Conditions) != 1 || out.Status.Conditions[0].Reason != "WaitingForFactory" {
		t.Errorf("conditions = %+v, want WaitingForFactory", out.Status.Conditions)
	}
	var pvc corev1.PersistentVolumeClaim
	if err := c.Get(context.Background(), types.NamespacedName{Name: "run-1-workdir", Namespace: "software-factory"}, &pvc); err == nil {
		t.Error("PVC must not be provisioned while factory is not Ready")
	}
}

func TestFactoryRunReconcileFailedFactoryDoesNotProvisionPVC(t *testing.T) {
	// A run pointing at a Failed factory must fail before any PVC exists.
	failedFactory := newTestFactory(map[string]string{"factory.yaml": validFiles}, func(f *factoryv1alpha1.Factory) {
		f.Status.Phase = factoryv1alpha1.FactoryPhaseFailed
	})
	c := reconcileRun(t, failedFactory, newTestRun("run-1-workdir"))
	var out factoryv1alpha1.FactoryRun
	_ = c.Get(context.Background(), types.NamespacedName{Name: "run-1", Namespace: "software-factory"}, &out)
	if out.Status.Phase != factoryv1alpha1.FactoryRunPhaseFailed {
		t.Errorf("phase = %q, want Failed", out.Status.Phase)
	}
	if len(out.Status.Conditions) != 1 || out.Status.Conditions[0].Reason != "FactoryInvalid" {
		t.Errorf("conditions = %+v, want FactoryInvalid", out.Status.Conditions)
	}
	var pvc corev1.PersistentVolumeClaim
	if err := c.Get(context.Background(), types.NamespacedName{Name: "run-1-workdir", Namespace: "software-factory"}, &pvc); err == nil {
		t.Error("PVC must not be provisioned for a run with a failed factory")
	}
}

func TestFactoryRunReconcileFactoryMissingFails(t *testing.T) {
	c := reconcileRun(t, newTestRun(""))
	var out factoryv1alpha1.FactoryRun
	_ = c.Get(context.Background(), types.NamespacedName{Name: "run-1", Namespace: "software-factory"}, &out)
	if out.Status.Phase != factoryv1alpha1.FactoryRunPhaseFailed {
		t.Errorf("phase = %q, want Failed", out.Status.Phase)
	}
	if len(out.Status.Conditions) != 1 || out.Status.Conditions[0].Reason != "FactoryMissing" {
		t.Errorf("conditions = %+v, want FactoryMissing", out.Status.Conditions)
	}
}

func TestFactoryRunReconcileProvisionsPVCAndStaysPending(t *testing.T) {
	runFactory := newTestFactory(map[string]string{"factory.yaml": validFiles}, func(f *factoryv1alpha1.Factory) {
		f.Status.Phase = factoryv1alpha1.FactoryPhaseReady
	})
	c := reconcileRun(t, runFactory, newTestRun("run-1-workdir"))

	var pvc corev1.PersistentVolumeClaim
	if err := c.Get(context.Background(), types.NamespacedName{Name: "run-1-workdir", Namespace: "software-factory"}, &pvc); err != nil {
		t.Fatalf("PVC not provisioned: %v", err)
	}
	if pvc.Spec.AccessModes[0] != corev1.ReadWriteOnce {
		t.Errorf("access mode = %v, want ReadWriteOnce", pvc.Spec.AccessModes)
	}
	// Owner reference must link the PVC to the run for GC.
	if len(pvc.OwnerReferences) != 1 || pvc.OwnerReferences[0].Name != "run-1" {
		t.Errorf("owner refs = %+v, want run-1", pvc.OwnerReferences)
	}

	var out factoryv1alpha1.FactoryRun
	_ = c.Get(context.Background(), types.NamespacedName{Name: "run-1", Namespace: "software-factory"}, &out)
	if out.Status.Phase != factoryv1alpha1.FactoryRunPhasePending {
		t.Errorf("phase = %q, want Pending (no fake progress)", out.Status.Phase)
	}
	if len(out.Status.Conditions) != 1 || out.Status.Conditions[0].Reason != "ExecutionNotImplemented" {
		t.Errorf("conditions = %+v, want ExecutionNotImplemented", out.Status.Conditions)
	}
}

func TestFactoryRunReconcileUnownedPVCRejected(t *testing.T) {
	// An unowned (e.g. admin-provisioned) PVC must NOT become this run's
	// workspace — only PVCs controlled by this run are usable.
	existing := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: "run-1-workdir", Namespace: "software-factory"},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany},
			Resources:   corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("5Gi")}},
		},
	}
	runFactory := newTestFactory(map[string]string{"factory.yaml": validFiles}, func(f *factoryv1alpha1.Factory) {
		f.Status.Phase = factoryv1alpha1.FactoryPhaseReady
	})
	c := reconcileRun(t, runFactory, existing, newTestRun("run-1-workdir"))
	var out factoryv1alpha1.FactoryRun
	_ = c.Get(context.Background(), types.NamespacedName{Name: "run-1", Namespace: "software-factory"}, &out)
	if out.Status.Phase != factoryv1alpha1.FactoryRunPhaseFailed {
		t.Errorf("phase = %q, want Failed", out.Status.Phase)
	}
	if len(out.Status.Conditions) != 1 || out.Status.Conditions[0].Reason != "PVCNotOwned" {
		t.Errorf("conditions = %+v, want PVCNotOwned", out.Status.Conditions)
	}
	// The admin PVC must be untouched.
	var pvc corev1.PersistentVolumeClaim
	_ = c.Get(context.Background(), types.NamespacedName{Name: "run-1-workdir", Namespace: "software-factory"}, &pvc)
	if len(pvc.OwnerReferences) != 0 {
		t.Errorf("unowned PVC was modified: %+v", pvc.OwnerReferences)
	}
}

func TestFactoryRunReconcileForeignOwnedPVCRejected(t *testing.T) {
	// A PVC owned by another FactoryRun must not become this run's workspace.
	foreign := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "run-1-workdir",
			Namespace: "software-factory",
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "factory.openfactory.dev/v1alpha1",
				Kind:       "FactoryRun",
				Name:       "some-other-run",
				UID:        "other-uid",
				Controller: ptr.To(true),
			}},
		},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
			Resources:   corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")}},
		},
	}
	runFactory := newTestFactory(map[string]string{"factory.yaml": validFiles}, func(f *factoryv1alpha1.Factory) {
		f.Status.Phase = factoryv1alpha1.FactoryPhaseReady
	})
	c := reconcileRun(t, runFactory, foreign, newTestRun("run-1-workdir"))
	var out factoryv1alpha1.FactoryRun
	_ = c.Get(context.Background(), types.NamespacedName{Name: "run-1", Namespace: "software-factory"}, &out)
	if out.Status.Phase != factoryv1alpha1.FactoryRunPhaseFailed {
		t.Errorf("phase = %q, want Failed", out.Status.Phase)
	}
	if len(out.Status.Conditions) != 1 || out.Status.Conditions[0].Reason != "PVCNotOwned" {
		t.Errorf("conditions = %+v, want PVCNotOwned", out.Status.Conditions)
	}
}
