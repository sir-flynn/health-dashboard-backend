#!/usr/bin/env bash
# Deploy the API, table, and site hosting. Does not upload the frontend.
set -euo pipefail
umask 077
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

CONFIG="${HOME}/.config/health-dashboard"
PIN_FILE="${CONFIG}/pin"
ORIGIN_FILE="${CONFIG}/origin"
PLAN_FILE="${CONFIG}/programme.json"
mkdir -p "$CONFIG"
if [[ -s "${CONFIG}/settings.env" ]]; then
  # shellcheck source=/dev/null
  source "${CONFIG}/settings.env"
fi
REGION="${REGION:-eu-west-1}"
TIME_ZONE="${TIME_ZONE:-UTC}"
if ! python3 -c 'import sys, zoneinfo; zoneinfo.ZoneInfo(sys.argv[1])' "$TIME_ZONE" 2>/dev/null; then
  echo "TIME_ZONE has to be a name like Europe/London." >&2
  exit 1
fi
DOMAIN_NAME="${DOMAIN_NAME:-}"
HOSTED_ZONE_ID="${HOSTED_ZONE_ID:-}"
if [[ -n "$DOMAIN_NAME" && -z "$HOSTED_ZONE_ID" ]]; then
  echo "Set HOSTED_ZONE_ID in ${CONFIG}/settings.env too, or leave DOMAIN_NAME out." >&2
  exit 1
fi
ACCOUNT="$(aws sts get-caller-identity --query Account --output text)"
SITE_BUCKET="${SITE_BUCKET:-health-dashboard-site-${ACCOUNT}}"
ART="${ARTIFACT_BUCKET:-health-dashboard-artifacts-${ACCOUNT}}"
if [[ ! -s "$PIN_FILE" ]]; then
  python3 -c 'import secrets; print(secrets.randbelow(9 * 10**11) + 10**11)' > "$PIN_FILE"
  echo "Wrote a new site code to $PIN_FILE"
fi
if [[ ! -s "$ORIGIN_FILE" ]]; then
  python3 -c 'import secrets; print(secrets.token_hex(16))' > "$ORIGIN_FILE"
fi
chmod 600 "$PIN_FILE" "$ORIGIN_FILE"
PIN="$(tr -d '[:space:]' < "$PIN_FILE")"
ORIGIN="$(tr -d '[:space:]' < "$ORIGIN_FILE")"
if (( ${#PIN} < 12 )); then
  echo "The site code has to have at least 12 digits. The README says how to change it." >&2
  exit 1
fi

CERT=""
if [[ -n "$DOMAIN_NAME" ]]; then
  echo "Checking the certificate for ${DOMAIN_NAME}. The first time, this waits for DNS and can take a while."
  aws cloudformation deploy \
    --region us-east-1 \
    --stack-name health-dashboard-cert \
    --template-file infra/cert.yaml \
    --no-fail-on-empty-changeset \
    --parameter-overrides "DomainName=${DOMAIN_NAME}" "HostedZoneId=${HOSTED_ZONE_ID}"

  CERT="$(aws cloudformation describe-stacks \
    --region us-east-1 \
    --stack-name health-dashboard-cert \
    --query "Stacks[0].Outputs[?OutputKey=='CertificateArn'].OutputValue" \
    --output text)"
fi

rm -rf dist
mkdir -p dist
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o dist/bootstrap ./cmd/api
chmod 755 dist/bootstrap # Lambda runs it as another user.
(cd dist && zip -q -X api.zip bootstrap)
HASH="$(python3 -c 'import hashlib; print(hashlib.sha256(open("dist/api.zip", "rb").read()).hexdigest()[:16])')"
KEY="api/${HASH}.zip"

if ! aws s3api head-bucket --bucket "$ART" --region "$REGION" --expected-bucket-owner "$ACCOUNT" 2>/dev/null; then
  PLACE=()
  if [[ "$REGION" != us-east-1 ]]; then # The default there, and an error to name.
    PLACE=(--create-bucket-configuration "LocationConstraint=${REGION}")
  fi
  aws s3api create-bucket \
    --bucket "$ART" \
    --region "$REGION" \
    ${PLACE[@]+"${PLACE[@]}"} >/dev/null
fi
aws s3api put-public-access-block \
  --bucket "$ART" \
  --public-access-block-configuration BlockPublicAcls=true,IgnorePublicAcls=true,BlockPublicPolicy=true,RestrictPublicBuckets=true
aws s3 cp dist/api.zip "s3://${ART}/${KEY}" --region "$REGION"

aws cloudformation deploy \
  --region us-east-1 \
  --stack-name health-dashboard-waf \
  --template-file infra/waf.yaml \
  --no-fail-on-empty-changeset

WAF="$(aws cloudformation describe-stacks \
  --region us-east-1 \
  --stack-name health-dashboard-waf \
  --query "Stacks[0].Outputs[?OutputKey=='WebACLArn'].OutputValue" \
  --output text)"

PARAMS="$(mktemp)"
chmod 600 "$PARAMS"
trap 'rm -f "$PARAMS"' EXIT
PARAMS="$PARAMS" DOMAIN_NAME="$DOMAIN_NAME" HOSTED_ZONE_ID="$HOSTED_ZONE_ID" SITE_BUCKET="$SITE_BUCKET" TIME_ZONE="$TIME_ZONE" RESERVED="${RESERVED_CONCURRENCY:-}" CERT="$CERT" PIN="$PIN" ORIGIN="$ORIGIN" WAF="$WAF" ART="$ART" KEY="$KEY" python3 - <<'PY'
import json, os
with open(os.environ["PARAMS"], "w") as f:
    json.dump([
        {"ParameterKey": "DomainName", "ParameterValue": os.environ["DOMAIN_NAME"]},
        {"ParameterKey": "HostedZoneId", "ParameterValue": os.environ["HOSTED_ZONE_ID"]},
        {"ParameterKey": "TimeZone", "ParameterValue": os.environ["TIME_ZONE"]},
        {"ParameterKey": "ReservedConcurrency", "ParameterValue": os.environ["RESERVED"]},
        {"ParameterKey": "SiteBucketName", "ParameterValue": os.environ["SITE_BUCKET"]},
        {"ParameterKey": "CertificateArn", "ParameterValue": os.environ["CERT"]},
        {"ParameterKey": "SitePin", "ParameterValue": os.environ["PIN"]},
        {"ParameterKey": "OriginSecret", "ParameterValue": os.environ["ORIGIN"]},
        {"ParameterKey": "WebACLArn", "ParameterValue": os.environ["WAF"]},
        {"ParameterKey": "ArtifactBucket", "ParameterValue": os.environ["ART"]},
        {"ParameterKey": "ArtifactKey", "ParameterValue": os.environ["KEY"]},
    ], f)
PY

aws cloudformation deploy \
  --region "$REGION" \
  --stack-name health-dashboard \
  --template-file infra/template.yaml \
  --capabilities CAPABILITY_NAMED_IAM \
  --no-fail-on-empty-changeset \
  --parameter-overrides "file://${PARAMS}"

TABLE="$(aws cloudformation describe-stacks \
  --region "$REGION" \
  --stack-name health-dashboard \
  --query "Stacks[0].Outputs[?OutputKey=='TableName'].OutputValue" \
  --output text)"
SEED=()
if [[ -s "$PLAN_FILE" ]]; then
  SEED=(--plan "$PLAN_FILE")
fi
AWS_REGION="$REGION" AWS_DEFAULT_REGION="$REGION" TABLE_NAME="$TABLE" go run ./cmd/seed ${SEED[@]+"${SEED[@]}"}
URL="$(aws cloudformation describe-stacks \
  --region "$REGION" \
  --stack-name health-dashboard \
  --query "Stacks[0].Outputs[?OutputKey=='SiteUrl'].OutputValue" \
  --output text)"
echo "Your site is ${URL}. The site code is in ${PIN_FILE}."
