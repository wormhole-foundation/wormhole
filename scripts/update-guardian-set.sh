#!/usr/bin/env bash
# This script submits a guardian set update using the VAA injection admin command.
# First argument is the number of guardians for the new guardian set.
set -e

# wait for the guardians to establish networking
sleep 20

newNumGuardians=$1
echo "new number of guardians: ${newNumGuardians}"

webHost=$2
echo "webHost ${webHost}"

namespace=$3
echo "namespace ${namespace}"

# file & path to save governance VAA
tmpFile=$(mktemp -q)
if [ $? -ne 0 ]; then
    echo "$0: Can't create temp file, bye.." 1>&2;
    exit 1
fi
trap 'rm -f -- "$tmpFile"' EXIT

# the admin socket of the devnet guardians. used for executing commands in guardian pods.
sock=/tmp/admin.sock

guardianPublicWebBaseUrl="${webHost}:7071"

currentGuardianSetUrl="${guardianPublicWebBaseUrl}/v1/guardianset/current"

# fetch result and parse json body:
guardianSet=$(curl ${currentGuardianSetUrl} | jq ".guardianSet")
currentIndex=$(echo ${guardianSet} | jq ".index")
guardianAddresses=$(echo ${guardianSet} | jq -c ".addresses")
currentNumGuardians=$(echo ${guardianSet} | jq ".addresses | length")
echo "currentIndex: ${currentIndex}"
echo "currentNumGuardians ${currentNumGuardians}"


if [ ${currentNumGuardians} == ${newNumGuardians} ]; then
    echo "number of guardians is as expected."
    exit 0
fi

echo "creating guardian set update governance message template prototext"
minikube kubectl -- exec -n ${namespace} guardian-0 -c guardiand -- /guardiand template guardian-set-update --num=${newNumGuardians} --idx=${currentIndex} > ${tmpFile}

# for i in $(seq ${newNumGuardians})
for i in $(seq ${currentNumGuardians})
do
  # create guardian index: [0-18]
  guardianIndex=$((i-1))

  # create the governance guardian set update prototxt file in the container
  echo "created governance file for guardian-${guardianIndex}"
  minikube kubectl -- cp ${tmpFile} ${namespace}/guardian-${guardianIndex}:${tmpFile} -c guardiand

  # inject the guardian set update
  minikube kubectl -- exec -n ${namespace} guardian-${guardianIndex} -c guardiand -- /guardiand admin governance-vaa-inject --socket $sock $tmpFile
  echo "injected governance VAA for guardian-${guardianIndex}"
done

# Guardians don't form signed VAAs for governance messages, so sign it here with the devnet guardian keys.
echo "signing governance VAA"
verifyOutput=$(minikube kubectl -- exec -n ${namespace} guardian-0 -c guardiand -- /guardiand admin governance-vaa-verify ${tmpFile} 2>&1) || {
  echo "ERROR: failed to build the unsigned governance VAA: ${verifyOutput}"
  exit 1
}
hexVaa=$("$(dirname "$0")/sign-devnet-governance-vaa.sh" "${verifyOutput}" "${currentIndex}" "${guardianAddresses}")
echo "got hex VAA: ${hexVaa}"

# fire off the Golang script in clients/eth:
./scripts/send-vaa.sh $webHost $hexVaa

# give some time for guardians to observe the tx and update their state
sleep 30

# fetch result and parse json body:
echo "going to fetch current guardianset from ${currentGuardianSetUrl}"
nextGuardianSet=$(curl ${currentGuardianSetUrl} | jq ".guardianSet")
nextIndex=$(echo ${nexGuardianSet} | jq ".index")
nextNumGuardians=$(echo ${nextGuardianSet} | jq ".addresses | length")
echo "nextIndex: ${nextIndex}"
echo "nextNumGuardians ${nextNumGuardians}"

if [ ${nextNumGuardians} == ${newNumGuardians} ]; then
    echo "number of guardians is as expected."
else
    echo "number of guardians is not as expected. number of guardians in set: ${nextNumGuardians}."
    exit 1
fi

echo "update-guardian-set.sh succeeded."
