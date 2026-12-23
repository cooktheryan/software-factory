package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	factoryv1alpha1 "github.com/rcook/software-factory/api/v1alpha1"
	"github.com/rcook/software-factory/internal/graph"
	"github.com/rcook/software-factory/internal/validation"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	kvalidation "k8s.io/apimachinery/pkg/util/validation"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

var scheme = runtime.NewScheme()

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(factoryv1alpha1.AddToScheme(scheme))
}

type FactoryReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

func (r *FactoryReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := ctrl.Log.WithName("factory").WithValues("factory", req.NamespacedName)
	var f factoryv1alpha1.Factory
	if err := r.Get(ctx, req.NamespacedName, &f); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	files := map[string]string{}
	// Exactly one source may be configured — a manifest with several would
	// silently prefer inline and mark the wrong content Ready.
	configured := 0
	if f.Spec.Source.Inline != nil {
		configured++
	}
	if f.Spec.Source.ConfigMapRef != nil {
		configured++
	}
	if f.Spec.Source.Git != nil {
		configured++
	}
	if configured > 1 {
		f.Status.ObservedGeneration = f.Generation
		f.Status.Phase = factoryv1alpha1.FactoryPhaseFailed
		f.Status.ValidationErrors = []factoryv1alpha1.ValidationError{{
			Path:    "spec.source",
			Message: "exactly one source must be configured (inline, configMapRef, or git)",
		}}
		f.Status.Conditions = []metav1.Condition{{
			Type: "Valid", Status: metav1.ConditionFalse, Reason: "MultipleSources",
			Message: "spec.source has more than one source configured", LastTransitionTime: metav1.Now(),
		}}
		if err := r.Status().Update(ctx, &f); err != nil {
			log.Error(err, "update status")
			return ctrl.Result{}, err
		}
		log.Info("reconciled", "phase", f.Status.Phase, "source", "multiple")
		return ctrl.Result{}, nil
	}
	if f.Spec.Source.Inline != nil {
		files = f.Spec.Source.Inline.Files
	} else if f.Spec.Source.ConfigMapRef != nil || f.Spec.Source.Git != nil {
		// Non-inline sources aren't supported yet — fail fast with an explicit
		// condition instead of validating an empty tree and reporting noise.
		f.Status.ObservedGeneration = f.Generation
		f.Status.Phase = factoryv1alpha1.FactoryPhaseFailed
		f.Status.ValidationErrors = []factoryv1alpha1.ValidationError{{
			Path:    "spec.source",
			Message: "source type not yet supported: only inline files are validated (configMapRef/git land in a later lift)",
		}}
		f.Status.Conditions = []metav1.Condition{{
			Type: "Valid", Status: metav1.ConditionFalse, Reason: "UnsupportedSource",
			Message: "only spec.source.inline is currently supported", LastTransitionTime: metav1.Now(),
		}}
		if err := r.Status().Update(ctx, &f); err != nil {
			log.Error(err, "update status")
			return ctrl.Result{}, err
		}
		log.Info("reconciled", "phase", f.Status.Phase, "source", "unsupported")
		return ctrl.Result{}, nil
	} else {
		// No source configured at all — fail fast with an explicit condition
		// instead of validating an empty tree and reporting noise.
		f.Status.ObservedGeneration = f.Generation
		f.Status.Phase = factoryv1alpha1.FactoryPhaseFailed
		f.Status.ValidationErrors = []factoryv1alpha1.ValidationError{{
			Path:    "spec.source",
			Message: "no source configured: set spec.source.inline.files",
		}}
		f.Status.Conditions = []metav1.Condition{{
			Type: "Valid", Status: metav1.ConditionFalse, Reason: "NoSource",
			Message: "spec.source is empty", LastTransitionTime: metav1.Now(),
		}}
		if err := r.Status().Update(ctx, &f); err != nil {
			log.Error(err, "update status")
			return ctrl.Result{}, err
		}
		log.Info("reconciled", "phase", f.Status.Phase, "source", "none")
		return ctrl.Result{}, nil
	}
	result := validation.ValidateTree(files)
	g := graph.DeriveFromFiles(files)

	// Patch status
	f.Status.ValidationErrors = nil
	for _, e := range result.Errors {
		f.Status.ValidationErrors = append(f.Status.ValidationErrors, factoryv1alpha1.ValidationError{Path: e.Path, Message: e.Message})
	}
	f.Status.Components = factoryv1alpha1.Components(result.Components)
	f.Status.FactoryHash = result.Hash
	f.Status.ObservedGeneration = f.Generation
	f.Status.Space = f.Spec.Space
	if f.Spec.Intent != nil {
		f.Status.Intent = &factoryv1alpha1.IntentStatus{
			UUID:    f.Spec.Intent.UUID,
			DirName: f.Spec.Intent.DirName,
			Scope:   f.Spec.Intent.Scope,
		}
	} else {
		f.Status.Intent = nil // spec intent removed — don't advertise stale identity
	}
	if g != nil {
		f.Status.BlueprintGraph = g
	} else {
		f.Status.BlueprintGraph = nil // blueprint became invalid/missing — don't advertise a stale graph
	}

	// Verification gates (Lift 1): gate1 schema+invariants, gate2 graph derivation,
	// gate3 sensors (evaluation pending — blocked until Lift 4 lands).
	checked := metav1.Now().UTC().Format(time.RFC3339)
	gate1 := factoryv1alpha1.GateStatus{State: "passed", Reason: "schema + SPEC §5 invariants valid", Checked: checked}
	if !result.Valid {
		gate1 = factoryv1alpha1.GateStatus{State: "failed", Reason: fmt.Sprintf("%d validation error(s)", len(result.Errors)), Checked: checked}
	}
	gate2 := factoryv1alpha1.GateStatus{State: "passed", Reason: "blueprint graph derived", Checked: checked}
	if g == nil {
		gate2 = factoryv1alpha1.GateStatus{State: "failed", Reason: "no blueprint graph (missing or invalid blueprint)", Checked: checked}
	}
	gate3 := factoryv1alpha1.GateStatus{State: "passed", Reason: "no sensors configured", Checked: checked}
	if len(f.Spec.Sensors) > 0 {
		gate3 = factoryv1alpha1.GateStatus{State: "pending", Reason: fmt.Sprintf("%d sensor(s) configured — evaluation not yet implemented", len(f.Spec.Sensors)), Checked: checked}
	}
	f.Status.VerificationGates = &factoryv1alpha1.VerificationGates{Gate1: gate1, Gate2: gate2, Gate3: gate3}

	switch {
	case gate1.State == "failed" || gate2.State == "failed":
		f.Status.Phase = factoryv1alpha1.FactoryPhaseFailed
		msgs := ""
		for _, e := range result.Errors {
			msgs += e.Path + ": " + e.Message + "; "
		}
		f.Status.Conditions = []metav1.Condition{{Type: "Valid", Status: metav1.ConditionFalse, Reason: "Invalid", Message: msgs, LastTransitionTime: metav1.Now()}}
	case gate3.State == "pending":
		f.Status.Phase = factoryv1alpha1.FactoryPhaseGating
		f.Status.Conditions = []metav1.Condition{
			{Type: "Valid", Status: metav1.ConditionTrue, Reason: "Validated", Message: "Factory is valid", LastTransitionTime: metav1.Now()},
			{Type: "SensorCheck", Status: metav1.ConditionUnknown, Reason: "SensorsPending", Message: gate3.Reason, LastTransitionTime: metav1.Now()},
		}
	default:
		f.Status.Phase = factoryv1alpha1.FactoryPhaseReady
		f.Status.Conditions = []metav1.Condition{{Type: "Valid", Status: metav1.ConditionTrue, Reason: "Validated", Message: "Factory is valid", LastTransitionTime: metav1.Now()}}
	}
	if err := r.Status().Update(ctx, &f); err != nil {
		log.Error(err, "update status")
		return ctrl.Result{}, err
	}
	log.Info("reconciled", "phase", f.Status.Phase, "valid", result.Valid)
	return ctrl.Result{}, nil
}

func (r *FactoryReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).For(&factoryv1alpha1.Factory{}).Complete(r)
}

// FactoryRunReconciler moves a FactoryRun through its lifecycle. Stage
// execution is not implemented yet (Lift 3); today the reconciler resolves the
// referenced Factory, provisions the run's working PVC when requested, and
// records an explicit condition so a run never sits silently Pending.
type FactoryRunReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

const defaultRunPVCSize = "1Gi"

func (r *FactoryRunReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := ctrl.Log.WithName("factoryrun").WithValues("factoryrun", req.NamespacedName)
	var run factoryv1alpha1.FactoryRun
	if err := r.Get(ctx, req.NamespacedName, &run); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	// Terminal runs are never reprocessed — no PVC churn after completion.
	if run.Status.Phase == factoryv1alpha1.FactoryRunPhaseSucceeded ||
		run.Status.Phase == factoryv1alpha1.FactoryRunPhaseFailed {
		return ctrl.Result{}, nil
	}

	// Resolve the referenced Factory — a run without its factory cannot start.
	var f factoryv1alpha1.Factory
	if err := r.Get(ctx, types.NamespacedName{Name: run.Spec.FactoryRef, Namespace: run.Namespace}, &f); err != nil {
		if apierrors.IsNotFound(err) {
			run.Status.Phase = factoryv1alpha1.FactoryRunPhaseFailed
			run.Status.Conditions = []metav1.Condition{{
				Type: "Ready", Status: metav1.ConditionFalse, Reason: "FactoryMissing",
				Message: "spec.factoryRef does not exist in this namespace", LastTransitionTime: metav1.Now(),
			}}
			if uerr := r.Status().Update(ctx, &run); uerr != nil {
				return ctrl.Result{}, uerr
			}
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}
	// An invalid factory can never execute — fail the run before provisioning
	// any workspace PVC (no leaked volumes from doomed runs).
	if f.Status.Phase == factoryv1alpha1.FactoryPhaseFailed {
		run.Status.Phase = factoryv1alpha1.FactoryRunPhaseFailed
		run.Status.Conditions = []metav1.Condition{{
			Type: "Ready", Status: metav1.ConditionFalse, Reason: "FactoryInvalid",
			Message: "referenced factory is in Failed phase", LastTransitionTime: metav1.Now(),
		}}
		if uerr := r.Status().Update(ctx, &run); uerr != nil {
			return ctrl.Result{}, uerr
		}
		return ctrl.Result{}, nil
	}
	// Only a Ready factory may provision a run workspace — a factory still
	// Validating or Gating (gate 3 sensor evaluation is pending) has not
	// cleared its verification gates yet.
	if f.Status.Phase != factoryv1alpha1.FactoryPhaseReady {
		desiredConds := []metav1.Condition{{
			Type: "Ready", Status: metav1.ConditionFalse, Reason: "WaitingForFactory",
			Message: fmt.Sprintf("factory %q is in %q phase; waiting for Ready", f.Name, f.Status.Phase),
		}}
		if run.Status.Phase != factoryv1alpha1.FactoryRunPhasePending || !conditionsEqual(run.Status.Conditions, desiredConds) {
			desiredConds[0].LastTransitionTime = metav1.Now()
			run.Status.Phase = factoryv1alpha1.FactoryRunPhasePending
			run.Status.Conditions = desiredConds
			if uerr := r.Status().Update(ctx, &run); uerr != nil {
				return ctrl.Result{}, uerr
			}
		}
		return ctrl.Result{}, nil
	}

	// Provision the working PVC when one is requested: it must end up
	// controlled by THIS run. A PVC owned by anyone else (another run, or an
	// unowned/admin claim) is rejected — a run must never mount another
	// workload's volume.
	if pvcName := strings.TrimSpace(run.Spec.PVC); pvcName != "" {
		// An invalid name would wedge the run: Create fails forever with no
		// path to recovery. Fail fast instead.
		if nameErrs := kvalidation.IsDNS1123Subdomain(pvcName); len(nameErrs) > 0 {
			run.Status.Phase = factoryv1alpha1.FactoryRunPhaseFailed
			run.Status.Conditions = []metav1.Condition{{
				Type: "Ready", Status: metav1.ConditionFalse, Reason: "InvalidPVCName",
				Message:            fmt.Sprintf("spec.pvc %q is not a valid PVC name: %s", pvcName, strings.Join(nameErrs, ", ")),
				LastTransitionTime: metav1.Now(),
			}}
			if uerr := r.Status().Update(ctx, &run); uerr != nil {
				return ctrl.Result{}, uerr
			}
			return ctrl.Result{}, nil
		}
		var existing corev1.PersistentVolumeClaim
		err := r.Get(ctx, types.NamespacedName{Name: pvcName, Namespace: run.Namespace}, &existing)
		switch {
		case apierrors.IsNotFound(err):
			pvc := &corev1.PersistentVolumeClaim{
				ObjectMeta: metav1.ObjectMeta{Name: pvcName, Namespace: run.Namespace},
				Spec: corev1.PersistentVolumeClaimSpec{
					AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
					Resources: corev1.VolumeResourceRequirements{
						Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse(defaultRunPVCSize)},
					},
				},
			}
			if err := ctrl.SetControllerReference(&run, pvc, r.Scheme); err != nil {
				return ctrl.Result{}, err
			}
			if err := r.Create(ctx, pvc); err != nil {
				if !apierrors.IsAlreadyExists(err) {
					return ctrl.Result{}, err
				}
				// Lost a creation race — re-read what actually exists and
				// apply the same ownership check before using it. A cache-lag
				// NotFound returns the error and requeues with backoff.
				if err := r.Get(ctx, types.NamespacedName{Name: pvcName, Namespace: run.Namespace}, &existing); err != nil {
					return ctrl.Result{}, err
				}
			} else {
				// Freshly created and controller-owned — use it directly; the
				// informer cache may not have our own create yet.
				existing = *pvc
			}
		case err != nil:
			return ctrl.Result{}, err
		}
		if !ownedByRun(&existing, &run) {
			run.Status.Phase = factoryv1alpha1.FactoryRunPhaseFailed
			run.Status.Conditions = []metav1.Condition{{
				Type: "Ready", Status: metav1.ConditionFalse, Reason: "PVCNotOwned",
				Message:            fmt.Sprintf("pvc %q exists but is not controlled by this FactoryRun", pvcName),
				LastTransitionTime: metav1.Now(),
			}}
			if uerr := r.Status().Update(ctx, &run); uerr != nil {
				return ctrl.Result{}, uerr
			}
			return ctrl.Result{}, nil
		}
	}

	// Execution lands in a later lift — keep the run honestly Pending with an
	// explicit condition instead of silently stalling or faking progress.
	// Only write status when something actually changed: an unconditional
	// update with a fresh LastTransitionTime would feed the watch back into
	// reconcile and hot-loop.
	desiredConds := []metav1.Condition{{
		Type: "Ready", Status: metav1.ConditionFalse, Reason: "ExecutionNotImplemented",
		Message: fmt.Sprintf("factory %q resolved; stage execution is not implemented yet (Lift 3)", f.Name),
	}}
	if run.Status.Phase != factoryv1alpha1.FactoryRunPhasePending || !conditionsEqual(run.Status.Conditions, desiredConds) {
		desiredConds[0].LastTransitionTime = metav1.Now()
		run.Status.Phase = factoryv1alpha1.FactoryRunPhasePending
		run.Status.Conditions = desiredConds
		if err := r.Status().Update(ctx, &run); err != nil {
			log.Error(err, "update status")
			return ctrl.Result{}, err
		}
	}
	log.Info("reconciled", "phase", run.Status.Phase)
	return ctrl.Result{}, nil
}

// conditionsEqual compares conditions ignoring LastTransitionTime — a
// time-only change is not a state change and must not trigger a status write.
func conditionsEqual(a, b []metav1.Condition) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Type != b[i].Type || a[i].Status != b[i].Status ||
			a[i].Reason != b[i].Reason || a[i].Message != b[i].Message {
			return false
		}
	}
	return true
}

func (r *FactoryRunReconciler) SetupWithManager(mgr ctrl.Manager) error {
	// Watch the referenced Factory too: a run waits in Pending until its
	// factory reaches Ready, and nothing else touches the run in the meantime
	// — without this watch it would stall forever.
	return ctrl.NewControllerManagedBy(mgr).
		For(&factoryv1alpha1.FactoryRun{}).
		Watches(&factoryv1alpha1.Factory{}, handler.EnqueueRequestsFromMapFunc(r.runsForFactory)).
		Complete(r)
}

// runsForFactory maps a Factory event to reconcile requests for every run in
// the same namespace referencing it.
func (r *FactoryRunReconciler) runsForFactory(ctx context.Context, o client.Object) []reconcile.Request {
	var runs factoryv1alpha1.FactoryRunList
	if err := r.List(ctx, &runs, client.InNamespace(o.GetNamespace())); err != nil {
		return nil
	}
	reqs := []reconcile.Request{}
	for _, run := range runs.Items {
		if run.Spec.FactoryRef == o.GetName() {
			reqs = append(reqs, reconcile.Request{NamespacedName: types.NamespacedName{Name: run.Name, Namespace: run.Namespace}})
		}
	}
	return reqs
}

// ownedByRun reports whether the PVC is controller-owned by the given run.
func ownedByRun(pvc *corev1.PersistentVolumeClaim, run *factoryv1alpha1.FactoryRun) bool {
	ref := metav1.GetControllerOf(pvc)
	if ref == nil || ref.Kind != "FactoryRun" {
		return false
	}
	// The run's UID is the authoritative identity — a run without a UID
	// (never possible from the API server) owns nothing. Name matching
	// would let a recreated run adopt a deleted predecessor's workspace.
	if run.UID == "" {
		return false
	}
	return ref.UID == run.UID && ref.APIVersion == factoryv1alpha1.SchemeGroupVersion.String()
}

func main() {
	var metricsAddr, probeAddr string
	flag.StringVar(&metricsAddr, "metrics-bind-address", ":8080", "metrics")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "health probe")
	opts := zap.Options{Development: false}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()
	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&opts)))

	// The operator's RBAC is a namespaced Role — restrict the manager's cache
	// to WATCH_NAMESPACE (deploy sets it to the operator's namespace). An
	// empty value means all namespaces, which only works with cluster-scoped
	// RBAC; the shipped deployment always sets it.
	watchNS := os.Getenv("WATCH_NAMESPACE")
	cacheOpts := cache.Options{}
	if watchNS != "" {
		cacheOpts.DefaultNamespaces = map[string]cache.Config{watchNS: {}}
	}
	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{Scheme: scheme, HealthProbeBindAddress: probeAddr, Cache: cacheOpts})
	if err != nil {
		ctrl.Log.Error(err, "manager")
		os.Exit(1)
	}
	if err := (&FactoryReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme()}).SetupWithManager(mgr); err != nil {
		ctrl.Log.Error(err, "setup")
		os.Exit(1)
	}
	if err := (&FactoryRunReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme()}).SetupWithManager(mgr); err != nil {
		ctrl.Log.Error(err, "setup factoryrun")
		os.Exit(1)
	}
	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		ctrl.Log.Error(err, "healthz")
		os.Exit(1)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		ctrl.Log.Error(err, "readyz")
		os.Exit(1)
	}
	ctrl.Log.Info("starting manager")
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		ctrl.Log.Error(err, "start")
		os.Exit(1)
	}
}
