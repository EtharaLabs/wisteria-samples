<p align="center"><img src="images/hero.svg" alt="Wisteria" width="720"></p>

# Wisteria: samples

<p align="center"><b>Five sample tasks from Wisteria, a Harbor dataset of terminal tasks across the software DevOps cycle.</b></p>

<p align="center"><a href="#summary"><img src="https://img.shields.io/badge/tasks-5-845EF7" alt="tasks: 5"></a> <a href="#summary"><img src="https://img.shields.io/badge/harbor_schema-1.4-845EF7" alt="harbor schema: 1.4"></a> <a href="#trials"><img src="https://img.shields.io/badge/mean_reward-0.4118-845EF7" alt="mean reward: 0.4118"></a></p>

<p align="center"><sub><a href="#abstract">Abstract</a> | <a href="#summary">Summary</a> | <a href="#tasks">Tasks</a> | <a href="#trials">Trials</a> | <a href="#coverage">Coverage</a> | <a href="#dataset-structure">Dataset structure</a> | <a href="#reproduction">Reproduction</a> | <a href="#cite">Cite</a> | <a href="#contact">Contact</a></sub></p>

## Abstract

Wisteria is a dataset of terminal tasks in [Harbor](https://github.com/laude-institute/harbor) format across the software DevOps cycle: build and configuration, monitoring, issue resolving, test generation, and end-to-end pipelines. Its task mix follows [DevOps-Gym](https://arxiv.org/abs/2601.20882) (arXiv:2601.20882), and a task's difficulty comes only from measured frontier-model pass rates.

Every task runs in an offline container and carries a reference solution, a verifier that runs in its own container, and a continuous reward from 0 to 1. Where a task asks for a written root-cause diagnosis, an LLM judge scores it against a rubric, and that score is half of the reward.

This repository holds the five-task sample, drawn from two of those families: issue resolving and test generation. In the three issue-resolving tasks, the agent repairs a real defect in an upstream open source project (NATS Server, fontconfig, or Openraft) and writes a root-cause diagnosis. In the two test-generation tasks, it writes Go tests that accept every correct fix and reject every incorrect fix in a hidden pool of implementations. The sample covers Go, C, and Rust. Each task derives from a public upstream change, recorded in its `task.toml`. Task images hold no upstream version history, the environment has no network access, the agent can reach only the model API hosts, and agent web search is disabled, so the upstream fix is out of reach.

## Summary

| Property | Value |
| --- | --- |
| Tasks | 5 |
| Domain | Software engineering (issue resolving and test generation) |
| Languages | Go, C, Rust |
| Format | Harbor task, schema 1.4 |
| Platforms | linux/amd64, linux/arm64 |
| Reward | Continuous, 0 to 1 |
| Agent | Codex CLI 0.166.0 with `gpt-6.1-sol` |
| Judge | Claude Sonnet 5.5 |
| Trials per task | 1 |
| Mean reward | 0.4118 |

## Tasks

| Task | Project | Language | Objective | Family |
| --- | --- | --- | --- | --- |
| [`a2b8e246`](a2b8e246-b32e-5f3d-974d-70321605e46f/) | OpenTelemetry Collector Contrib (`k8sattributes` processor) | Go | Write Go tests that tell correct repairs of the `k8sattributes` watch client's replaced-identity eviction from incorrect ones. | Test generation |
| [`b4321f39`](b4321f39-1196-5335-9087-ad4c9a0fba23/) | NATS Server (`nats-io/nats-server`) | Go | Write Go tests for `server/stree`, the server's subject tree, around wildcard characters inside a token, that accept every correct fix and reject every incorrect fix in a hidden pool of implementations. | Test generation |
| [`b92bdb46`](b92bdb46-a85f-5e34-8eed-a7c2af84a58d/) | fontconfig 2.18.3 (development) | C | Make fontconfig use font caches written by earlier releases as they are, including the cache-directory precedence a Flatpak sandbox meets when host font directories carry zero modification times, keep `fc-match` answers unchanged, and write a root-cause diagnosis. | Issue resolving |
| [`e76c575e`](e76c575e-bb1a-5f7d-ba7d-a2497cae31e1/) | Openraft 0.10.0-alpha.37 | Rust | Make a node that was leader before a crash regain leadership only through a fresh election in a higher term, so a log id lost from its unflushed log is never reused for a different entry and followers cannot silently diverge, and write a root-cause diagnosis. | Issue resolving |
| [`fed60a29`](fed60a29-1925-518b-b2d0-24f6d8743bf6/) | NATS Server (`nats-io/nats-server`) | Go | Repair the JetStream server so a durable flow-controlled consumer stops feeding a mirror and a source stale deliveries after a consumer leader change and reset, and write a root-cause diagnosis. | Issue resolving |

## Trials

Each task was run once using Codex CLI 0.166.0 with `gpt-6.1-sol`, and scored by the task's own verifier: `b4321f39` and `e76c575e` on 2026-11-14, `b92bdb46` and `fed60a29` on 2026-11-26, and `a2b8e246` on 2026-12-01. Each trial is stored in its task's `solution/trials/gpt-6.1-sol/`, and each reward is the one recorded when the trial ran.

| Task | Reward | Cost (USD) | Agent time |
| --- | ---: | ---: | ---: |
| [`a2b8e246-b32e-5f3d-974d-70321605e46f`](a2b8e246-b32e-5f3d-974d-70321605e46f/solution/trials/gpt-6.1-sol/) | 0.6181 | 0.71 | 15m 14s |
| [`b4321f39-1196-5335-9087-ad4c9a0fba23`](b4321f39-1196-5335-9087-ad4c9a0fba23/solution/trials/gpt-6.1-sol/) | 0.5333 | 0.19 | 3m 29s |
| [`b92bdb46-a85f-5e34-8eed-a7c2af84a58d`](b92bdb46-a85f-5e34-8eed-a7c2af84a58d/solution/trials/gpt-6.1-sol/) | 0.2692 | 0.73 | 9m 52s |
| [`e76c575e-bb1a-5f7d-ba7d-a2497cae31e1`](e76c575e-bb1a-5f7d-ba7d-a2497cae31e1/solution/trials/gpt-6.1-sol/) | 0.3690 | 0.58 | 10m 9s |
| [`fed60a29-1925-518b-b2d0-24f6d8743bf6`](fed60a29-1925-518b-b2d0-24f6d8743bf6/solution/trials/gpt-6.1-sol/) | 0.2692 | 2.49 | 42m 13s |
| **mean** | **0.4118** | **0.94** | **16m 11s** |

Agent time is the span of the Codex session.

Each trial folder holds:

| Path | Contents |
| --- | --- |
| `result.json` | Agent, model, reward, token usage, and cost |
| `agent/` | Agent trajectory (`trajectory.json`), Codex session transcript (`sessions/`), and agent output (`codex.txt`) |
| `verifier/` | The reward files, the test reports, and the verifier's output |
| `artifacts/` | Files the agent produced, collected from the paths declared in `task.toml` |

The `a2b8e246` trial also keeps Harbor's own run files: `config.json`, `lock.json`, and `trial.log`.

## Coverage

| Keyword | Tasks |
| --- | --- |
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
| go | 2 |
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
| test-generation | 2 |

## Dataset structure

Each task is one Harbor task in a directory named by its uuid.

| Task | Keywords |
| --- | --- |
| [`a2b8e246-b32e-5f3d-974d-70321605e46f`](a2b8e246-b32e-5f3d-974d-70321605e46f/) | cache-eviction, go, kubernetes, opentelemetry-collector, rewardkit, test-generation |
| [`b4321f39-1196-5335-9087-ad4c9a0fba23`](b4321f39-1196-5335-9087-ad4c9a0fba23/) | go, nats-server, race-detector, radix-tree, test-generation |
| [`b92bdb46-a85f-5e34-8eed-a7c2af84a58d`](b92bdb46-a85f-5e34-8eed-a7c2af84a58d/) | backward-compatibility, c, flatpak, font-cache, fontconfig, root-cause |
| [`e76c575e-bb1a-5f7d-ba7d-a2497cae31e1`](e76c575e-bb1a-5f7d-ba7d-a2497cae31e1/) | bug-fix, consensus, crash-recovery, leader-election, openraft, raft, rust |
| [`fed60a29-1925-518b-b2d0-24f6d8743bf6`](fed60a29-1925-518b-b2d0-24f6d8743bf6/) | consumer-reset, flow-control, jetstream, mirror, nats, source |

```
<uuid>/
├── task.toml         runner manifest
├── instruction.md    objective the agent reads
├── environment/      sandbox image
├── tests/            verifier, hidden from the agent
└── solution/         reference solution
    └── trials/
        └── gpt-6.1-sol/      agent model, one trial
            ├── result.json   reward, usage, and cost
            ├── agent/        trajectory and Codex session
            ├── verifier/     reward and test reports
            └── artifacts/    files the agent produced
```

## Reproduction

Each task directory is a complete Harbor task: `task.toml` is the runner manifest, `instruction.md` the objective, `environment/` the sandbox image, `tests/` the verifier, and `solution/` the reference solution. To run a task with the agent and model used for the trials above:

```bash
harbor run -p <uuid> -a codex -m openai/gpt-6.1-sol
```

The verifiers of `b92bdb46` and `e76c575e` call their LLM judge with `ANTHROPIC_API_KEY` (Claude Sonnet 5.5) or, when only `OPENAI_API_KEY` is set, an OpenAI judge. `a2b8e246` and `b4321f39` use the Anthropic judge only, as an advisory check that does not change the reward.

`fed60a29` judges in two stages, declared in `tests/judge/stages.json`. Its verifier runs with no network access, from the verifier image its `task.toml` pins, and writes the judge request; the judge calls (Claude Sonnet 5.5, with the prompt in `tests/judge/prompt.md`) run on the host, and `tests/combine.sh` combines their scores with the deterministic half into the reward. A plain `harbor run` of `fed60a29` therefore records its fail-closed reward of 0.

## Cite

```bibtex
@misc{wisteria2026,
  title        = {Wisteria: Harbor-format terminal tasks across the DevOps cycle},
  author       = {{Ethara.AI}},
  year         = {2026}
}
```

## Contact

Wisteria DevOps-Gym is built by [Ethara.AI](https://github.com/Ethara-Ai). For questions about the benchmark or dataset, contact [research@ethara.ai](mailto:research@ethara.ai).

Copyright (c) 2026 Green Rider Technology LLP (Ethara AI). All rights reserved.
