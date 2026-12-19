#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
AGENTCTL="$ROOT/bin/agentctl"

OWNER="${AGENTSHIELD_OWNER:-}"
AGENT="${AGENTSHIELD_AGENT:-}"
RECIPIENT="${AGENTSHIELD_RECIPIENT:-}"

AUTHORIZED_AMOUNT=20000
OVER_LIMIT_AMOUNT=40000

usage() {
    echo "Usage: $0 [--execute]"
    echo
    echo "Required environment variables:"
    echo "  AGENTSHIELD_OWNER"
    echo "  AGENTSHIELD_AGENT"
    echo "  AGENTSHIELD_RECIPIENT"
    echo
    echo "Default: dry run only."
    echo "Use --execute to submit both spending requests."
}

EXECUTE=false

if [[ "${1:-}" == "--help" ]]; then
    usage
    exit 0
elif [[ "${1:-}" == "--execute" ]]; then
    EXECUTE=true
elif [[ $# -ne 0 ]]; then
    usage
    exit 2
fi

for item in OWNER AGENT RECIPIENT; do
    if [[ -z "${!item}" ]]; then
        echo "ERROR: AGENTSHIELD_${item} is required."
        usage
        exit 1
    fi
done

if [[ ! -x "$AGENTCTL" ]]; then
    echo "ERROR: agentctl binary not found or not executable: $AGENTCTL"
    exit 1
fi

echo "AgentShield sample spending client"
echo "Owner:     $OWNER"
echo "Agent:     $AGENT"
echo "Recipient: $RECIPIENT"
echo
echo "Authorized request: ${AUTHORIZED_AMOUNT} uCNPY"
echo "Over-limit request: ${OVER_LIMIT_AMOUNT} uCNPY"
echo

if [[ "$EXECUTE" != true ]]; then
    echo "DRY RUN: No transactions were submitted."
    echo "Review the values above. Use --execute to submit the requests."
    exit 0
fi

echo "WARNING: This will submit two transactions to the configured Canopy node."
echo "The owner must already have a funded vault and an active allowance."
echo "The allowance must permit 20,000 uCNPY and reject 40,000 uCNPY."
read -r -p "Type EXECUTE to continue: " CONFIRM

if [[ "$CONFIRM" != "EXECUTE" ]]; then
    echo "Cancelled. No transactions submitted."
    exit 0
fi

if [[ -z "${AGENTSHIELD_KEYSTORE_PASSWORD:-}" ]]; then
    read -r -s -p "Local Canopy keystore password: " AGENTSHIELD_KEYSTORE_PASSWORD
    echo
fi

echo
echo "Submitting authorized payment request..."
"$AGENTCTL" -pw "$AGENTSHIELD_KEYSTORE_PASSWORD" \
    spend "$AGENT" "$OWNER" "$RECIPIENT" "$AUTHORIZED_AMOUNT"

echo
echo "Submitting over-limit payment request..."
"$AGENTCTL" -pw "$AGENTSHIELD_KEYSTORE_PASSWORD" \
    spend "$AGENT" "$OWNER" "$RECIPIENT" "$OVER_LIMIT_AMOUNT"

unset AGENTSHIELD_KEYSTORE_PASSWORD

echo
echo "Requests submitted. Submission messages do not prove contract acceptance."
echo "Verify vault, allowance and recipient state before drawing conclusions."
echo "Use agentctl vaults and agentctl allowances for the contract queries."
