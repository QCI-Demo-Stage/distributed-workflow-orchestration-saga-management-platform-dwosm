# Distributed Workflow Orchestration & Saga Management Platform (DWOSM)

Stateless orchestration service for domain-driven workflow definitions, saga execution, and compensating transactions.

## Workflow DSL

The Core Orchestration Engine workflow language is specified in:

- [DSL Specification](docs/dsl/workflow-dsl-spec.md)
- [Compensation Strategy](docs/compensation/compensation-strategy.md)
- [JSON Schema](schemas/workflow-dsl/workflow.schema.json)
- [Event Schemas](schemas/events/)
- [Example Workflows](examples/workflows/)

Validate workflow definitions:

```bash
npm install
npm run validate:workflows
```

**API version:** `dwosm.io/v1alpha1`
