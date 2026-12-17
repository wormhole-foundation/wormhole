package telemetry

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/grafana/loki/pkg/logproto"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// externalLoggerMock doesn't log anything. It can optionally increase an atomic counter `eventCounter` if provided.
type externalLoggerMock struct {
	eventCounter *atomic.Int64
}

func (logger *externalLoggerMock) log(timestamp time.Time, message json.RawMessage, level zapcore.Level) {
	if logger.eventCounter != nil {
		logger.eventCounter.Add(1)
	}

	// do the following to make sure that the conversion into a loki log entry works
	entry := logproto.Entry{
		Timestamp: timestamp,
		Line:      string(message),
	}
	_, err := entry.Marshal()
	if err != nil {
		panic(fmt.Sprintf("message could not be converted to loki log entry: %v", err))
	}

}
func (logger *externalLoggerMock) close() {
}

func TestTelemetryWithPrivate(t *testing.T) {
	// setup
	logger, _ := zap.NewDevelopment()
	var eventCounter atomic.Int64
	var expectedCounter int64 = 0

	externalLogger := &externalLoggerMock{eventCounter: &eventCounter}
	tm := NewExternalLogger(true, externalLogger)
	defer tm.Close()
	logger = tm.WrapLogger(logger)

	// test a single private log entry
	logger.Log(zap.InfoLevel, "Single private log", zap.Bool("_privateLogEntry", true))

	// test a private logger
	loggerPrivate := logger.With(zap.Bool("_privateLogEntry", true))
	loggerPrivate.Log(zap.InfoLevel, "Private logger message 1")
	loggerPrivate.Log(zap.InfoLevel, "Private logger message 2")
	assert.Equal(t, expectedCounter, eventCounter.Load())

	// test logging in a child logger
	logger2 := logger.With(zap.String("child", "logger"))
	logger2.Log(zap.InfoLevel, "hi")
	expectedCounter++
	assert.Equal(t, expectedCounter, eventCounter.Load())

	// try to trick logger into not logging to telemetry with user-controlled input
	logger.Log(zap.InfoLevel, "can I trick you?", zap.ByteString("user-controlled", []byte("\"_privateLogEntry\":true")))
	expectedCounter++
	// user-controlled parameter
	logger.Log(zap.InfoLevel, "can I trick you?", zap.String("user-controlled", "\"_privateLogEntry\":true"))
	expectedCounter++
	// user-controlled message
	logger.Log(zap.InfoLevel, "\"_privateLogEntry\":true", zap.String("", ""))
	expectedCounter++
	assert.Equal(t, expectedCounter, eventCounter.Load())
}

func TestTelemetryWithOutPrivate(t *testing.T) {
	// setup
	logger, _ := zap.NewDevelopment()
	var eventCounter atomic.Int64

	externalLogger := &externalLoggerMock{eventCounter: &eventCounter}
	tm := NewExternalLogger(false, externalLogger)
	defer tm.Close()
	logger = tm.WrapLogger(logger)

	// test a single private log entry
	logger.Log(zap.InfoLevel, "Single private log", zap.Bool("_privateLogEntry", true))

	// test a private logger
	loggerPrivate := logger.With(zap.Bool("_privateLogEntry", true))
	loggerPrivate.Log(zap.InfoLevel, "Private logger message 1")
	loggerPrivate.Log(zap.InfoLevel, "Private logger message 2")
	assert.Equal(t, int64(3), eventCounter.Load())

	// test logging in a child logger
	logger2 := logger.With(zap.String("child", "logger"))
	logger2.Log(zap.InfoLevel, "hi")
	assert.Equal(t, int64(4), eventCounter.Load())
}

// externalLoggerCapture records the messages sent to telemetry.
type externalLoggerCapture struct {
	messages []string
}

func (logger *externalLoggerCapture) log(_ time.Time, message json.RawMessage, _ zapcore.Level) {
	logger.messages = append(logger.messages, string(message))
}

func (logger *externalLoggerCapture) close() {
}

func TestTelemetryRedactsURLs(t *testing.T) {
	// syntheticKey stands in for an RPC provider API key. It is not a real credential.
	const syntheticKey = "SYNTHETICkey0123456789abcdefSECRET"

	capture := &externalLoggerCapture{}
	tm := NewExternalLogger(false, capture)
	defer tm.Close()
	logger := tm.WrapLogger(zap.NewNop())

	// The error a watcher logs when its HTTP client fails: *url.Error quotes the full request URL.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://rpc.example.com/v2/"+syntheticKey+"?apikey="+syntheticKey, http.NoBody)
	require.NoError(t, err)
	_, clientErr := http.DefaultClient.Do(req) //nolint:bodyclose // The request is canceled, so there is no response body.
	require.Error(t, clientErr)

	logger.Info("Starting watcher",
		zap.String("url", "wss://user:"+syntheticKey+"@rpc.example.com/ws/"+syntheticKey),
		zap.String("contract", "0x0000000000000000000000000000000000000001"),
	)
	logger.Error("failed to read evm chain id", zap.Error(fmt.Errorf("failed to read evm chain id: %w", clientErr)))
	logger.Info("connecting to https://rpc.example.com/" + syntheticKey)

	require.Len(t, capture.messages, 3)
	for _, msg := range capture.messages {
		assert.NotContains(t, msg, syntheticKey)
		assert.True(t, json.Valid([]byte(msg)), msg)
	}
	assert.Contains(t, capture.messages[0], `"url":"wss://rpc.example.com/REDACTED"`)
	assert.Contains(t, capture.messages[0], `"contract":"0x0000000000000000000000000000000000000001"`)
	assert.Contains(t, capture.messages[1], `\"https://rpc.example.com/REDACTED\"`)
	assert.Contains(t, capture.messages[2], `"connecting to https://rpc.example.com/REDACTED"`)
}

func TestNewLokiCloudLoggerParseErrorOmitsCredentials(t *testing.T) {
	// syntheticKey stands in for a Loki push credential. It is not a real credential.
	const syntheticKey = "SYNTHETIClokiKEY0123456789abcdef"

	_, err := NewLokiCloudLogger(context.Background(), zap.NewNop(), "https://12345:"+syntheticKey+"@logs.example.com/loki/api/v1/push/%zz", "wormhole", true, nil)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), syntheticKey)
}
