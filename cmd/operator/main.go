package main

import (
	"context"
	"flag"
	"os"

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
	if g != nil {
		f.Status.BlueprintGraph = g
	}
	if result.Valid {
		f.Status.Phase = "Ready"
		f.Status.Conditions = []metav1.Condition{{Type: "Valid", Status: metav1.ConditionTrue, Reason: "Validated", Message: "Factory is valid", LastTransitionTime: metav1.Now()}}
	} else {
		f.Status.Phase = "Failed"
		msgs := ""
		for _, e := range result.Errors {
			msgs += e.Path + ": " + e.Message + "; "
		}
		f.Status.Conditions = []metav1.Condition{{Type: "Valid", Status: metav1.ConditionFalse, Reason: "Invalid", Message: msgs, LastTransitionTime: metav1.Now()}}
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
