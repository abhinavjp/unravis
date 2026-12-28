# The Linux image the local pipeline runs Linux steps in (.github/local-ci.yml, step-docker). Go and Node are copied from their official
# images, so the toolchain is exactly the one the workflows pin; the rest is Ubuntu 24.04 like the GitHub runner, with a non-root user
# (uid 1001, like the runner) because root hides permission errors.
# PowerShell is the version of GitHub's Ubuntu 24.04 runner, from its official release, pinned by checksum: without it the tests that need
# pwsh are skipped here and run only on GitHub (CUTOVER.md, G10).
# The image tag in .github/local-ci.yml names both versions (a test checks they agree), because an image is built only when its tag is not
# on the PC. When go.mod's Go version changes, change GO_VERSION here and the tag.
ARG GO_VERSION=1.27.5
FROM golang:${GO_VERSION}-bookworm AS go
FROM node:22-bookworm-slim AS node
FROM ubuntu:24.04
ARG GO_VERSION=1.27.5
LABEL localci.go-version=${GO_VERSION}
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates git build-essential curl jq unzip libicu74 libssl3t64 \
 && rm -rf /var/lib/apt/lists/*
COPY --from=go /usr/local/go /usr/local/go
COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=node /usr/local/lib/node_modules /usr/local/lib/node_modules
RUN ln -s ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm \
 && ln -s ../lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx \
 && groupadd -g 1001 runner && useradd -m -u 1001 -g 1001 -s /bin/bash runner \
 && mkdir -p /go/pkg/mod /home/runner/.cache/go-build \
 && chown -R runner:runner /go /home/runner \
 && git config --system --add safe.directory '*'
ARG PWSH_VERSION=7.6.10
ARG PWSH_SHA256=e261cabc91c78a9afe8d1e5f24731ab0d38204735ab2ec94b0af55102652e10d
RUN curl -fsSL --retry 3 -o /tmp/pwsh.tar.gz "https://github.com/PowerShell/PowerShell/releases/download/v${PWSH_VERSION}/powershell-${PWSH_VERSION}-linux-x64.tar.gz" \
 && echo "${PWSH_SHA256}  /tmp/pwsh.tar.gz" | sha256sum -c - \
 && mkdir -p /opt/powershell && tar -xzf /tmp/pwsh.tar.gz -C /opt/powershell && rm /tmp/pwsh.tar.gz \
 && chmod 755 /opt/powershell/pwsh && ln -s /opt/powershell/pwsh /usr/local/bin/pwsh
ENV POWERSHELL_TELEMETRY_OPTOUT=1 POWERSHELL_UPDATECHECK=Off
ENV PATH=/usr/local/go/bin:/go/bin:$PATH GOPATH=/go GOTOOLCHAIN=local CI=true
USER runner
WORKDIR /work
