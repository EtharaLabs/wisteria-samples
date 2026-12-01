# syntax=docker/dockerfile:1.28.0@sha256:bb22d9815c728170f72750f4e5b0d672e06176142e1d602c7e66c050100b7e5b
# check=error=true

# Agent image. It carries the k8sattributes processor module of opentelemetry-collector-contrib
# at the commit the task starts from, vendored, with a warm build cache so the package's tests
# build and run without a network, and the two agent command line tools at pinned versions.
# The build fetches every remote byte by name and checks it before use; nothing is fetched
# when the image runs, and the module carries no git metadata.

# Go toolchain for the target platform, downloaded on the build platform and checked.
FROM --platform=$BUILDPLATFORM python@sha256:17b9724493d916f56565c131f389faff2597f46dec6ce09516f95125bc9f519f AS toolchain
ARG TARGETARCH
ARG GO_VERSION=1.26.10
ARG GO_SHA256_AMD64=ccfe7ae822d2c2f41f4fe7c956199967a4dac22d0ee0d2b2bfdb440aab3b20c5
ARG GO_SHA256_ARM64=3f4227ce7b206a513e794f1393adb473a07b46e94d18bd15d1c684bbb7319797
SHELL ["/bin/bash", "-o", "pipefail", "-euc"]
RUN arch="${TARGETARCH:-$(dpkg --print-architecture)}"; \
    case "${arch}" in \
      amd64) sum="${GO_SHA256_AMD64}" ;; \
      arm64) sum="${GO_SHA256_ARM64}" ;; \
      *) echo "unsupported architecture ${arch}" >&2; exit 1 ;; \
    esac; \
    curl -fsSL --retry 3 -o /tmp/go.tgz "https://go.dev/dl/go${GO_VERSION}.linux-${arch}.tar.gz"; \
    echo "${sum}  /tmp/go.tgz" | sha256sum --check --strict; \
    tar -C /usr/local -xzf /tmp/go.tgz; \
    rm -f /tmp/go.tgz

# The upstream module at the starting commit, fetched by commit name, checked against that
# name and against the digest of the client source, and stripped of git metadata.
FROM --platform=$BUILDPLATFORM python@sha256:17b9724493d916f56565c131f389faff2597f46dec6ce09516f95125bc9f519f AS upstream
ARG UPSTREAM_REPO=https://github.com/open-telemetry/opentelemetry-collector-contrib.git
ARG UPSTREAM_COMMIT=f386880196505e5542152e970be609571259219b
ARG CLIENT_SHA256=c4a6e6f69179aef6f95e679d0b3cb6b843a1ffbd324a105b222789125325c5b7
SHELL ["/bin/bash", "-o", "pipefail", "-euc"]
RUN git init -q /src; \
    git -C /src remote add origin "${UPSTREAM_REPO}"; \
    git -C /src fetch -q --depth 1 --filter=blob:none origin "${UPSTREAM_COMMIT}"; \
    git -C /src sparse-checkout set --cone processor/k8sattributesprocessor internal/common internal/coreinternal internal/k8sconfig internal/kubelet internal/sharedcomponent pkg/golden pkg/pdatatest pkg/semconvtest pkg/xk8stest; \
    git -C /src checkout -q --detach FETCH_HEAD; \
    test "$(git -C /src rev-parse HEAD)" = "${UPSTREAM_COMMIT}"; \
    echo "${CLIENT_SHA256}  /src/processor/k8sattributesprocessor/internal/kube/client.go" | sha256sum --check --strict; \
    rm -rf /src/.git

# Vendor the module against its checksum file and warm the build cache at the exact path and
# with the exact settings the agent uses, on the target platform. A few vendored dependencies
# ship instruction files written for their own maintainers' coding agents; they are removed,
# so the image carries no agent instruction file and no git metadata anywhere under /app.
FROM python@sha256:17b9724493d916f56565c131f389faff2597f46dec6ce09516f95125bc9f519f AS module
COPY --from=toolchain /usr/local/go /usr/local/go
COPY --from=upstream /src /src
ENV PATH=/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
    GOTOOLCHAIN=local \
    GOTELEMETRY=off \
    GOWORK=off \
    CGO_ENABLED=0 \
    GOPATH=/build/gopath \
    GOCACHE=/home/dev/.cache/go-build
SHELL ["/bin/bash", "-o", "pipefail", "-euc"]
WORKDIR /src/processor/k8sattributesprocessor
RUN go mod download; \
    go mod verify; \
    go mod vendor; \
    mkdir -p /app/opentelemetry-collector-contrib/processor; \
    cp -a /src/processor/k8sattributesprocessor /app/opentelemetry-collector-contrib/processor/k8sattributesprocessor; \
    find /app -type f \( -name AGENTS.md -o -name CLAUDE.md -o -name GEMINI.md \) -print -delete; \
    test -z "$(find /app \( -name .git -o -name AGENTS.md -o -name CLAUDE.md -o -name GEMINI.md \) -print)"
WORKDIR /app/opentelemetry-collector-contrib/processor/k8sattributesprocessor
ENV GOFLAGS=-mod=vendor \
    GOPROXY=off
RUN go test -count=1 -run '^$' ./...; \
    go vet ./internal/kube/

# The two agent command line tools, installed from the committed lock file. Only their
# packages reach the runtime stage, not Node: codex, rg, and claude are native binaries.
FROM node:22.23.4-bookworm-slim@sha256:5ec23b7c622b00547753bc6ffd78085dd868a68aeb41c8e0a1418f033e13d96d AS cli
SHELL ["/bin/bash", "-o", "pipefail", "-euc"]
WORKDIR /opt/cli
COPY cli/package.json cli/package-lock.json /opt/cli/
RUN npm ci --omit=dev --no-audit --no-fund; \
    test -d /opt/cli/node_modules/@openai/codex; \
    test -d /opt/cli/node_modules/@anthropic-ai/claude-code

FROM python@sha256:17b9724493d916f56565c131f389faff2597f46dec6ce09516f95125bc9f519f AS runtime
LABEL org.opencontainers.image.title="k8sattributes replaced identity test generation agent image" \
      org.opencontainers.image.source="https://github.com/open-telemetry/opentelemetry-collector-contrib" \
      org.opencontainers.image.revision="f386880196505e5542152e970be609571259219b" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.base.name="python@sha256:17b9724493d916f56565c131f389faff2597f46dec6ce09516f95125bc9f519f"
SHELL ["/bin/bash", "-o", "pipefail", "-euc"]
RUN groupadd --gid 10001 dev; \
    useradd --uid 10001 --gid 10001 --no-log-init --create-home --home-dir /home/dev --shell /bin/bash dev
COPY --from=toolchain /usr/local/go /usr/local/go
COPY --from=module --chown=10001:10001 /app /app
COPY --from=module --chown=10001:10001 /home/dev/.cache /home/dev/.cache
COPY --from=cli --chown=0:0 /opt/cli/node_modules /opt/cli/node_modules
RUN codex_bin="$(find /opt/cli/node_modules/@openai -type f -path '*/vendor/*/bin/codex' -print -quit)"; \
    rg_bin="$(find /opt/cli/node_modules/@openai -type f -path '*/codex-path/rg' -print -quit)"; \
    claude_bin=/opt/cli/node_modules/@anthropic-ai/claude-code/bin/claude.exe; \
    for f in "${codex_bin}" "${rg_bin}" "${claude_bin}"; do \
      test -n "${f}"; \
      python3 -c 'import sys; sys.exit(0 if open(sys.argv[1], "rb").read(4) == b"\x7fELF" else sys.argv[1] + ": not an ELF file")' "${f}"; \
    done; \
    ln -sf "${codex_bin}" /usr/local/bin/codex; \
    ln -sf "${claude_bin}" /usr/local/bin/claude; \
    ln -sf "${rg_bin}" /usr/local/bin/rg; \
    test -x /usr/local/bin/codex; \
    test -x /usr/local/bin/claude; \
    test -x /usr/local/bin/rg; \
    mkdir -p /etc/codex /etc/claude-code; \
    chmod 0755 /etc/codex /etc/claude-code; \
    printf 'web_search = "disabled"\n' > /etc/codex/managed_config.toml; \
    printf '{"permissions": {"deny": ["WebSearch", "WebFetch"]}}\n' > /etc/claude-code/managed-settings.json; \
    chmod 0444 /etc/codex/managed_config.toml /etc/claude-code/managed-settings.json
ENV PATH=/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
    HOME=/home/dev \
    GOTOOLCHAIN=local \
    GOTELEMETRY=off \
    GOWORK=off \
    GOFLAGS=-mod=vendor \
    GOPROXY=off \
    CGO_ENABLED=0 \
    GOPATH=/home/dev/go \
    GOCACHE=/home/dev/.cache/go-build
WORKDIR /app/opentelemetry-collector-contrib/processor/k8sattributesprocessor
USER 10001:10001
