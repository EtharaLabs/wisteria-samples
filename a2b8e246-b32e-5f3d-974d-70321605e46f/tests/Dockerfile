# syntax=docker/dockerfile:1.28.0@sha256:bb22d9815c728170f72750f4e5b0d672e06176142e1d602c7e66c050100b7e5b
# check=error=true

# Verifier image. It carries the pristine upstream module at the State A commit, the
# candidate sources applied from plain patch files and checked by digest, the static check
# tool, the grader, the reward criteria and named checks, the advisory review rubric, and the
# reward toolkit and test runner from a hash locked set. No review key is baked in: a runner
# that wants the advisory review passes its key at run time.
# Nothing is fetched when the verifier runs; the build fetches every remote byte by name
# and checks it before use.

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

# The upstream module at the State A commit, fetched by commit name, checked against that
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

# Vendor the module's dependencies against its checksum file, on the target platform.
FROM python@sha256:17b9724493d916f56565c131f389faff2597f46dec6ce09516f95125bc9f519f AS module
COPY --from=toolchain /usr/local/go /usr/local/go
COPY --from=upstream /src /src
ENV PATH=/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
    GOTOOLCHAIN=local \
    GOTELEMETRY=off \
    GOWORK=off \
    CGO_ENABLED=0 \
    GOPATH=/build/gopath \
    GOCACHE=/build/gocache
WORKDIR /src/processor/k8sattributesprocessor
SHELL ["/bin/bash", "-o", "pipefail", "-euc"]
RUN go mod download; \
    go mod verify; \
    go mod vendor; \
    go list -mod=vendor -deps -test ./internal/kube > /dev/null

# Apply the panel, build the static check tool, and warm the build cache the grade uses.
FROM python@sha256:17b9724493d916f56565c131f389faff2597f46dec6ce09516f95125bc9f519f AS grader
COPY --from=toolchain /usr/local/go /usr/local/go
COPY --from=module /src/processor/k8sattributesprocessor /opt/grade/module
COPY grade/ /opt/grade/src/
COPY panel/ /opt/grade/panelsrc/
ENV PATH=/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
    GOTOOLCHAIN=local \
    GOTELEMETRY=off \
    GOWORK=off \
    GOPROXY=off \
    GOFLAGS=-mod=vendor \
    CGO_ENABLED=0 \
    GOPATH=/build/gopath \
    GOCACHE=/opt/grade/gocache
WORKDIR /opt/grade/module
SHELL ["/bin/bash", "-o", "pipefail", "-euc"]
RUN python3 /opt/grade/src/applypanel.py /opt/grade/panelsrc /opt/grade/module /opt/grade/panel /opt/grade/pristine.json; \
    rm -rf /opt/grade/panelsrc; \
    mkdir -p /opt/grade/bin /build; \
    go build -trimpath -o /opt/grade/bin/discover /opt/grade/src/discover.go; \
    go test -c -trimpath -vet=off -o /build/warm.test ./internal/kube; \
    rm -f /build/warm.test; \
    printf '' | go tool test2json -t > /dev/null

# The reward toolkit version the pinned Harbor release records and the test runner with its
# report plugin, from hashed wheels only.
FROM python@sha256:17b9724493d916f56565c131f389faff2597f46dec6ce09516f95125bc9f519f AS rewardkit
COPY rk/requirements.txt /build/requirements.txt
SHELL ["/bin/bash", "-o", "pipefail", "-euc"]
RUN python3 -m venv /opt/rk; \
    /opt/rk/bin/pip install --no-cache-dir --disable-pip-version-check --no-deps --require-hashes --only-binary=:all: -r /build/requirements.txt; \
    /opt/rk/bin/rewardkit --help > /dev/null; \
    /opt/rk/bin/pytest --version > /dev/null; \
    /opt/rk/bin/python -c 'import ctrf.main'

FROM python@sha256:17b9724493d916f56565c131f389faff2597f46dec6ce09516f95125bc9f519f AS runtime
LABEL org.opencontainers.image.title="k8sattributes replaced identity eviction test generation verifier" \
      org.opencontainers.image.source="https://github.com/open-telemetry/opentelemetry-collector-contrib" \
      org.opencontainers.image.revision="f386880196505e5542152e970be609571259219b" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.base.name="docker.io/library/python:3.12-trixie" \
      org.opencontainers.image.base.digest="sha256:17b9724493d916f56565c131f389faff2597f46dec6ce09516f95125bc9f519f"
SHELL ["/bin/bash", "-o", "pipefail", "-euc"]
COPY --from=toolchain /usr/local/go /usr/local/go
COPY --from=grader /opt/grade /opt/grade
COPY --from=rewardkit /opt/rk /opt/rk
COPY test.sh test_output.py reward.toml judge.toml cheat-checks.json /tests/
COPY test_output.py /opt/grade/compiled/test_output.py
COPY grade/compiled.toml /opt/grade/compiled/reward.toml
ENV PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/opt/rk/bin \
    PYTHONDONTWRITEBYTECODE=1 \
    LITELLM_LOCAL_MODEL_COST_MAP=True
RUN groupadd --gid 20001 gradebuild; \
    useradd --uid 20001 --gid 20001 --no-log-init --no-create-home --home-dir /work/build/home --shell /usr/sbin/nologin gradebuild; \
    groupadd --gid 20002 graderun; \
    useradd --uid 20002 --gid 20002 --no-log-init --no-create-home --home-dir /work/run/home --shell /usr/sbin/nologin graderun; \
    chown -R 0:20001 /opt/grade; \
    chmod -R u=rwX,g=rX,o= /opt/grade; \
    chown -R 20001:20001 /opt/grade/gocache; \
    chmod -R u=rwX,g=,o= /opt/grade/gocache; \
    chmod 0700 /opt/grade/src; \
    chmod 0700 /tests; \
    chmod 0755 /tests/test.sh; \
    chmod 0644 /tests/test_output.py /tests/reward.toml /tests/judge.toml /tests/cheat-checks.json; \
    install -d -m 0711 /work; \
    test -x /opt/grade/bin/discover; \
    test -f /opt/grade/pristine.json; \
    test -f /opt/grade/src/judge_record.py; \
    test -f /opt/grade/compiled/reward.toml; \
    test "$(command -v rewardkit)" = /opt/rk/bin/rewardkit; \
    test "$(command -v pytest)" = /opt/rk/bin/pytest; \
    test "$(command -v python3)" = /usr/local/bin/python3; \
    test "$(find /opt/grade/panel -name 'k*.go' | wc -l)" -eq 73
WORKDIR /work
USER 20001:20001
CMD ["/bin/bash"]
