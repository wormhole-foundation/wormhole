package common

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// syntheticKey stands in for an RPC provider API key. It is not a real credential.
const syntheticKey = "SYNTHETICkey0123456789abcdefSECRET"

func TestRedactURL(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"host only", "https://rpc.example.com", "https://rpc.example.com"},
		{"host and port", "ws://rpc.example.com:8546", "ws://rpc.example.com:8546"},
		{"trailing slash", "https://rpc.example.com/", "https://rpc.example.com/"},
		{"key in path", "https://rpc.example.com/v2/" + syntheticKey, "https://rpc.example.com/REDACTED"},
		{"key in websocket path", "wss://rpc.example.com:443/ws/" + syntheticKey, "wss://rpc.example.com:443/REDACTED"},
		{"key in query", "https://rpc.example.com?apikey=" + syntheticKey, "https://rpc.example.com/REDACTED"},
		{"key in userinfo", "https://user:" + syntheticKey + "@rpc.example.com", "https://rpc.example.com/REDACTED"},
		{"key in fragment", "https://rpc.example.com#" + syntheticKey, "https://rpc.example.com/REDACTED"},
		{"bare host:port", "fullnode.example.com:443", "fullnode.example.com:443"},
		{"bare ip:port", "10.0.0.1:9000", "10.0.0.1:9000"},
		{"bare host with path", "rpc.example.com:443/" + syntheticKey, "REDACTED"},
		{"unparseable", "https://rpc.example.com/%zz" + syntheticKey, "REDACTED"},
		{"no host", "unix:///var/run/" + syntheticKey, "REDACTED"},
		{"already redacted", "https://rpc.example.com/REDACTED", "https://rpc.example.com/REDACTED"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := RedactURL(tc.in)
			assert.Equal(t, tc.want, got)
			assert.NotContains(t, got, syntheticKey)
		})
	}
}

func TestRedactURLs(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"no url", "failed to read evm chain id", "failed to read evm chain id"},
		{
			"quoted url with key in path",
			`failed to connect to endpoint "https://rpc.example.com/` + syntheticKey + `": EOF`,
			`failed to connect to endpoint "https://rpc.example.com/REDACTED": EOF`,
		},
		{
			"two urls, key in query and userinfo",
			"ws://u:" + syntheticKey + "@a.example.com:8546 and https://b.example.com/x?key=" + syntheticKey,
			"ws://a.example.com:8546/REDACTED and https://b.example.com/REDACTED",
		},
		{
			"trailing punctuation kept",
			"dial https://rpc.example.com:8545: connection refused",
			"dial https://rpc.example.com:8545: connection refused",
		},
		{
			"url inside json-escaped quotes",
			`{"error":"Post \"https://rpc.example.com/` + syntheticKey + `\": EOF"}`,
			`{"error":"Post \"https://rpc.example.com/REDACTED\": EOF"}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := RedactURLs(tc.in)
			assert.Equal(t, tc.want, got)
			assert.NotContains(t, got, syntheticKey)
		})
	}
}

func TestRedactURLsInClientError(t *testing.T) {
	// A real *url.Error from net/http, wrapped the way watchers wrap client errors.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://user:"+syntheticKey+"@rpc.example.com/v2/"+syntheticKey+"?apikey="+syntheticKey, http.NoBody)
	require.NoError(t, err)
	_, clientErr := http.DefaultClient.Do(req) //nolint:bodyclose // The request is canceled, so there is no response body.
	require.Error(t, clientErr)
	wrapped := fmt.Errorf("failed to read evm chain id: %w", clientErr)

	got := RedactURLs(wrapped.Error())
	assert.NotContains(t, got, syntheticKey)
	assert.Contains(t, got, `"https://rpc.example.com/REDACTED"`)
	assert.Contains(t, got, "failed to read evm chain id")
}

func TestRedactURLError(t *testing.T) {
	assert.NoError(t, RedactURLError(nil))

	plain := errors.New("context deadline exceeded")
	assert.Equal(t, "context deadline exceeded", RedactURLError(plain).Error())

	// url.Parse quotes the input it rejects.
	_, parseErr := url.Parse("https://push.example.com/%zz" + syntheticKey) //nolint:staticcheck // The URL is invalid on purpose.
	require.Error(t, parseErr)
	got := RedactURLError(parseErr)
	assert.Same(t, parseErr, got)
	assert.NotContains(t, got.Error(), syntheticKey)
	assert.NotContains(t, fmt.Errorf("failed to parse url: %w", got).Error(), syntheticKey)

	// net/http quotes the request URL.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://push.example.com/v1/"+syntheticKey, http.NoBody)
	require.NoError(t, err)
	_, clientErr := http.DefaultClient.Do(req) //nolint:bodyclose // The request is canceled, so there is no response body.
	require.Error(t, clientErr)
	got = RedactURLError(clientErr)
	assert.NotContains(t, got.Error(), syntheticKey)
	assert.Contains(t, got.Error(), `"https://push.example.com/REDACTED"`)
}
