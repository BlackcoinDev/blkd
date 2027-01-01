# This Dockerfile builds blkd from source and creates a small (55 MB) docker container based on alpine linux.
#
# Clone this repository and run the following command to build and tag a fresh blkd amd64 container:
#
# docker build . -t yourregistry/blkd
#
# You can use the following command to build an arm64v8 container:
#
# docker build . -t yourregistry/blkd --platform linux/arm64 --build-arg ARCH=arm64v8
#
# For more information how to use this docker image visit:
# https://github.com/BlackcoinDev/blkd/tree/blackcoin/docs
#
# 15714 Mainnet Blackcoin peer-to-peer port
# 15715 Mainnet RPC port

ARG ARCH=amd64
# using the SHA256 instead of tags
# https://github.com/opencontainers/image-spec/blob/main/descriptor.md#digests
# https://cloud.google.com/architecture/using-container-images
# https://github.com/google/go-containerregistry/blob/main/cmd/crane/README.md
# ➜  ~ crane digest golang:1.27.5-alpine3.24
# sha256:73ccbb50bd7aee45389a12248d61e76f144a841429551fd6208201b535b09868
# Build on the host platform and cross-compile for ARCH, so no emulation is
# needed for other architectures.
FROM --platform=$BUILDPLATFORM golang@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS build-container

ARG ARCH

ADD . /app
WORKDIR /app
RUN set -ex \
  && if [ "${ARCH}" = "amd64" ]; then export GOARCH=amd64; fi \
  && if [ "${ARCH}" = "arm32v7" ]; then export GOARCH=arm; fi \
  && if [ "${ARCH}" = "arm64v8" ]; then export GOARCH=arm64; fi \
  && echo "Compiling for $GOARCH" \
  && go build -v -o /out/blkd . \
  && go build -v -o /out/blkctl ./cmd/btcctl \
  && go build -v -o /out/ ./cmd/addblock ./cmd/findcheckpoint ./cmd/gencerts

FROM $ARCH/alpine:3.24

COPY --from=build-container /out/ /bin/

VOLUME ["/root/.blkd"]

EXPOSE 15714 15715

ENTRYPOINT ["blkd"]
