package common

import (
	"errors"
	"net"
	"net/url"
	"regexp"
	"strings"
)

// redactedURLPart replaces whatever follows the host of a URL in log output.
const redactedURLPart = "REDACTED"

// urlInTextRegex matches absolute URLs embedded in free text, such as the
// `Post "https://host/path": ...` strings produced by *url.Error. A match ends at
// whitespace, a quote, an angle bracket or a backslash (the start of a JSON escape).
var urlInTextRegex = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.\-]*://[^\s"'<>\\]+`)

// RedactURL returns rawURL reduced to its scheme and host so that it can be logged.
// RPC providers often put API keys in the userinfo, path or query of an endpoint URL;
// if any of those (or a fragment) is present, it is replaced by a fixed marker.
// A bare host:port is returned unchanged. A string that cannot be parsed is replaced entirely.
// The result is for logging only; connect to the original URL.
func RedactURL(rawURL string) string {
	if rawURL == "" {
		return ""
	}

	if !strings.Contains(rawURL, "://") {
		// Endpoints such as gRPC targets are configured as host:port, which carries nothing to redact.
		if _, _, err := net.SplitHostPort(rawURL); err == nil && !strings.ContainsAny(rawURL, "/?#@") {
			return rawURL
		}
		return redactedURLPart
	}

	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return redactedURLPart
	}

	if u.User == nil && (u.Path == "" || u.Path == "/") && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" {
		return rawURL
	}

	return u.Scheme + "://" + u.Host + "/" + redactedURLPart
}

// RedactURLError applies RedactURL, in place, to the URL of the first *url.Error in err's chain
// and returns err. net/http clients and url.Parse return *url.Error, whose message quotes the full URL.
// Call it before wrapping err: fmt.Errorf copies the message of the error it wraps.
func RedactURLError(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		urlErr.URL = RedactURL(urlErr.URL)
	}
	return err
}

// RedactURLs applies RedactURL to every absolute URL embedded in text, such as the message
// of an error returned by an HTTP or websocket client.
func RedactURLs(text string) string {
	if !strings.Contains(text, "://") {
		return text
	}
	return urlInTextRegex.ReplaceAllStringFunc(text, func(match string) string {
		// Punctuation that ends a sentence or a "host:port:" prefix is not part of the URL.
		trimmed := strings.TrimRight(match, ".,;:)]}")
		return RedactURL(trimmed) + match[len(trimmed):]
	})
}
