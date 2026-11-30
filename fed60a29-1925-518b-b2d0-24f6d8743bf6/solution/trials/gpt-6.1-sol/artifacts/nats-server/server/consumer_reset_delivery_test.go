// Copyright 2026 The NATS Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0

//go:build !skip_js_tests && !skip_js_consumer_tests

package server

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
)

func TestJetStreamConsumerResetBlocksSelectionBeforeQuorum(t *testing.T) {
	c := createJetStreamClusterExplicit(t, "RESET", 3)
	defer c.shutdown()
	nc, js := jsClientConnect(t, c.randomServer())
	defer nc.Close()
	_, err := js.AddStream(&nats.StreamConfig{Name: "O", Subjects: []string{"foo"}, Replicas: 3})
	require_NoError(t, err)
	_, err = js.AddConsumer("O", &nats.ConsumerConfig{Durable: "C", AckPolicy: nats.AckExplicitPolicy, Replicas: 3})
	require_NoError(t, err)
	for range 3 {
		_, err = js.Publish("foo", nil)
		require_NoError(t, err)
	}
	s := c.consumerLeader(globalAccountName, "O", "C")
	mset, err := s.globalAccount().lookupStream("O")
	require_NoError(t, err)
	o := mset.lookupConsumer("C")

	// Holding the lock prevents apply, without relying on Raft timing.
	o.mu.Lock()
	sseq, dseq, npc, pending := o.sseq, o.dseq, o.npc, len(o.pending)
	_, _, err = o.resetStartingSeqLocked(2, _EMPTY_, false, false)
	if err != nil {
		o.mu.Unlock()
		t.Fatal(err)
	}
	pmsg, _, selectionErr := o.getNextMsg()
	if pmsg != nil {
		pmsg.returnToPool()
	}
	unchanged := sseq == o.sseq && dseq == o.dseq && npc == o.npc && pending == len(o.pending)
	// Working/progress updates use the delivered-state path without selecting
	// a message. They must obey the same barrier.
	tail := o.ptail
	o.updateDelivered(dseq, sseq, 1, time.Now().UnixNano())
	unchanged = unchanged && tail == o.ptail
	o.mu.Unlock()
	if selectionErr == nil || pmsg != nil || !unchanged {
		t.Fatalf("selection during reset: err=%v message=%v unchanged=%v", selectionErr, pmsg != nil, unchanged)
	}

	sub, err := js.PullSubscribe("foo", "C", nats.Bind("O", "C"))
	require_NoError(t, err)
	msgs, err := sub.Fetch(1, nats.MaxWait(2*time.Second))
	require_NoError(t, err)
	md, err := msgs[0].Metadata()
	require_NoError(t, err)
	require_Equal(t, md.Sequence.Consumer, 1)
	require_Equal(t, md.Sequence.Stream, 2)
	require_NoError(t, msgs[0].AckSync())
	checkFor(t, 2*time.Second, 10*time.Millisecond, func() error {
		for _, replica := range c.servers {
			stream, err := replica.globalAccount().lookupStream("O")
			if err != nil {
				return err
			}
			state, err := stream.lookupConsumer("C").store.State()
			if err != nil {
				return err
			}
			if state.Delivered.Consumer != 1 || state.Delivered.Stream != 2 {
				return fmt.Errorf("replica %s delivered %+v", replica.Name(), state.Delivered)
			}
		}
		return nil
	})
	require_NoError(t, o.raftNode().StepDown())
	c.waitOnConsumerLeader(globalAccountName, "O", "C")
	msgs, err = sub.Fetch(1, nats.MaxWait(2*time.Second))
	require_NoError(t, err)
	md, err = msgs[0].Metadata()
	require_NoError(t, err)
	require_Equal(t, md.Sequence.Consumer, 2)
	require_Equal(t, md.Sequence.Stream, 3)
}

func TestJetStreamConsumerResetResponseUsesResetBoundary(t *testing.T) {
	s := RunBasicJetStreamServer(t)
	defer s.Shutdown()
	nc, js := jsClientConnect(t, s)
	defer nc.Close()
	_, err := js.AddStream(&nats.StreamConfig{Name: "O", Subjects: []string{"foo"}})
	require_NoError(t, err)
	_, err = nc.Subscribe("deliver", func(*nats.Msg) {})
	require_NoError(t, err)
	require_NoError(t, nc.Flush())
	_, err = jsConsumerCreate(t, nc, "O", ConsumerConfig{
		Durable: "C", DeliverSubject: "deliver", AckPolicy: AckFlowControl,
		FlowControl: true, Heartbeat: time.Second, MaxAckPending: 1000,
	}, false)
	require_NoError(t, err)
	for range 100 {
		_, err = js.Publish("foo", nil)
		require_NoError(t, err)
	}
	for range 100 {
		msg, err := nc.Request("$JS.API.CONSUMER.RESET.O.C", []byte(`{"seq":1}`), time.Second)
		require_NoError(t, err)
		var resp JSApiConsumerResetResponse
		require_NoError(t, json.Unmarshal(msg.Data, &resp))
		require_True(t, resp.Error == nil)
		require_Equal(t, resp.ResetSeq, 1)
		require_Equal(t, resp.Delivered.Stream, 0)
		require_Equal(t, resp.Delivered.Consumer, 0)
		require_Equal(t, resp.AckFloor.Stream, 0)
		require_Equal(t, resp.NumPending, 100)
	}
}

// Embedding the interface is sufficient: this test manually applies the queued
// proposals, so there is no Raft goroutine or timing dependency.
type resetDeliveryRaftNode struct{ RaftNode }

func TestJetStreamConsumerFlowControlFollowsCommittedDeliveries(t *testing.T) {
	s := RunBasicJetStreamServer(t)
	defer s.Shutdown()
	nc, js := jsClientConnect(t, s)
	defer nc.Close()
	_, err := js.AddStream(&nats.StreamConfig{Name: "O", Subjects: []string{"foo"}})
	require_NoError(t, err)
	_, err = jsConsumerCreate(t, nc, "O", ConsumerConfig{
		Durable: "C", DeliverSubject: "deliver", AckPolicy: AckFlowControl,
		FlowControl: true, Heartbeat: time.Second, MaxAckPending: 3,
	}, false)
	require_NoError(t, err)
	mset, err := s.globalAccount().lookupStream("O")
	require_NoError(t, err)
	o := mset.lookupConsumer("C")
	require_NoError(t, o.setLeader(false, 0))
	sub, err := nc.SubscribeSync("deliver")
	require_NoError(t, err)
	require_NoError(t, nc.Flush())
	for range 3 {
		_, err = js.Publish("foo", nil)
		require_NoError(t, err)
	}

	o.mu.Lock()
	o.node = &resetDeliveryRaftNode{}
	o.leader.Store(true)
	o.maxpb, o.pblimit = 16, 16
	for range 3 {
		pmsg, dc, err := o.getNextMsg()
		if err != nil {
			o.mu.Unlock()
			t.Fatal(err)
		}
		o.deliverMsg("deliver", o.ackReply(pmsg.seq, o.dseq, dc, pmsg.ts, 0), pmsg, dc, LimitsPolicy)
	}
	proposal := o.phead
	o.phead, o.ptail = nil, nil
	o.mu.Unlock()
	defer func() {
		o.mu.Lock()
		o.node = nil
		o.leader.Store(false)
		o.resetPendingDeliveries()
		o.mu.Unlock()
	}()

	// Neither a data message nor a flow control request may escape before apply.
	_, err = sub.NextMsg(50 * time.Millisecond)
	require_Error(t, err, nats.ErrTimeout)
	for seq := uint64(1); proposal != nil; seq++ {
		require_NoError(t, s.getJetStream().applyConsumerMsgOp(o, proposal.data))
		msg, err := sub.NextMsg(time.Second)
		require_NoError(t, err)
		md, err := msg.Metadata()
		require_NoError(t, err)
		require_Equal(t, md.Sequence.Stream, seq)
		proposal = proposal.next
	}
	msg, err := sub.NextMsg(time.Second)
	require_NoError(t, err)
	require_Equal(t, msg.Header.Get("Status"), "100")
	require_True(t, msg.Reply != _EMPTY_)
}

func TestJetStreamDurableMirrorSourceConsumerMaintenance(t *testing.T) {
	const config = `
		listen: 127.0.0.1:-1
		server_name: %s
		jetstream: {store_dir: %q}
		cluster { name: %s, listen: 127.0.0.1:%d, routes: [%s] }
		system_account: SYS
		accounts {
			A {
				jetstream: enabled
				users: [{user: a, password: a}]
				exports: [
					{service: "$JS.API.CONSUMER.>"}
					{service: "$JS.FC.>"}
					{stream: "deliver"}
				]
			}
			B {
				jetstream: enabled
				users: [{user: b, password: b}]
				imports: [
					{service: {account: A, subject: "$JS.API.CONSUMER.>"}, to: "REMOTE.API.CONSUMER.>"}
					{service: {account: A, subject: "$JS.FC.>"}}
					{stream: {account: A, subject: "deliver"}}
				]
			}
			SYS {users: [{user: admin, password: admin}]}
		}
	`
	c := createJetStreamClusterWithTemplate(t, config, "MAINT", 3)
	defer c.shutdown()
	nc, js := jsClientConnect(t, c.randomServer(), nats.UserInfo("a", "a"))
	defer nc.Close()
	ncb, jsb := jsClientConnect(t, c.randomServer(), nats.UserInfo("b", "b"))
	defer ncb.Close()
	_, err := js.AddStream(&nats.StreamConfig{Name: "O", Subjects: []string{"kv.>"}, Replicas: 3})
	require_NoError(t, err)
	_, err = jsConsumerCreate(t, nc, "O", ConsumerConfig{
		Durable: "C", DeliverSubject: "deliver", AckPolicy: AckFlowControl,
		FlowControl: true, Heartbeat: time.Second, MaxAckPending: 1000, Replicas: 3,
	}, false)
	require_NoError(t, err)
	upstream := &StreamSource{
		Name: "O", External: &ExternalStream{ApiPrefix: "REMOTE.API"},
		Consumer: &StreamConsumerSource{Name: "C", DeliverSubject: "deliver"},
	}
	_, err = jsStreamCreate(t, ncb, &StreamConfig{Name: "M", Mirror: upstream, Replicas: 3, Storage: FileStorage})
	require_NoError(t, err)
	_, err = jsStreamCreate(t, ncb, &StreamConfig{Name: "S", Sources: []*StreamSource{upstream}, Replicas: 3, Storage: FileStorage})
	require_NoError(t, err)

	const total = 400
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		for i := 1; i <= total; i++ {
			msg := nats.NewMsg(fmt.Sprintf("kv.key.%d", i%5))
			msg.Header.Set(JSMsgId, fmt.Sprintf("id-%d", i))
			msg.Data = []byte(fmt.Sprintf("value-%d", i))
			// A publish may have been accepted before a disconnect. Reuse its
			// id when retrying and require the origin to deduplicate it.
			deadline := time.Now().Add(15 * time.Second)
			for {
				_, err := js.PublishMsg(msg)
				if err == nil {
					break
				}
				if time.Now().After(deadline) {
					done <- err
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
			if i == 100 {
				close(started)
			}
			time.Sleep(10 * time.Millisecond)
		}
		done <- nil
	}()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("writer stopped before maintenance: %v", err)
	}
	cl := c.consumerLeader("A", "O", "C")
	acc, err := cl.lookupAccount("A")
	require_NoError(t, err)
	mset, err := acc.lookupStream("O")
	require_NoError(t, err)
	require_NoError(t, mset.lookupConsumer("C").raftNode().StepDown())
	c.waitOnConsumerLeader("A", "O", "C")
	cl.Shutdown()
	c.restartServer(cl)
	c.waitOnConsumerLeader("A", "O", "C")
	require_NoError(t, <-done)
	ack, err := js.Publish("kv.key.0", []byte("value-400"), nats.MsgId("id-400"))
	require_NoError(t, err)
	require_True(t, ack.Duplicate)
	require_Equal(t, ack.Sequence, total)

	// Explicit resets exercise the same durable object after maintenance.
	_, err = nc.Request("$JS.API.CONSUMER.RESET.O.C", nil, 2*time.Second)
	require_NoError(t, err)
	checkFor(t, 15*time.Second, 100*time.Millisecond, func() error {
		for _, name := range []string{"M", "S"} {
			info, err := jsb.StreamInfo(name, &nats.StreamInfoRequest{DeletedDetails: true})
			if err != nil {
				return err
			}
			if info.State.Msgs != total || info.State.LastSeq != total || len(info.State.Deleted) != 0 {
				return fmt.Errorf("%s: %+v", name, info.State)
			}
		}
		return nil
	})
	info, err := js.StreamInfo("O")
	require_NoError(t, err)
	require_Equal(t, info.State.Msgs, total)
	for seq := uint64(1); seq <= total; seq++ {
		for _, name := range []string{"M", "S"} {
			msg, err := jsb.GetMsg(name, seq)
			require_NoError(t, err)
			require_Equal(t, string(msg.Data), fmt.Sprintf("value-%d", seq))
		}
	}
}
