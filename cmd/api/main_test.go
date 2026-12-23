package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	factoryv1alpha1 "github.com/rcook/software-factory/api/v1alpha1"

	"github.com/go-chi/chi/v5"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrlclient "sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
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

func testClient(t *testing.T, objs ...ctrlclient.Object) ctrlclient.Client {
	t.Helper()
	s := runtime.NewScheme()
	utilruntime.Must(clientgoscheme.AddToScheme(s))
	utilruntime.Must(factoryv1alpha1.AddToScheme(s))
	return fake.NewClientBuilder().WithScheme(s).WithObjects(objs...).Build()
}

func testFactory() *factoryv1alpha1.Factory {
	return &factoryv1alpha1.Factory{
		ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "software-factory"},
		Spec: factoryv1alpha1.FactorySpec{
			DisplayName: "Demo",
			Source:      factoryv1alpha1.FactorySource{Inline: &factoryv1alpha1.InlineSource{Files: map[string]string{"factory.yaml": validFiles}}},
		},
	}
}

func postJSON(t *testing.T, h http.HandlerFunc, pattern, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	r.Post(pattern, h)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func doJSON(t *testing.T, h http.HandlerFunc, pattern, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	r.Method(method, pattern, h)
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, bytes.NewBufferString(body))
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestHandleValidate(t *testing.T) {
	files, _ := json.Marshal(map[string]string{
		"factory.yaml":              validFiles,
		"workers/foreman/worker.md": workerMd,
		"runners/small.yaml":        runnerYaml,
	})
	w := postJSON(t, handleValidate, "/api/v1/validate", "/api/v1/validate", `{"files":`+string(files)+`}`)
	if w.Code != 200 {
		t.Fatalf("code = %d, body %s", w.Code, w.Body.String())
	}
	var res struct {
		Valid bool `json:"valid"`
		Graph *factoryv1alpha1.BlueprintGraph
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !res.Valid {
		t.Errorf("expected valid, body: %s", w.Body.String())
	}
	if res.Graph == nil || len(res.Graph.Nodes) == 0 {
		t.Error("expected graph nodes")
	}
}

func TestHandleValidateMalformedBody(t *testing.T) {
	w := postJSON(t, handleValidate, "/api/v1/validate", "/api/v1/validate", "{not json")
	if w.Code != 400 {
		t.Errorf("code = %d, want 400", w.Code)
	}
}

func TestHandleCreateValid(t *testing.T) {
	c := testClient(t)
	files, _ := json.Marshal(map[string]string{
		"factory.yaml":              validFiles,
		"workers/foreman/worker.md": workerMd,
		"runners/small.yaml":        runnerYaml,
	})
	body := `{"name":"demo","displayName":"Demo","files":` + string(files) + `}`
	w := postJSON(t, handleCreate(c), "/api/v1/factories", "/api/v1/factories", body)
	if w.Code != 201 {
		t.Fatalf("code = %d, body %s", w.Code, w.Body.String())
	}
	var f factoryv1alpha1.Factory
	if err := json.Unmarshal(w.Body.Bytes(), &f); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if f.Name != "demo" || f.Spec.Source.Inline == nil {
		t.Errorf("created factory malformed: %+v", f)
	}
}

func TestHandleCreateInvalidReturns422(t *testing.T) {
	c := testClient(t)
	body := `{"name":"demo","files":{"factory.yaml":"name: demo\n"}}`
	w := postJSON(t, handleCreate(c), "/api/v1/factories", "/api/v1/factories", body)
	if w.Code != 422 {
		t.Errorf("code = %d, want 422 (body %s)", w.Code, w.Body.String())
	}
}

func TestHandleGetFoundAndMissing(t *testing.T) {
	c := testClient(t, testFactory())
	w := doJSON(t, handleGet(c), "/api/v1/factories/{name}", http.MethodGet, "/api/v1/factories/demo", "")
	if w.Code != 200 {
		t.Fatalf("code = %d, want 200", w.Code)
	}
	w = doJSON(t, handleGet(c), "/api/v1/factories/{name}", http.MethodGet, "/api/v1/factories/ghost", "")
	if w.Code != 404 {
		t.Errorf("code = %d, want 404", w.Code)
	}
}

func TestHandleList(t *testing.T) {
	c := testClient(t, testFactory())
	w := doJSON(t, handleList(c), "/api/v1/factories", http.MethodGet, "/api/v1/factories", "")
	if w.Code != 200 {
		t.Fatalf("code = %d", w.Code)
	}
	var res struct {
		Items []map[string]interface{} `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(res.Items) != 1 {
		t.Errorf("items = %d, want 1", len(res.Items))
	}
}

func TestHandleUpdate(t *testing.T) {
	c := testClient(t, testFactory())
	files, _ := json.Marshal(map[string]string{
		"factory.yaml":              validFiles,
		"workers/foreman/worker.md": workerMd,
		"runners/small.yaml":        runnerYaml,
	})
	w := doJSON(t, handleUpdate(c), "/api/v1/factories/{name}", http.MethodPut, "/api/v1/factories/demo", `{"files":`+string(files)+`}`)
	if w.Code != 200 {
		t.Fatalf("code = %d, body %s", w.Code, w.Body.String())
	}
}

func TestHandleDelete(t *testing.T) {
	c := testClient(t, testFactory())
	w := doJSON(t, handleDelete(c), "/api/v1/factories/{name}", http.MethodDelete, "/api/v1/factories/demo", "")
	if w.Code != 204 {
		t.Errorf("code = %d, want 204", w.Code)
	}
}

func TestHandleGraph(t *testing.T) {
	c := testClient(t, testFactory())
	w := doJSON(t, handleGraph(c), "/api/v1/factories/{name}/graph", http.MethodGet, "/api/v1/factories/demo/graph", "")
	if w.Code != 200 {
		t.Fatalf("code = %d, body %s", w.Code, w.Body.String())
	}
	var g factoryv1alpha1.BlueprintGraph
	if err := json.Unmarshal(w.Body.Bytes(), &g); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(g.Nodes) == 0 {
		t.Error("expected nodes")
	}
}

func TestHandleGraphNoInlineSource(t *testing.T) {
	f := testFactory()
	f.Spec.Source.Inline = nil
	c := testClient(t, f)
	w := doJSON(t, handleGraph(c), "/api/v1/factories/{name}/graph", http.MethodGet, "/api/v1/factories/demo/graph", "")
	if w.Code != 400 {
		t.Errorf("code = %d, want 400", w.Code)
	}
}

func TestCors(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	h := cors(inner)
	req := httptest.NewRequest(http.MethodOptions, "/x", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 204 {
		t.Errorf("preflight code = %d, want 204", w.Code)
	}
	if w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Error("missing CORS header")
	}
}
