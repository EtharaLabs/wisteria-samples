# syntax=docker/dockerfile:1@sha256:4edf897a3ffa55b89f906fc8cc78afdb3f1834cc9c7083565e611a8a7d5fe99e
#
# Verifier image. Everything grading needs is built here, so grading fetches nothing; the judge
# runs on the host, which answers the request tests/request.py writes:
# - the pristine tree at commit c8b9654feda3612f65eb70c4f8db8910d1a7daf1 (/opt/statea);
# - fontconfig 2.17.1 and 2.18.1 built from their release commits (/opt/baselines);
# - test/test_cache_cross_version.py from commit f477dc2185135a0c0eae3f56f17d9dd08d0c3afc,
#   checked against its sha256, and the reader checks written beside it (/opt/graded);
# - Reward Kit 0.2.4 from a hash-locked manifest, with litellm's model map entry for
#   claude-sonnet-5-5 set to supports_native_structured_output = false;
# - the grading program (/opt/verifier) and the Reward Kit inputs, the judge request builder,
#   the judge packet and the combine step (/tests).
# The submission is built and tested as the unprivileged identity 20002, which the build proves
# cannot read the private reference note or the rubric. Every form here also builds under
# Kaniko: no heredoc, no `ADD --checksum`, no `COPY --chmod`, no `cd`. The runtime stage ends on
# the fixed non-root user 20001:20001, which owns nothing and is not the sandbox identity, because
# the runner starts the container's keepalive as the image user and tests/test.sh ends every
# process of 20002; the runner starts tests/test.sh as root.

# Stage 1: sources fetched by commit on the build host's own architecture.
FROM --platform=$BUILDPLATFORM debian:trixie-slim@sha256:a72b4433de1cf7d6bae0c4cee74d0547f58601a643b3375f070c51600d63b6b2 AS source
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
ARG BUILDARCH
ARG SOURCE_REPO=https://gitlab.freedesktop.org/fontconfig/fontconfig.git
ARG STATE_A_COMMIT=c8b9654feda3612f65eb70c4f8db8910d1a7daf1
ARG BASELINE_2_17_1_COMMIT=6d0a98982ec351c165c9224c8b7dbdfca3010e47
ARG BASELINE_2_18_1_COMMIT=d87ec67db56518e9e9c36ff38f151dfc9b728b2e
ARG GRADED_COMMIT=f477dc2185135a0c0eae3f56f17d9dd08d0c3afc
ARG GRADED_SHA256=b6b2089da8f19fb334c0434cc911a55ac563015328a4f0722f4c014b4edc4136
COPY --chown=0:0 .build/debian.sources /etc/apt/sources.list.d/debian.sources
RUN case "${BUILDARCH:-$(dpkg --print-architecture)}" in \
      amd64) git_version=1:2.47.3-0+deb13u1 ;; \
      arm64) git_version=1:2.47.3-0+deb13u1 ;; \
      *) echo "no pinned git for build architecture ${BUILDARCH:-unknown}" >&2; exit 1 ;; \
    esac \
 && apt-get -o Acquire::Retries=5 update \
 && DEBIAN_FRONTEND=noninteractive apt-get -o Acquire::Retries=5 install -y --no-install-recommends \
      ca-certificates=20250419+deb13u1 \
      git="$git_version" \
 && rm -rf /var/lib/apt/lists/*
RUN git init --quiet /opt/repo \
 && for commit in "$STATE_A_COMMIT" "$BASELINE_2_17_1_COMMIT" "$BASELINE_2_18_1_COMMIT" "$GRADED_COMMIT"; do \
      git -C /opt/repo fetch --quiet --depth 1 --no-tags "$SOURCE_REPO" "$commit" \
      && test "$(git -C /opt/repo rev-parse FETCH_HEAD)" = "$commit" || exit 1; \
    done \
 && mkdir -p /opt/statea /opt/baselines/2.17.1/src /opt/baselines/2.18.1/src /opt/graded \
 && git -C /opt/repo archive "$STATE_A_COMMIT" | tar -x -C /opt/statea \
 && git -C /opt/repo archive "$BASELINE_2_17_1_COMMIT" | tar -x -C /opt/baselines/2.17.1/src \
 && git -C /opt/repo archive "$BASELINE_2_18_1_COMMIT" | tar -x -C /opt/baselines/2.18.1/src \
 && git -C /opt/repo show "$GRADED_COMMIT:test/test_cache_cross_version.py" \
      > /opt/graded/test_cache_cross_version.py \
 && echo "$GRADED_SHA256  /opt/graded/test_cache_cross_version.py" | sha256sum --check --strict \
 && rm -rf /opt/repo

# Stage 2: Reward Kit and meson from hash-locked manifests, for the target architecture.
FROM debian:trixie-slim@sha256:a72b4433de1cf7d6bae0c4cee74d0547f58601a643b3375f070c51600d63b6b2 AS wheels
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
ARG TARGETARCH
ARG PIP_ZIPAPP_URL=https://bootstrap.pypa.io/pip/zipapp/pip-26.3.pyz
ARG PIP_ZIPAPP_SHA256=be510f6d23d345eeabdd3eec2599a3ca2df3cbc98c4afbe2631561ca12e744d7
COPY --chown=0:0 .build/debian.sources /etc/apt/sources.list.d/debian.sources
RUN case "${TARGETARCH:-$(dpkg --print-architecture)}" in \
      amd64|arm64) ;; \
      *) echo "no pinned python3 for ${TARGETARCH:-unknown}" >&2; exit 1 ;; \
    esac \
 && apt-get -o Acquire::Retries=5 update \
 && DEBIAN_FRONTEND=noninteractive apt-get -o Acquire::Retries=5 install -y --no-install-recommends \
      ca-certificates=20250419+deb13u1 \
      python3=3.13.5-1 \
      python3.13=3.13.5-2+deb13u5 \
 && rm -rf /var/lib/apt/lists/*
COPY --chown=0:0 .build/rewardkit.lock .build/meson.lock /opt/pip/
RUN python3 -c 'import sys, urllib.request; urllib.request.urlretrieve(sys.argv[1], sys.argv[2])' \
      "$PIP_ZIPAPP_URL" /opt/pip/pip.pyz \
 && echo "$PIP_ZIPAPP_SHA256  /opt/pip/pip.pyz" | sha256sum --check --strict \
 && python3 /opt/pip/pip.pyz install --no-cache-dir --disable-pip-version-check --no-deps \
      --require-hashes --only-binary=:all: --target /opt/rewardkit/site -r /opt/pip/rewardkit.lock \
 && python3 /opt/pip/pip.pyz install --no-cache-dir --disable-pip-version-check --no-deps \
      --require-hashes --only-binary=:all: --target /opt/meson/site -r /opt/pip/meson.lock \
 && rm -rf /opt/rewardkit/site/bin /opt/meson/site/bin /opt/meson/site/share
# litellm 1.108.0 sends Anthropic's retired output_format field for claude-sonnet-5-5, which the
# API now refuses with HTTP 400. The edit is a build-context file, because Kaniko drops the body
# of a heredoc, and it checks the result again from disk.
COPY --chown=0:0 .build/litellm_model_map.py /opt/pip/litellm_model_map.py
RUN python3 /opt/pip/litellm_model_map.py

# Stage 3: the C toolchain shared by the baseline builds and the runtime.
FROM debian:trixie-slim@sha256:a72b4433de1cf7d6bae0c4cee74d0547f58601a643b3375f070c51600d63b6b2 AS toolchain
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
ARG TARGETARCH
COPY --chown=0:0 .build/debian.sources /etc/apt/sources.list.d/debian.sources
RUN case "${TARGETARCH:-$(dpkg --print-architecture)}" in \
      amd64) ninja_version=1.12.1-1 ;; \
      arm64) ninja_version=1.12.1-1+b1 ;; \
      *) echo "no pinned ninja-build for ${TARGETARCH:-unknown}" >&2; exit 1 ;; \
    esac \
 && apt-get -o Acquire::Retries=5 update \
 && DEBIAN_FRONTEND=noninteractive apt-get -o Acquire::Retries=5 install -y --no-install-recommends \
      ca-certificates=20250419+deb13u1 \
      gcc=4:14.2.0-1 \
      gperf=3.2.1-1 \
      libc6-dev=2.41-12+deb13u4 \
      libexpat1-dev=2.9.0-1~deb13u1 \
      libfreetype-dev=2.13.3+dfsg-1+deb13u1 \
      libjson-c-dev=0.18+ds-1 \
      ninja-build="$ninja_version" \
      patch=2.8-2 \
      pkgconf=1.8.1-4 \
      python3=3.13.5-1 \
      python3.13=3.13.5-2+deb13u5 \
      python3-pytest=8.3.5-2 \
 && rm -rf /var/lib/apt/lists/*
COPY --from=wheels /opt/meson/site/ /usr/local/lib/python3.13/dist-packages/
COPY --chown=0:0 .build/meson.sh /usr/local/bin/meson
RUN chmod 0755 /usr/local/bin/meson \
 && test "$(meson --version)" = "1.11.2"

# Stage 4: the earlier releases the graded tests read and write caches with.
FROM toolchain AS baselines
ARG BASELINE_OPTIONS="-Ddoc=disabled -Dnls=disabled -Dtests=disabled -Dtools=enabled -Dcache-build=disabled -Dfontations=disabled -Dxml-backend=expat"
COPY --from=source /opt/baselines /opt/baselines
RUN for tag in 2.17.1 2.18.1; do \
      meson setup "/opt/baselines/$tag/build" "/opt/baselines/$tag/src" $BASELINE_OPTIONS \
        > "/tmp/setup-$tag.log" 2>&1 || { tail -n 60 "/tmp/setup-$tag.log"; exit 1; }; \
      ninja -C "/opt/baselines/$tag/build" > "/tmp/ninja-$tag.log" 2>&1 \
        || { tail -n 60 "/tmp/ninja-$tag.log"; exit 1; }; \
      test -x "/opt/baselines/$tag/build/fc-cache/fc-cache" || exit 1; \
      test -x "/opt/baselines/$tag/build/fc-list/fc-list" || exit 1; \
      test -x "/opt/baselines/$tag/build/fc-match/fc-match" || exit 1; \
    done \
 && rm -f /tmp/setup-*.log /tmp/ninja-*.log

# Stage 5: the runtime the verifier runs in.
FROM toolchain AS runtime
ARG SANDBOX_UID=20002
ARG SANDBOX_GID=20002
LABEL org.opencontainers.image.title="fontconfig older-cache repair verifier" \
      org.opencontainers.image.source="https://gitlab.freedesktop.org/fontconfig/fontconfig" \
      org.opencontainers.image.revision="c8b9654feda3612f65eb70c4f8db8910d1a7daf1" \
      org.opencontainers.image.licenses="LicenseRef-fontconfig-COPYING" \
      org.opencontainers.image.base.name="docker.io/library/debian:trixie-slim" \
      org.opencontainers.image.base.digest="sha256:a72b4433de1cf7d6bae0c4cee74d0547f58601a643b3375f070c51600d63b6b2"
COPY --from=wheels /opt/rewardkit/site/ /usr/local/lib/python3.13/dist-packages/
COPY --from=source /opt/statea /opt/statea
COPY --from=source /opt/graded /opt/graded
COPY --from=baselines /opt/baselines /opt/baselines
COPY --chown=0:0 verifier/graded.py verifier/manifest.json /opt/verifier/
COPY --chown=0:0 verifier/plugins/fcv_record.py /opt/verifier/plugins/
COPY --chown=0:0 verifier/test_cache_cross_version_reader.py /opt/graded/
COPY --chown=0:0 test.sh test_output.py judge.toml reward.toml cheat-checks.json request.py combine.py combine.sh /tests/
COPY --chown=0:0 judge/ /tests/judge/
COPY --chown=0:0 .nokey/reward.toml /tests/.nokey/reward.toml
COPY --chown=0:0 reference/diagnosis.md /tests/reference/
COPY --chown=0:0 .build/sandbox_check.py /opt/verifier/sandbox_check.py
RUN python3 -c 'import importlib.metadata as m, sys; v = m.version("harbor-rewardkit"); sys.exit(0 if v == "0.2.4" else "harbor-rewardkit " + v)' \
 && python3 -c 'import rewardkit.__main__, mesonbuild.mesonmain' \
 && command -v setpriv > /dev/null \
 && chown -R 0:0 /opt/statea /opt/graded /opt/baselines /opt/verifier /tests \
 && chmod -R a-w,a+rX /opt/statea /opt/graded /opt/baselines /opt/verifier /tests \
 && chmod 0555 /tests/test.sh /tests/combine.sh /opt/verifier/graded.py \
 && chmod 0700 /tests/reference \
 && chmod 0600 /tests/reference/diagnosis.md /tests/judge.toml \
 && groupadd --gid "$SANDBOX_GID" sandbox \
 && useradd --uid "$SANDBOX_UID" --gid "$SANDBOX_GID" --no-log-init --home-dir /home/sandbox \
      --create-home --shell /bin/bash sandbox \
 && groupadd --gid 20001 idle \
 && useradd --uid 20001 --gid 20001 --no-log-init --no-create-home --home-dir /nonexistent \
      --shell /usr/sbin/nologin idle \
 && install -d -o 0 -g 0 -m 0755 /app /logs /work \
 && python3 /opt/verifier/sandbox_check.py
ENV PYTHONDONTWRITEBYTECODE=1 \
    LITELLM_LOCAL_MODEL_COST_MAP=True \
    LITELLM_DROP_PARAMS=True
WORKDIR /tests
ENTRYPOINT []
CMD ["/bin/bash"]
# The runner starts tests/test.sh as the task's [verifier].user, root, which then builds and
# tests the submission as the sandbox identity 20002. The image ends on 20001, which owns
# nothing: the runner starts the container's keepalive as the image user, and test.sh's
# kill_sandbox, which ends every process of 20002, would end that keepalive with it.
USER 20001:20001
