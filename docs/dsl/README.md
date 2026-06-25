# DWOSM Workflow DSL

Domain-driven workflow and saga definition language for the Distributed Workflow Orchestration & Saga Management Platform.

## Contents

| Path | Description |
|------|-------------|
| [workflow-dsl-spec.md](./workflow-dsl-spec.md) | Normative DSL specification |
| [../compensation/compensation-strategy.md](../compensation/compensation-strategy.md) | Runtime compensation strategy (ordering, idempotency, events) |
| [../../schemas/workflow-dsl/workflow.schema.json](../../schemas/workflow-dsl/workflow.schema.json) | JSON Schema grammar |
| [../../examples/workflows/](../../examples/workflows/) | Reference workflow definitions |

## Quick Start

```bash
npm install
npm run validate:workflows
```

## API Version

Current DSL version: `dwosm.io/v1alpha1`
