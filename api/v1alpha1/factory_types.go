package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

var (
	SchemeGroupVersion = schema.GroupVersion{Group: "factory.openfactory.dev", Version: "v1alpha1"}
	SchemeBuilder      = runtime.NewSchemeBuilder(addKnownTypes)
	AddToScheme        = SchemeBuilder.AddToScheme
)

func addKnownTypes(s *runtime.Scheme) error {
	s.AddKnownTypes(SchemeGroupVersion, &Factory{}, &FactoryList{})
	metav1.AddToGroupVersion(s, SchemeGroupVersion)
	return nil
}

// Factory is the single CRD that holds an Open Factory Spec tree.
type Factory struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              FactorySpec   `json:"spec"`
	Status            FactoryStatus `json:"status,omitempty"`
}

type FactorySpec struct {
	DisplayName string        `json:"displayName,omitempty"`
	Description string        `json:"description,omitempty"`
	Source      FactorySource `json:"source"`
	// FactorySpec holds the parsed factory.yaml for convenience (optional, server-derived).
	FactorySpecRaw map[string]interface{} `json:"factorySpec,omitempty"`
}

type FactorySource struct {
	Inline       *InlineSource `json:"inline,omitempty"`
	ConfigMapRef *ConfigMapRef `json:"configMapRef,omitempty"`
	Git          *GitSource    `json:"git,omitempty"`
}

type InlineSource struct {
	Files map[string]string `json:"files"`
}

type ConfigMapRef struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace,omitempty"`
	Key       string `json:"key,omitempty"`
}

type GitSource struct {
	URL  string `json:"url"`
	Ref  string `json:"ref,omitempty"`
	Path string `json:"path,omitempty"`
}

type FactoryStatus struct {
	Conditions       []metav1.Condition `json:"conditions,omitempty"`
	Phase            string             `json:"phase,omitempty"`
	ObservedGeneration int64            `json:"observedGeneration,omitempty"`
	FactoryHash      string             `json:"factoryHash,omitempty"`
	Components       Components         `json:"components,omitempty"`
	BlueprintGraph   *BlueprintGraph    `json:"blueprintGraph,omitempty"`
	ValidationErrors []ValidationError  `json:"validationErrors,omitempty"`
}

type Components struct {
	Workers     int `json:"workers"`
	Runners     int `json:"runners"`
	Automations int `json:"automations"`
	Webhooks    int `json:"webhooks"`
	Stages      int `json:"stages"`
}

type BlueprintGraph struct {
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
}

type GraphNode struct {
	ID     string   `json:"id"`
	Label  string   `json:"label"`
	Type   string   `json:"type"`
	Worker string   `json:"worker,omitempty"`
	Gates  []string `json:"gates,omitempty"`
	X      float64  `json:"x,omitempty"`
	Y      float64  `json:"y,omitempty"`
	Width  float64  `json:"width,omitempty"`
	Height float64  `json:"height,omitempty"`
}

type GraphEdge struct {
	ID            string `json:"id"`
	Source        string `json:"source"`
	Target        string `json:"target"`
	When          string `json:"when,omitempty"`
	IsConditional bool   `json:"isConditional"`
}

type ValidationError struct {
	Path      string `json:"path"`
	Message   string `json:"message"`
	SchemaRef string `json:"schemaRef,omitempty"`
}

type FactoryList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Factory `json:"items"`
}

func (f *Factory) DeepCopyObject() runtime.Object       { c := *f; return &c }
func (f *FactoryList) DeepCopyObject() runtime.Object { c := *f; return &c }
func (f *Factory) DeepCopy() *Factory { c := *f; return &c }
