package dsl

// DAG is an executable directed acyclic graph materialized from a workflow definition.
type DAG struct {
	WorkflowName    string
	WorkflowVersion string
	ExecutionMode   string
	Nodes           map[string]*DAGNode
	EntryNodeIDs    []string
	Compensation    *CompensationPolicy
}

// DAGNode represents a schedulable step in the execution graph.
type DAGNode struct {
	ID           string
	Type         string
	Step         Step
	Dependencies []string
	Successors   []string
	Compensation *CompensationMeta
	Scope        NodeScope
}

// NodeScope identifies where a step lives in the workflow hierarchy.
type NodeScope struct {
	ParentParallelID string
	BranchID         string
}

// CompensationMeta holds rollback metadata attached to activity nodes.
type CompensationMeta struct {
	Activity   string
	TaskQueue  string
	Input      map[string]any
	Output     map[string]any
	Idempotent bool
	When       string
	Order      *int
	Timeout    string
	Retry      *RetryPolicy
}

// CompensationMetaFromBlock converts a DSL compensation block to DAG metadata.
func CompensationMetaFromBlock(block *CompensationBlock) *CompensationMeta {
	if block == nil {
		return nil
	}
	when := block.When
	if when == "" {
		when = "on-success"
	}
	return &CompensationMeta{
		Activity:   block.Activity,
		TaskQueue:  block.TaskQueue,
		Input:      block.Input,
		Output:     block.Output,
		Idempotent: block.IsIdempotent(),
		When:       when,
		Order:      block.Order,
		Timeout:    block.Timeout,
		Retry:      block.Retry,
	}
}
