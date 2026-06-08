#!/usr/bin/env bash
# Deploy Confluent Schema Registry to dwosm-eventstore with TLS to Kafka.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
HELM_DIR="${ROOT_DIR}/helm"
NAMESPACE="${NAMESPACE:-dwosm-eventstore}"
RELEASE_NAME="${RELEASE_NAME:-schema-registry}"
VALUES_FILE="${VALUES_FILE:-${HELM_DIR}/values.yaml}"
KUBECTL="${KUBECTL:-kubectl}"
HELM="${HELM:-helm}"

"${SCRIPT_DIR}/generate-tls-material.sh"
"${SCRIPT_DIR}/create-tls-secret.sh"

"${KUBECTL}" apply -f "${ROOT_DIR}/k8s/namespace.yaml"

"${HELM}" upgrade --install "${RELEASE_NAME}" "${HELM_DIR}" \
  --namespace "${NAMESPACE}" \
  --create-namespace \
  -f "${VALUES_FILE}" \
  --wait \
  --timeout 10m

echo "Schema Registry deployed. Running readiness verification..."
"${SCRIPT_DIR}/verify.sh"
