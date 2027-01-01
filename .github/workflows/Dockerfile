# GitHub action dockerfile
# Requires docker experimental features as buildx and BuildKit so not suitable for developers regular use.
# https://docs.docker.com/develop/develop-images/build_enhancements/#to-enable-buildkit-builds

###########################
# Build binaries stage
###########################
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine3.24@sha256:73ccbb50bd7aee45389a12248d61e76f144a841429551fd6208201b535b09868 AS build
ADD . /app
WORKDIR /app
# Arguments required to build binaries targetting the correct OS and CPU architectures
ARG TARGETOS TARGETARCH
# Build into a flat directory. When cross-compiling, go install would put the
# binaries into a per-platform subdirectory such as /go/bin/linux_arm64.
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH go build -v -o /out/blkd . \
  && GOOS=$TARGETOS GOARCH=$TARGETARCH go build -v -o /out/blkctl ./cmd/btcctl \
  && GOOS=$TARGETOS GOARCH=$TARGETARCH go build -v -o /out/ ./cmd/addblock ./cmd/findcheckpoint ./cmd/gencerts

###########################
# Build docker image stage
###########################
FROM alpine:3.24
COPY --from=build /out/ /bin/
# 15714 Mainnet Blackcoin peer-to-peer port
# 15715 Mainnet RPC port
EXPOSE 15714 15715
ENTRYPOINT ["blkd"]
