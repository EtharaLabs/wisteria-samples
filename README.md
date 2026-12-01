<p align="center"><img src="images/hero.svg" alt="wisteria" width="720"></p>

# wisteria: samples

<p align="center"><b>The wisteria samples lane: 5 of 5 Harbor task bundles.</b></p>

<p align="center"><a href="#task-overview"><img src="https://img.shields.io/badge/bundles-5_of_5-845EF7" alt="bundles: 5 of 5"></a> <a href="#task-overview"><img src="https://img.shields.io/badge/sealed-5-845EF7" alt="sealed: 5"></a> <a href="#task-overview"><img src="https://img.shields.io/badge/measured-3_of_5%2C_3_unattested-845EF7" alt="measured: 3 of 5, 3 unattested"></a></p>

<p align="center"><sub><a href="#research-paper">Research paper</a> | <a href="#research-problem-statement">Research problem statement</a> | <a href="#research-experimentation-design">Research experimentation design</a> | <a href="#task-overview">Task overview</a> | <a href="#harbor-format-walkthrough">Harbor format walkthrough</a> | <a href="#contact">Contact</a></sub></p>

## Research paper

_Not yet written._

## Research problem statement

_Not yet written._

## Research experimentation design

_Not yet written._

## Task overview

The public sample of this corpus: at most 5 Harbor task bundles, anchors first, then in seal order.

Each bundle is one Harbor task in a directory named by its content-derived uuid5, so the name doubles as an integrity check. This page is rendered from the resident bundles on every reconcile; a value a bundle does not carry reads `absent`, and the page never fills one in.

| Property | Value |
| --- | --- |
| Bundles | 5 of 5 |
| Sealed | 5 of 5 |
| Registrations | sample (4), unregistered (1) |
| Audit verdicts | clean (1), none (4) |
| Harbor schema | 1.4 (5) |

Pass rates are measured by the trials recorded in each bundle, not by a signed pilot, and no tier is claimed.

A model marked unattested counts trials the bundle held when it was sealed, and no execution attestation binds them.

| Bundle | Model | Trials | Successes | pass@1 | pass@5 |
| --- | --- | --- | --- | --- | --- |
| fed60a29-1925-518b-b2d0-24f6d8743bf6 | gpt-6.1-sol (unattested) | 1 | 0 | 0.00 | - |
| b4321f39-1196-5335-9087-ad4c9a0fba23 | not yet measured | - | - | - | - |
| e76c575e-bb1a-5f7d-ba7d-a2497cae31e1 | not yet measured | - | - | - | - |
| b92bdb46-a85f-5e34-8eed-a7c2af84a58d | gpt-6.1-sol (unattested) | 1 | 0 | 0.00 | - |
| a2b8e246-b32e-5f3d-974d-70321605e46f | gpt-6.1-sol (unattested) | 1 | 0 | 0.00 | - |

```mermaid
%%{init: {"theme":"base","themeVariables":{"primaryColor":"#131a33","primaryTextColor":"#e8ecff","primaryBorderColor":"#845EF7","lineColor":"#22d3ee","fontFamily":"monospace"}}}%%
xychart-beta
    x-axis ["gpt-6.1-sol (unattested)"]
    y-axis "pass@1" 0 --> 1
    bar [0.00]
```

```mermaid
%%{init: {"theme":"base","themeVariables":{"primaryColor":"#131a33","primaryTextColor":"#e8ecff","primaryBorderColor":"#845EF7","lineColor":"#22d3ee","fontFamily":"monospace"}}}%%
xychart-beta
    x-axis ["go", "test-generation", "backward-compatibility", "bug-fix", "c", "cache-eviction", "consensus", "consumer-reset", "crash-recovery", "flatpak"]
    y-axis 0 --> 2
    bar [2, 2, 1, 1, 1, 1, 1, 1, 1, 1]
```

The verdict is the audit outcome recorded at the sealed digest, and `none` means no verdict has landed for that digest yet. Only an authoring run removes a bundle from this lane, so removal waits for the next one.

| uuid | Verdict | Sealed digest | Stream |
| --- | --- | --- | --- |
| fed60a29-1925-518b-b2d0-24f6d8743bf6 | none | `ca8b6800ec1ee8329f3a09632113764d092161e967c8a0cb07c55ca779be4890` | forge-dinesh-kumar-ethara-ai-20261102t060655z-fce8c8 |
| b4321f39-1196-5335-9087-ad4c9a0fba23 | clean | `27d22c615ffa01c09219f4b480ba5619ad7f3a660ce4dae82a7084b59a705e09` | forge-dinesh-kumar-ethara-ai-20261110t180133z-a51dc4 |
| e76c575e-bb1a-5f7d-ba7d-a2497cae31e1 | none | `adf6eba4501e2af873512161e1bdc5f8723d09959f574786b798598b16ee56e1` | forge-dinesh-kumar-ethara-ai-20261110t180133z-a51dc4 |
| b92bdb46-a85f-5e34-8eed-a7c2af84a58d | none | `0fb92f59044de4193060d0509fceb8ff9770bb7885b1e2522a22fc2b1104d318` | forge-dinesh-kumar-ethara-ai-20261110t180133z-a51dc4 |
| a2b8e246-b32e-5f3d-974d-70321605e46f | none | `8f82926a917f428ca0c1402ddc651c384a865cf68cb7c5d11e7a7f06e5801773` | forge-dineshkumar-ethara-20261130t074931z-5022df |

| Keyword | Bundles |
| --- | --- |
| go | 2 |
| test-generation | 2 |
| backward-compatibility | 1 |
| bug-fix | 1 |
| c | 1 |
| cache-eviction | 1 |
| consensus | 1 |
| consumer-reset | 1 |
| crash-recovery | 1 |
| flatpak | 1 |
| flow-control | 1 |
| font-cache | 1 |
| fontconfig | 1 |
| jetstream | 1 |
| kubernetes | 1 |
| leader-election | 1 |
| mirror | 1 |
| nats | 1 |
| nats-server | 1 |
| openraft | 1 |
| opentelemetry-collector | 1 |
| race-detector | 1 |
| radix-tree | 1 |
| raft | 1 |
| rewardkit | 1 |
| root-cause | 1 |
| rust | 1 |
| source | 1 |

| Bundle | Task | Keywords | Registration | Sealed at |
| --- | --- | --- | --- | --- |
| [`fed60a29-1925-518b-b2d0-24f6d8743bf6`](fed60a29-1925-518b-b2d0-24f6d8743bf6/) | `wisteria/nats-sourcing-stale-delivery` | consumer-reset, flow-control, jetstream, mirror, nats, source | unregistered | 2026-11-29T19:07:45Z |
| [`b4321f39-1196-5335-9087-ad4c9a0fba23`](b4321f39-1196-5335-9087-ad4c9a0fba23/) | `ethara/b4321f39-1196-5335-9087-ad4c9a0fba23` | go, nats-server, race-detector, radix-tree, test-generation | sample | 2026-11-30T18:21:57Z |
| [`e76c575e-bb1a-5f7d-ba7d-a2497cae31e1`](e76c575e-bb1a-5f7d-ba7d-a2497cae31e1/) | `ethara/e76c575e-bb1a-5f7d-ba7d-a2497cae31e1` | bug-fix, consensus, crash-recovery, leader-election, openraft, raft, rust | sample | 2026-12-01T04:49:16Z |
| [`b92bdb46-a85f-5e34-8eed-a7c2af84a58d`](b92bdb46-a85f-5e34-8eed-a7c2af84a58d/) | `wisteria/fontconfig-older-cache-562` | backward-compatibility, c, flatpak, font-cache, fontconfig, root-cause | sample | 2026-12-01T07:46:14Z |
| [`a2b8e246-b32e-5f3d-974d-70321605e46f`](a2b8e246-b32e-5f3d-974d-70321605e46f/) | `wisteria/k8sattributes-replaced-uid-eviction-testgen` | cache-eviction, go, kubernetes, opentelemetry-collector, rewardkit, test-generation | sample | 2026-12-01T20:32:24Z |

## Harbor format walkthrough

| Entry | Role |
| --- | --- |
| `task.toml` | runner manifest |
| `instruction.md` | objective the agent reads |
| `environment/` | agent sandbox image |
| `tests/` | verifier, hidden from the agent |
| `solution/` | private oracle |
| `solution/trials/` | recorded trial outputs, hidden from the solver |

```mermaid
%%{init: {"theme":"base","themeVariables":{"primaryColor":"#131a33","primaryTextColor":"#e8ecff","primaryBorderColor":"#845EF7","lineColor":"#22d3ee","fontFamily":"monospace"}}}%%
flowchart LR
    bundle["&lt;uuid&gt;/"]
    bundle --> n0["task.toml<br/>runner manifest"]
    bundle --> n1["instruction.md<br/>objective the agent reads"]
    bundle --> n2["environment/<br/>agent sandbox image"]
    bundle --> n3["tests/<br/>verifier, hidden from the agent"]
    bundle --> n4["solution/<br/>private oracle"]
```

1. `task.toml` declares the schema, the metadata, the agent, and the environment.
2. `instruction.md` is what the agent reads.
3. `environment/` builds the sandbox the agent works in.
4. `tests/` grades the result.
5. `solution/` is the private oracle.
6. Run one bundle with Harbor against its directory: `harbor run -p <bundle> -a <agent> -e docker`.

Each bundle directory is a complete Harbor task: `task.toml` is the runner manifest, `instruction.md` the objective, `environment/` the sandbox image, and `tests/` the verifier. Point a Harbor runner at one bundle directory to reproduce it; `solution/` stays private.

## Contact

[research@ethara.ai](mailto:research@ethara.ai)

Copyright (c) 2026 Green Rider Technology LLP (Ethara AI). All rights reserved.
