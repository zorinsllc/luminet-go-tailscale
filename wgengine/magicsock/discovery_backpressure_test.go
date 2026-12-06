// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

package magicsock

import (
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"tailscale.com/net/stun"
	"tailscale.com/tstime/mono"
	"tailscale.com/types/key"
)

func TestDiscoverySendBackpressureCoalescesAfterTimeout(t *testing.T) {
	c := &Conn{closed: true}
	de := &endpoint{
		c:                 c,
		publicKey:         key.NewNode().Public(),
		sentPing:          map[stun.TxID]sentPing{},
		pendingDiscoSends: map[discoSendKey]struct{}{},
		endpointState:     map[netip.AddrPort]*endpointState{},
	}
	de.disco.Store(&endpointDisco{controlKey: key.NewDisco().Public()})
	addr := epAddr{ap: netip.MustParseAddrPort("192.0.2.1:41641")}
	de.endpointState[addr.ap] = &endpointState{}

	c.mu.Lock()
	de.mu.Lock()
	de.startDiscoPingLocked(addr, mono.Now(), pingDiscovery, 0, nil)
	de.mu.Unlock()

	for i := 0; i < 3; i++ {
		de.mu.Lock()
		var txid stun.TxID
		for id := range de.sentPing {
			txid = id
			break
		}
		de.mu.Unlock()
		de.discoPingTimeout(txid)
		de.mu.Lock()
		de.startDiscoPingLocked(addr, mono.Now(), pingDiscovery, 0, nil)
		if got := len(de.pendingDiscoSends); got != 1 {
			de.mu.Unlock()
			t.Fatal("pending sends =", got, ", want 1")
		}
		de.mu.Unlock()
	}
	c.closed = true
	c.mu.Unlock()

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		de.mu.Lock()
		n := len(de.pendingDiscoSends)
		de.mu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("pending discovery send did not finish")
}

func TestPingRemovalCancelsQueuedSend(t *testing.T) {
	var canceled atomic.Bool
	timer := time.NewTimer(time.Hour)
	de := &endpoint{sentPing: map[stun.TxID]sentPing{}}
	txid := stun.NewTxID()
	sp := sentPing{timer: timer, cancel: &canceled}
	de.sentPing[txid] = sp
	de.removeSentDiscoPingLocked(txid, sp, discoPingFailed)
	if !canceled.Load() || len(de.sentPing) != 0 {
		t.Fatal("removed ping still permits queued send")
	}
}

func TestSendDiscoMessageCancelableCanceledBeforeInfrastructure(t *testing.T) {
	c := &Conn{}
	var canceled atomic.Bool
	canceled.Store(true)
	sent, err := c.sendDiscoMessageCancelable(epAddr{}, key.NodePublic{}, key.DiscoPublic{}, nil, discoLog, &canceled)
	if sent || err != nil {
		t.Fatalf("send = (%v, %v), want (false, nil)", sent, err)
	}
}

func TestDiscoPongQueueDropsExcessWithoutBlocking(t *testing.T) {
	c := newConn(nil)
	c.pongQueue = make(chan discoPongReply, 2)
	for range 10000 {
		c.enqueueDiscoPong(discoPongReply{})
	}
	if got := len(c.pongQueue); got != cap(c.pongQueue) {
		t.Fatalf("queued pong replies = %d, want %d", got, cap(c.pongQueue))
	}
}
