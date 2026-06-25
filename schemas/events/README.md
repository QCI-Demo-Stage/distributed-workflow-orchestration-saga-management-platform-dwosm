# DWOSM Event Schemas

JSON Schema definitions for workflow lifecycle events emitted to the Event Store (Kafka).

## Schemas

| File | Description |
|------|-------------|
| [workflow-event-envelope.schema.json](./workflow-event-envelope.schema.json) | Common event envelope (eventId, eventType, correlationId, payload) |
| [compensation-events.schema.json](./compensation-events.schema.json) | Compensation-specific payload types and idempotency store record |

## Event Types

### Compensation events

| eventType | Payload `$ref` |
|-----------|----------------|
| `CompensationPhaseStarted` | Stack computed; compensation phase begins |
| `CompensationScheduled` | Compensating activity dispatched |
| `CompensationCompleted` | Rollback succeeded |
| `CompensationFailed` | Rollback exhausted retries |
| `CompensationSkipped` | Step excluded by filter or timeout |
| `CompensationPhaseTimedOut` | Phase maxDuration exceeded |
| `WorkflowCompensated` | Saga rollback complete |

See [compensation-strategy.md §8](../docs/compensation/compensation-strategy.md#8-compensation-event-schema) for examples and Schema Registry subject naming.

## Schema Registry

Register under subject `{streamPrefix}.workflow-events-value` using JSON Schema Draft 2020-12.
