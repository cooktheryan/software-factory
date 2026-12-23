package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	factoryv1alpha1 "github.com/rcook/software-factory/api/v1alpha1"
	"github.com/rcook/software-factory/internal/graph"
	"github.com/rcook/software-factory/internal/validation"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	ctrlclient "sigs.k8s.io/controller-runtime/pkg/client"
)

func main() {
	var kubeconfig, addr string
	flag.StringVar(&kubeconfig, "kubeconfig", "", "kubeconfig path (in-cluster if empty)")
	flag.StringVar(&addr, "addr", ":8080", "listen address")
	flag.Parse()

	var cfg *rest.Config
	var err error
	if kubeconfig != "" {
		cfg, err = clientcmd.BuildConfigFromFlags("", kubeconfig)
	} else if _, statErr := os.Stat("/var/run/secrets/kubernetes.io/serviceaccount/token"); statErr == nil {
		cfg, err = rest.InClusterConfig()
	} else {
		// dev fallback: no cluster — still serve /validate and /health without K8s
		cfg = nil
	}
	if err != nil {
		log.Printf("k8s config unavailable (%v) — running in no-cluster mode", err)
		cfg = nil
	}

	var c ctrlclient.Client
	if cfg != nil {
		_ = factoryv1alpha1.AddToScheme(scheme.Scheme)
		c, err = ctrlclient.New(cfg, ctrlclient.Options{Scheme: scheme.Scheme})
		if err != nil {
			log.Fatalf("create client: %v", err)
		}
	}

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(cors)

	r.Get("/api/v1/health", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "version": "0.1.0"})
	})
	r.Post("/api/v1/validate", handleValidate)
	if c != nil {
		r.Get("/api/v1/factories", handleList(c))
		r.Post("/api/v1/factories", handleCreate(c))
		r.Get("/api/v1/factories/{name}", handleGet(c))
		r.Put("/api/v1/factories/{name}", handleUpdate(c))
		r.Delete("/api/v1/factories/{name}", handleDelete(c))
		r.Get("/api/v1/factories/{name}/graph", handleGraph(c))
	} else {
		// stub for dev without cluster
		r.Get("/api/v1/factories", func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"items": []interface{}{}})
		})
		for _, pat := range []string{"/api/v1/factories/{name}", "/api/v1/factories/{name}/graph"} {
			p := pat
			r.Get(p, func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no cluster", http.StatusNotImplemented) })
		}
		r.Post("/api/v1/factories", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no cluster", http.StatusNotImplemented) })
		r.Put("/api/v1/factories/{name}", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no cluster", http.StatusNotImplemented) })
		r.Delete("/api/v1/factories/{name}", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no cluster", http.StatusNotImplemented) })
	}

	fmt.Printf("API listening on %s (cluster=%v)\n", addr, c != nil)
	log.Fatal(http.ListenAndServe(addr, r))
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(204)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type validateReq struct {
	Files map[string]string `json:"files"`
}

func handleValidate(w http.ResponseWriter, r *http.Request) {
	var req validateReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	result := validation.ValidateTree(req.Files)
	g := graph.DeriveFromFiles(req.Files)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"valid":      result.Valid,
		"errors":     result.Errors,
		"graph":      g,
		"components": result.Components,
	})
}

func handleList(c ctrlclient.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ns := os.Getenv("POD_NAMESPACE")
		if ns == "" {
			ns = "software-factory"
		}
		var list factoryv1alpha1.FactoryList
		if err := c.List(r.Context(), &list, &ctrlclient.ListOptions{Namespace: ns}); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		type summary struct {
			Name              string                       `json:"name"`
			DisplayName       string                       `json:"displayName,omitempty"`
			Phase             factoryv1alpha1.FactoryPhase `json:"phase"`
			Conditions        interface{}                  `json:"conditions"`
			Components        interface{}                  `json:"components"`
			CreationTimestamp metav1.Time                  `json:"creationTimestamp"`
			UID               string                       `json:"uid"`
		}
		items := make([]summary, 0, len(list.Items))
		for _, f := range list.Items {
			items = append(items, summary{
				Name: f.Name, DisplayName: f.Spec.DisplayName, Phase: f.Status.Phase,
				Conditions: f.Status.Conditions, Components: f.Status.Components,
				CreationTimestamp: f.CreationTimestamp, UID: string(f.UID),
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"items": items})
	}
}

func handleGet(c ctrlclient.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := chi.URLParam(r, "name")
		ns := os.Getenv("POD_NAMESPACE")
		if ns == "" {
			ns = "software-factory"
		}
		var f factoryv1alpha1.Factory
		f.Name = name
		f.Namespace = ns
		if err := c.Get(r.Context(), ctrlclient.ObjectKey{Namespace: ns, Name: name}, &f); err != nil {
			http.Error(w, err.Error(), 404)
			return
		}
		_ = json.NewEncoder(w).Encode(f)
	}
}

func handleCreate(c ctrlclient.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name        string            `json:"name"`
			DisplayName string            `json:"displayName"`
			Files       map[string]string `json:"files"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		ns := os.Getenv("POD_NAMESPACE")
		if ns == "" {
			ns = "software-factory"
		}
		vr := validation.ValidateTree(req.Files)
		if !vr.Valid {
			w.WriteHeader(422)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"errors": vr.Errors})
			return
		}
		f := factoryv1alpha1.Factory{
			ObjectMeta: metav1.ObjectMeta{Name: req.Name, Namespace: ns},
			Spec:       factoryv1alpha1.FactorySpec{DisplayName: req.DisplayName, Source: factoryv1alpha1.FactorySource{Inline: &factoryv1alpha1.InlineSource{Files: req.Files}}},
		}
		if err := c.Create(r.Context(), &f); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(f)
	}
}

func handleUpdate(c ctrlclient.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := chi.URLParam(r, "name")
		var req struct {
			Files map[string]string `json:"files"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		ns := os.Getenv("POD_NAMESPACE")
		if ns == "" {
			ns = "software-factory"
		}
		var f factoryv1alpha1.Factory
		if err := c.Get(r.Context(), ctrlclient.ObjectKey{Namespace: ns, Name: name}, &f); err != nil {
			http.Error(w, err.Error(), 404)
			return
		}
		f.Spec.Source.Inline = &factoryv1alpha1.InlineSource{Files: req.Files}
		if err := c.Update(r.Context(), &f); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		_ = json.NewEncoder(w).Encode(f)
	}
}

func handleDelete(c ctrlclient.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := chi.URLParam(r, "name")
		ns := os.Getenv("POD_NAMESPACE")
		if ns == "" {
			ns = "software-factory"
		}
		var f factoryv1alpha1.Factory
		f.Name = name
		f.Namespace = ns
		if err := c.Delete(r.Context(), &f); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.WriteHeader(204)
	}
}

func handleGraph(c ctrlclient.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := chi.URLParam(r, "name")
		ns := os.Getenv("POD_NAMESPACE")
		if ns == "" {
			ns = "software-factory"
		}
		var f factoryv1alpha1.Factory
		if err := c.Get(r.Context(), ctrlclient.ObjectKey{Namespace: ns, Name: name}, &f); err != nil {
			http.Error(w, err.Error(), 404)
			return
		}
		if f.Spec.Source.Inline == nil {
			http.Error(w, "factory has no inline source (configMapRef/git not yet supported)", 400)
			return
		}
		g := graph.DeriveFromFiles(f.Spec.Source.Inline.Files)
		if g == nil {
			http.Error(w, "no blueprint", 404)
			return
		}
		_ = json.NewEncoder(w).Encode(g)
	}
}
