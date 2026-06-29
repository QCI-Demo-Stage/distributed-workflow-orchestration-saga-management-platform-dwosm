package dsl

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed schema/workflow.schema.json
var schemaFS embed.FS

var compiledSchema *jsonschema.Schema

func init() {
	data, err := schemaFS.ReadFile("schema/workflow.schema.json")
	if err != nil {
		panic(fmt.Sprintf("load embedded workflow schema: %v", err))
	}
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		panic(fmt.Sprintf("parse embedded workflow schema: %v", err))
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("workflow.schema.json", doc); err != nil {
		panic(fmt.Sprintf("register workflow schema: %v", err))
	}
	compiledSchema, err = compiler.Compile("workflow.schema.json")
	if err != nil {
		panic(fmt.Sprintf("compile workflow schema: %v", err))
	}
}

// ValidateSchema checks structural constraints from workflow.schema.json.
func validateSchema(wf *WorkflowDefinition) error {
	var doc any
	raw, err := json.Marshal(wf)
	if err != nil {
		return fmt.Errorf("marshal workflow for schema validation: %w", err)
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("unmarshal workflow for schema validation: %w", err)
	}
	if err := compiledSchema.Validate(doc); err != nil {
		if ve, ok := err.(*jsonschema.ValidationError); ok {
			return dslValidationFromSchema(ve)
		}
		return err
	}
	return nil
}

func dslValidationFromSchema(ve *jsonschema.ValidationError) error {
	var messages []string
	collectSchemaErrors(ve, &messages)
	if len(messages) == 0 {
		messages = append(messages, ve.Error())
	}
	return &ValidationError{Errors: messages}
}

func collectSchemaErrors(ve *jsonschema.ValidationError, out *[]string) {
	if ve == nil {
		return
	}
	if len(ve.Causes) == 0 {
		path := instancePath(ve.InstanceLocation)
		*out = append(*out, fmt.Sprintf("%s: %s", path, ve.Error()))
		return
	}
	for _, child := range ve.Causes {
		collectSchemaErrors(child, out)
	}
}

func instancePath(loc []string) string {
	if len(loc) == 0 {
		return "/"
	}
	return "/" + strings.Join(loc, "/")
}

// ValidateSemantics applies deploy-time rules from the DSL specification.
func validateSemantics(wf *WorkflowDefinition) error {
	v := &semanticValidator{wf: wf}
	v.run()
	if len(v.errors) > 0 {
		return &ValidationError{Errors: v.errors}
	}
	return nil
}

type semanticValidator struct {
	wf     *WorkflowDefinition
	errors []string
}

func (v *semanticValidator) run() {
	v.validateStepIDs()
	v.validateReferences()
	v.validateChoiceBranches()
	v.validateParallelBranches()
	v.validateSagaCompensation()
	v.validateCompensationRules()
	v.validateExpressions()
	v.validateGraph()
	v.validateLimits()
}

type stepLocation struct {
	step           Step
	location       string
	parentParallel string
	branchID       string
	index          int
	siblingList    []Step
}

func (v *semanticValidator) collectSteps() []stepLocation {
	var out []stepLocation
	var walk func(steps []Step, location, parentParallel, branchID string)
	walk = func(steps []Step, location, parentParallel, branchID string) {
		for i, step := range steps {
			out = append(out, stepLocation{
				step:           step,
				location:       fmt.Sprintf("%s/%s", location, step.ID),
				parentParallel: parentParallel,
				branchID:       branchID,
				index:          i,
				siblingList:    steps,
			})
			if step.Type == "parallel" {
				for _, branch := range step.Branches {
					walk(branch.Steps, fmt.Sprintf("%s/%s", location, step.ID), step.ID, branch.ID)
				}
			}
		}
	}
	walk(v.wf.Spec.Steps, "root", "", "")
	return out
}

func (v *semanticValidator) stepIDSet() map[string]struct{} {
	ids := make(map[string]struct{})
	for _, loc := range v.collectSteps() {
		ids[loc.step.ID] = struct{}{}
	}
	return ids
}

func (v *semanticValidator) validateStepIDs() {
	seen := make(map[string]string)
	for _, loc := range v.collectSteps() {
		if prev, ok := seen[loc.step.ID]; ok {
			v.errors = append(v.errors, fmt.Sprintf("VAL-ID-01: duplicate step id '%s' at %s (first seen at %s)", loc.step.ID, loc.location, prev))
		} else {
			seen[loc.step.ID] = loc.location
		}
	}
}

func (v *semanticValidator) validateReferences() {
	ids := v.stepIDSet()
	for _, loc := range v.collectSteps() {
		check := func(next, context string) {
			if next != "" {
				if _, ok := ids[next]; !ok {
					v.errors = append(v.errors, fmt.Sprintf("VAL-GRAPH-02: %s references unknown step '%s'", context, next))
				}
			}
		}
		check(loc.step.Next, fmt.Sprintf("step '%s' next", loc.step.ID))
		for _, choice := range loc.step.Choices {
			check(choice.Next, fmt.Sprintf("choice in step '%s'", loc.step.ID))
		}
		if loc.step.OnError != nil {
			for _, c := range loc.step.OnError.Catch {
				check(c.Next, fmt.Sprintf("onError.catch in step '%s'", loc.step.ID))
			}
		}
	}
}

func (v *semanticValidator) validateChoiceBranches() {
	for _, loc := range v.collectSteps() {
		if loc.step.Type != "choice" {
			continue
		}
		defaultCount := 0
		for _, choice := range loc.step.Choices {
			if choice.Default {
				defaultCount++
			}
		}
		if defaultCount > 1 {
			v.errors = append(v.errors, fmt.Sprintf("VAL-GRAPH-04: step '%s' has %d default branches; at most one allowed", loc.step.ID, defaultCount))
		}
	}
}

func (v *semanticValidator) validateParallelBranches() {
	for _, loc := range v.collectSteps() {
		if loc.step.Type != "parallel" {
			continue
		}
		seen := make(map[string]struct{})
		for _, branch := range loc.step.Branches {
			if _, ok := seen[branch.ID]; ok {
				v.errors = append(v.errors, fmt.Sprintf("VAL-GRAPH-05: parallel step '%s' has duplicate branch id '%s'", loc.step.ID, branch.ID))
			}
			seen[branch.ID] = struct{}{}
		}
	}
}

func (v *semanticValidator) validateSagaCompensation() {
	if v.wf.Spec.ExecutionMode != "saga" {
		return
	}
	for _, loc := range v.collectSteps() {
		if loc.step.Type == "activity" && loc.step.Compensation == nil {
			v.errors = append(v.errors, fmt.Sprintf("VAL-COMP-01: saga mode requires compensation on activity step '%s'", loc.step.ID))
		}
	}
}

func (v *semanticValidator) validateCompensationRules() {
	policy := v.wf.Spec.Compensation
	strategy := "reverse-order"
	if policy != nil && policy.Strategy != "" {
		strategy = policy.Strategy
	}

	for _, loc := range v.collectSteps() {
		if loc.step.Type != "activity" || loc.step.Compensation == nil {
			continue
		}
		comp := loc.step.Compensation
		if comp.Activity == loc.step.Activity {
			v.errors = append(v.errors, fmt.Sprintf("VAL-COMP-02: step '%s' compensation activity must differ from forward activity", loc.step.ID))
		}
		if !comp.IsIdempotent() {
			waiver := false
			if v.wf.Metadata.Annotations != nil {
				_, waiver = v.wf.Metadata.Annotations["dwosm.io/non-idempotent-compensation-waiver"]
			}
			if !waiver {
				v.errors = append(v.errors, fmt.Sprintf("VAL-COMP-04: step '%s' has idempotent=false without metadata waiver annotation 'dwosm.io/non-idempotent-compensation-waiver'", loc.step.ID))
			}
		}
		if strategy == "parallel" && !comp.IsIdempotent() {
			v.errors = append(v.errors, fmt.Sprintf("VAL-COMP-05: parallel compensation strategy requires idempotent=true on step '%s'", loc.step.ID))
		}
		if strategy == "explicit-order" && comp.Order == nil {
			v.errors = append(v.errors, fmt.Sprintf("VAL-COMP-07: explicit-order strategy requires compensation.order on step '%s'", loc.step.ID))
		}
	}

	if policy != nil && policy.MaxDuration != "" && v.wf.Spec.Timeouts != nil && v.wf.Spec.Timeouts.Execution != "" {
		maxComp, err1 := parseDuration(policy.MaxDuration)
		maxExec, err2 := parseDuration(v.wf.Spec.Timeouts.Execution)
		if err1 == nil && err2 == nil && maxComp > maxExec {
			v.errors = append(v.errors, fmt.Sprintf("VAL-COMP-06: compensation.maxDuration (%s) exceeds spec.timeouts.execution (%s)", policy.MaxDuration, v.wf.Spec.Timeouts.Execution))
		}
	}
}

func (v *semanticValidator) validateExpressions() {
	checkExpr := func(value any, context string) {
		switch t := value.(type) {
		case string:
			if strings.HasPrefix(t, "${") && !exprPattern.MatchString(t) {
				v.errors = append(v.errors, fmt.Sprintf("VAL-EXPR-01: invalid expression in %s: %q", context, t))
			}
		}
	}
	checkMap := func(m map[string]any, context string) {
		for k, val := range m {
			checkExpr(val, fmt.Sprintf("%s.%s", context, k))
		}
	}

	if v.wf.Spec.IdempotencyKey != "" {
		checkExpr(v.wf.Spec.IdempotencyKey, "spec.idempotencyKey")
	}
	checkMap(v.wf.Spec.Output, "spec.output")
	if v.wf.Spec.EventStore != nil && v.wf.Spec.EventStore.CorrelationID != "" {
		checkExpr(v.wf.Spec.EventStore.CorrelationID, "spec.eventStore.correlationId")
	}

	for _, loc := range v.collectSteps() {
		checkMap(loc.step.Input, fmt.Sprintf("step '%s' input", loc.step.ID))
		checkMap(loc.step.Output, fmt.Sprintf("step '%s' output", loc.step.ID))
		checkMap(loc.step.Assign, fmt.Sprintf("step '%s' assign", loc.step.ID))
		for _, choice := range loc.step.Choices {
			checkExpr(choice.When, fmt.Sprintf("step '%s' choice", loc.step.ID))
		}
		if loc.step.Compensation != nil {
			checkMap(loc.step.Compensation.Input, fmt.Sprintf("step '%s' compensation.input", loc.step.ID))
			checkMap(loc.step.Compensation.Output, fmt.Sprintf("step '%s' compensation.output", loc.step.ID))
		}
		if loc.step.WorkflowRef != nil {
			checkMap(loc.step.WorkflowRef.Input, fmt.Sprintf("step '%s' workflowRef.input", loc.step.ID))
		}
	}
}

func (v *semanticValidator) validateGraph() {
	adj := buildAdjacency(v.wf)
	if hasCycle(adj) {
		v.errors = append(v.errors, "VAL-GRAPH-01: workflow contains a cycle without choice/wait escape hatch")
	}

	ids := v.stepIDSet()
	reachable := reachableFromEntries(adj, entryNodes(v.wf))
	for id := range ids {
		if _, ok := reachable[id]; !ok {
			v.errors = append(v.errors, fmt.Sprintf("VAL-GRAPH-03: step '%s' is unreachable", id))
		}
	}
}

func (v *semanticValidator) validateLimits() {
	locations := v.collectSteps()
	if len(locations) > 256 {
		v.errors = append(v.errors, fmt.Sprintf("VAL-LIM-01: workflow has %d steps; maximum is 256", len(locations)))
	}
	for _, loc := range v.collectSteps() {
		if loc.step.Type == "parallel" {
			if len(loc.step.Branches) > 16 {
				v.errors = append(v.errors, fmt.Sprintf("VAL-LIM-02: parallel step '%s' has %d branches; maximum is 16", loc.step.ID, len(loc.step.Branches)))
			}
			for _, branch := range loc.step.Branches {
				if len(branch.Steps) > 64 {
					v.errors = append(v.errors, fmt.Sprintf("VAL-LIM-03: branch '%s' in parallel step '%s' has %d steps; maximum is 64", branch.ID, loc.step.ID, len(branch.Steps)))
				}
			}
		}
	}
}
