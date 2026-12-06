package tui

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alexrios/libgen/internal/libgen"
)

func TestHelpModalDocumentsCoreKeyMap(t *testing.T) {
	m := NewModel(Config{NoColor: true})
	m.Width = 120
	m.Height = 40
	rendered := renderHelpModal(m, m.Width, m.Height)

	// Every user-facing primary shortcut in DefaultKeyMap must appear in the runtime ? Help modal.
	requiredTokens := []string{
		"/", "j/k", "g / G", "n/p", "Enter", "Tab",
		"d", "D", "x", "r", "b", "u", "f", "s / S", "e", "c", "m", "?", "Esc", "q / ^C",
	}
	for _, tok := range requiredTokens {
		if !strings.Contains(rendered, tok) {
			t.Errorf("Help modal missing keybinding token %q; keep components_modals.go in sync with keys.go", tok)
		}
	}
}

func TestDownloadBulkheadConcurrencyCap(t *testing.T) {
	m := NewModel(Config{NoColor: true})
	if maxConcurrentDownloads != 2 {
		t.Fatalf("maxConcurrentDownloads = %d, want 2", maxConcurrentDownloads)
	}
	if m.downloadBulkhead == nil {
		t.Fatal("downloadBulkhead must be initialized in NewModel")
	}

	var active, peak atomic.Int32
	done := make(chan error, 4)
	for i := 0; i < 4; i++ {
		go func() {
			err := m.downloadBulkhead.AcquirePermit(context.Background())
			if err != nil {
				done <- err
				return
			}
			cur := active.Add(1)
			for {
				p := peak.Load()
				if cur <= p || peak.CompareAndSwap(p, cur) {
					break
				}
			}
			time.Sleep(25 * time.Millisecond)
			active.Add(-1)
			m.downloadBulkhead.ReleasePermit()
			done <- nil
		}()
	}
	for i := 0; i < 4; i++ {
		if err := <-done; err != nil {
			t.Fatalf("AcquirePermit failed: %v", err)
		}
	}
	if got := peak.Load(); got > maxConcurrentDownloads {
		t.Fatalf("peak concurrent downloads = %d, exceeded cap %d", got, maxConcurrentDownloads)
	}
	_ = libgen.DefaultMirror
}
