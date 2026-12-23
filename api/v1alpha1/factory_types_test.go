package v1alpha1

import (
	"reflect"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

func TestFactoryPhases(t *testing.T) {
	want := []string{"Pending", "Validating", "Planned", "Building", "Gating", "Ready", "Failed"}
	got := []string{
		string(FactoryPhasePending),
		string(FactoryPhaseValidating),
		string(FactoryPhasePlanned),
		string(FactoryPhaseBuilding),
		string(FactoryPhaseGating),
		string(FactoryPhaseReady),
		string(FactoryPhaseFailed),
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("phase constants = %v, want %v", got, want)
	}
}

func TestGuardPolicyEnumValues(t *testing.T) {
	// GuardPolicy is a plain string field constrained by the CRD enum strict;relaxed;off.
	for _, want := range []string{"strict", "relaxed", "off"} {
		f := &Factory{Spec: FactorySpec{GuardPolicy: want}}
		if f.Spec.GuardPolicy != want {
			t.Errorf("guard policy = %q, want %q", f.Spec.GuardPolicy, want)
		}
	}
}

func TestFactoryDeepCopyIsolatesNestedFields(t *testing.T) {
	f := &Factory{
		ObjectMeta: metav1.ObjectMeta{Name: "demo", Generation: 3},
		Spec: FactorySpec{
			Space: "team-a",
			Intent: &FactoryIntent{
				UUID:    "intent-1",
				DirName: "001-demo",
				Scope:   "blueprint",
			},
			Source: FactorySource{
				Inline: &InlineSource{Files: map[string]string{
					"factory.yaml":              "name: demo\n",
					"workers/foreman/worker.md": "---\nworkerRole: foreman\n---\n",
				}},
			},
			Sensors: []SensorConfig{{Stage: "implement", Sensor: "lint", Blocking: true}},
		},
		Status: FactoryStatus{
			Phase: string(FactoryPhaseReady),
			VerificationGates: &VerificationGates{
				Gate1: GateStatus{State: "passed", Reason: "ok", Checked: "2026-12-23T00:00:00Z"},
				Gate2: GateStatus{State: "passed", Reason: "ok", Checked: "2026-12-23T00:00:00Z"},
				Gate3: GateStatus{State: "passed", Reason: "ok", Checked: "2026-12-23T00:00:00Z"},
			},
			ValidationErrors: []ValidationError{{Path: "factory.yaml#name", Message: "boom"}},
		},
	}

	c := f.DeepCopy()
	if c == f {
		t.Fatal("DeepCopy returned receiver")
	}
	// Mutate every nested field on the copy; the original must be unchanged.
	c.Spec.Source.Inline.Files["factory.yaml"] = "name: mutated\n"
	c.Spec.Sensors[0].Stage = "mutated"
	c.Status.ValidationErrors[0].Message = "mutated"
	c.Status.VerificationGates.Gate1.State = "failed"
	if f.Spec.Source.Inline.Files["factory.yaml"] != "name: demo\n" {
		t.Error("inline files map shared after DeepCopy")
	}
	if f.Spec.Sensors[0].Stage != "implement" {
		t.Error("sensors slice shared after DeepCopy")
	}
	if f.Status.ValidationErrors[0].Message != "boom" {
		t.Error("validation errors shared after DeepCopy")
	}
	if f.Status.VerificationGates.Gate1.State != "passed" {
		t.Error("verification gates shared after DeepCopy")
	}
}

func TestFactoryRunDeepCopy(t *testing.T) {
	r := &FactoryRun{
		ObjectMeta: metav1.ObjectMeta{Name: "run-1"},
		Spec: FactoryRunSpec{
			FactoryRef:  "demo",
			Space:       "team-a",
			Intent:      &FactoryIntent{UUID: "intent-1", DirName: "001-demo", Scope: "blueprint"},
			PVC:         "run-1-pvc",
			GuardPolicy: "strict",
		},
		Status: FactoryRunStatus{
			Phase: FactoryRunPhasePending,
			Conditions: []metav1.Condition{{
				Type: "Valid", Status: metav1.ConditionTrue, Reason: "Validated", Message: "ok",
			}},
		},
	}
	c := r.DeepCopy()
	c.Spec.Intent.UUID = "mutated"
	c.Spec.GuardPolicy = "off"
	c.Status.Conditions[0].Reason = "mutated"
	if r.Spec.Intent.UUID != "intent-1" || r.Spec.GuardPolicy != "strict" {
		t.Error("FactoryRun spec shared after DeepCopy")
	}
	if r.Status.Conditions[0].Reason != "Validated" {
		t.Error("FactoryRun conditions shared after DeepCopy")
	}
}

func TestAddToSchemeRegistersAllTypes(t *testing.T) {
	s := runtime.NewScheme()
	if err := AddToScheme(s); err != nil {
		t.Fatalf("AddToScheme: %v", err)
	}
	for _, obj := range []runtime.Object{&Factory{}, &FactoryList{}, &FactoryRun{}, &FactoryRunList{}} {
		kinds, _, err := s.ObjectKinds(obj)
		if err != nil {
			t.Errorf("ObjectKinds(%T): %v", obj, err)
			continue
		}
		if len(kinds) != 1 {
			t.Errorf("%T kinds = %+v, want exactly 1", obj, kinds)
			continue
		}
		gvk := kinds[0]
		if gvk.Group != SchemeGroupVersion.Group || gvk.Version != SchemeGroupVersion.Version {
			t.Errorf("%T group/version = %s/%s, want %s/%s", obj, gvk.Group, gvk.Version, SchemeGroupVersion.Group, SchemeGroupVersion.Version)
		}
	}
}
