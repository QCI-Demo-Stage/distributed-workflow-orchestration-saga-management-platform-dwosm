# Example Workflow Definitions

Reference saga definitions for the DWOSM Core Orchestration Engine.

| Workflow | File | Domain |
|----------|------|--------|
| Order Fulfillment Saga | `order-fulfillment-saga.yaml` | E-commerce |
| Customer Onboarding Saga | `customer-onboarding-saga.yaml` | Banking / KYC |
| Payment Transfer Saga | `payment-transfer-saga.yaml` | Cross-border payments |

Validate all examples:

```bash
npm run validate:workflows
```

Validate a single file:

```bash
node scripts/validate-workflows.js examples/workflows/order-fulfillment-saga.yaml
```
