// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

package magicsock

import (
	"net/http"
	"testing"
	"time"

	"tailscale.com/types/key"
)

type blockingDebugWriter struct {
	header  http.Header
	entered chan struct{}
	release chan struct{}
}

var _ http.ResponseWriter = (*blockingDebugWriter)(nil)

func (w *blockingDebugWriter) Write(p []byte) (int, error) {
	close(w.entered)
	<-w.release
	return len(p), nil
}

func (w *blockingDebugWriter) Header() http.Header { return w.header }
func (w *blockingDebugWriter) WriteHeader(int)     {}

func TestServeHTTPDebugWritesAfterUnlocking(t *testing.T) {
	ep := &endpoint{}
	pub := key.NewNode().Public()
	c := &Conn{peerMap: newPeerMap()}
	c.peerMap.byNodeKey[pub] = &peerInfo{ep: ep}

	w := &blockingDebugWriter{
		header:  make(http.Header),
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	done := make(chan struct{})
	go func() {
		c.ServeHTTPDebug(w, nil)
		close(done)
	}()

	select {
	case <-w.entered:
	case <-time.After(time.Second):
		t.Fatal("ServeHTTPDebug did not reach ResponseWriter")
	}

	if !c.mu.TryLock() {
		close(w.release)
		t.Fatal("Conn.mu held during ResponseWriter.Write")
	}
	c.mu.Unlock()
	if !ep.mu.TryLock() {
		close(w.release)
		t.Fatal("endpoint.mu held during ResponseWriter.Write")
	}
	ep.mu.Unlock()

	close(w.release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("ServeHTTPDebug did not finish")
	}
}
