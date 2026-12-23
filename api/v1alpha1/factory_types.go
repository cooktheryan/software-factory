//go:generate go run sigs.k8s.io/controller-tools/cmd/controller-gen@v0.17.2 object paths=./...

// Package v1alpha1 contains the Factory and FactoryRun CRD types.
// +kubebuilder:object:generate=true
// +groupName=factory.openfactory.dev
package v1alpha1

import (
	"encoding/json"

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
	// Both Factory and FactoryRun (with their List variants) are registered
	// here — the operator's manager scheme uses AddToScheme, and
	// TestAddToSchemeRegistersAllTypes guards the full set.
	s.AddKnownTypes(SchemeGroupVersion, &Factory{}, &FactoryList{}, &FactoryRun{}, &FactoryRunList{})
	metav1.AddToGroupVersion(s, SchemeGroupVersion)
	return nil
}

// Factory is the single CRD that holds an Open Factory Spec tree.
// +kubebuilder:object:root=true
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
	// Space groups factories by team/area, mirroring aidlc spaces/<space>/.
	Space string `json:"space,omitempty"`
	// Intent ties Factory to one run identity (aidlc intent: uuid + dirName + scope).
	Intent *FactoryIntent `json:"intent,omitempty"`
	// GuardPolicy controls re-approval on edits: strict reopens Plan Approval, relaxed continues with warning, off disables.
	// +kubebuilder:validation:Enum=strict;relaxed;off
	GuardPolicy string `json:"guardPolicy,omitempty"`
	// Rules are standing decisions injected into every run (aidlc memory/org.md style).
	Rules []string `json:"rules,omitempty"`
	// Sensors are deterministic checks bound to stages (aidlc sensors/).
	Sensors []SensorConfig `json:"sensors,omitempty"`
	// KnowledgeConfigMapRef mounts team knowledge (aidlc knowledge/) into runners.
	KnowledgeConfigMapRef *ConfigMapRef `json:"knowledgeConfigMapRef,omitempty"`
	// FactorySpec holds the parsed factory.yaml for convenience (optional, server-derived).
	FactorySpecRaw json.RawMessage `json:"factorySpec,omitempty"`
}

type FactoryIntent struct {
	UUID    string   `json:"uuid,omitempty"`
	DirName string   `json:"dirName,omitempty"`
	Scope   string   `json:"scope,omitempty"`
	Repos   []string `json:"repos,omitempty"`
}

type SensorConfig struct {
	Stage    string `json:"stage"`
	Sensor   string `json:"sensor"`
	Blocking bool   `json:"blocking,omitempty"`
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

type FactoryPhase string

const (
	FactoryPhasePending    FactoryPhase = "Pending"
	FactoryPhaseValidating FactoryPhase = "Validating"
	FactoryPhasePlanned    FactoryPhase = "Planned"
	FactoryPhaseBuilding   FactoryPhase = "Building"
	FactoryPhaseGating     FactoryPhase = "Gating"
	FactoryPhaseReady      FactoryPhase = "Ready"
	FactoryPhaseFailed     FactoryPhase = "Failed"
)

type FactoryStatus struct {
	Conditions []metav1.Condition `json:"conditions,omitempty"`
	// +kubebuilder:validation:Enum=Pending;Validating;Planned;Building;Gating;Ready;Failed
	Phase              FactoryPhase       `json:"phase,omitempty"`
	ObservedGeneration int64              `json:"observedGeneration,omitempty"`
	FactoryHash        string             `json:"factoryHash,omitempty"`
	Components         Components         `json:"components,omitempty"`
	BlueprintGraph     *BlueprintGraph    `json:"blueprintGraph,omitempty"`
	ValidationErrors   []ValidationError  `json:"validationErrors,omitempty"`
	Space              string             `json:"space,omitempty"`
	Intent             *IntentStatus      `json:"intent,omitempty"`
	VerificationGates  *VerificationGates `json:"verificationGates,omitempty"`
}

type IntentStatus struct {
	UUID    string `json:"uuid,omitempty"`
	DirName string `json:"dirName,omitempty"`
	Scope   string `json:"scope,omitempty"`
}

type VerificationGates struct {
	Gate1 GateStatus `json:"gate1,omitempty"`
	Gate2 GateStatus `json:"gate2,omitempty"`
	Gate3 GateStatus `json:"gate3,omitempty"`
}

type GateStatus struct {
	State   string `json:"state,omitempty"` // pending|passed|failed
	Reason  string `json:"reason,omitempty"`
	Checked string `json:"checked,omitempty"`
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

// FactoryList contains a list of Factory.
// +kubebuilder:object:root=true
type FactoryList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Factory `json:"items"`
}

// FactoryRun tracks one execution of a Factory (spaces/intents/audit, Lift 3).
// +kubebuilder:object:root=true
type FactoryRun struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              FactoryRunSpec   `json:"spec"`
	Status            FactoryRunStatus `json:"status,omitempty"`
}
type FactoryRunSpec struct {
	FactoryRef  string         `json:"factoryRef"`
	Space       string         `json:"space,omitempty"`
	Intent      *FactoryIntent `json:"intent,omitempty"`
	PVC         string         `json:"pvc,omitempty"`
	GuardPolicy string         `json:"guardPolicy,omitempty"`
}
type FactoryRunStatus struct {
	Phase             FactoryRunPhase    `json:"phase,omitempty"`
	Conditions        []metav1.Condition `json:"conditions,omitempty"`
	Intent            *IntentStatus      `json:"intent,omitempty"`
	VerificationGates *VerificationGates `json:"verificationGates,omitempty"`
}

// FactoryRunPhase is the lifecycle phase of one Factory execution.
// +kubebuilder:validation:Enum=Pending;Running;Gating;Succeeded;Failed
type FactoryRunPhase string

const (
	FactoryRunPhasePending   FactoryRunPhase = "Pending"
	FactoryRunPhaseRunning   FactoryRunPhase = "Running"
	FactoryRunPhaseGating    FactoryRunPhase = "Gating"
	FactoryRunPhaseSucceeded FactoryRunPhase = "Succeeded"
	FactoryRunPhaseFailed    FactoryRunPhase = "Failed"
)

// FactoryRunList contains a list of FactoryRun.
// +kubebuilder:object:root=true
type FactoryRunList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []FactoryRun `json:"items"`
}
