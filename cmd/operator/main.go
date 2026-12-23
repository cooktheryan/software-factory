package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	factoryv1alpha1 "github.com/rcook/software-factory/api/v1alpha1"
	"github.com/rcook/software-factory/internal/graph"
	"github.com/rcook/software-factory/internal/validation"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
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
	if f.Spec.Source.Inline != nil {
		files = f.Spec.Source.Inline.Files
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
		f.Status.Phase = string(factoryv1alpha1.FactoryPhaseFailed)
		msgs := ""
		for _, e := range result.Errors {
			msgs += e.Path + ": " + e.Message + "; "
		}
		f.Status.Conditions = []metav1.Condition{{Type: "Valid", Status: metav1.ConditionFalse, Reason: "Invalid", Message: msgs, LastTransitionTime: metav1.Now()}}
	case gate3.State == "pending":
		f.Status.Phase = string(factoryv1alpha1.FactoryPhaseGating)
		f.Status.Conditions = []metav1.Condition{
			{Type: "Valid", Status: metav1.ConditionTrue, Reason: "Validated", Message: "Factory is valid", LastTransitionTime: metav1.Now()},
			{Type: "SensorCheck", Status: metav1.ConditionUnknown, Reason: "SensorsPending", Message: gate3.Reason, LastTransitionTime: metav1.Now()},
		}
	default:
		f.Status.Phase = string(factoryv1alpha1.FactoryPhaseReady)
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

func main() {
	var metricsAddr, probeAddr string
	flag.StringVar(&metricsAddr, "metrics-bind-address", ":8080", "metrics")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "health probe")
	opts := zap.Options{Development: false}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()
	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&opts)))

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{Scheme: scheme, HealthProbeBindAddress: probeAddr})
	if err != nil {
		ctrl.Log.Error(err, "manager")
		os.Exit(1)
	}
	if err := (&FactoryReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme()}).SetupWithManager(mgr); err != nil {
		ctrl.Log.Error(err, "setup")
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
