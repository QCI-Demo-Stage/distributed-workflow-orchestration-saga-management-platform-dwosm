#!/usr/bin/env bash
# Generate TLS keystores and truststores for Schema Registry -> Kafka SSL connectivity.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TLS_DIR="${TLS_DIR:-${SCRIPT_DIR}/../tls}"
PASSWORD="${TLS_PASSWORD:-changeit}"
VALIDITY_DAYS="${TLS_VALIDITY_DAYS:-3650}"
CA_CN="${TLS_CA_CN:-dwosm-eventstore-ca}"
SR_CN="${TLS_SR_CN:-schema-registry.dwosm-eventstore.svc.cluster.local}"
KAFKA_CN="${TLS_KAFKA_CN:-kafka.dwosm-eventstore.svc.cluster.local}"

mkdir -p "${TLS_DIR}"

echo "Generating TLS material in ${TLS_DIR}"

# Certificate authority
openssl req -new -x509 -keyout "${TLS_DIR}/ca-key.pem" -out "${TLS_DIR}/ca-cert.pem" \
  -days "${VALIDITY_DAYS}" -nodes -subj "/CN=${CA_CN}/O=DWOSM/L=EventStore/ST=NA/C=US"

# Schema Registry client certificate (used as Kafka SSL client identity)
openssl req -new -keyout "${TLS_DIR}/schema-registry-key.pem" -out "${TLS_DIR}/schema-registry.csr" \
  -nodes -subj "/CN=${SR_CN}/O=DWOSM/L=EventStore/ST=NA/C=US"
openssl x509 -req -in "${TLS_DIR}/schema-registry.csr" -CA "${TLS_DIR}/ca-cert.pem" \
  -CAkey "${TLS_DIR}/ca-key.pem" -CAcreateserial -out "${TLS_DIR}/schema-registry-cert.pem" \
  -days "${VALIDITY_DAYS}"

# Kafka broker certificate (imported into truststore for broker verification)
openssl req -new -keyout "${TLS_DIR}/kafka-key.pem" -out "${TLS_DIR}/kafka.csr" \
  -nodes -subj "/CN=${KAFKA_CN}/O=DWOSM/L=EventStore/ST=NA/C=US"
openssl x509 -req -in "${TLS_DIR}/kafka.csr" -CA "${TLS_DIR}/ca-cert.pem" \
  -CAkey "${TLS_DIR}/ca-key.pem" -CAcreateserial -out "${TLS_DIR}/kafka-cert.pem" \
  -days "${VALIDITY_DAYS}"

# PKCS12 bundle for keystore import
openssl pkcs12 -export -in "${TLS_DIR}/schema-registry-cert.pem" \
  -inkey "${TLS_DIR}/schema-registry-key.pem" -out "${TLS_DIR}/schema-registry.p12" \
  -name schema-registry -password "pass:${PASSWORD}" -CAfile "${TLS_DIR}/ca-cert.pem"

# Keystore: client identity presented to Kafka brokers
keytool -importkeystore -noprompt \
  -srckeystore "${TLS_DIR}/schema-registry.p12" -srcstoretype PKCS12 -srcstorepass "${PASSWORD}" \
  -destkeystore "${TLS_DIR}/keystore.jks" -deststoretype JKS -deststorepass "${PASSWORD}"

# Truststore: CA + Kafka broker certificate
keytool -import -noprompt -alias dwosm-ca -file "${TLS_DIR}/ca-cert.pem" \
  -keystore "${TLS_DIR}/truststore.jks" -storepass "${PASSWORD}"
keytool -import -noprompt -alias kafka-broker -file "${TLS_DIR}/kafka-cert.pem" \
  -keystore "${TLS_DIR}/truststore.jks" -storepass "${PASSWORD}"

cat > "${TLS_DIR}/credentials.env" <<EOF
TLS_KEYSTORE_PASSWORD=${PASSWORD}
TLS_TRUSTSTORE_PASSWORD=${PASSWORD}
EOF

echo "TLS material generated:"
echo "  Keystore:   ${TLS_DIR}/keystore.jks"
echo "  Truststore: ${TLS_DIR}/truststore.jks"
