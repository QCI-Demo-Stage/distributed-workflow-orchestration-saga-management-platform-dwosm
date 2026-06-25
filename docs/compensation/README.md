# DWOSM Compensation Strategy

Runtime compensation framework for the Core Orchestration Engine saga executor.

## Contents

| Path | Description |
|------|-------------|
| [compensation-strategy.md](./compensation-strategy.md) | Normative compensation strategy (scenarios, ordering, idempotency, timeouts, retries) |
| [../../schemas/events/](../../schemas/events/) | JSON Schema for compensation event payloads |

## Related Documentation

| Path | Description |
|------|-------------|
| [../dsl/workflow-dsl-spec.md](../dsl/workflow-dsl-spec.md) | Workflow DSL specification (compensation block syntax, §7) |
| [../../examples/workflows/](../../examples/workflows/) | Reference saga definitions with compensation blocks |

## Key Topics

- **Typical scenarios** — forward failure, timeout, cancellation, parallel branch failure, crash recovery (§2)
- **Event schema** — envelope + compensation payload types (§8)
- **Idempotency** — key format, Redis store, Event Store fallback (§5)
- **Ordering** — `reverse-order`, `explicit-order`, `parallel` strategies (§3)
- **Timeouts** — activity, phase, and workflow hierarchy (§6)
- **Retry/back-off** — exponential with jitter, non-retryable errors (§7)
