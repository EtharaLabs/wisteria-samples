# Durable sourcing loss across consumer reset and leadership changes

## Root cause

The defect is a broken ordering boundary between consumer delivery and consumer reset. Delivery state from the old delivery numbering can cross a replicated reset, and the reset response can report delivery progress rather than the reset's starting point. Mirror/source setup trusts that reported progress as an upstream starting boundary. It can therefore permanently advance past messages that the origin still holds and that the downstream has never stored.

Flow control makes this particularly exposed in this deployment: the original `consumer.replicateDeliveries` explicitly excluded every consumer with `cfg.FlowControl`, including the durable `AckFlowControl` consumer used here. Such a consumer published data immediately after *proposing* its delivered-state update, without waiting for that update to commit. Moving leadership could consequently leave externally visible deliveries ahead of the consumer state recovered by the next leader. Flow control is byte-window regulation; it did not supply the missing consensus ordering.

There are two independently unsafe intervals around reset in the supplied production code:

1. `resetStartingSeqLocked` enqueues `resetSeqOp` and returns while waiting for quorum. It does not block `getNextMsg` or the delivery loop. The loop can select more origin messages, change `sseq` and pending accounting, and propose delivered updates using the **old** consumer delivery numbers *after* the reset proposal. Applying `resetSeqOp` resets the running numbers to `sseq = resetSeq`, `dseq = 1` and resets the consumer store. Subsequent old-numbered delivered updates then advance that store again. The running leader and the replicated store can disagree; a later leader restores the contaminated store state. Applying a reset locally before quorum would also be wrong: an uncommitted reset must not change the agreed delivery and acknowledgement positions.
2. After applying a reset, the code signals the delivery loop, releases the consumer lock, and calls `o.info()` to build the reset response. The nonreplicated path also signals and unlocks before its response is built. `info()` reads current consumer/store state. Delivery can resume before that read. Thus even a correctly applied reset can answer with `Delivered.Stream` beyond `ResetSeq-1`. That progress is not a promise that a downstream which is reconnecting has received those messages.

This is a reset/delivery consistency defect, not deletion or corruption of origin storage, message-id deduplication deleting valid origin sequences, or an acknowledgement-timeout tuning problem.

## Evidence in the tree and the loss mechanism

The following are the relevant production paths, including the behavior of the original tree:

| Path | Evidence and consequence |
| --- | --- |
| `server/consumer.go`, `replicateDeliveries`, `deliverMsg` | The original predicate was `o.isClustered() && o.cfg.AckPolicy != AckNone && !o.cfg.FlowControl`. A flow-controlled consumer bypassed the queue which waits for the delivered update to commit. |
| `server/consumer.go`, `resetStartingSeqLocked`, `getNextMsg`, `loopAndGatherMsgs` | Reset was proposed without a delivery barrier. Selection continued to mutate sequence and pending state before reset apply. |
| `server/jetstream_cluster.go`, `applyConsumerMsgOp` | Reset is a log operation. It resets local numbering and the consumer store on each replica; delivered operations following it update that store using the numbers encoded in those operations. Those updates are not renumbered by reset. |
| `server/consumer.go`, `infoWithSnapAndReply` | Consumer information takes delivered sequence information from the consumer store when it has state. The original reset response used this ordinary live information path. |
| `server/jetstream_cluster.go`, reset response; `server/consumer.go`, `processResetReq` | Both original response paths could read information after reset had already allowed delivery to resume. |
| `server/stream.go`, `setupMirrorConsumer` | Setup compares the response's `ConsumerInfo.Delivered.Stream` with the mirror's stored last sequence. It calls `skipMsgs` over the intervening range (or advances an empty store), then initializes its upstream position using that reported boundary. |
| `server/stream.go`, `setupSourceConsumer` | Setup advances `si.sseq` to the response's delivered stream position when that position is greater, then initializes delivery tracking. This can omit upstream messages without requiring a physical deletion in the origin. |
| `server/stream.go`, inbound mirror/source processing | Delivery numbers are used to distinguish missing transport deliveries from legitimate gaps in the origin. In particular, a mirror can call `skipMsgs` for a stream-sequence jump accompanied by a consecutive consumer delivery number. Those decisions require a coherent delivery-number history. |

A concrete explanation of a two-message gap is as follows. Suppose a mirror has stored through origin sequence 550. Recovery resets its durable consumer to start at 551. While the mirror's old subscription is being replaced, the consumer can still have interest from the source using the same delivery subject. The origin can deliver 551 and 552 during the reset/setup interval. In the original implementation these deliveries can cross the reset proposal, or can run between reset apply and the information read for the response. If the response consequently reports delivered stream sequence 552, mirror setup advances through 551 and 552 as skipped and begins from 553. The origin did not delete either message. The mirror's store now has skipped sequence positions which its detailed stream state reports as deleted.

The same incorrect boundary can advance a source's upstream checkpoint. A source assigns its own local stream sequences, so missing origin messages do not necessarily produce identical numeric holes in the source's local sequence space. Its contents, rather than just its latest local sequence, must be checked against the origin.

The steps from the reported maintenance to persistent loss are:

1. The consumer leader changes. The next leader resumes from replicated consumer state, while old deliveries and control replies may still be in queues or on connections. Previously, flow-controlled deliveries could be ahead of that state.
2. A downstream observes delivery/heartbeat disagreement or interruption and uses its existing retry/setup path. An operator need not explicitly request reset: durable sourcing setup sends a consumer reset request instead of creating another consumer. Stopping and restarting the former leader adds another interval with delayed delivery and state propagation.
3. The unfenced reset and its live-state response allow a boundary to include messages the reconnecting downstream has not stored. A stream using the same durable consumer can keep delivery interest active during the other's setup.
4. Setup advances the downstream's checkpoint over that range. A mirror records skipped positions; a source omits those upstream records. New messages continue normally because the new checkpoint is internally accepted.
5. Later retries resume from that checkpoint/acknowledgement state. They do not search below the high-water mark for content present at the origin. No protocol or storage error is required, so absence of an error log is expected. Reaching the latest sequence or reporting zero lag does not prove equality of contents.

Once ingestion has advanced beyond a bad checkpoint, a subsequent flow-control response can acknowledge a higher stream sequence cumulatively. AckFlowControl functions like AckAll and clears pending records through that sequence; it does not examine the downstream store for interior holes. That consolidates the incorrect progress rather than redelivering the omitted range. This policy has no AckWait timer that would independently rescue those records. Advancing this consumer's acknowledgement floor does not require deletion of the origin records in this deployment: the observed origin still holds them.

CPU load lengthens the intervals between proposal, commit/apply, queue draining, and construction/processing of the reset response. It makes the bad interleavings easier to hit. Ten milliseconds between publisher acknowledgements orders accepted origin writes; it does not synchronize those writes with consumer consensus or downstream setup. The reported origin counts and interior downstream holes fit the explicit `skipMsgs` mechanism, rather than origin retention deleting those messages.

Two observations against the original production source make these ordering failures concrete. The reset-selection regression returned `err=<nil>`, a nonnil message, and changed state while apply was blocked. A separate API-level probe created an active, single-server durable AckFlowControl consumer with 100 origin records and repeatedly reset it to sequence 1. In 1,000 resets, three responses reported progress beyond the reset boundary; one reported `reset_seq=1`, `delivered_stream=97`, `delivered_consumer=97`. A single server suffices to expose the response race; replicated reset and leadership changes add the other unsafe interval. These observations demonstrate the implementation faults, rather than purporting to reconstruct packet scheduling in the deployment's historical runs.

The added regression `TestJetStreamConsumerResetBlocksSelectionBeforeQuorum` holds the consumer lock across reset proposal and a call to `getNextMsg`. Apply cannot run while that lock is held, so any successful selection or sequence change is a deterministic violation of the reset boundary, independent of machine load. Separate regressions check that an active consumer's reset responses retain the reset boundary, that data and flow-control requests wait for the matching committed delivery operations, and that a mirror and a source sharing a cross-account durable consumer retain every payload through the maintenance sequence.

## Other behavior in the same window

### Ordinary redelivery

A redelivery concerns an origin sequence that was already selected. Its delivery attempt count and consumer delivery number differ from the first attempt. This is not a new origin record, and it does not itself mean that the origin deleted a sequence.

The mirror and source inbound paths explicitly recognize attempt counts greater than one. They also compare consumer delivery progress and heartbeats to decide when setup must be retried. Redelivery or discarded deliveries can therefore expose a disagreement and lead to a reset; they are possible triggers for the defective path. They do not justify treating an existing but unstored origin record as deleted. The loss occurs when the reset/delivery ordering and reported boundary are wrong, not simply because an attempt is a redelivery.

The repair preserves these existing redelivery rules. Removing the `dc > 1` checks would not repair old-numbered updates after a reset or a reset response that tells setup to skip messages. It could also violate the existing sourcing assumptions about replay and ordering.

### Ordinary duplicate suppression

There are two different duplicate checks. At ingress, a repeated publish with the same `Nats-Msg-Id` is deduplicated according to the origin's existing duplicate-window semantics and acknowledges the existing sequence. It does not remove an already accepted unique origin message to create a new hole. The origin in the incident still contains the missing records, which rules out ingress deduplication as their disappearance mechanism.

At downstream ingestion, previously seen upstream sequences can be ignored while delivery accounting advances. Source message-id deduplication can also report an ordinary duplicate without logging an error. These are expected when recovery revisits records already stored. A mirror deliberately does not independently deduplicate origin records by message id: it must preserve the origin's sequence history, including distinct accepted origin records with reused ids outside the origin's deduplication window.

Suppressing an actual repeat is not what authorizes skipping never-stored origin records in this incident. The repair leaves origin message-id deduplication and downstream duplicate handling intact; neither globally disabling deduplication nor forcing all repeats into downstream storage is a solution.

### Ordinary acknowledgement lag

For `AckFlowControl`, downstream flow-control responses carry the last processed consumer and stream sequences. Replicated downstreams pass the flow-control response through their own replication path before replying. The consumer's acknowledgement floor can therefore lag its delivery position normally. An empty reset request chooses `asflr + 1`, revisiting unacknowledged records rather than assuming they were stored everywhere.

A lagging acknowledgement floor generally increases replay; it is not evidence that the origin lost data or that unacknowledged interior records may be skipped. It can widen a reset and reveal the ordering race, but lag alone does not cause the loss. This acknowledgement policy has no ordinary AckWait-based redelivery timeout to tune into a solution: configuration requires AckWait to be zero for this policy.

There is, however, a separate reset-ordering hazard involving an already received flow-control response: validating its reply token and then unlocking before processing its acknowledgement lets a reset intervene. An old response must not acknowledge a new delivery numbering. The repair fences that acknowledgement by reset generation. This addresses stale protocol work, not normal acknowledgement latency.

## Repair design

The repair is in `server/consumer.go` and `server/jetstream_cluster.go`. Existing names, signatures, and fields remain; the consumer gains reset-barrier and generation fields and a few helpers. It does not delete or recreate streams or consumers, rewrite stored downstream messages, or disable flow control.

1. **Wait for committed delivery state for replicated consumers that use acknowledgements, including flow-controlled ones.** Flow control no longer exempts an acknowledged delivery from the existing replication queue. A former leader cannot expose a first delivery whose sequence accounting is merely an uncommitted proposal. Unreplicated consumers and the existing AckNone delivery behavior keep their immediate-delivery behavior.
2. **Order control traffic behind the data it describes.** A flow-control request is deferred while data remains in the replication queue; the last matching delivery apply rechecks the flow-control window. Heartbeats are suppressed while those deliveries are pending or reset is in flight, so they cannot advertise progress ahead of data or provoke a reset based on unsent deliveries. Flow control remains active, including byte accounting, window ramp-up, pending-message limits, replies, and end-of-stream acknowledgement requests. Removing the flow-control exception alone would allow a control request to overtake queued data and would not preserve the protocol's meaning.
3. **Block selection from reset proposal through apply.** The leader records outstanding resets before proposing them. Both external next-message processing and `getNextMsg` refuse work while this barrier is set. `getNextMsg` returns an error before reading, dequeuing redeliveries, or changing sequence/pending state. The delivered-state update entry point also obeys the barrier, so working/progress acknowledgements cannot enqueue old-numbered delivered updates without going through selection. Existing queued unsent deliveries are discarded as delivery attempts, not removed from stream storage; reset will make those origin records eligible again. Multiple outstanding reset proposals keep the barrier until they have applied. Leadership teardown clears local outstanding work and advances the generation, preventing a failed proposal from leaving a later leader permanently blocked.
4. **Invalidate already selected work.** Replay and rate limiting can temporarily release the lock between selection and delivery. A generation captured at selection is checked again before publishing or proposing the delivered update. A reset or leadership transition invalidates that selection even if the reset has finished by the time the lock is reacquired. The gather loop also refuses to continue using a retired leadership quit channel, and the delivery function itself checks the reset barrier before advancing state. Pending-message accounting is recalculated after discarding such a selection. Checking only the public next-message endpoint, or only a boolean at the top of the gather loop, would miss these paths.
5. **Reset the local protocol state with the sequence state on every replica.** Applying reset clears pending/redelivery state as before, cancels the old pending timer and unsent delivery queue, resets the flow-control byte/token accounting, and starts delivery numbering at one for the chosen origin sequence. The consumer store is reset through the same replicated operation. Old flow-control reply subjects no longer release or acknowledge the new window. A generation check also closes the unlock interval between token validation and acknowledgement processing. The normal upper-bound check on acknowledgement stream sequence now applies to flow-controlled consumers as well; their deliveries no longer need the old exception for unreplicated progress.
6. **Release a queued message only for its matching committed update.** The pending-delivery map is keyed by origin sequence, but a later attempt for that sequence can replace the queued attempt. Apply checks its consumer delivery number and attempt count before releasing it, and does not publish on a store-update error. Matching only the origin sequence could release a different attempt before its own state was committed.
7. **Return the reset's boundary, not live delivery progress.** All reset response paths, including internal sourcing responses, use `resetInfo(resetSeq)`. Delivered consumer sequence and acknowledgement consumer floor describe the reset's zero-delivery state; their stream positions are `resetSeq-1`. Pending information is calculated from that starting sequence without changing the running consumer's position. Delivery may resume immediately; it cannot move the response boundary. Ordinary consumer-information requests still report live state. Fencing proposals alone would leave the response-after-resumption race intact, including on a single-server consumer.

Together, the barrier prevents stale delivered updates from being ordered after reset, the generation checks prevent already-selected and already-validated work from crossing it, the replicated store preserves the reset numbering for future leaders, and the response boundary prevents setup from turning legitimate origin records into downstream skips. Fixing just one of these boundaries leaves another way to violate the same invariant.

This is a prevention repair. It does not claim to fill historical gaps already recorded in a downstream store. Appending later messages cannot retroactively restore a previously skipped interior sequence, and this change does not rewrite existing stored data.

## Why operational shortcuts do not repair the defect

- **Restarting servers:** Restart loads stream and consumer state; it does not change the faulty reset/delivery ordering in the executable. Previously recorded mirror skips and advanced source checkpoints survive. The restart itself may exercise the race again. A quiet restart might temporarily conceal the symptom, not remove its cause.
- **Purging, truncating, or re-reading a downstream:** Purge and truncation remove already stored data and violate the preservation requirement. Reading stored data changes neither the consumer protocol nor the downstream checkpoint. A replay through the normal setup path starts from its accepted boundary, and old upstream sequences below the downstream high-water mark are normally treated as already seen; that does not repair interior holes. Rebuilding an empty destination from the origin might recover content in a favorable quiet run, but it discards the existing downstream history and still runs the same race. It is not a source repair.
- **Deleting and recreating the consumer:** This destroys the durable object's identity/state and violates the requirement to preserve it. The new consumer still runs the same unfenced delivery/reset implementation. Recreation may reset counters or replay data temporarily but cannot make later leadership changes and resets safe.
- **Deleting and recreating the mirror:** This discards stored mirror data and its identity. Rebuilding may copy missing data again, but the same setup/reset response race remains and can create new skips.
- **Deleting and recreating the source:** This likewise discards stored source data/state and its identity. Its replacement still trusts the same unsafe consumer setup boundary. It is not a durable prevention mechanism.
- **Turning off flow control on this consumer:** `AckFlowControl` requires flow control, and existing consumer validation rejects changing the flow-control setting in place. Removing it would break the acknowledgement protocol this durable sourcing configuration uses, besides violating the explicit requirement to retain flow control. Changing policy or replacing the consumer is not an equivalent configuration. Even for a different acknowledgement policy, disabling flow control would not fix selection during an asynchronous reset or construction of a reset response from later live progress. The repair keeps the protocol and fixes its ordering.

## Validation

All commands use the local Go toolchain and cached modules with `GOPROXY=off GOSUMDB=off`. Existing test files are preserved byte-for-byte; added regression coverage supplements the production repair.

- `go build ./...`: passed on the final production source.
- `go vet ./server`: passed on the final production source.
- `go test ./server -run '^TestJetStreamDurableMirrorSourceConsumerMaintenance$' -count=5 -timeout=5m -v`: all five repetitions passed. Each run keeps the same consumer, mirror, and source, publishes 400 records with ten-millisecond pauses, steps down the consumer leader, restarts its former leader, resets again, checks every payload and detailed downstream deletion state, and explicitly verifies that another publish with the final message id is suppressed.
- The API-level reset-response probe reported 3/1,000 bad boundaries on the original source and 0/1,000 on the repair.
- The reset-selection regression fails on the original source and passes on the repair. Its repaired form additionally checks stored delivery numbering on all replicas and continued numbering after another leadership change.

The original mirror/source/flow-control/consumer-reset selection passed in full before the final additional guard on progress updates (511.624 seconds). The final expanded selection includes names containing `Sourcing` and the acknowledgement-policy/metadata cases, in addition to the original selection:

```sh
go test ./server -run '(Mirror|Sourc|FlowControl|Consumer.*Reset|Reset.*Consumer|DurableProbeShortCircuitsBackoff|ClusterAckAllAfterConsumerFilterUpdate|SetStaticConsumerMetadata)' -count=1 -timeout=30m -v
```

On the final tree, that expanded run completed in 533.439 seconds: 173 top-level tests passed; two tests retain their pre-existing in-test skips; two cases failed once. The failures were `TestJetStreamFastBatchPublishFlowControlOnLeaderChangeAfterFailedCommitProposal` reporting "batches map is nil" after a stream leadership transition, and `TestJetStreamClusterMessageTTLWhenMirroring/TTLEnabled` reporting "no responders available for request" on its first pull. Both had passed the preceding full selection. The batch test creates no consumer. Neither failure is evidence of missing downstream origin records. The unchanged full flow-control group plus the TTL mirror case was then rerun sequentially:

```sh
go test ./server -run '(FlowControl|^TestJetStreamClusterMessageTTLWhenMirroring$)' -count=1 -timeout=5m -v
```

That rerun passed all 13 top-level tests in 17.104 seconds, including both cases above. Across these final-source runs, all 175 active top-level tests in the expanded selection passed; the two original in-test skips remain unchanged. The full expanded command was not a single uninterrupted green run, and its two transient failures are disclosed here rather than hidden. No existing test expectations, timeouts, or skips were edited.

An earlier validation attempt also encountered a route-port bind collision when two test binaries used the same fixed port range concurrently. Subsequent test binaries were run sequentially.


Final logs are `/app/final-tests.log`, `/app/flow-control-ttl-tests.log`, `/app/maintenance-repeat.log`, `/app/build.log`, and `/app/vet.log`. Original-test SHA-256 verification is recorded in `/app/test-integrity.log`. Existing function signatures and consumer fields were also compared with the saved original production files and retained unchanged.
