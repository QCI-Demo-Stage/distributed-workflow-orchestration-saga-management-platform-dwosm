# DWOSM Compensation Strategy

**Version:** `dwosm.io/v1alpha1`  
**Status:** Draft  
**Authors:** Core Orchestration Engine Team (with Solution Architect Elena)  
**Project:** Distributed Workflow Orchestration & Saga Management Platform (DWOSM)  
**Related:** [Workflow DSL Specification](../dsl/workflow-dsl-spec.md) · [Compensation Event Schemas](../../schemas/events/)

---

## 1. Purpose and Scope

This document defines the **runtime compensation strategy** for the Core Orchestration Engine. It complements the DSL syntax in [workflow-dsl-spec.md §7](../dsl/workflow-dsl-spec.md#7-compensation-block-syntax) with engine behavior, event contracts, idempotency guarantees, and operational policies.

The compensation framework ensures that when a saga fails, previously committed side effects are rolled back to a consistent state while remaining safe under at-least-once delivery, partial failures, and concurrent orchestrator instances.

### 1.1 Design Principles

| Principle | Description |
|-----------|-------------|
| **Semantic undo** | Compensation reverses business effects, not merely technical state. Each compensating activity is a domain operation (e.g. `payment.RefundCharge`), not a generic rollback. |
| **Idempotent by default** | Every compensation is safe to invoke multiple times with the same key; the engine assumes at-least-once dispatch. |
| **Deterministic ordering** | Rollback order is predictable and auditable; LIFO is the default, with explicit overrides for ledger-sensitive flows. |
| **Event-sourced** | Every compensation transition emits an immutable event to the Event Store for audit, projection, and recovery. |
| **Bounded recovery** | Timeouts and retry budgets prevent infinite compensation loops; terminal failure surfaces for manual intervention. |

### 1.2 Relationship to the DSL

```
┌─────────────────────┐     deploy-time      ┌──────────────────────────┐
│ WorkflowDefinition  │ ───────────────────► │ Compensation Stack Build │
│ (YAML/JSON)         │                      │ (per instance, at start) │
└─────────────────────┘                      └────────────┬─────────────┘
                                                            │
                     failure / cancel / timeout             ▼
┌─────────────────────┐                      ┌──────────────────────────┐
│ Event Store (Kafka) │ ◄── append events ── │ Compensation Executor    │
└─────────────────────┘                      │ (ordering, retry, idem)  │
                                             └────────────┬─────────────┘
                                                          │
                                                          ▼
                                             ┌──────────────────────────┐
                                             │ Activity Workers         │
                                             │ (compensating handlers)  │
                                             └──────────────────────────┘
```

---

## 2. Typical Compensation Scenarios

The engine triggers compensation when a saga cannot proceed forward and `spec.onError.strategy` is `compensate` (the default for `executionMode: saga`).

### 2.1 Scenario Catalog

| # | Scenario | Trigger | Steps Compensated | Example |
|---|----------|---------|-------------------|---------|
| **S1** | **Forward step failure** | Activity exhausts retries; error not caught by `onError.catch` | All completed activities with `when: on-success` (default) or `when: always`, in policy order | Payment capture succeeds; shipment booking fails → refund payment, release inventory |
| **S2** | **Workflow execution timeout** | `spec.timeouts.execution` exceeded | Same as S1 for all completed compensatable steps | Transfer saga exceeds 2h → reverse FX lock, ledger postings |
| **S3** | **Workflow run timeout** | `spec.timeouts.run` exceeded (active time, excluding `wait`) | Same as S1 | Compliance review wait excluded; active processing timeout triggers rollback |
| **S4** | **Explicit cancellation** | Client calls `POST /v1/workflows/{instanceId}/cancel` | Completed steps per `when` filter; in-flight forward step aborted first | User cancels order before shipment |
| **S5** | **Subworkflow failure** | Child saga enters `Compensated` or `Failed` and parent policy propagates | Parent compensates its own completed steps; child self-compensates independently | Fraud-check sub-saga fails → parent transfer saga rolls back |
| **S6** | **Parallel branch partial failure** | `join: all` and one branch fails uncaught | Compensate completed steps **across all branches** in global policy order; incomplete branch steps skipped | KYC identity passes, sanctions fails → undo identity provisioning |
| **S7** | **Parallel branch `join: any` cancellation** | Winning branch completes; losing branches cancelled mid-flight | Only **completed** steps on all branches are eligible; cancelled in-flight steps are not compensated | Race condition resolved; non-winning branch partial work rolled back |
| **S8** | **Caught error escalation** | Error caught and routed, but recovery path eventually fails uncaught | Steps compensated up to the failure point; caught step included if its forward activity completed | Compliance timeout → hold path → manual review timeout → compensate |
| **S9** | **Non-idempotent compensation failure** | Compensating activity returns non-retryable error | Per `continueOnError`: proceed or halt at `CompensationFailed` | Ledger reversal rejected (account closed) → halt, alert ops |
| **S10** | **Compensation phase timeout** | `spec.compensation.maxDuration` exceeded | Remaining compensations marked `skipped-timeout`; instance → `CompensationFailed` | 20m budget exhausted during multi-service rollback |
| **S11** | **Orchestrator crash recovery** | Engine restarts mid-compensation | Resume from Event Store; re-dispatch in-flight compensations using idempotency keys | Pod restart during inventory release |
| **S12** | **Duplicate workflow start (no-op)** | Same `spec.idempotencyKey` resubmitted | No compensation; return existing instance state | Client retry of `POST /start` |

### 2.2 `when` Filter Semantics

The per-step `compensation.when` field controls eligibility:

| Value | Compensate when forward step… |
|-------|-------------------------------|
| `on-success` (default) | Completed successfully |
| `on-failure` | Failed (rare; used for cleanup of partial forward attempts) |
| `always` | Completed or failed (audit markers, lock release) |

The compensation stack is built **at compensation trigger time** by filtering completed steps against their `when` condition.

### 2.3 Scenarios That Do **Not** Trigger Compensation

| Condition | Behavior |
|-----------|----------|
| `spec.onError.strategy: fail` | Workflow → `Failed`; no rollback |
| `executionMode: workflow` | Forward-only; no compensation blocks |
| Error caught and recovery succeeds | No compensation for the caught step |
| Step never started (unreachable branch) | Excluded from stack |
| Duplicate compensation dispatch | Idempotency store returns cached result |

---

## 3. Compensation Execution Model

### 3.1 Compensation Stack

When compensation triggers, the engine constructs an ordered **compensation stack** from the instance's completed steps:

```
Forward execution:  [A] → [B] → [C] → [D fails]
Completed steps:     A✓   B✓   C✓
Compensation stack:  C → B → A   (reverse-order / LIFO)
```

Each stack entry contains:

| Field | Source |
|-------|--------|
| `stepId` | DSL step identifier |
| `forwardActivity` | Original activity |
| `compensationActivity` | From `compensation.activity` |
| `input` | Resolved DEL expressions at compensation time |
| `idempotencyKey` | Derived (see §5) |
| `order` | From `compensation.order` or stack position |
| `timeout` | Step `compensation.timeout` → `spec.defaults.timeout` |
| `retry` | Step `compensation.retry` → `spec.defaults.retry` |

### 3.2 Ordering Strategies

#### `reverse-order` (default)

Compensate in **reverse completion order** (LIFO). This mirrors Camunda compensation boundary events and Temporal saga stacks.

```
Completion order: A, B, C, D
Compensation order: C, B, A
```

Within parallel branches, completion timestamps determine relative order (ties broken by step id lexicographic ascending for determinism).

#### `explicit-order`

Use ascending `compensation.order` integers. Steps without `order` are compensated **after** all ordered steps, in reverse completion order among themselves.

Required for ledger flows where debit must be reversed before credit (see `payment-transfer-saga.yaml`):

```yaml
compensation:
  strategy: explicit-order
```

Validation: every compensatable step must declare `order` when strategy is `explicit-order` (VAL-COMP-07, engine-enforced).

#### `parallel`

Dispatch all compensations concurrently. **Requirements:**

- All entries must have `idempotent: true` (VAL-COMP-05)
- Compensating activities must be **commutative** (no ordering dependency)
- Engine waits for all to complete or fail before transitioning

Use for independent resource releases (e.g. cancel three external API holds simultaneously).

### 3.3 Ordering Decision Matrix

| Domain concern | Recommended strategy | Rationale |
|----------------|---------------------|-----------|
| General business sagas | `reverse-order` | Safe default; mirrors transaction nesting |
| Double-entry ledger | `explicit-order` | Debit reversal before credit reversal |
| Independent external holds | `parallel` | Minimize compensation phase duration |
| Mixed (ledger + notifications) | `explicit-order` for ledger steps; others use high `order` values | Critical path ordered; notifications last |

### 3.4 Compensation State Machine

```mermaid
stateDiagram-v2
    [*] --> Running: WorkflowStarted

    Running --> Compensating: TriggerCompensation
    note right of Compensating
      Triggers: step failure, timeout,
      cancellation, subworkflow failure
    end note

    Compensating --> Compensating: CompensationCompleted
    Compensating --> Compensating: CompensationFailed AND continueOnError=true
    Compensating --> Compensated: AllCompensationsDone
    Compensating --> CompensationFailed: continueOnError=false OR maxDuration exceeded

    CompensationFailed --> Compensated: ManualIntervention / RetryCompensation
    Compensated --> [*]
```

Per-compensation item states:

```
pending → scheduled → running → completed
                              → failed (retryable)
                              → failed-terminal (non-retryable or maxAttempts)
                              → skipped (when filter / timeout budget)
                              → skipped-timeout (phase maxDuration)
```

---

## 4. Idempotent Design

### 4.1 Idempotency Layers

| Layer | Owner | Guarantee |
|-------|-------|-----------|
| **Workflow start** | Orchestration Engine | `spec.idempotencyKey` deduplicates instance creation |
| **Forward activity** | Activity worker (recommended) | `input.idempotencyKey` prevents duplicate side effects |
| **Compensation dispatch** | Orchestration Engine | Engine-generated compensation idempotency key deduplicates dispatch |
| **Compensation activity** | Activity worker (required) | Handler must return success for duplicate key without re-executing undo |
| **Event emission** | Event Store | `eventId` (UUID v7) enables exactly-once projection |

### 4.2 Compensation Idempotency Contract

Every compensating activity handler **must** satisfy:

1. **Same key → same outcome.** Invoking with identical `idempotencyKey` returns the same result (HTTP 200 / gRPC OK) whether or not the undo was previously applied.
2. **Safe on replay.** Network retries, engine restarts, and Kafka redelivery must not cause double-refund, double-release, or duplicate ledger entries.
3. **Observable status.** Return structured output indicating `alreadyCompensated: true` when the undo was previously applied (recommended, not required).

Non-idempotent compensations (`idempotent: false`) require a metadata waiver annotation (VAL-COMP-04):

```yaml
metadata:
  annotations:
    dwosm.io/compensation-waiver: "manual-ledger-reversal-approved-by-finance"
```

The engine logs a warning at deploy time and restricts strategy to `reverse-order` or `explicit-order` (never `parallel`).

### 4.3 Idempotency Key Derivation

See §5 for canonical key format and storage.

### 4.4 Engine Dispatch Idempotency

Before dispatching a compensating activity, the engine:

1. Computes the idempotency key (§5.1).
2. Checks the **Compensation Idempotency Store** (§5.3).
3. If `completed` → emit `CompensationCompleted` (replay), skip dispatch.
4. If `in-flight` and not stale → wait or retry read (see §5.4).
5. If absent → record `in-flight`, dispatch, update to `completed` or `failed`.

This prevents duplicate dispatch even when multiple orchestrator replicas process the same event.

---

## 5. Idempotency Keys and Storage Requirements

### 5.1 Idempotency Key Format

Compensation idempotency keys are **deterministic** and **unique per forward step per workflow instance**:

```
comp:{workflowInstanceId}:{stepId}:{compensationAttempt}
```

| Component | Format | Description |
|-----------|--------|-------------|
| `workflowInstanceId` | UUID v7 | Immutable instance identifier |
| `stepId` | DSL step id | The forward step being compensated |
| `compensationAttempt` | Integer ≥ 1 | Incremented only on manual re-compensation after `CompensationFailed` |

**Examples:**

```
comp:0192a3b4-c5d6-7890-abcd-ef1234567890:reserve-inventory:1
comp:0192a3b4-c5d6-7890-abcd-ef1234567890:process-payment:1
```

The key is passed to the activity worker in `compensation.input.idempotencyKey` (engine-injected; merged with DSL-mapped input).

Forward activity idempotency keys remain separate:

```
fwd:{workflowInstanceId}:{stepId}:{forwardAttempt}
```

### 5.2 Workflow-Level Idempotency Key

Workflow start deduplication uses `spec.idempotencyKey` (DEL expression). Storage:

| Key | Value | TTL |
|-----|-------|-----|
| `wf:{resolvedIdempotencyKey}` | `{ workflowInstanceId, status, createdAt }` | 7 days default; configurable per tenant |

Duplicate starts return the existing instance without creating a new compensation stack.

### 5.3 Compensation Idempotency Store

#### Storage backend

Primary store: **Redis Cluster** (or equivalent low-latency KV) for dispatch deduplication.  
Authoritative audit trail: **Event Store** (Kafka) — the idempotency store is a performance cache; events are source of truth for recovery.

#### Record schema

```json
{
  "idempotencyKey": "comp:0192a3b4-...:reserve-inventory:1",
  "workflowInstanceId": "0192a3b4-c5d6-7890-abcd-ef1234567890",
  "stepId": "reserve-inventory",
  "compensationActivity": "inventory.ReleaseStock",
  "status": "completed",
  "attempt": 1,
  "result": { "released": true },
  "error": null,
  "createdAt": "2026-06-25T10:15:30.123Z",
  "updatedAt": "2026-06-25T10:15:32.456Z",
  "expiresAt": "2026-07-25T10:15:30.123Z"
}
```

#### Status values

| Status | Meaning |
|--------|---------|
| `in-flight` | Dispatch sent; awaiting worker response |
| `completed` | Compensation succeeded; result cached |
| `failed` | Retryable failure; may be re-attempted within retry policy |
| `failed-terminal` | Non-retryable or exhausted; requires manual intervention |

#### Storage requirements

| Requirement | Specification |
|-------------|---------------|
| **Consistency** | Linearizable writes per idempotency key (SET NX or equivalent) |
| **TTL** | Default 30 days; minimum 7 days; extend on manual re-compensation |
| **Capacity** | Plan for 3× peak compensation rate × TTL (include retries) |
| **Recovery** | On cache miss, rebuild from Event Store `CompensationCompleted` / `CompensationFailed` events |
| **Partition key** | Hash of `workflowInstanceId` for co-location with instance state |
| **Encryption** | At-rest encryption; no PII in keys; results may contain redacted payloads |

### 5.4 In-Flight Stale Detection

If status is `in-flight` for longer than `compensation.timeout + 30s`:

1. Engine treats the record as stale.
2. Re-dispatches with the same idempotency key.
3. Worker idempotency ensures safety.

### 5.5 Event Store Idempotency

Event consumers deduplicate on `eventId` (UUID v7). Projection workers maintain a processed-event set:

```
evt:{eventId} → processedAt
```

TTL: 14 days (≥ Kafka retention for workflow topics).

---

## 6. Timeout Handling

### 6.1 Timeout Hierarchy

```
spec.timeouts.execution          (workflow wall-clock ceiling)
  └── spec.compensation.maxDuration   (compensation phase budget)
        └── compensation.timeout per step   (single activity start-to-close)
              └── compensation.retry max cumulative time
```

**Constraint:** `compensation.maxDuration` ≤ `spec.timeouts.execution` (VAL-COMP-06).

### 6.2 Default Timeout Values

| Scope | Default | Override |
|-------|---------|----------|
| Compensation activity | Inherits `spec.defaults.timeout` (30s if unset) | `compensation.timeout` |
| Compensation phase | 10m | `spec.compensation.maxDuration` |
| In-flight stale threshold | `compensation.timeout + 30s` | Engine constant |

### 6.3 Timeout Behavior

| Timeout type | Action |
|--------------|--------|
| **Activity timeout** | Treat as retryable failure; apply retry policy (§7). If retries exhausted → `CompensationFailed` for that step. |
| **Phase maxDuration** | Stop scheduling new compensations; mark remaining stack entries `skipped-timeout`; transition to `CompensationFailed`; emit `CompensationPhaseTimedOut` event. |
| **Workflow execution timeout** | Abort forward path; trigger compensation with remaining phase budget = `maxDuration - elapsedCompensationTime` (or full `maxDuration` if compensation not yet started). |

### 6.4 Timeout and Parallel Strategy

Under `parallel` strategy, the phase timeout applies to the **entire concurrent batch**. Individual activity timeouts still govern per-worker calls.

---

## 7. Retry and Back-Off Policies

### 7.1 Forward vs. Compensation Retries

| Phase | When retries apply | Effect |
|-------|-------------------|--------|
| **Forward activity** | Before compensation triggers | Transient failures absorbed; non-retryable errors fail fast |
| **Compensation activity** | During compensation phase | Rollback attempts; distinct policy and counters |

Forward retries do **not** increment `compensationAttempt`. Compensation retries increment an internal `compensationRetryCount` but **not** the idempotency key.

### 7.2 Default Compensation Retry Policy

When `compensation.retry` is omitted, the engine uses:

```yaml
retry:
  maxAttempts: 5
  initialInterval: 2s
  maxInterval: 1m
  backoffCoefficient: 2
  nonRetryableErrors: []
```

Merged with `spec.defaults.retry` if present (compensation block overrides defaults).

### 7.3 Back-Off Formula

Exponential back-off with cap:

```
delay(n) = min(initialInterval × backoffCoefficient^(n-1), maxInterval)
```

With jitter (±10%) to prevent thundering herd:

```
actualDelay = delay(n) × (0.9 + random(0, 0.2))
```

where `n` is the retry attempt (1-based, after initial failure).

**Example** (defaults): 2s → 4s → 8s → 16s → 32s (capped at 1m).

### 7.4 Non-Retryable Errors

If the worker returns an error code listed in `compensation.retry.nonRetryableErrors`:

1. Mark step `failed-terminal` immediately.
2. Emit `CompensationFailed` with `retryable: false`.
3. If `continueOnError: true`, proceed to next stack entry; else → `CompensationFailed` workflow state.

### 7.5 `continueOnError` Semantics

| Value | Behavior on compensation step failure |
|-------|---------------------------------------|
| `true` (default) | Log failure, emit event, continue with remaining stack |
| `false` | Halt compensation; workflow → `CompensationFailed` |

When `true` and one or more steps fail, the workflow still transitions to `Compensated` with a `partialCompensation: true` flag in `WorkflowCompensated` event metadata. Operators must reconcile failed entries manually.

### 7.6 Manual Re-Compensation

Operators may invoke `POST /v1/workflows/{instanceId}/compensations/{stepId}/retry` which:

1. Increments `compensationAttempt` in the idempotency key.
2. Creates a new idempotency store record.
3. Emits `CompensationScheduled` with `trigger: manual`.

---

## 8. Compensation Event Schema

All compensation events share a common envelope and are appended to the workflow event stream (Kafka topic: `{streamPrefix}.workflow-events`, partitioned by `correlationId`).

### 8.1 Event Envelope

Every event includes:

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `eventId` | UUID v7 | Yes | Unique event identifier |
| `eventType` | string | Yes | Discriminator (see §8.2) |
| `eventVersion` | string | Yes | Schema version (`1.0.0`) |
| `occurredAt` | ISO 8601 | Yes | Event timestamp (UTC) |
| `correlationId` | string | Yes | Business correlation id |
| `workflowInstanceId` | UUID | Yes | Instance identifier |
| `workflowName` | string | Yes | DSL `metadata.name` |
| `workflowVersion` | semver | Yes | DSL `metadata.version` |
| `causationId` | UUID | No | Prior event that caused this event |
| `metadata` | object | No | Engine metadata (region, shard, etc.) |
| `payload` | object | Yes | Type-specific payload |

Normative JSON Schema: [`schemas/events/workflow-event-envelope.schema.json`](../../schemas/events/workflow-event-envelope.schema.json).

### 8.2 Compensation Event Types

| eventType | When emitted |
|-----------|--------------|
| `CompensationPhaseStarted` | Engine enters compensating state; stack computed |
| `CompensationScheduled` | Compensating activity dispatched to worker |
| `CompensationCompleted` | Compensating activity succeeded |
| `CompensationFailed` | Compensating activity exhausted retries or non-retryable error |
| `CompensationSkipped` | Step excluded by `when` filter or operator skip |
| `CompensationPhaseTimedOut` | Phase `maxDuration` exceeded |
| `WorkflowCompensated` | All compensations done (or `continueOnError` with partial) |

Normative payload schemas: [`schemas/events/compensation-events.schema.json`](../../schemas/events/compensation-events.schema.json).

### 8.3 Example: CompensationScheduled

```json
{
  "eventId": "0192a3b4-c5d6-7890-abcd-ef1234567891",
  "eventType": "CompensationScheduled",
  "eventVersion": "1.0.0",
  "occurredAt": "2026-06-25T10:15:30.123Z",
  "correlationId": "ord-2026-001234",
  "workflowInstanceId": "0192a3b4-c5d6-7890-abcd-ef1234567890",
  "workflowName": "order-fulfillment-saga",
  "workflowVersion": "1.0.0",
  "causationId": "0192a3b4-c5d6-7890-abcd-ef1234567890",
  "metadata": {
    "engineVersion": "0.1.0",
    "region": "eu-west-1"
  },
  "payload": {
    "stepId": "reserve-inventory",
    "forwardActivity": "inventory.ReserveStock",
    "compensationActivity": "inventory.ReleaseStock",
    "idempotencyKey": "comp:0192a3b4-c5d6-7890-abcd-ef1234567890:reserve-inventory:1",
    "stackPosition": 2,
    "stackSize": 3,
    "orderingStrategy": "reverse-order",
    "trigger": "step-failure",
    "triggerStepId": "arrange-shipment",
    "input": {
      "reservationId": "res-abc123",
      "orderId": "ord-2026-001234",
      "idempotencyKey": "comp:0192a3b4-c5d6-7890-abcd-ef1234567890:reserve-inventory:1"
    },
    "timeout": "15s",
    "retryPolicy": {
      "maxAttempts": 5,
      "initialInterval": "2s",
      "maxInterval": "1m",
      "backoffCoefficient": 2
    }
  }
}
```

### 8.4 Example: CompensationFailed

```json
{
  "eventId": "0192a3b4-c5d6-7890-abcd-ef1234567892",
  "eventType": "CompensationFailed",
  "eventVersion": "1.0.0",
  "occurredAt": "2026-06-25T10:16:45.789Z",
  "correlationId": "ord-2026-001234",
  "workflowInstanceId": "0192a3b4-c5d6-7890-abcd-ef1234567890",
  "workflowName": "order-fulfillment-saga",
  "workflowVersion": "1.0.0",
  "payload": {
    "stepId": "process-payment",
    "compensationActivity": "payment.RefundCharge",
    "idempotencyKey": "comp:0192a3b4-c5d6-7890-abcd-ef1234567890:process-payment:1",
    "retryable": false,
    "attemptsExhausted": 5,
    "error": {
      "code": "REFUND_WINDOW_EXPIRED",
      "message": "Charge older than 180 days cannot be refunded automatically"
    },
    "continueOnError": true
  }
}
```

### 8.5 Schema Registry Integration

Compensation event schemas are registered in Confluent Schema Registry under subjects:

```
{streamPrefix}.workflow-events-value
```

Format: JSON Schema (Draft 2020-12). Avro conversion may be added in a future version for cross-language consumers.

---

## 9. Subworkflow Compensation Boundaries

| Responsibility | Owner |
|----------------|-------|
| Child saga rollback | Child orchestration instance |
| Parent rollback of its own steps | Parent orchestration instance |
| Propagation trigger | Parent receives `SubworkflowFailed` or `SubworkflowCompensated` event |

Parent steps that invoked a subworkflow compensate using the parent's `compensation` block (e.g. `ledger.ClearValidationMarker`), not the child's internal handlers. The child's compensation stack is independent.

If the child completes but the parent later fails, the parent **does not** automatically reverse the child. The parent's compensation block must invoke a semantic undo (e.g. `fraud.RevokeApproval`) or the subworkflow definition must expose a compensating API.

---

## 10. Observability and Operations

### 10.1 Metrics

| Metric | Labels | Purpose |
|--------|--------|---------|
| `dwosm_compensation_scheduled_total` | workflow, activity | Throughput |
| `dwosm_compensation_completed_total` | workflow, activity | Success rate |
| `dwosm_compensation_failed_total` | workflow, activity, error_code | Failure analysis |
| `dwosm_compensation_phase_duration_seconds` | workflow, strategy | Phase latency |
| `dwosm_compensation_idempotency_cache_hit_total` | — | Dedup effectiveness |

### 10.2 Alerts

| Condition | Severity |
|-----------|----------|
| `CompensationFailed` with `retryable: false` | High |
| `CompensationPhaseTimedOut` | High |
| `partialCompensation: true` on `WorkflowCompensated` | Medium |
| Compensation phase duration > 80% of `maxDuration` | Warning |

### 10.3 Payload Redaction

Sensitive fields in compensation event payloads are redacted per `spec.eventStore.payloadRedaction` JSONPath expressions before emission (same rules as forward step events).

---

## 11. Validation Rules (Engine-Enforced)

Extends DSL VAL-COMP-* rules:

| Rule ID | Constraint |
|---------|------------|
| VAL-COMP-07 | `explicit-order` strategy requires `order` on every compensatable activity |
| VAL-COMP-08 | `compensation.maxDuration` must allow ≥ 1 activity timeout × stack depth at minimum |
| VAL-COMP-09 | Manual re-compensation API rejected when workflow not in `CompensationFailed` or `Compensated` with partial flag |
| VAL-COMP-10 | `idempotencyKey` injected by engine must not be overridden in DSL `compensation.input` |

---

## 12. Implementation Checklist

Subsequent implementation epics should deliver:

- [ ] Compensation stack builder with `when` filtering and ordering strategies
- [ ] Idempotency store adapter (Redis) with Event Store fallback
- [ ] Compensation executor with timeout and retry scheduler
- [ ] Event emitter for all §8.2 event types
- [ ] Schema Registry registration for compensation event schemas
- [ ] Manual re-compensation API and operator dashboard hooks
- [ ] Integration tests covering scenarios S1–S12

---

## Appendix A: End-to-End Compensation Flow

```mermaid
sequenceDiagram
    participant E as Orchestration Engine
    participant I as Idempotency Store
    participant K as Event Store (Kafka)
    participant W as Activity Worker

    E->>E: Build compensation stack
    E->>K: CompensationPhaseStarted

    loop Each stack entry (ordered)
        E->>E: Compute idempotency key
        E->>I: GET idempotency key
        alt Already completed
            I-->>E: cached result
            E->>K: CompensationCompleted (replay)
        else Not found
            E->>I: SET in-flight (NX)
            E->>K: CompensationScheduled
            E->>W: Dispatch compensation activity
            alt Success
                W-->>E: OK + result
                E->>I: SET completed
                E->>K: CompensationCompleted
            else Retryable failure
                W-->>E: Error
                E->>E: Back-off and retry
            else Terminal failure
                W-->>E: Error (non-retryable)
                E->>I: SET failed-terminal
                E->>K: CompensationFailed
            end
        end
    end

    E->>K: WorkflowCompensated
```

## Appendix B: Glossary

| Term | Definition |
|------|------------|
| **Compensation stack** | Ordered list of compensating activities to execute on rollback |
| **Compensation phase** | Wall-clock period from first `CompensationScheduled` to `WorkflowCompensated` or `CompensationFailed` |
| **Idempotency key** | Deterministic identifier ensuring at-most-once semantic effect |
| **LIFO** | Last-In-First-Out; reverse completion order |
| **Semantic undo** | Domain-level reversal of a business operation |

---

*This document is the runtime complement to [Workflow DSL Specification §7](../dsl/workflow-dsl-spec.md#7-compensation-block-syntax). Implementation epics should treat it as normative for engine behavior.*
