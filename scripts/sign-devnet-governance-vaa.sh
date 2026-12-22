#!/usr/bin/env bash
# This script signs a governance VAA with the deterministic devnet guardian keys and prints the signed VAA as hex.
# Guardians gossip signatures for governance messages, but don't form signed VAAs for them, so there is none to fetch.
#
# First argument is the output of "guardiand admin governance-vaa-verify", which includes the unsigned VAA.
# Second argument is the current guardian set index.
# Third argument is a JSON array of the addresses in the current guardian set, in order.
#
# Requires cast and jq. Only the signed VAA is written to stdout.
set -euo pipefail

verifyOutput=$1
guardianSetIndex=$2
guardianAddresses=$3

constsJson="$(dirname "${BASH_SOURCE[0]}")/devnet-consts.json"

function fail {
    echo "ERROR: $1" >&2
    exit 1
}

unsignedVaa=$(echo "${verifyOutput}" | sed -n 's/^.*Serialized: \([0-9a-f]*\).*$/\1/p')
# Header without signatures: version (1 byte), guardian set index (4 bytes), signature count (1 byte, zero).
[[ "${unsignedVaa}" =~ ^01[0-9a-f]{8}00([0-9a-f]+)$ ]] || fail "expected exactly one unsigned VAA, got: ${verifyOutput}"
body=${BASH_REMATCH[1]}

digest=$(cast keccak "$(cast keccak "0x${body}")")

numGuardians=$(echo "${guardianAddresses}" | jq 'length')
[ "${numGuardians}" -gt 0 ] || fail "the guardian set is empty"

signatures=""
for ((i = 0; i < numGuardians; i++)); do
    address=$(echo "${guardianAddresses}" | jq -r ".[$i]")
    key=$(jq -r --arg address "${address}" \
        '.devnetGuardians[] | select((.public | ascii_downcase) == ($address | ascii_downcase)) | .private' "${constsJson}")
    [ -n "${key}" ] || fail "no devnet key for guardian ${address}"

    # cast returns r || s || v with v as 27 or 28, VAAs use a recovery ID of 0 or 1.
    signature=$(cast wallet sign --no-hash --private-key "0x${key}" "${digest}")
    [[ "${signature}" =~ ^0x([0-9a-f]{128})(1b|1c)$ ]] || fail "unexpected signature format for guardian ${address}"
    recoveryId=$((16#${BASH_REMATCH[2]} - 27))
    signatures+=$(printf '%02x%s%02x' "${i}" "${BASH_REMATCH[1]}" "${recoveryId}")
done

printf '01%08x%02x%s%s\n' "${guardianSetIndex}" "${numGuardians}" "${signatures}" "${body}"
