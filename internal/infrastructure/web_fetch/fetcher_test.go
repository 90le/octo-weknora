package web_fetch

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (function roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
}

func TestFetcherFetchSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte("<html><body><main>official specifications</main></body></html>"))
	}))
	defer server.Close()

	fetcher := newTestFetcher(server.Client())
	content, err := fetcher.Fetch(context.Background(), server.URL)

	require.NoError(t, err)
	assert.Contains(t, content, "official specifications")
}

func TestFetcherClassifiesHTTPStatus(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		code      ErrorCode
		retryable bool
	}{
		{name: "forbidden", status: http.StatusForbidden, code: ErrorHTTP403, retryable: false},
		{name: "rate limited", status: http.StatusTooManyRequests, code: ErrorHTTP429, retryable: true},
		{name: "server error", status: http.StatusServiceUnavailable, code: ErrorHTTP5xx, retryable: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(test.status)
			}))
			defer server.Close()

			_, err := newTestFetcher(server.Client()).Fetch(context.Background(), server.URL)
			code, retryable, _ := ErrorDetails(err)
			assert.Equal(t, test.code, code)
			assert.Equal(t, test.retryable, retryable)
		})
	}
}

func TestFetcherClassifiesNetworkFailures(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		code      ErrorCode
		retryable bool
	}{
		{name: "dns", err: &net.DNSError{Err: "no such host", Name: "invalid.example"}, code: ErrorDNS, retryable: true},
		{name: "timeout", err: context.DeadlineExceeded, code: ErrorTimeout, retryable: true},
		{name: "tls", err: x509.HostnameError{Host: "example.com"}, code: ErrorTLS, retryable: false},
		{name: "redirect", err: errors.New("redirect blocked by SSRF private address"), code: ErrorRedirectRejected, retryable: false},
		{name: "dial-time SSRF", err: errors.New("connection blocked: host resolves to restricted IP"), code: ErrorSSRFRejected, retryable: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return nil, test.err
			})}
			_, err := newTestFetcher(client).Fetch(context.Background(), "https://example.com")
			code, retryable, _ := ErrorDetails(err)
			assert.Equal(t, test.code, code)
			assert.Equal(t, test.retryable, retryable)
		})
	}
}

func TestFetcherClassifiesDNSFailureDuringSSRFValidation(t *testing.T) {
	fetcher := newTestFetcher(&http.Client{})
	fetcher.validateURL = func(string) error {
		return errors.New("SSRF validation failed: DNS resolution failed for hostname unavailable.example")
	}

	_, err := fetcher.Fetch(context.Background(), "https://unavailable.example")
	code, retryable, _ := ErrorDetails(err)

	assert.Equal(t, ErrorDNS, code)
	assert.True(t, retryable)
}

func TestFetcherRejectsEmptyContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte("<html><body><script>ignored()</script></body></html>"))
	}))
	defer server.Close()

	_, err := newTestFetcher(server.Client()).Fetch(context.Background(), server.URL)
	code, retryable, _ := ErrorDetails(err)
	assert.Equal(t, ErrorEmptyContent, code)
	assert.False(t, retryable)
}

func TestFetcherUsesBrowserFallbackForClientRenderedPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(`<html><body><div id="app">Loading...</div><script>render()</script></body></html>`))
	}))
	defer server.Close()

	fetcher := newTestFetcher(server.Client())
	fetcher.resolveIPs = func(context.Context, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	}
	fetcher.renderBrowser = func(context.Context, pinnedTarget) (string, error) {
		return `<html><body><main>rendered product specifications</main></body></html>`, nil
	}

	content, err := fetcher.Fetch(context.Background(), server.URL)

	require.NoError(t, err)
	assert.Contains(t, content, "rendered product specifications")
}

func TestFetcherReportsBrowserDeadlineAsRetryableTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(`<html><body><div id="app">Loading...</div><script>render()</script></body></html>`))
	}))
	defer server.Close()

	fetcher := newTestFetcher(server.Client())
	fetcher.resolveIPs = func(context.Context, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	}
	fetcher.renderBrowser = func(context.Context, pinnedTarget) (string, error) {
		return "", fmt.Errorf("chromium render failed: %w", context.DeadlineExceeded)
	}

	_, err := fetcher.Fetch(context.Background(), server.URL)
	code, retryable, _ := ErrorDetails(err)
	assert.Equal(t, ErrorTimeout, code)
	assert.True(t, retryable)
}

func TestNewFetcherKeepsAgentCompatibleTimeout(t *testing.T) {
	// The agent's fetcher must use the shared page budget, not a value of its
	// own: the wrapper, the HTTP client and the browser render all time out on
	// the same deadline.
	assert.Equal(t, PageFetchTimeout(), NewFetcher().timeout)
}

func TestNewPipelineFetcherUsesHTTPOnlyAndLegacyTimeout(t *testing.T) {
	fetcher := NewPipelineFetcher()
	assert.Equal(t, 15*time.Second, fetcher.timeout)
	assert.Nil(t, fetcher.renderBrowser)
}

func TestPipelineFetcherIgnoresWebFetchToolTimeout(t *testing.T) {
	t.Setenv("WEKNORA_WEB_FETCH_TIMEOUT", "180")
	fetcher := NewPipelineFetcher()
	assert.Equal(t, 15*time.Second, fetcher.timeout)
	assert.Nil(t, fetcher.renderBrowser)
	assert.Equal(t, 180*time.Second, PageFetchTimeout())
}

func TestFetcherReturnsErrorWhenBrowserFallbackFailsOnSPA(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(`<html><body><div id="app">Loading...</div><script>render()</script></body></html>`))
	}))
	defer server.Close()

	fetcher := newTestFetcher(server.Client())
	fetcher.resolveIPs = func(context.Context, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	}
	fetcher.renderBrowser = func(context.Context, pinnedTarget) (string, error) {
		return "", errors.New("browser unavailable")
	}

	_, err := fetcher.Fetch(context.Background(), server.URL)
	code, retryable, _ := ErrorDetails(err)
	assert.Equal(t, ErrorEmptyContent, code)
	assert.False(t, retryable)
}

func TestFetcherClassifiesInvalidAndSSRFURLs(t *testing.T) {
	fetcher := NewFetcher()
	_, invalidErr := fetcher.Fetch(context.Background(), "not-a-url")
	invalidCode, invalidRetryable, _ := ErrorDetails(invalidErr)
	assert.Equal(t, ErrorInvalidURL, invalidCode)
	assert.False(t, invalidRetryable)

	_, ssrfErr := fetcher.Fetch(context.Background(), "http://127.0.0.1:1/private")
	ssrfCode, ssrfRetryable, _ := ErrorDetails(ssrfErr)
	assert.Equal(t, ErrorSSRFRejected, ssrfCode)
	assert.False(t, ssrfRetryable)
}

func TestPinnedDialUsesValidatedIPAndPreservesPort(t *testing.T) {
	var dialedAddress string
	fetcher := &Fetcher{
		resolveIPs: func(context.Context, string) ([]net.IP, error) {
			return []net.IP{net.ParseIP("93.184.216.34")}, nil
		},
		dialContext: func(_ context.Context, _, address string) (net.Conn, error) {
			dialedAddress = address
			return nil, errors.New("stop dial")
		},
	}

	_, err := fetcher.pinnedDialContext()(context.Background(), "tcp", "example.com:443")

	assert.Equal(t, "93.184.216.34:443", dialedAddress)
	assert.EqualError(t, err, "stop dial")
}

func TestPinnedDialRejectsRebindingToRestrictedIP(t *testing.T) {
	dialCalled := false
	fetcher := &Fetcher{
		resolveIPs: func(context.Context, string) ([]net.IP, error) {
			return []net.IP{net.ParseIP("93.184.216.34"), net.ParseIP("127.0.0.1")}, nil
		},
		dialContext: func(context.Context, string, string) (net.Conn, error) {
			dialCalled = true
			return nil, nil
		},
	}

	_, err := fetcher.pinnedDialContext()(context.Background(), "tcp", "example.com:443")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "connection blocked")
	assert.False(t, dialCalled)
}

func TestFetcherKeepsOriginalHostForTLSAndHTTPRouting(t *testing.T) {
	var requestURL string
	client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		requestURL = request.URL.Host
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Body:       http.NoBody,
			Request:    request,
		}, nil
	})}
	fetcher := newTestFetcher(client)
	fetcher.validateURL = func(string) error { return nil }

	_, err := fetcher.Fetch(context.Background(), "https://example.com/specs")

	require.Error(t, err)
	assert.Equal(t, "example.com", requestURL)
	assert.Contains(t, err.Error(), "no readable text")
}

func newTestFetcher(client *http.Client) *Fetcher {
	return &Fetcher{
		client:      client,
		timeout:     time.Second,
		maxBodySize: maxBodySize,
		validateURL: func(string) error { return nil },
	}
}

// 页面预算以前散在四处，各自 60 秒，需要 150 秒的页面永远读不完。现在只有这一个
// 值，HTTP、取上下文和 chromedp 共用它，所以它必须是可配置的、而且非法值不能变成
// 无限等待。
func TestPageFetchTimeout(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  string
		want time.Duration
	}{
		{"unset uses the default", "", defaultPageFetchTimeout},
		{"blank uses the default", "   ", defaultPageFetchTimeout},
		{"bare seconds are accepted", "240", 4 * time.Minute},
		{"a Go duration is accepted", "150s", 150 * time.Second},
		{"minutes are accepted", "5m", 5 * time.Minute},
		{"zero is not an unlimited budget", "0", defaultPageFetchTimeout},
		{"a negative value is not a budget", "-30", defaultPageFetchTimeout},
		{"garbage is not a budget", "abc", defaultPageFetchTimeout},
		{"a bad unit is not a budget", "5x", defaultPageFetchTimeout},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("WEKNORA_WEB_FETCH_TIMEOUT", tc.env)
			if got := PageFetchTimeout(); got != tc.want {
				t.Fatalf("PageFetchTimeout() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPinnedDialFallsBackToAnotherValidatedAddress(t *testing.T) {
	var addresses []string
	expected, peer := net.Pipe()
	defer func() { _ = expected.Close() }()
	defer func() { _ = peer.Close() }()
	f := &Fetcher{
		resolveIPs: func(context.Context, string) ([]net.IP, error) {
			return []net.IP{net.ParseIP("2606:4700:4700::1111"), net.ParseIP("1.1.1.1")}, nil
		},
		dialContext: func(_ context.Context, _ string, address string) (net.Conn, error) {
			addresses = append(addresses, address)
			if len(addresses) == 1 {
				return nil, errors.New("IPv6 route unavailable")
			}
			return expected, nil
		},
	}
	conn, err := f.pinnedDialContext()(t.Context(), "tcp", "example.com:443")
	require.NoError(t, err)
	require.Same(t, expected, conn)
	require.Equal(t, []string{"[2606:4700:4700::1111]:443", "1.1.1.1:443"}, addresses)
}
