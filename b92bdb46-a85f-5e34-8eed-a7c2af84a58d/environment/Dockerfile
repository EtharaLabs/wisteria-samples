# syntax=docker/dockerfile:1@sha256:4edf897a3ffa55b89f906fc8cc78afdb3f1834cc9c7083565e611a8a7d5fe99e
#
# Agent image. fontconfig at commit c8b9654feda3612f65eb70c4f8db8910d1a7daf1 sits at
# /app/fontconfig without git metadata, configured and built once in /app/fontconfig-build with
# its test suite enabled, so an edit is rebuilt with `ninja -C /app/fontconfig-build`. The C
# toolchain, ninja, gperf, FreeType, Expat, json-c, Python 3.13 and pytest come from a dated
# Debian snapshot, pinned per architecture; meson comes from a hash-locked wheel, and the two
# command-line agents from a committed npm lockfile. Nothing is fetched at run time. Every form
# here also builds under Kaniko: no heredoc, no `ADD --checksum`, no `COPY --chmod`, no `cd`.
# The runtime stage ends on the fixed non-root user 10001:10001 (dev).

# Stage 1: the tree under repair, fetched by commit on the build host's own architecture.
FROM --platform=$BUILDPLATFORM debian:trixie-slim@sha256:a72b4433de1cf7d6bae0c4cee74d0547f58601a643b3375f070c51600d63b6b2 AS source
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
ARG BUILDARCH
ARG SOURCE_REPO=https://gitlab.freedesktop.org/fontconfig/fontconfig.git
ARG SOURCE_COMMIT=c8b9654feda3612f65eb70c4f8db8910d1a7daf1
ARG SOURCE_DATE_EPOCH=1791169496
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
RUN git init --quiet /opt/source \
 && git -C /opt/source fetch --quiet --depth 1 --no-tags "$SOURCE_REPO" "$SOURCE_COMMIT" \
 && git -C /opt/source checkout --quiet FETCH_HEAD \
 && test "$(git -C /opt/source rev-parse HEAD)" = "$SOURCE_COMMIT" \
 && test "$(git -C /opt/source log -1 --format=%ct HEAD)" = "$SOURCE_DATE_EPOCH" \
 && rm -rf /opt/source/.git

# Stage 2: meson from its hash-locked wheel (pure Python, so the build architecture serves both).
FROM --platform=$BUILDPLATFORM debian:trixie-slim@sha256:a72b4433de1cf7d6bae0c4cee74d0547f58601a643b3375f070c51600d63b6b2 AS wheels
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
ARG BUILDARCH
ARG PIP_ZIPAPP_URL=https://bootstrap.pypa.io/pip/zipapp/pip-26.3.pyz
ARG PIP_ZIPAPP_SHA256=be510f6d23d345eeabdd3eec2599a3ca2df3cbc98c4afbe2631561ca12e744d7
COPY --chown=0:0 .build/debian.sources /etc/apt/sources.list.d/debian.sources
RUN case "${BUILDARCH:-$(dpkg --print-architecture)}" in \
      amd64|arm64) ;; \
      *) echo "no pinned python3 for build architecture ${BUILDARCH:-unknown}" >&2; exit 1 ;; \
    esac \
 && apt-get -o Acquire::Retries=5 update \
 && DEBIAN_FRONTEND=noninteractive apt-get -o Acquire::Retries=5 install -y --no-install-recommends \
      ca-certificates=20250419+deb13u1 \
      python3=3.13.5-1 \
      python3.13=3.13.5-2+deb13u5 \
 && rm -rf /var/lib/apt/lists/*
COPY --chown=0:0 .build/meson.lock /opt/pip/meson.lock
RUN python3 -c 'import sys, urllib.request; urllib.request.urlretrieve(sys.argv[1], sys.argv[2])' \
      "$PIP_ZIPAPP_URL" /opt/pip/pip.pyz \
 && echo "$PIP_ZIPAPP_SHA256  /opt/pip/pip.pyz" | sha256sum --check --strict \
 && python3 /opt/pip/pip.pyz install --no-cache-dir --disable-pip-version-check --no-deps \
      --require-hashes --only-binary=:all: --target /opt/meson/site -r /opt/pip/meson.lock \
 && rm -rf /opt/meson/site/bin /opt/meson/site/share

# Stage 3: the two command-line agents, installed for the target architecture from the committed
# lockfile, so the runner's install check finds them and fetches nothing at run time. Only the
# native binaries are carried into the runtime, never Node.
FROM node:22.23.4-bookworm-slim@sha256:5ec23b7c622b00547753bc6ffd78085dd868a68aeb41c8e0a1418f033e13d96d AS cli
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
WORKDIR /opt/cli
COPY --chown=0:0 .build/cli/package.json .build/cli/package-lock.json ./
RUN npm ci --omit=dev --no-fund --no-audit \
 && npm cache clean --force \
 && codex_bin="$(find node_modules/@openai -type f -path '*/vendor/*/bin/codex' -print -quit)" \
 && rg_bin="$(find node_modules/@openai -type f -path '*/codex-path/rg' -print -quit)" \
 && claude_bin="$(find node_modules/@anthropic-ai/claude-code/bin -type f -name 'claude.exe' -print -quit)" \
 && test -n "$codex_bin" && test -x "$codex_bin" \
 && test -n "$rg_bin" && test -x "$rg_bin" \
 && test -n "$claude_bin" && test -x "$claude_bin" \
 && install -d /opt/agents \
 && cp -a "$(dirname "$(dirname "$codex_bin")")" /opt/agents/codex \
 && install -D -m 0755 "$claude_bin" /opt/agents/claude/claude \
 && test -x /opt/agents/codex/bin/codex \
 && test -x /opt/agents/codex/codex-path/rg \
 && test -x /opt/agents/claude/claude \
 && chmod -R go-w /opt/agents

# Stage 4: the runtime the agent works in.
FROM debian:trixie-slim@sha256:a72b4433de1cf7d6bae0c4cee74d0547f58601a643b3375f070c51600d63b6b2 AS runtime
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
ARG TARGETARCH
ARG SOURCE_DATE_EPOCH=1791169496
ARG MESON_OPTIONS="-Ddoc=disabled -Dnls=disabled -Dtests=enabled -Dtools=enabled -Dtests-external-fonts=disabled -Dtests-bwrap=disabled -Dcache-build=disabled -Dfontations=disabled -Dxml-backend=expat"
LABEL org.opencontainers.image.title="fontconfig repair workspace" \
      org.opencontainers.image.source="https://gitlab.freedesktop.org/fontconfig/fontconfig" \
      org.opencontainers.image.revision="c8b9654feda3612f65eb70c4f8db8910d1a7daf1" \
      org.opencontainers.image.licenses="LicenseRef-fontconfig-COPYING" \
      org.opencontainers.image.base.name="docker.io/library/debian:trixie-slim" \
      org.opencontainers.image.base.digest="sha256:a72b4433de1cf7d6bae0c4cee74d0547f58601a643b3375f070c51600d63b6b2"
COPY --chown=0:0 .build/debian.sources /etc/apt/sources.list.d/debian.sources
RUN case "${TARGETARCH:-$(dpkg --print-architecture)}" in \
      amd64) ninja_version=1.12.1-1 ;; \
      arm64) ninja_version=1.12.1-1+b1 ;; \
      *) echo "no pinned ninja-build for ${TARGETARCH:-unknown}" >&2; exit 1 ;; \
    esac \
 && apt-get -o Acquire::Retries=5 update \
 && DEBIAN_FRONTEND=noninteractive apt-get -o Acquire::Retries=5 install -y --no-install-recommends \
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

# The two command-line agents, linked into PATH with their web tools denied by a managed config.
COPY --from=cli --chown=0:0 /opt/agents /opt/agents
RUN ln -sf /opt/agents/codex/bin/codex /usr/local/bin/codex \
 && ln -sf /opt/agents/codex/codex-path/rg /usr/local/bin/rg \
 && ln -sf /opt/agents/claude/claude /usr/local/bin/claude \
 && test -x /usr/local/bin/codex && test -x /usr/local/bin/rg && test -x /usr/local/bin/claude \
 && install -d -m 0755 /etc/codex /etc/claude-code \
 && printf 'web_search = "disabled"\n' > /etc/codex/managed_config.toml \
 && printf '{"permissions": {"deny": ["WebSearch", "WebFetch"]}}\n' > /etc/claude-code/managed-settings.json \
 && chmod 0444 /etc/codex/managed_config.toml /etc/claude-code/managed-settings.json \
 && grep -qx 'web_search = "disabled"' /etc/codex/managed_config.toml \
 && python3 -c 'import json, sys; d = set(json.load(open("/etc/claude-code/managed-settings.json"))["permissions"]["deny"]); sys.exit(0 if {"WebSearch", "WebFetch"} <= d else "managed-settings.json does not deny WebSearch and WebFetch")' \
 && if command -v node > /dev/null; then echo "node must not be in the runtime image" >&2; exit 1; fi

# The unprivileged user the work runs as; it owns /app and nothing else.
RUN groupadd --gid 10001 dev \
 && useradd --uid 10001 --gid 10001 --home-dir /home/dev --create-home --shell /bin/bash dev \
 && chage --lastday "$(( SOURCE_DATE_EPOCH / 86400 ))" dev \
 && install -d -o 10001 -g 10001 -m 0755 /app /app/fontconfig-build
COPY --from=source --chown=10001:10001 /opt/source /app/fontconfig
ENV PYTHONDONTWRITEBYTECODE=1
USER 10001:10001
RUN before="$(find /app/fontconfig -type f -print0 | sort -z | xargs -0 sha256sum | sha256sum)" \
 && meson setup /app/fontconfig-build /app/fontconfig $MESON_OPTIONS > /tmp/meson-setup.log 2>&1 \
      || { tail -n 60 /tmp/meson-setup.log; exit 1; } \
 && ninja -C /app/fontconfig-build > /tmp/ninja.log 2>&1 \
      || { tail -n 60 /tmp/ninja.log; exit 1; } \
 && rm -f /tmp/meson-setup.log /tmp/ninja.log \
 && after="$(find /app/fontconfig -type f -print0 | sort -z | xargs -0 sha256sum | sha256sum)" \
 && test "$before" = "$after" \
 && printf '%s\n' "$MESON_OPTIONS" > /app/fontconfig-build/MESON_OPTIONS
WORKDIR /app/fontconfig
ENTRYPOINT []
CMD ["/bin/bash"]
