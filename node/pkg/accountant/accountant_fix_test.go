package accountant

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	ethCommon "github.com/ethereum/go-ethereum/common"

	"github.com/certusone/wormhole/node/pkg/common"
	gossipv1 "github.com/certusone/wormhole/node/pkg/proto/gossip/v1"
	"github.com/wormhole-foundation/wormhole/sdk/vaa"
)

// Finding 2: when handleBatch drops messages it has already read, their submit-pending flags must be cleared.
// Otherwise the audit skips those transfers forever ("already pending submission").
func TestHandleBatchClearsSubmitPendingWhenDroppingBatch(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)
	obsvReqWriteC := make(chan *gossipv1.ObservationRequest, 10)
	acctChan := make(chan *common.MessagePublication, MsgChannelCapacity)

	payload := buildMockTransferPayloadBytes(1, vaa.ChainIDEthereum, "0x707f9118e33a9b8998bea41dd0d46f38bb963fc8", vaa.ChainIDPolygon, "0x707f9118e33a9b8998bea41dd0d46f38bb963fc8", 1.25)
	pe := createTestPendingEntry(vaa.ChainIDEthereum, testEmitterAddr, testSequence, testTxHash, payload)

	wormchainConn := &AuditMockWormchainConn{}
	acct := newAccountantForAuditTest(t, logger, ctx, obsvReqWriteC, acctChan, wormchainConn)

	acct.pendingTransfersLock.Lock()
	acct.pendingTransfers[pe.msgId] = pe
	acct.pendingTransfersLock.Unlock()

	// Simulate submitObservation having flagged the transfer and queued it for the worker.
	require.True(t, acct.submitObservation(ctx, pe, false))
	require.True(t, pe.submitPending())

	// Our guardian is no longer in the guardian set, so handleBatch drops the batch after reading it.
	other := ethCommon.HexToAddress("0x1111111111111111111111111111111111111111")
	acct.gst.Set(&common.GuardianSet{Index: 1, Keys: []ethCommon.Address{other}})

	err := acct.handleBatch(ctx, acct.subChan, wormchainConn, "test-contract", SubmitObservationPrefix, "accountant")
	require.Error(t, err)

	assert.False(t, pe.submitPending(), "submit-pending flag must be cleared when the batch is dropped")
	assert.Equal(t, 0, len(wormchainConn.queries), "no contract submission expected")
}

// Finding 3: if the publish channel is full, an approved transfer must stay in the pending map so it can be retried,
// and must only be removed after it has actually been published.
func TestPublishApprovedTransferKeptWhenChannelFull(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)
	obsvReqWriteC := make(chan *gossipv1.ObservationRequest, 10)

	payload := buildMockTransferPayloadBytes(1, vaa.ChainIDEthereum, "0x707f9118e33a9b8998bea41dd0d46f38bb963fc8", vaa.ChainIDPolygon, "0x707f9118e33a9b8998bea41dd0d46f38bb963fc8", 1.25)
	pe := createTestPendingEntry(vaa.ChainIDEthereum, testEmitterAddr, testSequence, testTxHash, payload)

	// Unbuffered and never read: the non-blocking send always fails.
	fullChan := make(chan *common.MessagePublication)
	wormchainConn := &AuditMockWormchainConn{}
	acct := newAccountantForAuditTest(t, logger, ctx, obsvReqWriteC, fullChan, wormchainConn)

	acct.pendingTransfersLock.Lock()
	acct.pendingTransfers[pe.msgId] = pe
	acct.pendingTransfersLock.Unlock()

	acct.pendingTransfersLock.Lock()
	published := acct.publishTransferAlreadyLocked(pe)
	acct.pendingTransfersLock.Unlock()
	assert.False(t, published)
	_, stillPending := acct.pendingTransfers[pe.msgId]
	assert.True(t, stillPending, "transfer must be kept when it could not be published")

	// Once the channel has room, the retry (the audit's committed-transfer path) publishes it and removes it.
	readyChan := make(chan *common.MessagePublication, 1)
	acct.msgChan = readyChan

	acct.handleCommittedTransfer(pe.msgId)

	select {
	case got := <-readyChan:
		assert.Equal(t, pe.msgId, got.MessageIDString())
	default:
		t.Fatal("expected the transfer to be published on retry")
	}
	_, stillPending = acct.pendingTransfers[pe.msgId]
	assert.False(t, stillPending, "transfer must be removed after a successful publish")
}
