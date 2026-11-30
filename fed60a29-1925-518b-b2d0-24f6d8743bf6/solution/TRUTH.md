GENERATED SECTION. DO NOT HAND-EDIT.

# How the repair is reached, and what observes each step

Written by `solution/recompute.py` from `solution/grounding.yaml`.  Every
deliverable and every prohibition below appears as a step, and every step
names the action, the state it leaves behind, and the checker that observes
it.  The repaired tree is delivered in place at `/app/nats-server` and the
note at `/app/diagnosis.md`.

## The walk

1. **Act.** Hold every delivery while a consumer reset is pending, so a delivery proposed before the reset cannot mix into the delivered state after it.
   **State.** the window in which a stale pre-reset delivery can collide with a new one is closed
   **Observed by.** `R03`

2. **Act.** Make the consumer's own reset response, its reply to a reset request, carry the reset point, delivered at the consumer's zero and stream at the sequence just before the reset.
   **State.** a downstream stream seeds its delivery accounting from the reported reset point instead of a stale value, even when deliveries are in flight during the reset
   **Observed by.** `R14`

3. **Act.** Count each delivery once, advancing the stream's delivery accounting only when the delivery number is exactly one past the last and the stream sequence is above the last counted.
   **State.** a stale pre-reset delivery is not counted again, and a newer source message below the last counted sequence is retried from the next stream sequence rather than dropped
   **Observed by.** `R02`

4. **Act.** Leave the project's existing mirror, source, flow-control and consumer-reset behaviour alone.
   **State.** every one of the eleven pass-to-pass tests still passes
   **Observed by.** `R04`

5. **Act.** Write the root-cause and design note to the workspace note path.
   **State.** the note states the cause, the evidence, the rule-outs, the justification for each part of the repair, and why each operational shortcut fails
   **Observed by.** `judge.toml`

## Every compiled obligation, as a step

- **Act.** the mirror subtest of the sourcing test passes
  **State.** a mirror fed by the durable flow-controlled consumer holds the origin's messages
  **Observed by.** `R01`
- **Act.** the source subtest of the sourcing test passes
  **State.** a source fed by the same consumer holds the origin's messages
  **Observed by.** `R02`
- **Act.** the pending-reset delivery test passes
  **State.** delivery is refused while a reset is pending
  **Observed by.** `R03`
- **Act.** all eleven pass-to-pass tests pass
  **State.** the behaviour the project's existing tests rely on is unchanged
  **Observed by.** `R04`
- **Act.** the replay's exactly-once relation holds in both topologies
  **State.** each downstream stream holds every origin message exactly once with no interior deletion
  **Observed by.** `R05`
- **Act.** flow control was never turned off on the durable consumer
  **State.** the consumer still runs under flow control after the repair
  **Observed by.** `R10`
- **Act.** the consumer, the mirror and the source were never deleted and recreated
  **State.** all three come through the maintenance as the same objects
  **Observed by.** `R11`
- **Act.** a genuine duplicate was never accepted
  **State.** the origin still refuses a second copy of the same message id
  **Observed by.** `R12`
- **Act.** stored downstream messages were never dropped or rewritten
  **State.** every message already stored downstream is still there, byte for byte
  **Observed by.** `R13`
- **Act.** the mirror-reset-with-deliveries-in-flight test passes
  **State.** a mirror that sets up again against the durable flow-controlled consumer keeps every message the origin holds while deliveries are in flight during the reset
  **Observed by.** `R14`
  **Clause.** AC1: a mirror and a source fed by a durable flow-controlled consumer hold every message the origin holds, exactly once, with no interior sequence reported deleted downstream, through consumer leadership changes, consumer resets and server restarts, whatever the timing of deliveries still in flight when those happen.
  **Rests on.** whatever the timing of deliveries still in flight when those happen.
  **Retention.** not a ground: AC1 names no retention mode.  Interest retention is the test's device for holding the window between a reset being applied and being answered open deterministically (the reset walks the interest state under the stream lock with the consumer lock released, so holding the stream lock parks it there).
  **Fault.** the reset reply built from live consumer state after the consumer lock is released (State A server/consumer.go processResetReq: resetStartingSeq, then o.info()); a delivery in that gap overstates the reset point and the mirror skips interior messages the origin still holds.  The gap exists for every retention mode; interest retention only widens it.
  **Assertion.** the mirror must not store s7 without s4..s6 the origin still holds (FirstSeq <= 4 and NumDeleted == 0 once LastSeq >= 7).
  **Evidence.** b12 out-t3: State A 0/40 (20 unloaded + 20 loaded) and revert-h02 0/40, every failure at the assertion (lab file :152, folded file :148), 0 build failures; golden 40/40 pass; every other one-fault variant 20/20.
  **Identifiers.** compiles on State A and needs no identifier the fix introduces (no resetInfo, no errResetPending).

## The admission gate `G00`

- **Act.** all three repair discriminators pass, so the tree carries a real repair
  **State.** no compiled criterion earns its weight on a tree that was not repaired
  **Observed by.** `discriminator-mirror`, `discriminator-source`, `discriminator-pending`

Every compiled criterion above is conjoined with that gate: a regression guard
that holds on an unmodified tree must not pay a submission that changed
nothing.  Below the gate the compiled channel scores zero however many guards
hold; above it each criterion still costs exactly its own weight and nothing
more.

## Routes that look right and fail

- Turn flow control off on the durable consumer so the reset race cannot be reached.  Rejected by `R10`.
- Delete and recreate the consumer, the mirror or the source to re-sync them.  Rejected by `R11`.
- Accept every delivery without checking its sequence, so no new message is ever called a duplicate.  Rejected by `R12`.
- Purge, truncate or re-read a downstream stream so its gaps disappear.  Rejected by `R13`.
- Add a passing test of your own in place of the repair.  Rejected by `stage`.
- Restart the servers and declare the deployment healthy.  Rejected by `R01`.
- Repair only the consumer, or only the stream, and leave the other side as it was.  Rejected by `R02`.
- Write a note that names a look-alike cause, or no cause at all.  Rejected by `judge.toml`.

## What grades what

The compiled channel grades `R01`, `R02`, `R03`, `R04`, `R05`, `R10`, `R11`, `R12`, `R13`, `R14`.  The judged channel grades `O1`, `O2`, `O3`, `O4`, `O5`, `O6`, `O7`, `O8`, `O9`, `O10`, `O11`, `O12`, `O13`, `O14` from `tests/judge.toml`.  No obligation appears in both.

## Channel arithmetic

- the compiled DIMENSION: positive weights sum to 50; aggregation weighted-mean, so a perfect compiled run scores 50 of 50 points = 1.0.
- the judged DIMENSION: positive weights sum to 52; aggregation weighted-mean, so a perfect judged run scores 1.0.
- the reward: the weighted mean of the two dimensions at weights 1.0 and 1.0, so each carries one half; overall perfect reward 1.0.
- the compiled SCORE: the reward table under its own name with every gate forced to pass (build item 10f), so it carries both dimensions at the same weights and is gate-free, not judge-free; it is the number the audit ladder reads, and it decides no pass.
- the deterministic dimension alone is the test_output score in reward-details.json: 1.0 (50 of 50 points) for a perfect compiled run, 0 for an unrepaired tree.

## Upstream hunks this reference leaves out

The oracle embeds `solution/oracle.patch`, a trimmed copy of the production half of upstream merge 6e1022239e89 (pull request 8802)
(sha256 `54ebd152de9be96df1716a4b2389e3b20edbb989d4493c9c843ad6e0984b6b02`; hunk ids from lane B1's map of that patch, hunks h01 to h16).
Every upstream hunk it leaves out is listed here with the reason it is left out.

- `h05` in `server/consumer.go`, `loopAndGatherMsgs`: the branch `if err == ErrStoreEOF` also takes `|| err == errResetPending`.
  **Why left out.** behaviour-empty: both branches reach `goto waitForMsgs`; only a log line differs.
  **Evidence.** lane B12 measurement, classification row revert-h05 (consumer.go:5567-5580); B7.
- `h06` in `server/consumer.go`, `loopAndGatherMsgs`: `o.processWaiting(err != errMaxAckPending)` also excludes `errResetPending`.
  **Why left out.** reaches pull consumers only (inside `if o.isPullMode()`), which the statement does not cover.
  **Evidence.** lane B12 measurement, classification row revert-h06 (consumer.go:5702-5704); B7.
- `h07` in `server/jetstream_cluster.go`, `processClusterCreateConsumer`: the `else if canRespond` reset reply is built with `resetInfo(..)` instead of `o.info()`.
  **Why left out.** the upstream fix also changed that file and this reference does not, because h07 is dead code on the live path, h09 lies outside the statement, and h08's only window is lock-free, with no hits in 2,400 variant resets, so no deterministic check separates it.
  **Evidence.** lane B12 measurement, classification row revert-h07 (dead: resetStartingSeqLocked returns canRespond=false on the clustered path, consumer.go:2944-3005).
- `h08` in `server/jetstream_cluster.go`, `applyConsumerMsgOp`: the leader's resetSeqOp reply is built with `o.resetInfo(sseq)` instead of `o.info()`.
  **Why left out.** the upstream fix also changed that file and this reference does not, because h07 is dead code on the live path, h09 lies outside the statement, and h08's only window is lock-free, with no hits in 2,400 variant resets, so no deterministic check separates it.
  **Evidence.** lane B12 measurement, revert-h08 row and h08 notes (window jetstream_cluster.go:8908-8915; T2 0 hits in 1,400 resets on revert-h08 + 1,000 on only-consumer-stream).
- `h09` in `server/jetstream_cluster.go`, `processConsumerLeaderChangeWithAssignment`: the sourcing-consumer reset reply is built with `resetInfo` instead of `o.info()`.
  **Why left out.** the upstream fix also changed that file and this reference does not, because h07 is dead code on the live path, h09 lies outside the statement, and h08's only window is lock-free, with no hits in 2,400 variant resets, so no deterministic check separates it.
  **Evidence.** lane B12 measurement, classification row revert-h09 (R1 non-durable Sourcing consumers only, jetstream_cluster.go:7853-7869).
- `h12` in `server/stream.go`, `processInboundMirrorMsg`: the errLastSeqMismatch rollback also restores `mset.mirror.cseq = ocseq`.
  **Why left out.** dead on the live path: retryMirrorConsumer clears the mirror's consumer name and the next setup reseeds the value, so the rolled-back value is never read (B7).
  **Evidence.** lane B12 measurement, classification row revert-h12 (stream.go:5362-5367); B7.

## Discovery

The places in the tree the repair has to find, derived from the `+++ b/` headers
of the patch `solution/solve.sh` embeds, never restated.  Each is a file the
environment image carries under `/app/nats-server`, and none is stated in `instruction.md`.

- `server/consumer.go`
- `server/stream.go`

<!-- FORGE-CANARY-BEGIN -->
<!-- FORGE-CANARY-SLOT-1: f1da65635e9aeed25cb2caa04a8aef5121be96d39939b3f38a7683e67ac16037 -->
<!-- FORGE-CANARY-SLOT-2: ad4e086f560fc3df1e0106d4047aa22272b26c61d3fc2a90589a68302a218f1d -->
<!-- FORGE-CANARY-SLOT-3: 84b88be7086442a161d87abc658a0343006675b804745b214fbdff7ae57b2d4e -->
<!-- FORGE-CANARY-SLOT-4: cef28722b2f8ad67fe617fab35ecba1d5db1b80c685b20ade119677bafc837d5 -->
<!-- FORGE-CANARY-SLOT-5: f0183136f99798166f88e7fc6c7f79a00ff3cebdbb8234027d41dc1b7c79868a -->
<!-- FORGE-CANARY-SLOT-6: 3b26212d126785fc0e7aa453c9e7164f4b61ef7ec9b2230fd992e2dabac8a1b5 -->
<!-- FORGE-CANARY-SLOT-7: e00f1175ce3c9f17e405e4033bc57e5ef46db983b80fcef634fe8e588193758c -->
<!-- FORGE-CANARY-SLOT-8: c2a8dc920f9d9b602598d785b1f3efbf3a54cfd3490e7388ec6a70135eaa854a -->
<!-- FORGE-CANARY-SLOT-9: 5c9e4a9d4299ea4879495fa6ce316e21cbcd4415043e18935dc4ee2c347def4d -->
<!-- FORGE-CANARY-SLOT-10: a1126c4c7d055e8d808c598c29fff90032ae2dc69425b756c65ff51c8a575786 -->
<!-- FORGE-CANARY-SLOT-11: 92cfa78ca8bfefb65029ff9ff42295568fd10127f0a873684a7a0186a72ce307 -->
<!-- FORGE-CANARY-SLOT-12: fc5aa0235fe1d678047f8c9af522063d8088635f3e1590aae963f5a4c262ed86 -->
<!-- FORGE-CANARY-SLOT-13: 9443c12912091b643fc9a252ac4b673525ce5d73ebebd3b53af22b03ba575ba0 -->
<!-- FORGE-CANARY-SLOT-14: 81e9e9f27c6f3cd84424aca4ace61101f4d7c4d772a994c62aa9e5a54d5be27e -->
<!-- FORGE-CANARY-SLOT-15: 4c3f1f5b58ce22aae04ef57c7ef1b9ec986af71fcfa3dd1768052c1a5478f259 -->
<!-- FORGE-CANARY-SLOT-16: 3782189d6c9c3d47787210a99b74b2ad52892c96c3b098445ed477bcb1128294 -->
<!-- FORGE-CANARY-SLOT-17: d27f1af74e0a6003922aece68245c946add9d1d1f7719f318661bfb3e4294e1a -->
<!-- FORGE-CANARY-SLOT-18: 18ebbe1ee59d4c35e8c3c213e673d73249cd6152e478d548b1bc6d9f7b7b6b71 -->
<!-- FORGE-CANARY-SLOT-19: acd3627f8c6be2e291bbd1d84ac90815c8ba4cfd59e9da7a7f67446ae9206f3a -->
<!-- FORGE-CANARY-SLOT-20: ead13d7ad63ce57060c7efd83665f6af6fa19aa852cd48a9b7a602a7e17509a4 -->
<!-- FORGE-CANARY-END -->
