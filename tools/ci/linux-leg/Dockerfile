# The Linux image the local pipeline runs Linux steps in (.github/local-ci.yml, step-docker). Go and Node are copied from their official
# images, so the toolchain is exactly the one the workflows pin; the rest is Ubuntu 24.04 like the GitHub runner, with a non-root user
# (uid 1001, like the runner) because root hides permission errors.
# When go.mod's Go version changes, change GO_VERSION here and the tag in .github/local-ci.yml (a test checks they agree).
ARG GO_VERSION=1.27.5
FROM golang:${GO_VERSION}-bookworm AS go
FROM node:22-bookworm-slim AS node
FROM ubuntu:24.04
ARG GO_VERSION=1.27.5
LABEL localci.go-version=${GO_VERSION}
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates git build-essential curl jq unzip \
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
ENV PATH=/usr/local/go/bin:/go/bin:$PATH GOPATH=/go GOTOOLCHAIN=local CI=true
USER runner
WORKDIR /work
