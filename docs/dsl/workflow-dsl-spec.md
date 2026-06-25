# DWOSM Workflow DSL Specification

**Version:** `dwosm.io/v1alpha1`  
**Status:** Draft  
**Authors:** Core Orchestration Engine Team (with Solution Architect Elena)  
**Project:** Distributed Workflow Orchestration & Saga Management Platform (DWOSM)

---

## 1. Overview

The DWOSM Workflow DSL is a declarative, domain-driven language for defining long-running business processes and distributed sagas. Workflow definitions are expressed in YAML or JSON, validated against a JSON Schema, and executed by the Core Orchestration Engine.

The DSL draws inspiration from established orchestration models:

| Source | Concepts Adopted |
|--------|------------------|
| **Camunda / BPMN** | Compensation boundary events, saga coordinator role, explicit rollback handlers per task, process versioning |
| **Temporal** | Durable execution, activity-based steps, idempotency keys, declarative retry policies, saga compensation stacks |
| **CNCF Serverless Workflow** | Document-oriented structure, `set` state, choice branching, parallel branches, expression-based data mapping |

### 1.1 Design Goals

1. **Domain-driven** — Business analysts and engineers share a readable workflow vocabulary.
2. **Saga-native** — First-class compensation blocks with reverse-order rollback semantics.
3. **Event-sourced** — Every step transition emits immutable events to the Event Store (Epic 1).
4. **Idempotent** — Workflows and compensations are safe to retry under at-least-once delivery.
5. **Versioned** — Semantic versioning on definitions; engine resolves compatible versions at runtime.
6. **Validated** — Definitions are rejected at deploy time if they violate schema or semantic rules.

### 1.2 Document Structure

Every workflow definition is a single document with four top-level fields:

```yaml
apiVersion: dwosm.io/v1alpha1   # DSL API version
kind: WorkflowDefinition         # Resource kind
metadata: ...                    # Identity and versioning
spec: ...                        # Execution semantics
```

---

## 2. Metadata and Versioning

### 2.1 Metadata Fields

| Field | Required | Description |
|-------|----------|-------------|
| `name` | Yes | Unique workflow identifier (`^[a-z][a-z0-9-]{1,62}[a-z0-9]$`). |
| `version` | Yes | Semantic version (`MAJOR.MINOR.PATCH[-prerelease]`). |
| `description` | No | Human-readable summary (max 1024 chars). |
| `labels` | No | Key-value tags for discovery and routing. |
| `annotations` | No | Non-identifying metadata (owner, SLA tier, etc.). |

### 2.2 Versioning Strategy

- **Immutable versions** — Once `order-fulfillment-saga@1.0.0` is deployed, its definition is never mutated.
- **Compatible upgrades** — `MINOR` and `PATCH` versions may add optional input fields or steps; `MAJOR` versions may break input contracts.
- **Runtime resolution** — Callers may pin an exact version or request `latest-compatible` within a major line.
- **In-flight instances** — Running sagas continue on the version they started with; compensations use the same version's handler map.

---

## 3. Workflow Specification (`spec`)

### 3.1 Top-Level Spec Fields

| Field | Required | Description |
|-------|----------|-------------|
| `executionMode` | Yes | `saga` (with compensation) or `workflow` (forward-only). |
| `steps` | Yes | Ordered list of step definitions (1–256 steps). |
| `idempotencyKey` | Recommended | DEL expression for deduplication across retries. |
| `input` | No | Input contract (inline JSON Schema subset). |
| `output` | No | Output mapping from step results. |
| `defaults` | No | Default timeout and retry policy for all steps. |
| `compensation` | No | Saga-level compensation policy. |
| `onError` | No | Workflow-level error handling strategy. |
| `eventStore` | No | Event Store integration configuration. |
| `timeouts` | No | Workflow-level execution and run timeouts. |

### 3.2 Execution Modes

#### `saga`

Enables the saga pattern. Every `activity` step **must** declare a `compensation` block. On failure, the engine invokes compensating activities in reverse completion order (LIFO), mirroring [Camunda compensation events](https://docs.camunda.io/docs/components/modeler/bpmn/bpmn-primer/#compensation-events) and [Temporal saga helpers](https://docs.temporal.io/develop/java/core-application#saga).

#### `workflow`

Forward-only orchestration without mandatory compensation. Suitable for reporting pipelines and notification fan-out where rollback is not required.

---

## 4. Step Types

### 4.1 Common Step Fields

All steps share these fields:

| Field | Required | Description |
|-------|----------|-------------|
| `id` | Yes | Unique step identifier within the workflow. |
| `type` | Yes | Step kind (see below). |
| `name` | No | Display name for observability. |
| `description` | No | Step-level documentation. |
| `timeout` | No | Overrides `spec.defaults.timeout`. |
| `retry` | No | Overrides `spec.defaults.retry`. |
| `input` | No | Input mapping (activity, subworkflow). |
| `output` | No | Output mapping to workflow context. |
| `next` | No | Explicit successor step id; default is the next array element. |
| `onError` | No | Step-level error catching. |

### 4.2 `activity`

Invokes a registered activity handler via the orchestration engine. This is the primary unit of side-effecting work.

```yaml
- id: reserve-inventory
  type: activity
  activity: inventory.ReserveStock        # service.Method notation
  taskQueue: inventory-workers            # optional routing
  timeout: 30s
  input:
    orderId: "${ workflow.input.orderId }"
    items: "${ workflow.input.items }"
  output:
    reservationId: "${ step.result.id }"
    available: "${ step.result.available }"
  retry:
    maxAttempts: 3
    nonRetryableErrors:
      - OUT_OF_STOCK
  compensation:
    activity: inventory.ReleaseStock
    input:
      reservationId: "${ steps['reserve-inventory'].output.reservationId }"
    idempotent: true
```

**Validation rules:**
- `activity` is required and must be non-empty.
- In `saga` mode, `compensation` is required.
- `compensation.activity` must differ from the forward `activity` (no self-compensation).
- `compensation.idempotent` defaults to `true`; non-idempotent compensations emit a deploy-time warning.

### 4.3 `choice`

Conditional branching, equivalent to BPMN exclusive gateways and Temporal `if/else` patterns.

```yaml
- id: check-payment
  type: choice
  choices:
    - when: "${ steps['process-payment'].output.status == 'succeeded' }"
      next: arrange-shipment
    - when: "${ steps['process-payment'].output.status == 'requires_action' }"
      next: await-payment-confirmation
    - default: true
      next: fail-order
```

**Validation rules:**
- At least one branch is required.
- Each branch must have either `when` + `next` or `default: true` + `next`.
- At most one `default: true` branch per choice step.
- `next` must reference an existing step id in the same workflow (or nested branch scope).
- Choice steps do not support `compensation` directly; compensations attach to the activities they protect.

### 4.4 `parallel`

Executes multiple branches concurrently. Join semantics are controlled by `join`:

| Value | Behavior |
|-------|----------|
| `all` (default) | Wait for every branch to complete. |
| `any` | Proceed when the first branch completes; cancel others. |
| `first` | Proceed on first success; fail if all branches fail. |

```yaml
- id: run-kyc-parallel
  type: parallel
  join: all
  branches:
    - id: identity-check
      steps:
        - id: verify-identity
          type: activity
          activity: kyc.VerifyIdentity
          ...
    - id: sanctions-check
      steps:
        - id: screen-sanctions
          type: activity
          activity: kyc.ScreenSanctionsList
          ...
  next: evaluate-kyc
```

**Validation rules:**
- Minimum 2 branches, maximum 16.
- Branch `id` values must be unique within the parallel step.
- Nested step ids must be globally unique within the workflow document.
- Parallel branches inherit the parent workflow's compensation policy.

### 4.5 `wait`

Timer step for delays, SLAs, or human-in-the-loop timeouts.

```yaml
- id: await-payment-confirmation
  type: wait
  duration: 15m
  next: verify-payment
```

**Validation rules:**
- `duration` is required and must match the duration pattern (e.g. `30s`, `5m`, `1h 30m`).

### 4.6 `set`

Assigns values to the workflow context without invoking external services (CNCF Serverless Workflow `operation: set`).

```yaml
- id: init-transfer-context
  type: set
  assign:
    transferState: starting
    progressPercent: 0
    fxQuoteId: "${ workflow.input.transferId }"
```

### 4.7 `subworkflow`

Invokes a child workflow definition.

```yaml
- id: run-fraud-check
  type: subworkflow
  workflowRef:
    name: fraud-detection-saga
    version: "1.0.0"
    input:
      transferId: "${ workflow.input.transferId }"
```

### 4.8 `noop`

Placeholder step for documentation or testing. Produces no side effects and emits a `StepCompleted` event.

---

## 5. Input and Output Mapping

### 5.1 DWOSM Expression Language (DEL)

Mappings use DEL expressions wrapped in `${ ... }`:

| Context Root | Description | Example |
|--------------|-------------|---------|
| `workflow.input` | Workflow start payload | `${ workflow.input.orderId }` |
| `steps['<id>'].output` | Completed step output | `${ steps['reserve-inventory'].output.reservationId }` |
| `step.result` | Current step activity result (within `output` mapping) | `${ step.result.chargeId }` |
| `context` | Engine-managed context | `${ context.correlationId }`, `${ context.lastError.code }` |

**Supported operators:** `==`, `!=`, `&&`, `||`, comparisons (`<`, `>`, `<=`, `>=`), and array/object navigation.

**Validation rules (VAL-EXPR-*):**

| Rule ID | Constraint |
|---------|------------|
| VAL-EXPR-01 | All expression values must match `^\$\{[^}]+\}$`. |
| VAL-EXPR-02 | Referenced step ids in expressions must exist and precede the current step in execution order (unless inside a `choice` branch that is reachable). |
| VAL-EXPR-03 | `step.result` is only valid inside the `output` block of the current `activity` step. |
| VAL-EXPR-04 | Circular references in `assign` or `output` mappings are rejected. |

### 5.2 Input Mapping

The `input` block constructs the activity request payload. Values may be:

- **Literals** — strings, numbers, booleans, objects, arrays.
- **Expressions** — resolved at runtime before the activity is dispatched.

```yaml
input:
  orderId: "${ workflow.input.orderId }"     # expression
  amount: "${ steps['validate-order'].output.totalAmount }"
  idempotencyKey: "${ workflow.input.correlationId }"
  metadata:                                   # nested literal object
    source: dwosm-engine
    priority: high
```

### 5.3 Output Mapping

The `output` block projects activity results into the step context, making them available to subsequent steps:

```yaml
output:
  chargeId: "${ step.result.chargeId }"
  status: "${ step.result.status }"
```

Workflow-level `spec.output` aggregates final results:

```yaml
output:
  orderId: "${ workflow.input.orderId }"
  status: "${ steps['arrange-shipment'].output.status }"
  shipmentId: "${ steps['arrange-shipment'].output.shipmentId }"
```

---

## 6. Conditional Branching

### 6.1 Exclusive Choice (if/else-if/else)

The `choice` step evaluates branches **in declaration order**. The first `when` expression that evaluates to `true` wins. If no `when` matches, the `default` branch is taken.

```
┌─────────────┐
│ check-payment│
└──────┬──────┘
       │
   ┌───┴───┬──────────────┬──────────┐
   │       │              │          │
 status  status         default    (unreachable)
=succeeded =requires_action
   │       │              │
   ▼       ▼              ▼
arrange  await-        fail-
shipment confirmation   order
```

### 6.2 Step-Level Error Catching

Activities may catch typed errors and route to recovery steps without triggering saga compensation:

```yaml
- id: compliance-screening
  type: activity
  activity: compliance.ScreenTransfer
  onError:
    catch:
      - errors:
          - COMPLIANCE_TIMEOUT
        next: compliance-hold
```

When an error is caught, compensation is **not** triggered for that step unless the catch target eventually fails uncaught.

### 6.3 Unreachable Step Detection

The validator performs control-flow analysis and warns on steps that are never referenced by any `next`, `choices`, or sequential fall-through path.

---

## 7. Compensation Block Syntax

Compensation is the cornerstone of the DWOSM saga model. It mirrors the [Temporal compensating transaction pattern](https://docs.temporal.io/develop/java/core-application#compensation) and [Camunda compensation handlers](https://docs.camunda.io/docs/components/concepts/compensation/).

### 7.1 Per-Step Compensation Block

```yaml
compensation:
  activity: inventory.ReleaseStock       # required: compensating activity
  taskQueue: inventory-workers           # optional routing
  input:                                 # required: rollback payload
    reservationId: "${ steps['reserve-inventory'].output.reservationId }"
    orderId: "${ workflow.input.orderId }"
  output:                                # optional: capture compensation result
    released: "${ step.result.released }"
  idempotent: true                       # default: true
  when: on-success                       # default: on-success
  order: 2                               # optional explicit ordering
  timeout: 15s
  retry:
    maxAttempts: 5
    initialInterval: 2s
```

### 7.2 Compensation Fields

| Field | Required | Default | Description |
|-------|----------|---------|-------------|
| `activity` | Yes | — | Compensating activity identifier. |
| `input` | Yes | — | Rollback payload (literals or DEL expressions). |
| `idempotent` | No | `true` | Must be `true` for production sagas. |
| `when` | No | `on-success` | `always`, `on-success`, `on-failure`. |
| `order` | No | — | Explicit ordering override (lower = compensated first). |
| `timeout` | No | inherits defaults | Max time for compensation activity. |
| `retry` | No | inherits defaults | Retry policy for compensation failures. |

### 7.3 Saga-Level Compensation Policy

```yaml
compensation:
  strategy: reverse-order      # reverse-order | explicit-order | parallel
  continueOnError: true      # proceed with remaining compensations on failure
  maxDuration: 10m           # total compensation phase timeout
```

| Strategy | Behavior |
|----------|----------|
| `reverse-order` | Compensate completed steps in LIFO order (default, Camunda/Temporal convention). |
| `explicit-order` | Use per-step `compensation.order` integers ascending. |
| `parallel` | Run all compensations concurrently (requires all to be idempotent and commutative). |

### 7.4 Compensation State Machine

```mermaid
stateDiagram-v2
    [*] --> Running: WorkflowStarted
    Running --> StepExecuting: ScheduleStep
    StepExecuting --> Running: StepCompleted
    StepExecuting --> Compensating: StepFailed / onError=compensate
    Running --> Completed: AllStepsDone
    Compensating --> Compensated: AllCompensationsDone
    Compensating --> CompensationFailed: continueOnError=false
    CompensationFailed --> Compensated: ManualIntervention
    Compensated --> [*]
    Completed --> [*]
```

### 7.5 Compensation Validation Rules (VAL-COMP-*)

| Rule ID | Constraint |
|---------|------------|
| VAL-COMP-01 | `saga` mode requires `compensation` on every `activity` step. |
| VAL-COMP-02 | `compensation.activity` must be registered in the activity catalog. |
| VAL-COMP-03 | `compensation.input` must only reference steps that can complete before the forward step fails. |
| VAL-COMP-04 | `idempotent: false` requires an `annotations` waiver on the workflow metadata. |
| VAL-COMP-05 | `parallel` strategy requires all compensations to declare `idempotent: true`. |
| VAL-COMP-06 | `maxDuration` must be ≤ `spec.timeouts.execution`. |

---

## 8. Error Handling

### 8.1 Workflow-Level `onError`

```yaml
onError:
  strategy: compensate          # compensate | fail | retry-workflow
  terminalStatus: compensated   # failed | compensated | cancelled
  retryWorkflow:
    maxAttempts: 2
    initialInterval: 5m
```

| Strategy | Behavior |
|----------|----------|
| `compensate` | Run compensation stack; set `terminalStatus`. |
| `fail` | Immediately mark workflow failed; no compensation. |
| `retry-workflow` | Restart the entire workflow with the same idempotency key. |

### 8.2 Retry Policy

```yaml
retry:
  maxAttempts: 3
  initialInterval: 1s
  maxInterval: 30s
  backoffCoefficient: 2
  nonRetryableErrors:
    - PAYMENT_DECLINED
    - INVALID_ACCOUNT
```

Retries apply to transient activity failures before compensation is triggered. Non-retryable errors fail fast.

---

## 9. Idempotency Guarantees

| Layer | Mechanism |
|-------|-----------|
| **Workflow** | `spec.idempotencyKey` deduplicates workflow starts. Duplicate submissions return the existing instance. |
| **Activity** | Forward activities should accept an `idempotencyKey` in `input` (recommended, not enforced by schema). |
| **Compensation** | `compensation.idempotent: true` is required by default; engine may retry compensations until `maxAttempts`. |
| **Event Store** | Events carry `eventId` (UUID v7) for exactly-once projection on the consumer side. |

---

## 10. Event Store Integration

```yaml
eventStore:
  enabled: true
  emitStepEvents: true
  emitCompensationEvents: true
  correlationId: "${ workflow.input.correlationId }"
  streamPrefix: order-saga
  payloadRedaction:
    - "$.steps['process-payment'].input.cardToken"
```

### 10.1 Emitted Event Types

| Event | When |
|-------|------|
| `WorkflowStarted` | Instance created. |
| `StepScheduled` | Activity dispatched to worker. |
| `StepCompleted` | Activity returned success. |
| `StepFailed` | Activity exhausted retries. |
| `CompensationScheduled` | Rollback activity dispatched. |
| `CompensationCompleted` | Rollback succeeded. |
| `CompensationFailed` | Rollback exhausted retries. |
| `WorkflowCompleted` | All steps finished successfully. |
| `WorkflowCompensated` | Saga rolled back to consistent state. |
| `WorkflowFailed` | Terminal failure without full compensation. |

Events are appended to Kafka topics via the Event Store infrastructure (`infrastructure/eventstore/`), partitioned by `correlationId`.

---

## 11. Timeouts and Durations

Duration literals use the pattern:

```
^[0-9]+(ms|s|m|h|d)( [0-9]+(ms|s|m|h|d))*$
```

Examples: `500ms`, `30s`, `5m`, `1h 30m`, `2d`.

| Timeout | Scope |
|---------|-------|
| `spec.timeouts.execution` | Total wall-clock time including waits. |
| `spec.timeouts.run` | Active execution time excluding `wait` steps. |
| `step.timeout` | Per-activity start-to-close timeout. |
| `compensation.maxDuration` | Total compensation phase budget. |

---

## 12. Semantic Validation Rules Summary

Beyond JSON Schema structural validation, the orchestration engine applies these semantic rules at deploy time:

| Category | Rule IDs | Description |
|----------|----------|-------------|
| Identity | VAL-ID-01–03 | Unique step ids; valid `name`/`version` formats. |
| Graph | VAL-GRAPH-01–05 | No cycles without `choice`/`wait`; reachable terminal steps; valid `next` references. |
| Saga | VAL-COMP-01–06 | Compensation completeness and ordering. |
| Expressions | VAL-EXPR-01–04 | DEL syntax and forward-reference safety. |
| Activities | VAL-ACT-01–02 | Forward and compensation activities registered in catalog. |
| Security | VAL-SEC-01 | Redaction paths must be valid JSONPath expressions. |
| Limits | VAL-LIM-01–03 | ≤256 steps, ≤16 parallel branches, ≤64 nested steps per branch. |

---

## 13. JSON Schema

The normative machine-readable grammar is defined at:

```
schemas/workflow-dsl/workflow.schema.json
```

Validate workflow definitions with:

```bash
npm run validate:workflows
```

---

## 14. Example Workflows

Three reference implementations are provided under `examples/workflows/`:

| File | Scenario | Highlights |
|------|----------|------------|
| `order-fulfillment-saga.yaml` | E-commerce order processing | Choice branching, 3DS wait, payment/inventory compensation |
| `customer-onboarding-saga.yaml` | Bank customer onboarding | Parallel KYC, manual review wait, compliance redaction |
| `payment-transfer-saga.yaml` | Cross-border payment transfer | FX lock, compliance hold, dual ledger posting, explicit compensation order |

---

## 15. Engine Integration Points

| Integration | Description |
|-------------|-------------|
| **REST/gRPC API** | `POST /v1/workflows/{name}/start` accepts validated definitions and input payload. |
| **Activity Workers** | Register handlers matching `service.Method` activity identifiers. |
| **Event Store** | Subscribes to step/compensation events for projections and audit. |
| **Schema Registry** | Workflow input schemas may be registered as Avro/JSON subjects for cross-service contracts. |
| **SDKs** | Client libraries load definitions from the registry and enforce `idempotencyKey` generation. |

---

## 16. Appendix A: DEL Quick Reference

```
${ workflow.input.<field> }
${ steps['<step-id>'].output.<field> }
${ step.result.<field> }
${ context.correlationId }
${ context.lastError.code }
${ context.lastError.message }
${ context.workflowInstanceId }
```

## Appendix B: Comparison with Camunda and Temporal

| Capability | Camunda BPMN | Temporal SDK | DWOSM DSL |
|------------|-------------|--------------|-----------|
| Format | XML BPMN 2.0 | Go/Java/TS code | YAML/JSON |
| Compensation | Boundary events | `Saga.compensate()` | `compensation` block per step |
| Branching | Exclusive gateway | if/else in code | `choice` step |
| Parallelism | Parallel gateway | `Promise.all` / `workflow.Go` | `parallel` step |
| Versioning | Deployment binding | Worker versioning | `metadata.version` semver |
| Idempotency | Application-level | Activity retry + workflow id | `idempotencyKey` + `idempotent` flag |

## Appendix C: Glossary

| Term | Definition |
|------|------------|
| **Saga** | A sequence of local transactions with compensating transactions for rollback. |
| **Activity** | A single unit of side-effecting work executed by a worker. |
| **Compensation** | A semantic undo operation for a previously completed activity. |
| **DEL** | DWOSM Expression Language for runtime data mapping. |
| **Event Store** | Append-only Kafka-backed log of workflow lifecycle events. |

---

*This specification is the foundation for Core Orchestration Engine implementation. For runtime compensation behavior (ordering, idempotency, timeouts, retries, and event schemas), see the [Compensation Strategy](../compensation/compensation-strategy.md). Subsequent epics will implement the parser, state machine executor, and SDK bindings described herein.*
