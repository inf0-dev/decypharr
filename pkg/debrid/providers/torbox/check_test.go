package torbox

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/sirrobot01/decypharr/internal/config"
	"github.com/sirrobot01/decypharr/internal/customerror"
	"github.com/sirrobot01/decypharr/internal/request"
)

func TestCheckFileHonorsCancellation(t *testing.T) {
	config.SetConfigPath(t.TempDir())
	t.Cleanup(config.Reset)
	for _, cancelBefore := range []bool{true, false} {
		name := "during request"
		if cancelBefore {
			name = "before request"
		}
		t.Run(name, func(t *testing.T) {
			started := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				close(started)
				<-r.Context().Done()
			}))
			defer server.Close()
			provider := &Torbox{Host: server.URL, client: request.New(request.WithMaxRetries(0))}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if cancelBefore {
				provider.downloadPresent.Store(&map[string]bool{})
				provider.downloadPresentLoadedAt = time.Now()
				cancel()
			}
			done := make(chan error, 1)
			go func() { done <- provider.CheckFile(ctx, "hash", "torbox://17/1") }()
			if !cancelBefore {
				select {
				case <-started:
				case <-time.After(3 * time.Second):
					t.Fatal("request did not start")
				}
				cancel()
			}
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("CheckFile = %v, want context.Canceled", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("check did not stop after cancellation")
			}
		})
	}
}

// fakeTorrentList serves /api/torrents/mylist from a set of torrent IDs and their download_present, one page, and
// counts list fetches. The set can change between probes, as TorBox's does.
type fakeTorrentList struct {
	mu       sync.Mutex
	torrents map[int]bool
	fetches  int
}

func (f *fakeTorrentList) set(torrents map[int]bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.torrents = torrents
}

func (f *fakeTorrentList) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fetches
}

func (f *fakeTorrentList) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data := []map[string]any{}
	if r.URL.Query().Get("offset") == "0" {
		f.fetches++
		for id, present := range f.torrents {
			data = append(data, map[string]any{"id": id, "download_present": present})
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data})
}

func newCheckProvider(t *testing.T, list *fakeTorrentList) *Torbox {
	t.Helper()
	config.SetConfigPath(t.TempDir())
	t.Cleanup(config.Reset)
	server := httptest.NewServer(list)
	t.Cleanup(server.Close)
	return &Torbox{Host: server.URL, client: request.New(request.WithMaxRetries(0))}
}

// ageSnapshot makes the current snapshot look as if it was fetched d ago.
func ageSnapshot(provider *Torbox, d time.Duration) {
	provider.downloadPresentMu.Lock()
	defer provider.downloadPresentMu.Unlock()
	provider.downloadPresentLoadedAt = time.Now().Add(-d)
}

// A torrent TorBox drops after the snapshot was fetched must show as unavailable once the snapshot is stale, not stay
// available until the process restarts (sirrobot01/decypharr#519)
func TestCheckFileSeesTorrentsDroppedSinceSnapshot(t *testing.T) {
	list := &fakeTorrentList{torrents: map[int]bool{17: true, 18: true}}
	provider := newCheckProvider(t, list)

	if err := provider.CheckFile(t.Context(), "hash", "torbox://17/1"); err != nil {
		t.Fatalf("CheckFile before the drop = %v, want nil", err)
	}

	list.set(map[int]bool{18: true}) // 17 removed from TorBox

	// Still fresh: answered from the snapshot, no refetch
	if err := provider.CheckFile(t.Context(), "hash", "torbox://17/1"); err != nil {
		t.Fatalf("CheckFile on a fresh snapshot = %v, want nil", err)
	}
	if got := list.count(); got != 1 {
		t.Fatalf("list fetched %d times within the TTL, want 1", got)
	}

	ageSnapshot(provider, defaultDownloadPresentMaxAge)
	if err := provider.CheckFile(t.Context(), "hash", "torbox://17/1"); !errors.Is(err, customerror.HosterUnavailableError) {
		t.Fatalf("CheckFile after the drop = %v, want HosterUnavailableError", err)
	}
	if err := provider.CheckFile(t.Context(), "hash", "torbox://18/1"); err != nil {
		t.Fatalf("CheckFile for a torrent still present = %v, want nil", err)
	}
	if got := list.count(); got != 2 {
		t.Fatalf("list fetched %d times, want 2 (one refetch once stale)", got)
	}
}

// A torrent added after the snapshot was fetched must not be reported unavailable (and re-inserted) just because the
// snapshot predates it; a recent snapshot is not refetched on every miss
func TestCheckFileRefetchesOnMissForTorrentsAddedSinceSnapshot(t *testing.T) {
	list := &fakeTorrentList{torrents: map[int]bool{17: true}}
	provider := newCheckProvider(t, list)

	if err := provider.CheckFile(t.Context(), "hash", "torbox://17/1"); err != nil {
		t.Fatalf("CheckFile = %v, want nil", err)
	}

	list.set(map[int]bool{17: true, 42: true}) // 42 added to TorBox

	// Snapshot under a minute old: no refetch on a miss
	if err := provider.CheckFile(t.Context(), "hash", "torbox://42/1"); !errors.Is(err, customerror.HosterUnavailableError) {
		t.Fatalf("CheckFile on a just-fetched snapshot = %v, want HosterUnavailableError", err)
	}
	if got := list.count(); got != 1 {
		t.Fatalf("list fetched %d times, want 1 (no refetch within a minute)", got)
	}

	ageSnapshot(provider, downloadPresentMissRefresh)
	if err := provider.CheckFile(t.Context(), "hash", "torbox://42/1"); err != nil {
		t.Fatalf("CheckFile for a torrent added since the snapshot = %v, want nil", err)
	}
	if got := list.count(); got != 2 {
		t.Fatalf("list fetched %d times, want 2 (one refetch on the miss)", got)
	}
}

// A torrent TorBox lists without its download present is unavailable
func TestCheckFileReportsDownloadNotPresent(t *testing.T) {
	list := &fakeTorrentList{torrents: map[int]bool{17: false}}
	provider := newCheckProvider(t, list)
	if err := provider.CheckFile(t.Context(), "hash", "torbox://17/1"); !errors.Is(err, customerror.HosterUnavailableError) {
		t.Fatalf("CheckFile = %v, want HosterUnavailableError", err)
	}
}

// repair_check_max_age sets how old the snapshot may get: within it nothing is refetched, past it the next probe does
func TestCheckFileHonorsConfiguredMaxAge(t *testing.T) {
	list := &fakeTorrentList{torrents: map[int]bool{17: true}}
	provider := newCheckProvider(t, list)
	provider.downloadPresentMaxAge = time.Hour

	if err := provider.CheckFile(t.Context(), "hash", "torbox://17/1"); err != nil {
		t.Fatalf("CheckFile = %v, want nil", err)
	}
	list.set(map[int]bool{}) // 17 removed from TorBox

	ageSnapshot(provider, 30*time.Minute) // past the default, within the configured hour
	if err := provider.CheckFile(t.Context(), "hash", "torbox://17/1"); err != nil {
		t.Fatalf("CheckFile within the configured max age = %v, want nil (answered from the snapshot)", err)
	}
	if got := list.count(); got != 1 {
		t.Fatalf("list fetched %d times within the configured max age, want 1", got)
	}

	ageSnapshot(provider, time.Hour)
	if err := provider.CheckFile(t.Context(), "hash", "torbox://17/1"); !errors.Is(err, customerror.HosterUnavailableError) {
		t.Fatalf("CheckFile past the configured max age = %v, want HosterUnavailableError", err)
	}
}
