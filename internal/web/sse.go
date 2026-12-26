package web

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"ediary/internal/storage"
)

type sseBroker struct {
	store        storage.Store
	pollInterval time.Duration

	mu          sync.Mutex
	subs        map[chan int64]struct{}
	actionSubs  map[chan string]struct{}
	lastRev     int64
	hasRev      bool
	watchCancel context.CancelFunc
	closed      bool
}

func newSSEBroker(store storage.Store, pollInterval time.Duration) *sseBroker {
	if pollInterval <= 0 {
		pollInterval = 1500 * time.Millisecond
	}
	return &sseBroker{
		store:        store,
		pollInterval: pollInterval,
		subs:         make(map[chan int64]struct{}),
		actionSubs:   make(map[chan string]struct{}),
	}
}

func (b *sseBroker) subscribe() (ch chan int64, actCh chan string, initRev int64) {
	ch = make(chan int64, 4)
	actCh = make(chan string, 16)

	b.mu.Lock()
	defer b.mu.Unlock()

	if b.closed {
		close(ch)
		close(actCh)
		return ch, actCh, b.lastRev
	}
	if !b.hasRev {
		if rev, err := b.store.DiaryRevision(); err == nil {
			b.lastRev = rev
			b.hasRev = true
		}
	}
	initRev = b.lastRev
	b.subs[ch] = struct{}{}
	b.actionSubs[actCh] = struct{}{}

	if b.watchCancel == nil {
		ctx, cancel := context.WithCancel(context.Background())
		b.watchCancel = cancel
		go b.watchLoop(ctx)
	}
	return ch, actCh, initRev
}

func (b *sseBroker) unsubscribe(ch chan int64, actCh chan string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if _, ok := b.subs[ch]; ok {
		delete(b.subs, ch)
		close(ch)
	}
	if _, ok := b.actionSubs[actCh]; ok {
		delete(b.actionSubs, actCh)
		close(actCh)
	}
	if len(b.subs) == 0 && b.watchCancel != nil {
		b.watchCancel()
		b.watchCancel = nil
	}
}

func (b *sseBroker) closeAll() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	if b.watchCancel != nil {
		b.watchCancel()
		b.watchCancel = nil
	}
	for ch := range b.subs {
		delete(b.subs, ch)
		close(ch)
	}
	for ach := range b.actionSubs {
		delete(b.actionSubs, ach)
		close(ach)
	}
}

// broadcastAction pushes a typed UI action JSON payload to every connected SSE client.
func (b *sseBroker) broadcastAction(payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	msg := string(raw)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	for ach := range b.actionSubs {
		select {
		case ach <- msg:
		default:
			select {
			case <-ach:
			default:
			}
			select {
			case ach <- msg:
			default:
			}
		}
	}
}

// notify checks the latest store revision and immediately fans out any update to active subscribers.
func (b *sseBroker) notify() {
	rev, err := b.store.DiaryRevision()
	if err != nil {
		return
	}
	b.broadcastIfChanged(rev)
}

func (b *sseBroker) broadcastIfChanged(rev int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.hasRev && rev <= b.lastRev {
		return
	}
	b.lastRev = rev
	b.hasRev = true
	for ch := range b.subs {
		select {
		case ch <- rev:
		default:
			// Drop stale queued revision and push newest.
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- rev:
			default:
			}
		}
	}
}

// forceReload resets cached revision after a profile DB switch and notifies all SSE subscribers.
func (b *sseBroker) forceReload() {
	rev, err := b.store.DiaryRevision()
	if err != nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lastRev = rev
	b.hasRev = true
	for ch := range b.subs {
		select {
		case ch <- rev:
		default:
		}
	}
}

func (b *sseBroker) watchLoop(ctx context.Context) {
	ticker := time.NewTicker(b.pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			b.notify()
		}
	}
}

func (s *Server) notifyChange() {
	if s.broker != nil {
		s.broker.notify()
	}
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch, actCh, initRev := s.broker.subscribe()
	defer s.broker.unsubscribe(ch, actCh)

	if _, err := fmt.Fprintf(w, "event: revision\ndata: {\"revision\":%d}\n\n", initRev); err != nil {
		return
	}
	flusher.Flush()

	pingTicker := time.NewTicker(s.pingInterval)
	defer pingTicker.Stop()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-pingTicker.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case rev, open := <-ch:
			if !open {
				return
			}
			if _, err := fmt.Fprintf(w, "event: revision\ndata: {\"revision\":%d}\n\n", rev); err != nil {
				return
			}
			flusher.Flush()
		case msg, open := <-actCh:
			if !open {
				return
			}
			if _, err := fmt.Fprintf(w, "event: action\ndata: %s\n\n", msg); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
