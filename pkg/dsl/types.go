package dsl

// WorkflowDefinition is the top-level DWOSM workflow document.
type WorkflowDefinition struct {
	APIVersion string           `yaml:"apiVersion" json:"apiVersion"`
	Kind       string           `yaml:"kind" json:"kind"`
	Metadata   WorkflowMetadata `yaml:"metadata" json:"metadata"`
	Spec       WorkflowSpec     `yaml:"spec" json:"spec"`
}

// WorkflowMetadata carries identity and versioning for a workflow definition.
type WorkflowMetadata struct {
	Name        string            `yaml:"name" json:"name"`
	Version     string            `yaml:"version" json:"version"`
	Description string            `yaml:"description,omitempty" json:"description,omitempty"`
	Labels      map[string]string `yaml:"labels,omitempty" json:"labels,omitempty"`
	Annotations map[string]string `yaml:"annotations,omitempty" json:"annotations,omitempty"`
}

// WorkflowSpec defines execution semantics for a workflow.
type WorkflowSpec struct {
	ExecutionMode  string              `yaml:"executionMode" json:"executionMode"`
	IdempotencyKey string              `yaml:"idempotencyKey,omitempty" json:"idempotencyKey,omitempty"`
	Input          *IOSchema           `yaml:"input,omitempty" json:"input,omitempty"`
	Output         map[string]any      `yaml:"output,omitempty" json:"output,omitempty"`
	Defaults       *StepDefaults       `yaml:"defaults,omitempty" json:"defaults,omitempty"`
	Steps          []Step              `yaml:"steps" json:"steps"`
	Compensation   *CompensationPolicy `yaml:"compensation,omitempty" json:"compensation,omitempty"`
	OnError        *ErrorPolicy        `yaml:"onError,omitempty" json:"onError,omitempty"`
	EventStore     *EventStoreConfig   `yaml:"eventStore,omitempty" json:"eventStore,omitempty"`
	Timeouts       *WorkflowTimeouts   `yaml:"timeouts,omitempty" json:"timeouts,omitempty"`
}

// IOSchema describes the workflow input contract.
type IOSchema struct {
	Schema     map[string]any       `yaml:"schema,omitempty" json:"schema,omitempty"`
	Required   []string             `yaml:"required,omitempty" json:"required,omitempty"`
	Properties map[string]IOProperty `yaml:"properties,omitempty" json:"properties,omitempty"`
}

// IOProperty is a single field in the input schema.
type IOProperty struct {
	Type        string `yaml:"type,omitempty" json:"type,omitempty"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	Format      string `yaml:"format,omitempty" json:"format,omitempty"`
	Default     any    `yaml:"default,omitempty" json:"default,omitempty"`
}

// StepDefaults provides default timeout and retry settings for steps.
type StepDefaults struct {
	Timeout          string      `yaml:"timeout,omitempty" json:"timeout,omitempty"`
	Retry            *RetryPolicy `yaml:"retry,omitempty" json:"retry,omitempty"`
	HeartbeatTimeout string      `yaml:"heartbeatTimeout,omitempty" json:"heartbeatTimeout,omitempty"`
}

// Step is a single node in the workflow control-flow graph.
type Step struct {
	ID           string              `yaml:"id" json:"id"`
	Name         string              `yaml:"name,omitempty" json:"name,omitempty"`
	Type         string              `yaml:"type" json:"type"`
	Description  string              `yaml:"description,omitempty" json:"description,omitempty"`
	Timeout      string              `yaml:"timeout,omitempty" json:"timeout,omitempty"`
	Retry        *RetryPolicy        `yaml:"retry,omitempty" json:"retry,omitempty"`
	Input        map[string]any      `yaml:"input,omitempty" json:"input,omitempty"`
	Output       map[string]any      `yaml:"output,omitempty" json:"output,omitempty"`
	Next         string              `yaml:"next,omitempty" json:"next,omitempty"`
	Activity     string              `yaml:"activity,omitempty" json:"activity,omitempty"`
	TaskQueue    string              `yaml:"taskQueue,omitempty" json:"taskQueue,omitempty"`
	Choices      []ChoiceBranch      `yaml:"choices,omitempty" json:"choices,omitempty"`
	Branches     []ParallelBranch    `yaml:"branches,omitempty" json:"branches,omitempty"`
	Join         string              `yaml:"join,omitempty" json:"join,omitempty"`
	Duration     string              `yaml:"duration,omitempty" json:"duration,omitempty"`
	WorkflowRef  *WorkflowRef        `yaml:"workflowRef,omitempty" json:"workflowRef,omitempty"`
	Assign       map[string]any      `yaml:"assign,omitempty" json:"assign,omitempty"`
	Compensation *CompensationBlock  `yaml:"compensation,omitempty" json:"compensation,omitempty"`
	OnError      *StepErrorPolicy    `yaml:"onError,omitempty" json:"onError,omitempty"`
}

// ChoiceBranch is a conditional branch in a choice step.
type ChoiceBranch struct {
	When    string `yaml:"when,omitempty" json:"when,omitempty"`
	Next    string `yaml:"next" json:"next"`
	Default bool   `yaml:"default,omitempty" json:"default,omitempty"`
}

// ParallelBranch is a concurrent branch within a parallel step.
type ParallelBranch struct {
	ID    string `yaml:"id" json:"id"`
	Steps []Step `yaml:"steps" json:"steps"`
}

// CompensationBlock defines rollback behavior for an activity step.
type CompensationBlock struct {
	Activity   string         `yaml:"activity" json:"activity"`
	TaskQueue  string         `yaml:"taskQueue,omitempty" json:"taskQueue,omitempty"`
	Input      map[string]any `yaml:"input" json:"input"`
	Output     map[string]any `yaml:"output,omitempty" json:"output,omitempty"`
	Idempotent *bool          `yaml:"idempotent,omitempty" json:"idempotent,omitempty"`
	Timeout    string         `yaml:"timeout,omitempty" json:"timeout,omitempty"`
	Retry      *RetryPolicy   `yaml:"retry,omitempty" json:"retry,omitempty"`
	When       string         `yaml:"when,omitempty" json:"when,omitempty"`
	Order      *int           `yaml:"order,omitempty" json:"order,omitempty"`
}

// IsIdempotent returns true when compensation is safe to retry (default true).
func (c *CompensationBlock) IsIdempotent() bool {
	if c == nil || c.Idempotent == nil {
		return true
	}
	return *c.Idempotent
}

// CompensationPolicy defines saga-level compensation behavior.
type CompensationPolicy struct {
	Strategy        string `yaml:"strategy,omitempty" json:"strategy,omitempty"`
	ContinueOnError *bool  `yaml:"continueOnError,omitempty" json:"continueOnError,omitempty"`
	MaxDuration     string `yaml:"maxDuration,omitempty" json:"maxDuration,omitempty"`
}

// ErrorPolicy defines workflow-level error handling.
type ErrorPolicy struct {
	Strategy       string      `yaml:"strategy,omitempty" json:"strategy,omitempty"`
	RetryWorkflow  *RetryPolicy `yaml:"retryWorkflow,omitempty" json:"retryWorkflow,omitempty"`
	TerminalStatus string      `yaml:"terminalStatus,omitempty" json:"terminalStatus,omitempty"`
}

// StepErrorPolicy defines step-level error catching.
type StepErrorPolicy struct {
	Catch []ErrorCatch  `yaml:"catch,omitempty" json:"catch,omitempty"`
	Retry *RetryPolicy  `yaml:"retry,omitempty" json:"retry,omitempty"`
}

// ErrorCatch routes specific errors to a recovery step.
type ErrorCatch struct {
	Errors []string `yaml:"errors" json:"errors"`
	Next   string   `yaml:"next" json:"next"`
}

// RetryPolicy configures retry behavior for activities.
type RetryPolicy struct {
	MaxAttempts        int      `yaml:"maxAttempts,omitempty" json:"maxAttempts,omitempty"`
	InitialInterval    string   `yaml:"initialInterval,omitempty" json:"initialInterval,omitempty"`
	MaxInterval        string   `yaml:"maxInterval,omitempty" json:"maxInterval,omitempty"`
	BackoffCoefficient float64  `yaml:"backoffCoefficient,omitempty" json:"backoffCoefficient,omitempty"`
	NonRetryableErrors []string `yaml:"nonRetryableErrors,omitempty" json:"nonRetryableErrors,omitempty"`
}

// EventStoreConfig configures Event Store integration.
type EventStoreConfig struct {
	Enabled                *bool    `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	EmitStepEvents         *bool    `yaml:"emitStepEvents,omitempty" json:"emitStepEvents,omitempty"`
	EmitCompensationEvents *bool    `yaml:"emitCompensationEvents,omitempty" json:"emitCompensationEvents,omitempty"`
	CorrelationID          string   `yaml:"correlationId,omitempty" json:"correlationId,omitempty"`
	StreamPrefix           string   `yaml:"streamPrefix,omitempty" json:"streamPrefix,omitempty"`
	PayloadRedaction       []string `yaml:"payloadRedaction,omitempty" json:"payloadRedaction,omitempty"`
}

// WorkflowTimeouts defines workflow-level timeout budgets.
type WorkflowTimeouts struct {
	Execution string `yaml:"execution,omitempty" json:"execution,omitempty"`
	Run       string `yaml:"run,omitempty" json:"run,omitempty"`
}

// WorkflowRef references a child workflow definition.
type WorkflowRef struct {
	Name    string         `yaml:"name" json:"name"`
	Version string         `yaml:"version" json:"version"`
	Input   map[string]any `yaml:"input,omitempty" json:"input,omitempty"`
}
