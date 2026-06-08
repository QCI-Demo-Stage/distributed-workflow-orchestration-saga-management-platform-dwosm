#!/usr/bin/env bash
# Verify Schema Registry pod readiness in dwosm-eventstore.
set -euo pipefail

NAMESPACE="${NAMESPACE:-dwosm-eventstore}"
RELEASE_NAME="${RELEASE_NAME:-schema-registry}"
KUBECTL="${KUBECTL:-kubectl}"
TIMEOUT="${VERIFY_TIMEOUT:-300}"

echo "Waiting for Schema Registry deployment rollout (timeout: ${TIMEOUT}s)..."
DEPLOYMENT_NAME="${DEPLOYMENT_NAME:-schema-registry}"
"${KUBECTL}" -n "${NAMESPACE}" rollout status "deployment/${DEPLOYMENT_NAME}" --timeout="${TIMEOUT}s"

echo ""
echo "Schema Registry pods:"
"${KUBECTL}" -n "${NAMESPACE}" get pods -l app.kubernetes.io/component=schema-registry -o wide

READY_COUNT=$("${KUBECTL}" -n "${NAMESPACE}" get pods -l app.kubernetes.io/component=schema-registry \
  -o jsonpath='{.items[*].status.conditions[?(@.type=="Ready")].status}' | tr ' ' '\n' | grep -c True || true)
TOTAL_COUNT=$("${KUBECTL}" -n "${NAMESPACE}" get pods -l app.kubernetes.io/component=schema-registry --no-headers 2>/dev/null | wc -l | tr -d ' ')

if [[ "${READY_COUNT}" -lt 1 || "${READY_COUNT}" -ne "${TOTAL_COUNT}" ]]; then
  echo "ERROR: Not all Schema Registry pods are Ready (${READY_COUNT}/${TOTAL_COUNT})." >&2
  "${KUBECTL}" -n "${NAMESPACE}" describe pods -l app.kubernetes.io/component=schema-registry || true
  exit 1
fi

echo "All ${READY_COUNT} Schema Registry pod(s) are Ready."
