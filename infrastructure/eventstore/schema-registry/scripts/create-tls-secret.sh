#!/usr/bin/env bash
# Create the schema-registry-tls Kubernetes secret in dwosm-eventstore.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TLS_DIR="${TLS_DIR:-${SCRIPT_DIR}/../tls}"
NAMESPACE="${NAMESPACE:-dwosm-eventstore}"
SECRET_NAME="${SECRET_NAME:-schema-registry-tls}"
KUBECTL="${KUBECTL:-kubectl}"

KEYSTORE="${TLS_DIR}/keystore.jks"
TRUSTSTORE="${TLS_DIR}/truststore.jks"
CREDENTIALS="${TLS_DIR}/credentials.env"

if [[ ! -f "${KEYSTORE}" || ! -f "${TRUSTSTORE}" ]]; then
  echo "TLS material not found. Run generate-tls-material.sh first." >&2
  exit 1
fi

# shellcheck source=/dev/null
source "${CREDENTIALS}"

"${KUBECTL}" create namespace "${NAMESPACE}" --dry-run=client -o yaml | "${KUBECTL}" apply -f -

"${KUBECTL}" -n "${NAMESPACE}" create secret generic "${SECRET_NAME}" \
  --from-file=keystore.jks="${KEYSTORE}" \
  --from-file=truststore.jks="${TRUSTSTORE}" \
  --from-literal=keystore-password="${TLS_KEYSTORE_PASSWORD}" \
  --from-literal=truststore-password="${TLS_TRUSTSTORE_PASSWORD}" \
  --dry-run=client -o yaml | "${KUBECTL}" apply -f -

echo "Secret ${SECRET_NAME} applied in namespace ${NAMESPACE}"
