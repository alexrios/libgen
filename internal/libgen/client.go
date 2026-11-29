package libgen

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/failsafe-go/failsafe-go"
	"github.com/failsafe-go/failsafe-go/circuitbreaker"
	"github.com/failsafe-go/failsafe-go/failsafehttp"
	"github.com/failsafe-go/failsafe-go/retrypolicy"
)

const defaultUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"

// Sentinel errors returned by Client operations.
var (
	// ErrDatabaseOverloaded is returned when a LibGen+ mirror reports DB connection exhaustion.
	ErrDatabaseOverloaded = errors.New("mirror database is overloaded (max_user_connections exceeded)")
	// ErrUnexpectedLayout is returned when a mirror serves HTML that no longer matches LibGen+ markup.
	ErrUnexpectedLayout = errors.New("mirror returned unexpected HTML layout (site markup may have changed)")
	// ErrFileExists is returned when a destination file already exists and Overwrite is false.
	ErrFileExists = errors.New("destination file already exists")
	// ErrPartLocked is returned when another process holds an exclusive lock on the .part file.
	ErrPartLocked = errors.New("partial download is already in progress in another process")
)

// Client talks to a LibGen+ mirror (default: https://libgen.li).
type Client struct {
	BaseURL         string
	FailoverMirrors []string
	HTTPClient      *http.Client
	DownloadClient  *http.Client
	UserAgent       string

	timeout         time.Duration
	rawHTTPClient   *http.Client
	htmlRetryPolicy retrypolicy.RetryPolicy[string]

	cbMu     sync.Mutex
	mirrorCB map[string]circuitbreaker.CircuitBreaker[string]
}

// NewClient creates a configured LibGen+ client backed by failsafe-go resilience policies.
func NewClient(baseURL string, timeout time.Duration) *Client {
	if baseURL == "" {
		baseURL = DefaultMirror
	}
	baseURL = strings.TrimRight(baseURL, "/")
	if !strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://") {
		baseURL = "https://" + baseURL
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}

	dialer := &net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		MaxIdleConns:          16,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: timeout,
		ExpectContinueTimeout: 2 * time.Second,
	}

	// Resilient RoundTripper for HTML/metadata calls: RetryPolicy -> CircuitBreaker.
	httpRetry := failsafehttp.NewRetryPolicyBuilder().
		WithMaxRetries(2).
		WithBackoff(500*time.Millisecond, 10*time.Second).
		WithJitterFactor(0.25).
		ReturnLastFailure().
		Build()

	httpCB := circuitbreaker.NewBuilder[*http.Response]().
		HandleIf(func(r *http.Response, err error) bool {
			return err != nil || (r != nil && r.StatusCode >= 500)
		}).
		WithFailureThresholdRatio(5, 10).
		WithDelay(30 * time.Second).
		Build()

	resilientTransport := failsafehttp.NewRoundTripper(transport, httpRetry, httpCB)

	// Retry policy for HTTP-200 HTML error pages (e.g., transient DB max_user_connections).
	htmlRetry := retrypolicy.NewBuilder[string]().
		HandleErrors(ErrDatabaseOverloaded).
		WithMaxRetries(2).
		WithBackoff(1*time.Second, 5*time.Second).
		WithJitterFactor(0.25).
		ReturnLastFailure().
		Build()

	jar, _ := cookiejar.New(nil)

	// Populate automatic failover mirrors only when using one of the official KnownMirrors,
	// so custom hosts and mock test servers stay isolated.
	var failovers []string
	for _, m := range KnownMirrors {
		if strings.EqualFold(strings.TrimRight(m, "/"), baseURL) {
			for _, candidate := range KnownMirrors {
				cand := strings.TrimRight(candidate, "/")
				if !strings.EqualFold(cand, baseURL) {
					failovers = append(failovers, cand)
				}
			}
			break
		}
	}

	return &Client{
		BaseURL:         baseURL,
		FailoverMirrors: failovers,
		HTTPClient: &http.Client{
			Timeout:   timeout,
			Transport: resilientTransport,
			Jar:       jar,
		},
		rawHTTPClient: &http.Client{
			Timeout:   timeout,
			Transport: transport,
			Jar:       jar,
		},
		// DownloadClient uses the raw transport (no overall Timeout so large files can stream)
		// because Download composes failsafe-go Fallback + RetryPolicy at the operation level.
		DownloadClient: &http.Client{
			Transport: transport,
			Jar:       jar,
		},
		UserAgent:       defaultUserAgent,
		timeout:         timeout,
		htmlRetryPolicy: htmlRetry,
		mirrorCB:        make(map[string]circuitbreaker.CircuitBreaker[string]),
	}
}

func (c *Client) getMirrorBreaker(mirror string) circuitbreaker.CircuitBreaker[string] {
	c.cbMu.Lock()
	defer c.cbMu.Unlock()
	if c.mirrorCB == nil {
		c.mirrorCB = make(map[string]circuitbreaker.CircuitBreaker[string])
	}
	if cb, ok := c.mirrorCB[mirror]; ok {
		return cb
	}
	cb := circuitbreaker.NewBuilder[string]().
		WithFailureThreshold(2).
		WithDelay(30 * time.Second).
		Build()
	c.mirrorCB[mirror] = cb
	return cb
}

func (c *Client) newRequest(ctx context.Context, method, rawURL string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
	if err != nil {
		return nil, err
	}
	ua := c.UserAgent
	if ua == "" {
		ua = defaultUserAgent
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	return req, nil
}

func (c *Client) fetchHTML(ctx context.Context, rawURL string) (string, error) {
	return c.fetchHTMLWithFailover(ctx, rawURL, true)
}

// fetchHTMLSingleAttempt fetches HTML without stacked inner retries (used inside Download,
// which already runs an outer failsafe-go RetryPolicy) to prevent retry amplification.
func (c *Client) fetchHTMLSingleAttempt(ctx context.Context, rawURL string) (string, string, error) {
	body, usedBase, err := c.fetchHTMLWithFailoverBase(ctx, rawURL, false)
	return body, usedBase, err
}

func (c *Client) fetchHTMLWithFailover(ctx context.Context, rawURL string, allowRetry bool) (string, error) {
	body, _, err := c.fetchHTMLWithFailoverBase(ctx, rawURL, allowRetry)
	return body, err
}

func (c *Client) fetchHTMLWithFailoverBase(ctx context.Context, rawURL string, allowRetry bool) (string, string, error) {
	body, err := c.fetchHTMLFrom(ctx, rawURL, allowRetry)
	if err == nil {
		return body, c.BaseURL, nil
	}
	if ctx.Err() != nil || len(c.FailoverMirrors) == 0 || !strings.HasPrefix(rawURL, c.BaseURL) {
		return "", c.BaseURL, err
	}

	rel := strings.TrimPrefix(rawURL, c.BaseURL)
	lastErr := err
	for _, mirror := range c.FailoverMirrors {
		if ctx.Err() != nil {
			return "", mirror, ctx.Err()
		}
		cb := c.getMirrorBreaker(mirror)
		candidateURL := mirror + rel
		b, cbErr := failsafe.With(cb).WithContext(ctx).Get(func() (string, error) {
			return c.fetchHTMLFrom(ctx, candidateURL, false)
		})
		if cbErr == nil {
			return b, mirror, nil
		}
		if !errors.Is(cbErr, circuitbreaker.ErrOpen) {
			lastErr = cbErr
		}
	}
	return "", c.BaseURL, lastErr
}

func (c *Client) fetchHTMLFrom(ctx context.Context, rawURL string, allowRetry bool) (string, error) {
	httpClient := c.HTTPClient
	if !allowRetry && c.rawHTTPClient != nil {
		httpClient = c.rawHTTPClient
	}

	doFetch := func() (string, error) {
		req, err := c.newRequest(ctx, http.MethodGet, rawURL)
		if err != nil {
			return "", err
		}

		resp, err := httpClient.Do(req)
		if err != nil {
			return "", fmt.Errorf("request %s: %w", rawURL, err)
		}
		defer resp.Body.Close()

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", fmt.Errorf("unexpected HTTP %d from %s", resp.StatusCode, rawURL)
		}

		// Cap HTML reads at 16 MiB to guard against runaway responses.
		bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		if err != nil {
			return "", fmt.Errorf("reading response from %s: %w", rawURL, err)
		}
		body := string(bodyBytes)

		if err := checkSiteError(body); err != nil {
			return "", err
		}
		return body, nil
	}

	if !allowRetry || c.htmlRetryPolicy == nil {
		return doFetch()
	}
	return failsafe.With(c.htmlRetryPolicy).WithContext(ctx).Get(doFetch)
}

func checkSiteError(htmlBody string) error {
	if strings.Contains(htmlBody, "<h1>Welcome to nginx!</h1>") {
		return errors.New("mirror returned nginx placeholder page (try a different mirror or check User-Agent)")
	}
	if strings.Contains(htmlBody, "Could not connect to the database") {
		return ErrDatabaseOverloaded
	}
	return nil
}

func (c *Client) resolveURL(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	base, err := url.Parse(c.BaseURL + "/")
	if err != nil {
		return ref
	}
	parsed, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return base.ResolveReference(parsed).String()
}

// MirrorStatus reports health and latency for a mirror probe.
type MirrorStatus struct {
	URL     string
	OK      bool
	Status  int
	Latency time.Duration
	Error   string
}

// MarshalJSON serializes Latency as integer milliseconds under "latency_ms".
func (m MirrorStatus) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		URL       string `json:"url"`
		OK        bool   `json:"ok"`
		Status    int    `json:"status,omitempty"`
		LatencyMS int64  `json:"latency_ms"`
		Error     string `json:"error,omitempty"`
	}{
		URL:       m.URL,
		OK:        m.OK,
		Status:    m.Status,
		LatencyMS: m.Latency.Milliseconds(),
		Error:     m.Error,
	})
}

// CheckMirror checks whether a LibGen+ mirror serves the homepage cleanly without retries.
func CheckMirror(ctx context.Context, mirrorURL string, timeout time.Duration) MirrorStatus {
	start := time.Now()
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	baseURL := strings.TrimRight(mirrorURL, "/")
	if !strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://") {
		baseURL = "https://" + baseURL
	}
	status := MirrorStatus{URL: baseURL}

	probeClient := &http.Client{Timeout: timeout}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/", nil)
	if err != nil {
		status.Error = err.Error()
		status.Latency = time.Since(start)
		return status
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := probeClient.Do(req)
	status.Latency = time.Since(start)
	if err != nil {
		status.Error = err.Error()
		return status
	}
	defer resp.Body.Close()

	status.Status = resp.StatusCode
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		status.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		return status
	}

	snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	body := string(snippet)
	if err := checkSiteError(body); err != nil {
		status.Error = err.Error()
		return status
	}
	if !strings.Contains(body, "Library Genesis") {
		status.Error = "unexpected response content"
		return status
	}
	status.OK = true
	return status
}
