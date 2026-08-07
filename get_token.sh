#!/usr/bin/env bash
# Генерация тестового JWT для stream-proxy 

set -euo pipefail

if [ -f .env ]; then
  set -a; . ./.env; set +a
fi

: "${STREAM_JWT_SECRET:?STREAM_JWT_SECRET не задан (проверьте .env)}"

USER_ID="${USER_ID:-1}"
OBJECT_ID="${OBJECT_ID:-42}"
TTL="${TTL:-300}"

if [ "$#" -gt 0 ]; then
  STREAMS=("$@")
else
  STREAMS=("test1")
fi

ids=""
for s in "${STREAMS[@]}"; do
  ids="${ids},\"${s}\""
done
ids="[${ids:1}]"

b64url() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }

now=$(date +%s)
exp=$((now + TTL))

header='{"alg":"HS256","typ":"JWT"}'
payload="{\"user_id\":\"${USER_ID}\",\"object_id\":\"${OBJECT_ID}\",\"stream_ids\":${ids},\"iat\":${now},\"exp\":${exp}}"

h=$(printf '%s' "$header"  | b64url)
p=$(printf '%s' "$payload" | b64url)

sig=$(printf '%s' "${h}.${p}" \
  | openssl dgst -sha256 -hmac "$STREAM_JWT_SECRET" -binary \
  | b64url)

echo "${h}.${p}.${sig}"