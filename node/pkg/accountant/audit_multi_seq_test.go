package accountant

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/certusone/wormhole/node/pkg/common"
	gossipv1 "github.com/certusone/wormhole/node/pkg/proto/gossip/v1"
	"github.com/wormhole-foundation/wormhole/sdk/vaa"
)

// A single transaction can carry several transfers (one per sequence). Phase 1 of the audit
// must match the contract's pending entries against the exact transfer, not just the tx hash.

// Regression: the contract reports seq N unsigned. Our local seq N+1 from the same tx must
// still go through phase 2 (status check), not be silently skipped.
func TestPerformAuditSiblingSequenceStillCheckedInPhase2(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)
	obsvReqWriteC := make(chan *gossipv1.ObservationRequest, 10)
	acctChan := make(chan *common.MessagePublication, MsgChannelCapacity)

	payload := buildMockTransferPayloadBytes(1, vaa.ChainIDEthereum, "0x707f9118e33a9b8998bea41dd0d46f38bb963fc8", vaa.ChainIDPolygon, "0x707f9118e33a9b8998bea41dd0d46f38bb963fc8", 1.25)

	pe1 := createTestPendingEntry(vaa.ChainIDEthereum, testEmitterAddr, testSequence, testTxHash, payload)
	pe2 := createTestPendingEntry(vaa.ChainIDEthereum, testEmitterAddr, testSequence+1, testTxHash, payload)

	digestBytes, err := hex.DecodeString(pe1.digest)
	require.NoError(t, err)

	// Contract lists only seq 1 as pending, unsigned by guardian 0.
	allPendingResp := createPendingTransfersForTestWithTxHash(
		uint16(vaa.ChainIDEthereum), testEmitterAddrStr, testSequence, testTxHash, digestBytes, 0, "0")

	wormchainConn := &AuditMockWormchainConn{
		allPendingTransfersResp: allPendingResp,
		batchTransferStatusResp: createBatchTransferStatusResponse(uint16(vaa.ChainIDEthereum), testEmitterAddrStr, testSequence+1, "pending", nil),
	}

	acct := newAccountantForAuditTest(t, logger, ctx, obsvReqWriteC, acctChan, wormchainConn)
	acct.pendingTransfersLock.Lock()
	acct.pendingTransfers[pe1.msgId] = pe1
	acct.pendingTransfers[pe2.msgId] = pe2
	acct.pendingTransfersLock.Unlock()

	tmpMap := map[string][]*pendingEntry{
		pe1.makeAuditKey(): {pe1, pe2},
	}

	acct.performAudit(ctx, tmpMap, wormchainConn, "test-contract")

	// Seq 1 is resubmitted because the contract says we have not signed it.
	assert.Equal(t, 1, len(acct.subChan), "expected seq 1 to be resubmitted")
	assert.True(t, pe1.submitPending())

	// Seq 2 is not in the contract's pending list, so it must be checked via batch_transfer_status.
	seq2Checked := false
	for _, q := range wormchainConn.queries {
		if strings.Contains(q, "batch_transfer_status") && strings.Contains(q, fmt.Sprintf(`"sequence":%d`, testSequence+1)) {
			seq2Checked = true
		}
	}
	assert.True(t, seq2Checked, "expected batch_transfer_status to be queried for sibling seq %d", testSequence+1)

	drainMsgChannel(acct.subChan)
	drainObsvReqChannel(obsvReqWriteC)
}

// Regression: we hold seq N from tx X, but the contract reports seq N+1 from tx X as unsigned.
// We do not have seq N+1, so a reobservation of tx X must be requested. Matching only by tx hash
// hid this, because seq N's entry made the tx look "known".
func TestPerformAuditRequestsReobservationForUnknownSiblingSequence(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)
	obsvReqWriteC := make(chan *gossipv1.ObservationRequest, 10)
	acctChan := make(chan *common.MessagePublication, MsgChannelCapacity)

	payload := buildMockTransferPayloadBytes(1, vaa.ChainIDEthereum, "0x707f9118e33a9b8998bea41dd0d46f38bb963fc8", vaa.ChainIDPolygon, "0x707f9118e33a9b8998bea41dd0d46f38bb963fc8", 1.25)

	// We only hold seq 1.
	pe1 := createTestPendingEntry(vaa.ChainIDEthereum, testEmitterAddr, testSequence, testTxHash, payload)

	// The contract reports seq 2 from the same tx as unsigned. The digest does not matter for this path.
	allPendingResp := createPendingTransfersForTestWithTxHash(
		uint16(vaa.ChainIDEthereum), testEmitterAddrStr, testSequence+1, testTxHash, []byte("digest"), 0, "0")

	wormchainConn := &AuditMockWormchainConn{allPendingTransfersResp: allPendingResp}

	acct := newAccountantForAuditTest(t, logger, ctx, obsvReqWriteC, acctChan, wormchainConn)
	acct.pendingTransfersLock.Lock()
	acct.pendingTransfers[pe1.msgId] = pe1
	acct.pendingTransfersLock.Unlock()

	tmpMap := map[string][]*pendingEntry{
		pe1.makeAuditKey(): {pe1},
	}

	acct.performAudit(ctx, tmpMap, wormchainConn, "test-contract")

	require.Equal(t, 1, len(obsvReqWriteC), "expected a reobservation request for the tx")
	req := <-obsvReqWriteC
	assert.Equal(t, uint32(vaa.ChainIDEthereum), req.ChainId)
	assert.True(t, bytes.Equal(testTxHash, req.TxHash), "reobservation must be for the tx hash")

	// Seq 1 is not reported by the contract as unsigned, so it must not be resubmitted.
	assert.Equal(t, 0, len(acct.subChan), "seq 1 must not be resubmitted by sibling's entry")
	assert.False(t, pe1.submitPending())

	drainObsvReqChannel(obsvReqWriteC)
}
