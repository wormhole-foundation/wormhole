package promremotew

import (
	"context"
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestScrapeAndSendLocalMetricsErrorOmitsURLCredential(t *testing.T) {
	// syntheticToken stands in for a push credential in the remote write URL. It is not a real credential.
	const syntheticToken = "SYNTHETICpushTOKEN0123456789abcdef"

	// A server that is already closed makes the HTTP client fail with a *url.Error quoting the URL.
	srv := httptest.NewServer(nil)
	srv.Close()

	tests := []struct {
		name string
		url  string
	}{
		{"unreachable endpoint", srv.URL + "/push/" + syntheticToken + "?key=" + syntheticToken},
		{"unparseable url", "https://push.example.com/%zz" + syntheticToken},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			core, logs := observer.New(zap.DebugLevel)
			err := ScrapeAndSendLocalMetrics(context.Background(), PromTelemetryInfo{PromRemoteURL: tc.url}, zap.New(core))
			require.Error(t, err)
			assert.NotContains(t, err.Error(), syntheticToken)

			require.Equal(t, 1, logs.Len())
			for _, value := range logs.All()[0].ContextMap() {
				assert.NotContains(t, fmt.Sprint(value), syntheticToken)
			}
		})
	}
}
