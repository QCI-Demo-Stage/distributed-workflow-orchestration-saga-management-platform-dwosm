package dsl_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/QCI-Demo-Stage/distributed-workflow-orchestration-saga-management-platform-dwosm/pkg/dsl"
)

func TestParseWorkflowExamples(t *testing.T) {
	examples := []string{
		"order-fulfillment-saga.yaml",
		"customer-onboarding-saga.yaml",
		"payment-transfer-saga.yaml",
	}

	for _, name := range examples {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("..", "..", "examples", "workflows", name)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read example: %v", err)
			}

			dag, err := dsl.ParseWorkflow(data, "yaml")
			if err != nil {
				t.Fatalf("ParseWorkflow: %v", err)
			}

			if dag.WorkflowName == "" {
				t.Error("expected workflow name")
			}
			if len(dag.Nodes) == 0 {
				t.Error("expected at least one DAG node")
			}
			if len(dag.EntryNodeIDs) == 0 {
				t.Error("expected entry nodes")
			}
			if dag.ExecutionMode != "saga" {
				t.Errorf("expected saga mode, got %q", dag.ExecutionMode)
			}

			activityWithComp := 0
			for _, node := range dag.Nodes {
				if node.Type == "activity" {
					if node.Compensation == nil {
						t.Errorf("activity node %q missing compensation metadata", node.ID)
					} else {
						activityWithComp++
					}
				}
				for _, dep := range node.Dependencies {
					if _, ok := dag.Nodes[dep]; !ok {
						t.Errorf("node %q has unknown dependency %q", node.ID, dep)
					}
				}
				for _, succ := range node.Successors {
					if _, ok := dag.Nodes[succ]; !ok {
						t.Errorf("node %q has unknown successor %q", node.ID, succ)
					}
				}
			}
			if activityWithComp == 0 {
				t.Error("expected compensatable activity nodes")
			}
		})
	}
}

func TestParseWorkflowDuplicateStepID(t *testing.T) {
	doc := []byte(`
apiVersion: dwosm.io/v1alpha1
kind: WorkflowDefinition
metadata:
  name: dup-test
  version: "1.0.0"
spec:
  executionMode: workflow
  steps:
    - id: step-a
      type: noop
    - id: step-a
      type: noop
`)
	_, err := dsl.ParseWorkflow(doc, "yaml")
	if err == nil {
		t.Fatal("expected validation error for duplicate step id")
	}
	ve, ok := err.(*dsl.ValidationError)
	if !ok {
		t.Fatalf("expected ValidationError, got %T: %v", err, err)
	}
	if len(ve.Errors) == 0 {
		t.Fatal("expected at least one validation error message")
	}
}

func TestParseWorkflowInvalidReference(t *testing.T) {
	doc := []byte(`
apiVersion: dwosm.io/v1alpha1
kind: WorkflowDefinition
metadata:
  name: ref-test
  version: "1.0.0"
spec:
  executionMode: workflow
  steps:
    - id: step-a
      type: noop
      next: missing-step
`)
	_, err := dsl.ParseWorkflow(doc, "yaml")
	if err == nil {
		t.Fatal("expected validation error for unknown next reference")
	}
}

func TestParseWorkflowSagaMissingCompensation(t *testing.T) {
	doc := []byte(`
apiVersion: dwosm.io/v1alpha1
kind: WorkflowDefinition
metadata:
  name: saga-test
  version: "1.0.0"
spec:
  executionMode: saga
  steps:
    - id: act
      type: activity
      activity: svc.Do
      input:
        key: value
`)
	_, err := dsl.ParseWorkflow(doc, "yaml")
	if err == nil {
		t.Fatal("expected validation error for missing compensation in saga mode")
	}
}

func TestParseWorkflowJSON(t *testing.T) {
	doc := []byte(`{
  "apiVersion": "dwosm.io/v1alpha1",
  "kind": "WorkflowDefinition",
  "metadata": { "name": "json-test", "version": "1.0.0" },
  "spec": {
    "executionMode": "workflow",
    "steps": [{ "id": "only", "type": "noop" }]
  }
}`)
	dag, err := dsl.ParseWorkflow(doc, "json")
	if err != nil {
		t.Fatalf("ParseWorkflow JSON: %v", err)
	}
	if dag.WorkflowName != "json-test" {
		t.Errorf("got name %q", dag.WorkflowName)
	}
}

func TestDAGDependencies(t *testing.T) {
	doc := []byte(`
apiVersion: dwosm.io/v1alpha1
kind: WorkflowDefinition
metadata:
  name: dep-test
  version: "1.0.0"
spec:
  executionMode: workflow
  steps:
    - id: first
      type: noop
    - id: second
      type: noop
`)
	dag, err := dsl.ParseWorkflow(doc, "yaml")
	if err != nil {
		t.Fatalf("ParseWorkflow: %v", err)
	}
	second := dag.Nodes["second"]
	if second == nil {
		t.Fatal("missing second node")
	}
	found := false
	for _, dep := range second.Dependencies {
		if dep == "first" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected second to depend on first, got %v", second.Dependencies)
	}
	first := dag.Nodes["first"]
	if len(first.Successors) == 0 || first.Successors[0] != "second" {
		t.Errorf("expected first -> second edge, got successors %v", first.Successors)
	}
}
