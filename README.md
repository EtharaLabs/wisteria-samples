<p align="center"><img src="images/hero.svg" alt="wisteria" width="720"></p>

# wisteria: samples

<p align="center"><b>The wisteria samples lane: 4 of 5 Harbor task bundles.</b></p>

<p align="center"><a href="#task-overview"><img src="https://img.shields.io/badge/bundles-4_of_5-845EF7" alt="bundles: 4 of 5"></a> <a href="#task-overview"><img src="https://img.shields.io/badge/sealed-4-845EF7" alt="sealed: 4"></a> <a href="#task-overview"><img src="https://img.shields.io/badge/measured-1_of_4%2C_1_unattested-845EF7" alt="measured: 1 of 4, 1 unattested"></a></p>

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
| Bundles | 4 of 5 |
| Sealed | 4 of 4 |
| Registrations | sample (3), unregistered (1) |
| Audit verdicts | none (4) |
| Harbor schema | 1.4 (4) |

Pass rates are measured by the trials recorded in each bundle, not by a signed pilot, and no tier is claimed.

A model marked unattested counts trials the bundle held when it was sealed, and no execution attestation binds them.

| Bundle | Model | Trials | Successes | pass@1 | pass@5 |
| --- | --- | --- | --- | --- | --- |
| b92bdb46-a85f-5e34-8eed-a7c2af84a58d | gpt-6.1-sol (unattested) | 1 | 0 | 0.00 | - |
| e76c575e-bb1a-5f7d-ba7d-a2497cae31e1 | not yet measured | - | - | - | - |
| b4321f39-1196-5335-9087-ad4c9a0fba23 | not yet measured | - | - | - | - |
| dba14210-8a3b-5c67-8beb-c715e9c75627 | not yet measured | - | - | - | - |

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
    x-axis ["go", "test-generation", "backward-compatibility", "bug-fix", "c", "consensus", "crash-recovery", "flatpak", "font-cache", "fontconfig"]
    y-axis 0 --> 2
    bar [2, 2, 1, 1, 1, 1, 1, 1, 1, 1]
```

The verdict is the audit outcome recorded at the sealed digest, and `none` means no verdict has landed for that digest yet. Only an authoring run removes a bundle from this lane, so removal waits for the next one.

| uuid | Verdict | Sealed digest | Stream |
| --- | --- | --- | --- |
| b92bdb46-a85f-5e34-8eed-a7c2af84a58d | none | `1edee6a6bb097a28862f012290e0051f9182721f4d8a97252b7198d87b7e3a47` | forge-dinesh-kumar-ethara-ai-20261110t180133z-a51dc4 |
| e76c575e-bb1a-5f7d-ba7d-a2497cae31e1 | none | `9067cd59e864c00275bdb55890ed82d633a6621134ff9bfac1b353240ce6f73e` | forge-dinesh-kumar-ethara-ai-20261110t180133z-a51dc4 |
| b4321f39-1196-5335-9087-ad4c9a0fba23 | none | `ca206881f098fcbb7f3953f191a96aaf4bfc9d079f16b8495237fe8eefe31ba3` | forge-dinesh-kumar-ethara-ai-20261110t180133z-a51dc4 |
| dba14210-8a3b-5c67-8beb-c715e9c75627 | none | `5cc9cd4a0f993bcdf8dd37b4ae919d222b5faecb52a9a6e1ac2dc319fd0be175` | forge-dinesh-kumar-ethara-ai-20261110t180133z-a51dc4 |

| Keyword | Bundles |
| --- | --- |
| go | 2 |
| test-generation | 2 |
| backward-compatibility | 1 |
| bug-fix | 1 |
| c | 1 |
| consensus | 1 |
| crash-recovery | 1 |
| flatpak | 1 |
| font-cache | 1 |
| fontconfig | 1 |
| kubernetes | 1 |
| leader-election | 1 |
| memory-leak | 1 |
| nats-server | 1 |
| openraft | 1 |
| opentelemetry-collector | 1 |
| race-detector | 1 |
| radix-tree | 1 |
| raft | 1 |
| rewardkit | 1 |
| root-cause | 1 |
| rust | 1 |

| Bundle | Task | Keywords | Registration | Sealed at |
| --- | --- | --- | --- | --- |
| [`b92bdb46-a85f-5e34-8eed-a7c2af84a58d`](b92bdb46-a85f-5e34-8eed-a7c2af84a58d/) | `wisteria/fontconfig-older-cache-562` | backward-compatibility, c, flatpak, font-cache, fontconfig, root-cause | unregistered | 2026-11-28T13:03:58Z |
| [`e76c575e-bb1a-5f7d-ba7d-a2497cae31e1`](e76c575e-bb1a-5f7d-ba7d-a2497cae31e1/) | `ethara/e76c575e-bb1a-5f7d-ba7d-a2497cae31e1` | bug-fix, consensus, crash-recovery, leader-election, openraft, raft, rust | sample | 2026-11-28T13:04:58Z |
| [`b4321f39-1196-5335-9087-ad4c9a0fba23`](b4321f39-1196-5335-9087-ad4c9a0fba23/) | `ethara/b4321f39-1196-5335-9087-ad4c9a0fba23` | go, nats-server, race-detector, radix-tree, test-generation | sample | 2026-11-28T13:06:27Z |
| [`dba14210-8a3b-5c67-8beb-c715e9c75627`](dba14210-8a3b-5c67-8beb-c715e9c75627/) | `ethara/dba14210-8a3b-5c67-8beb-c715e9c75627` | go, kubernetes, memory-leak, opentelemetry-collector, rewardkit, test-generation | sample | 2026-11-28T15:24:38Z |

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
