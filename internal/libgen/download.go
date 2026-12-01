package libgen

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	stdhtml "html"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/failsafe-go/failsafe-go"
	"github.com/failsafe-go/failsafe-go/fallback"
	"github.com/failsafe-go/failsafe-go/retrypolicy"
)

const (
	defaultIdleTimeout    = 45 * time.Second
	defaultMinSpeedBps    = 1024 // 1 KiB/s rolling floor
	defaultMinSpeedWindow = 30 * time.Second
	maxResumeSegments     = 50
)

var (
	reIPFSCID      = regexp.MustCompile(`/ipfs/([A-Za-z0-9]+)`)
	reHTMLTags     = regexp.MustCompile(`<[^>]+>`)
	reContentRange = regexp.MustCompile(`(?i)^bytes\s+(\d+)-(\d+)/(\d+|\*)$`)
	errStreamStall = errors.New("stream stalled without data")
	errSlowStream  = errors.New("stream speed below minimum threshold")
	errExpiredKey  = errors.New("download key expired or returned HTML")
)

// NormalizeMD5 validates and lowercases a 32-character hex MD5 hash.
// It also accepts a LibGen URL containing an md5 parameter or path segment.
func NormalizeMD5(input string) (string, error) {
	input = strings.TrimSpace(input)
	if m := reMD5.FindStringSubmatch(input); len(m) == 2 {
		return strings.ToLower(m[1]), nil
	}
	return "", fmt.Errorf("invalid MD5 hash %q (expected 32 hex characters)", input)
}

// ResolveDownloadURL fetches /ads.php?md5=<md5> and extracts the direct get.php URL with key.
// If /ads.php does not contain a keyed link, it falls back to /get.php?md5=<md5>.
func (c *Client) ResolveDownloadURL(ctx context.Context, md5Hash string) (string, error) {
	md5Hash, err := NormalizeMD5(md5Hash)
	if err != nil {
		return "", err
	}

	adsURL := fmt.Sprintf("%s/ads.php?md5=%s", c.BaseURL, md5Hash)
	adsHTML, usedBase, err := c.fetchHTMLWithFailoverBase(ctx, adsURL, true)
	if err != nil {
		return "", fmt.Errorf("fetching download page %s: %w", adsURL, err)
	}

	dlURL, err := ParseAdsDownloadURL(adsHTML, usedBase)
	if err != nil {
		return fmt.Sprintf("%s/get.php?md5=%s", usedBase, md5Hash), nil
	}
	return dlURL, nil
}

// resolveDownloadURLSingleAttempt avoids stacking inner HTTP/HTML retries inside Download's
// outer failsafe-go RetryPolicy (preventing retry amplification).
func (c *Client) resolveDownloadURLSingleAttempt(ctx context.Context, md5Hash string) (string, string, error) {
	adsURL := fmt.Sprintf("%s/ads.php?md5=%s", c.BaseURL, md5Hash)
	adsHTML, usedBase, err := c.fetchHTMLSingleAttempt(ctx, adsURL)
	if err != nil {
		return "", usedBase, fmt.Errorf("fetching download page %s: %w", adsURL, err)
	}
	dlURL, err := ParseAdsDownloadURL(adsHTML, usedBase)
	if err != nil {
		return fmt.Sprintf("%s/get.php?md5=%s", usedBase, md5Hash), usedBase, nil
	}
	return dlURL, usedBase, nil
}

// DownloadOptions configures how a file is downloaded and saved.
type DownloadOptions struct {
	OutputDir           string // Always treated as a directory (created if missing); takes precedence over OutputPath
	OutputPath          string // Directory (if existing or trailing /) or explicit file path; empty means current directory
	VerifyMD5           bool
	Overwrite           bool
	Retries             int           // Number of retry attempts on transient errors without progress (default: 3 if <0)
	RetryBase           time.Duration // Initial backoff delay (default: 2s)
	IdleTimeout         time.Duration // Max silence between stream chunks before treating stream as stalled (default: 45s)
	MinSpeedBytesPerSec int64         // Rolling throughput floor in bytes/sec before treating stream as zombie (default: 1024)
	MinSpeedWindow      time.Duration // Evaluation window for MinSpeedBytesPerSec (default: 30s)
	FallbackIPFS        bool          // Try IPFS HTTP gateways from /file.php if primary CDN fails
	ForceIPFS           bool          // Skip primary CDN and download directly via IPFS HTTP gateways (resumes existing .part)
	Progress            ProgressFunc
	OnStatus            func(msg string)
}

type httpStatusError struct {
	Code       int
	URL        string
	RetryAfter time.Duration
	Detail     string
}

func (e *httpStatusError) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("download failed with HTTP %d from %s (%s)", e.Code, e.URL, e.Detail)
	}
	return fmt.Sprintf("download failed with HTTP %d from %s", e.Code, e.URL)
}

func (e *httpStatusError) retryable() bool {
	return e.Code == http.StatusTooManyRequests ||
		e.Code == http.StatusInternalServerError ||
		e.Code == http.StatusBadGateway ||
		e.Code == http.StatusServiceUnavailable ||
		e.Code == http.StatusGatewayTimeout
}

type streamError struct {
	Err    error
	Offset int64
	Total  int64
}

func (e *streamError) Error() string {
	if e.Total > 0 {
		return fmt.Sprintf("stream interrupted at %d/%d bytes: %v", e.Offset, e.Total, e.Err)
	}
	if e.Offset > 0 {
		return fmt.Sprintf("stream interrupted after %d bytes: %v", e.Offset, e.Err)
	}
	return fmt.Sprintf("stream error: %v", e.Err)
}

func (e *streamError) Unwrap() error { return e.Err }

func isRetryableDownloadError(_ *DownloadResult, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, ErrFileExists) || errors.Is(err, ErrPartLocked) {
		return false
	}
	if errors.Is(err, ErrDatabaseOverloaded) || errors.Is(err, errStreamStall) || errors.Is(err, errSlowStream) || errors.Is(err, errExpiredKey) {
		return true
	}
	var statusErr *httpStatusError
	if errors.As(err, &statusErr) {
		return statusErr.retryable()
	}
	var sErr *streamError
	if errors.As(err, &sErr) {
		return true
	}
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	return false
}

func isFallbackEligibleError(_ *DownloadResult, err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, ErrFileExists) || errors.Is(err, ErrPartLocked) {
		return false
	}
	var statusErr *httpStatusError
	if errors.As(err, &statusErr) {
		return true
	}
	var sErr *streamError
	if errors.As(err, &sErr) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) || errors.Is(err, errStreamStall) || errors.Is(err, errSlowStream) || errors.Is(err, errExpiredKey)
}

// downloadSession preserves partial progress (deterministic .part file + running MD5 hasher)
// across HTTP Range resume segments and across separate CLI/TUI invocations.
type downloadSession struct {
	destPath    string
	tmpPath     string
	tmpFile     *os.File
	hasher      hash.Hash
	written     int64
	total       int64
	resolvedURL string
	finalized   bool
	removePart  bool // true when .part should be deleted on cleanup (0 bytes or fatal mismatch)
}

func partFilePath(destPath, md5Hash string) string {
	short := md5Hash
	if len(short) > 8 {
		short = short[:8]
	}
	return fmt.Sprintf("%s.%s.part", destPath, short)
}

// ensureFile opens or creates the deterministic .part file (respecting process umask).
// If partial bytes from an earlier interrupted run exist on disk, they are hashed into
// session.hasher and session.written is restored so the transfer resumes immediately.
func (s *downloadSession) ensureFile(destPath, md5Hash string, overwrite bool) (resumedBytes int64, err error) {
	if s.tmpFile != nil {
		return 0, nil
	}
	if !overwrite {
		if _, statErr := os.Stat(destPath); statErr == nil {
			return 0, fmt.Errorf("%w: %s", ErrFileExists, destPath)
		}
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return 0, fmt.Errorf("creating output directory: %w", err)
	}

	pPath := partFilePath(destPath, md5Hash)
	f, err := os.OpenFile(pPath, os.O_CREATE|os.O_RDWR, 0o666)
	if err != nil {
		return 0, fmt.Errorf("opening partial file: %w", err)
	}
	if lockErr := tryLockFile(f); lockErr != nil {
		_ = f.Close()
		return 0, fmt.Errorf("%w: %s", lockErr, pPath)
	}

	h := md5.New()
	var existing int64
	if info, statErr := f.Stat(); statErr == nil && info.Size() > 0 {
		n, copyErr := io.Copy(h, f)
		if copyErr != nil {
			_ = f.Close()
			return 0, fmt.Errorf("reading existing partial file: %w", copyErr)
		}
		existing = n
	}

	s.destPath = destPath
	s.tmpPath = pPath
	s.tmpFile = f
	s.hasher = h
	s.written = existing
	return existing, nil
}

func (s *downloadSession) reset() error {
	if s.tmpFile != nil {
		if err := s.tmpFile.Truncate(0); err != nil {
			return err
		}
		if _, err := s.tmpFile.Seek(0, io.SeekStart); err != nil {
			return err
		}
	}
	if s.hasher != nil {
		s.hasher.Reset()
	}
	s.written = 0
	return nil
}

func (s *downloadSession) cleanup() {
	if s.finalized || s.tmpFile == nil {
		return
	}
	unlockFile(s.tmpFile)
	_ = s.tmpFile.Close()
	// Keep non-empty .part files on disk so a subsequent run can resume via HTTP Range,
	// unless explicitly marked for removal (0 bytes written or fatal MD5 mismatch).
	if s.written == 0 || s.removePart {
		_ = os.Remove(s.tmpPath)
	}
	s.tmpFile = nil
}

// Download resolves the direct download URL for md5Hash and streams the file to disk.
// Uses failsafe-go policy composition: Fallback (IPFS mirrors) -> RetryPolicy (exponential backoff + jitter + Retry-After),
// with cross-session HTTP Range byte-resumption and per-read stall detection.
func (c *Client) Download(ctx context.Context, md5Hash string, opts DownloadOptions) (*DownloadResult, error) {
	md5Hash, err := NormalizeMD5(md5Hash)
	if err != nil {
		return nil, err
	}

	retries := opts.Retries
	if retries < 0 {
		retries = 3
	}
	retryBase := opts.RetryBase
	if retryBase <= 0 {
		retryBase = 2 * time.Second
	}
	maxDelay := retryBase * 8
	if maxDelay < 30*time.Second && retryBase >= time.Second {
		maxDelay = 30 * time.Second
	}
	if opts.IdleTimeout <= 0 {
		opts.IdleTimeout = defaultIdleTimeout
	}

	notify := func(format string, args ...any) {
		if opts.OnStatus != nil {
			opts.OnStatus(fmt.Sprintf(format, args...))
		}
	}

	if opts.ForceIPFS {
		notify("Switching to IPFS gateways from /file.php...")
		if res, ok := c.tryIPFSFallback(ctx, md5Hash, opts, notify); ok {
			return res, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("no working IPFS mirror available for %s", md5Hash)
	}

	session := &downloadSession{}
	defer session.cleanup()

	retryPolicy := retrypolicy.NewBuilder[*DownloadResult]().
		HandleIf(isRetryableDownloadError).
		WithMaxRetries(retries).
		WithBackoff(retryBase, maxDelay).
		WithJitterFactor(0.25).
		WithDelayFunc(func(exec failsafe.ExecutionAttempt[*DownloadResult]) time.Duration {
			var statusErr *httpStatusError
			if errors.As(exec.LastError(), &statusErr) && statusErr.RetryAfter > 0 && statusErr.RetryAfter <= 30*time.Second {
				return statusErr.RetryAfter
			}
			// Return negative duration to defer to configured exponential backoff + jitter.
			return -1
		}).
		ReturnLastFailure().
		OnRetryScheduled(func(e failsafe.ExecutionScheduledEvent[*DownloadResult]) {
			if session.written > 0 {
				notify("Temporary error at %d bytes (%v); resuming in %s (%d/%d)...",
					session.written, e.LastError(), e.Delay.Round(time.Millisecond), e.Attempts(), retries)
				return
			}
			notify("Temporary error (%v); retrying in %s (%d/%d)...",
				e.LastError(), e.Delay.Round(time.Millisecond), e.Attempts(), retries)
		}).
		Build()

	policies := make([]failsafe.Policy[*DownloadResult], 0, 2)
	if opts.FallbackIPFS {
		fb := fallback.NewBuilderWithFunc(func(exec failsafe.Execution[*DownloadResult]) (*DownloadResult, error) {
			notify("Primary CDN failed (%v); checking fallback mirrors on /file.php...", exec.LastError())
			if res, ok := c.tryIPFSFallback(exec.Context(), md5Hash, opts, notify); ok {
				return res, nil
			}
			return nil, exec.LastError()
		}).
			HandleIf(isFallbackEligibleError).
			Build()
		// Left-to-right composition: Fallback(RetryPolicy(resumablePrimaryDownload))
		policies = append(policies, fb)
	}
	policies = append(policies, retryPolicy)

	return failsafe.With(policies...).
		WithContext(ctx).
		Get(func() (*DownloadResult, error) {
			return c.downloadPrimaryResumable(ctx, session, md5Hash, opts, notify)
		})
}

// downloadPrimaryResumable keeps resuming with HTTP Range headers as long as each segment
// makes forward byte progress (up to maxResumeSegments), so long downloads survive periodic
// CDN/Cloudflare stream drops without exhausting failsafe-go's retry budget.
func (c *Client) downloadPrimaryResumable(
	ctx context.Context,
	session *downloadSession,
	md5Hash string,
	opts DownloadOptions,
	notify func(string, ...any),
) (*DownloadResult, error) {
	usedBase := c.BaseURL

	for seg := 0; seg < maxResumeSegments; seg++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		dlURL := session.resolvedURL
		if dlURL == "" {
			var err error
			dlURL, usedBase, err = c.resolveDownloadURLSingleAttempt(ctx, md5Hash)
			if err != nil {
				return nil, err
			}
		}

		referer := fmt.Sprintf("%s/ads.php?md5=%s", usedBase, md5Hash)
		startOffset := session.written
		res, err := c.downloadSegment(ctx, session, dlURL, referer, md5Hash, "", opts, notify)
		if err == nil {
			return res, nil
		}

		// If the cached CDN key expired or returned HTML, clear it and immediately re-resolve
		// a fresh key from /ads.php if we already made partial progress.
		if errors.Is(err, errExpiredKey) {
			session.resolvedURL = ""
			if startOffset > 0 {
				notify("Download key expired at %d bytes; refreshing key and resuming...", session.written)
				continue
			}
		}
		var statusErr *httpStatusError
		if errors.As(err, &statusErr) {
			session.resolvedURL = ""
			if (statusErr.Code == http.StatusForbidden || statusErr.Code == http.StatusGone) && startOffset > 0 {
				notify("Download key expired at %d bytes; refreshing key and resuming...", session.written)
				continue
			}
			return nil, err
		}

		// If we made forward progress before the stream dropped (and it wasn't a zombie slow-drip),
		// immediately resume from the new offset without burning failsafe-go's retry budget.
		var sErr *streamError
		if errors.As(err, &sErr) && !errors.Is(err, errSlowStream) && session.written > startOffset {
			notify("Stream dropped at %d bytes (%v); resuming with Range...", session.written, sErr.Err)
			continue
		}

		// No forward progress made (or slow-drip zombie stream): surface to failsafe-go RetryPolicy.
		session.resolvedURL = ""
		return nil, err
	}

	return nil, &streamError{
		Err:    fmt.Errorf("exceeded %d resume segments", maxResumeSegments),
		Offset: session.written,
		Total:  session.total,
	}
}

func (c *Client) tryIPFSFallback(ctx context.Context, md5Hash string, opts DownloadOptions, notify func(string, ...any)) (*DownloadResult, bool) {
	info, err := c.GetInfo(ctx, md5Hash)
	if err != nil || info == nil {
		return nil, false
	}

	urls := extractIPFSGatewayURLs(info.Mirrors, info.FileName)
	for _, u := range urls {
		host := u
		if parsed, err := url.Parse(u); err == nil && parsed.Host != "" {
			host = parsed.Host
		}
		notify("Trying IPFS fallback mirror %s...", host)
		fbSession := &downloadSession{}
		res, err := c.downloadURLResumable(ctx, fbSession, u, md5Hash, info.FileName, opts, notify)
		if err == nil {
			return res, true
		}
		fbSession.cleanup()
		notify("Fallback %s failed: %v", host, err)
	}
	return nil, false
}

// downloadURLResumable resumes a direct URL (such as an IPFS HTTP gateway) across
// mid-stream drops using HTTP Range requests as long as each segment makes forward progress.
func (c *Client) downloadURLResumable(
	ctx context.Context,
	session *downloadSession,
	dlURL, md5Hash, fallbackName string,
	opts DownloadOptions,
	notify func(string, ...any),
) (*DownloadResult, error) {
	for seg := 0; seg < maxResumeSegments; seg++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		startOffset := session.written
		res, err := c.downloadSegment(ctx, session, dlURL, "", md5Hash, fallbackName, opts, notify)
		if err == nil {
			return res, nil
		}
		var sErr *streamError
		if errors.As(err, &sErr) && !errors.Is(err, errSlowStream) && session.written > startOffset {
			notify("IPFS stream dropped at %d bytes (%v); resuming...", session.written, sErr.Err)
			continue
		}
		return nil, err
	}
	return nil, &streamError{
		Err:    fmt.Errorf("exceeded %d resume segments", maxResumeSegments),
		Offset: session.written,
		Total:  session.total,
	}
}

func extractIPFSGatewayURLs(mirrors []MirrorLink, fileName string) []string {
	var cid string
	var direct []string
	seen := make(map[string]bool)

	for _, m := range mirrors {
		lower := strings.ToLower(m.URL)
		if !strings.Contains(lower, "/ipfs/") {
			continue
		}
		if strings.HasPrefix(lower, "http://localhost:8080/") {
			continue
		}
		if !seen[m.URL] {
			seen[m.URL] = true
			direct = append(direct, m.URL)
		}
		if cid == "" {
			if match := reIPFSCID.FindStringSubmatch(m.URL); len(match) == 2 {
				cid = match[1]
			}
		}
	}

	// Add reliable public IPFS gateways if a CID was discovered.
	if cid != "" {
		extra := []string{
			"https://ipfs.io/ipfs/" + cid,
			"https://dweb.link/ipfs/" + cid,
		}
		for _, base := range extra {
			u := base
			if fileName != "" {
				u += "?filename=" + url.QueryEscape(fileName)
			}
			if !seen[u] {
				seen[u] = true
				direct = append(direct, u)
			}
		}
	}

	return direct
}

func (c *Client) downloadSegment(
	ctx context.Context,
	session *downloadSession,
	dlURL, referer, md5Hash, fallbackName string,
	opts DownloadOptions,
	notify func(string, ...any),
) (*DownloadResult, error) {
	// Per-attempt cancelable context so our idle-stall watchdog can abort a hung Read cleanly.
	segCtx, cancelSeg := context.WithCancel(ctx)
	defer cancelSeg()

	req, err := c.newRequest(segCtx, http.MethodGet, dlURL)
	if err != nil {
		return nil, err
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	req.Header.Set("Accept", "*/*")

	requestedRange := session.written > 0
	if requestedRange {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", session.written))
	}

	resp, err := c.DownloadClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &streamError{Err: err, Offset: session.written, Total: session.total}
	}
	defer resp.Body.Close()

	// Remember the final redirected CDN URL for subsequent Range resumes.
	if resp.Request != nil && resp.Request.URL != nil {
		session.resolvedURL = resp.Request.URL.String()
	}

	// Handle 416 Range Not Satisfiable when we already have all bytes.
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && requestedRange && session.total > 0 && session.written >= session.total {
		return finalizeSession(session, md5Hash, opts)
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, &httpStatusError{
			Code:       resp.StatusCode,
			URL:        resp.Request.URL.String(),
			RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After")),
			Detail:     extractConciseError(string(snippet)),
		}
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.HasPrefix(contentType, "text/html") {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if siteErr := checkSiteError(string(snippet)); siteErr != nil {
			return nil, siteErr
		}
		return nil, fmt.Errorf("%w (mirror returned HTML instead of a file)", errExpiredKey)
	}

	// Determine destination path on the first response and check for any existing .part file
	// from an earlier interrupted session.
	if session.tmpFile == nil {
		defaultName := fallbackName
		if defaultName == "" {
			defaultName = md5Hash
		}
		suggestedName := filenameFromHeader(resp.Header.Get("Content-Disposition"), defaultName)
		destPath, err := resolveDestination(opts, suggestedName)
		if err != nil {
			return nil, err
		}
		resumedBytes, err := session.ensureFile(destPath, md5Hash, opts.Overwrite)
		if err != nil {
			return nil, err
		}
		if resp.ContentLength > 0 {
			session.total = resp.ContentLength
		}
		if resumedBytes > 0 {
			// Already complete on disk from a previous run?
			if session.total > 0 && resumedBytes == session.total {
				return finalizeSession(session, md5Hash, opts)
			}
			// If existing .part is larger than the server's Content-Length, discard and restart.
			if session.total > 0 && resumedBytes > session.total {
				if err := session.reset(); err != nil {
					return nil, fmt.Errorf("resetting oversized partial file: %w", err)
				}
			} else if strings.EqualFold(strings.TrimSpace(resp.Header.Get("Accept-Ranges")), "bytes") {
				// Switch immediately to a Range request from resumedBytes instead of re-downloading from 0.
				notify("Resuming existing partial download from %d bytes...", resumedBytes)
				return nil, &streamError{Err: errors.New("resuming partial file"), Offset: resumedBytes, Total: session.total}
			} else {
				// Server does not advertise Range support; restart cleanly from 0.
				if err := session.reset(); err != nil {
					return nil, fmt.Errorf("resetting partial file: %w", err)
				}
			}
		}
	}

	if requestedRange && resp.StatusCode == http.StatusPartialContent {
		start, _, fullTotal, ok := parseContentRange(resp.Header.Get("Content-Range"))
		if !ok || start != session.written {
			if err := session.reset(); err != nil {
				return nil, fmt.Errorf("resetting partial file: %w", err)
			}
			session.resolvedURL = ""
			return nil, &streamError{Err: errors.New("unexpected Content-Range header"), Offset: 0, Total: session.total}
		}
		if fullTotal > 0 {
			session.total = fullTotal
		}
	} else {
		if session.written > 0 {
			if err := session.reset(); err != nil {
				return nil, fmt.Errorf("resetting partial file: %w", err)
			}
		}
		if resp.ContentLength > 0 {
			session.total = resp.ContentLength
		}
	}

	// Idle-stall watchdog: cancels segCtx if no bytes arrive within idleTimeout.
	idleTimeout := opts.IdleTimeout
	if idleTimeout <= 0 {
		idleTimeout = defaultIdleTimeout
	}
	var stalled atomic.Bool
	idleTimer := time.AfterFunc(idleTimeout, func() {
		stalled.Store(true)
		cancelSeg()
	})
	defer idleTimer.Stop()

	minSpeed := opts.MinSpeedBytesPerSec
	if minSpeed <= 0 {
		minSpeed = defaultMinSpeedBps
	}
	minSpeedWindow := opts.MinSpeedWindow
	if minSpeedWindow <= 0 {
		minSpeedWindow = defaultMinSpeedWindow
	}
	windowStart := time.Now()
	var windowBytes int64

	buf := make([]byte, 32*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			idleTimer.Reset(idleTimeout)
			if _, writeErr := session.tmpFile.Write(buf[:n]); writeErr != nil {
				return nil, fmt.Errorf("writing %s: %w", session.destPath, writeErr)
			}
			_, _ = session.hasher.Write(buf[:n])
			session.written += int64(n)
			windowBytes += int64(n)
			if opts.Progress != nil {
				opts.Progress(session.written, session.total)
			}
			if elapsed := time.Since(windowStart); elapsed >= minSpeedWindow {
				rate := float64(windowBytes) / elapsed.Seconds()
				if rate < float64(minSpeed) && (session.total <= 0 || session.written < session.total) {
					return nil, &streamError{
						Err:    fmt.Errorf("%w (%.0f B/s over %s)", errSlowStream, rate, elapsed.Round(time.Millisecond)),
						Offset: session.written,
						Total:  session.total,
					}
				}
				windowStart = time.Now()
				windowBytes = 0
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if stalled.Load() {
				return nil, &streamError{
					Err:    fmt.Errorf("%w (%s)", errStreamStall, idleTimeout),
					Offset: session.written,
					Total:  session.total,
				}
			}
			return nil, &streamError{
				Err:    readErr,
				Offset: session.written,
				Total:  session.total,
			}
		}
	}

	// Detect premature EOF (server closed connection early without sending full Content-Length).
	if session.total > 0 && session.written < session.total {
		return nil, &streamError{
			Err:    io.ErrUnexpectedEOF,
			Offset: session.written,
			Total:  session.total,
		}
	}

	return finalizeSession(session, md5Hash, opts)
}

func finalizeSession(session *downloadSession, md5Hash string, opts DownloadOptions) (*DownloadResult, error) {
	unlockFile(session.tmpFile)
	if err := session.tmpFile.Close(); err != nil {
		return nil, fmt.Errorf("closing temp file: %w", err)
	}

	actualMD5 := hex.EncodeToString(session.hasher.Sum(nil))
	if opts.VerifyMD5 && !strings.EqualFold(actualMD5, md5Hash) {
		session.removePart = true
		return nil, fmt.Errorf("MD5 mismatch: expected %s, got %s", md5Hash, actualMD5)
	}

	if !opts.Overwrite {
		// Atomic non-clobbering finalization on POSIX via hard link + unlink, avoiding TOCTOU races.
		if linkErr := os.Link(session.tmpPath, session.destPath); linkErr == nil {
			_ = os.Remove(session.tmpPath)
		} else if errors.Is(linkErr, os.ErrExist) {
			session.removePart = true
			return nil, fmt.Errorf("%w: %s", ErrFileExists, session.destPath)
		} else {
			// Fallback for filesystems without hard-link support (e.g., FAT32/exFAT).
			if _, statErr := os.Stat(session.destPath); statErr == nil {
				session.removePart = true
				return nil, fmt.Errorf("%w: %s", ErrFileExists, session.destPath)
			}
			if err := os.Rename(session.tmpPath, session.destPath); err != nil {
				return nil, fmt.Errorf("moving downloaded file into place: %w", err)
			}
		}
	} else {
		if err := os.Rename(session.tmpPath, session.destPath); err != nil {
			return nil, fmt.Errorf("moving downloaded file into place: %w", err)
		}
	}
	session.finalized = true

	return &DownloadResult{
		Path:         session.destPath,
		FileName:     filepath.Base(session.destPath),
		BytesWritten: session.written,
		TotalBytes:   session.total,
		ActualMD5:    actualMD5,
		ExpectedMD5:  md5Hash,
		MD5Verified:  strings.EqualFold(actualMD5, md5Hash),
		ResolvedURL:  session.resolvedURL,
	}, nil
}

func parseContentRange(header string) (start, end, total int64, ok bool) {
	m := reContentRange.FindStringSubmatch(strings.TrimSpace(header))
	if len(m) != 4 {
		return 0, 0, 0, false
	}
	var err error
	if start, err = strconv.ParseInt(m[1], 10, 64); err != nil {
		return 0, 0, 0, false
	}
	if end, err = strconv.ParseInt(m[2], 10, 64); err != nil {
		return 0, 0, 0, false
	}
	if m[3] != "*" {
		if total, err = strconv.ParseInt(m[3], 10, 64); err != nil {
			return 0, 0, 0, false
		}
	}
	return start, end, total, true
}

func parseRetryAfter(val string) time.Duration {
	val = strings.TrimSpace(val)
	if val == "" {
		return 0
	}
	if secs, err := strconv.Atoi(val); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(val); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

func extractConciseError(body string) string {
	plain := cleanSpace(reHTMLTags.ReplaceAllString(body, " "))
	if plain == "" {
		return ""
	}
	if len(plain) > 120 {
		plain = plain[:120] + "..."
	}
	return plain
}

func filenameFromHeader(contentDisposition, fallback string) string {
	var raw string
	if contentDisposition != "" {
		if _, params, err := mime.ParseMediaType(contentDisposition); err == nil {
			if fn := params["filename"]; fn != "" {
				raw = fn
			}
		}
		// Fallback for unquoted or slightly malformed Content-Disposition headers.
		if raw == "" {
			if idx := strings.Index(strings.ToLower(contentDisposition), "filename="); idx >= 0 {
				raw = strings.Trim(contentDisposition[idx+len("filename="):], "\"' \t\r\n;")
			}
		}
	}
	return sanitizeFilename(succinctName(raw), fallback)
}

var libgenYearRe = regexp.MustCompile(`^\((\d{4})`)

// succinctName shortens libgen's "[Series] Title_ Subtitle{Author}(Year, Publisher){id} libgen.li.ext"
// filenames to "Title - Author (Year).ext". Names that do not match the pattern are returned unchanged.
func succinctName(name string) string {
	open := strings.Index(name, "{")
	if open < 0 {
		return name
	}
	end := strings.Index(name[open:], "}")
	if end < 0 {
		return name
	}
	end += open

	title := name[:open]
	if strings.HasPrefix(title, "[") {
		if i := strings.Index(title, "] "); i >= 0 {
			title = title[i+2:]
		}
	}
	if i := strings.Index(title, "_ "); i >= 0 {
		title = title[:i]
	}
	title = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(title), "..."))
	if title == "" {
		return name
	}

	out := title
	if author := strings.TrimSpace(name[open+1 : end]); author != "" {
		out += " - " + author
	}
	if m := libgenYearRe.FindStringSubmatch(name[end+1:]); m != nil {
		out += " (" + m[1] + ")"
	}
	if ext := filepath.Ext(name); !strings.ContainsAny(ext, " {}()") {
		out += ext
	}
	return out
}

func sanitizeFilename(name, fallback string) string {
	name = stdhtml.UnescapeString(strings.TrimSpace(name))
	// Strip any directory components regardless of OS separator.
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(name)
	// Remove control characters and replace path/FAT32-hostile characters.
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r == '/' || r == '\x00' {
			return -1
		}
		switch r {
		case ':', '?', '*', '"', '<', '>', '|':
			return '_'
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return fallback
	}
	// Rune-safe truncation keeping the final UTF-8 byte length <= 200 bytes.
	if len(name) > 200 {
		ext := filepath.Ext(name)
		base := strings.TrimSuffix(name, ext)
		maxBaseBytes := 200 - len(ext)
		if maxBaseBytes < 16 {
			return fallback + ext
		}
		name = truncateUTF8Bytes(base, maxBaseBytes) + ext
	}
	return name
}

func truncateUTF8Bytes(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	var out strings.Builder
	for _, r := range s {
		rl := utf8.RuneLen(r)
		if rl < 0 {
			rl = 1
		}
		if out.Len()+rl > maxBytes {
			break
		}
		out.WriteRune(r)
	}
	return out.String()
}

func resolveDestination(opts DownloadOptions, suggestedName string) (string, error) {
	if opts.OutputDir != "" {
		return filepath.Join(opts.OutputDir, suggestedName), nil
	}
	return resolveOutputPath(opts.OutputPath, suggestedName)
}

func resolveOutputPath(outputPath, suggestedName string) (string, error) {
	if outputPath == "" {
		return suggestedName, nil
	}
	if strings.HasSuffix(outputPath, string(os.PathSeparator)) || strings.HasSuffix(outputPath, "/") {
		return filepath.Join(outputPath, suggestedName), nil
	}
	info, err := os.Stat(outputPath)
	if err == nil && info.IsDir() {
		return filepath.Join(outputPath, suggestedName), nil
	}
	return outputPath, nil
}
