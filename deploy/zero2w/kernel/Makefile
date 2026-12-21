# make: ghcr.io/ulm0/argus/kernel:<version>-zero2w, the Raspberry Pi Zero 2 W kernel (build.sh, FLAVOR=zero2w).
# Needs an arm64 docker daemon. The version is VERSION.stable.
export DOCKER_HOST ?= $(shell docker context inspect --format "{{.Endpoints.docker.Host}}")
# linuxkit master: no release since v1.8.2 (2025-09). Built from source at build.sh's LINUXKIT_REF, the same commit
# whose kernel packaging build.sh uses; the ref is in the file name so bumping it rebuilds.
LINUXKIT_REF := $(shell sed -n 's/^LINUXKIT_REF=\([0-9a-f]*\).*/\1/p' build.sh)
LK := bin/linuxkit-$(shell echo $(LINUXKIT_REF) | cut -c1-12)
GOLANG := golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa
IMAGE := ghcr.io/ulm0/argus/kernel
VERSION := $(shell cat VERSION.stable)

.PHONY: zero2w clean
zero2w: | $(LK)
	FLAVOR=zero2w LINUXKIT=$(LK) ./build.sh $(VERSION)
	echo FROM linuxkit/kernel:$(VERSION)-lk-zero2w | docker build -q -t $(IMAGE):$(VERSION)-zero2w \
		--label org.opencontainers.image.source="https://github.com/ulm0/argus" -

$(LK):
	mkdir -p bin
	curl -fsSL https://codeload.github.com/linuxkit/linuxkit/tar.gz/$(LINUXKIT_REF) | docker run --rm -i \
		-e CGO_ENABLED=0 -e GOOS=$$(uname -s | tr A-Z a-z) -e GOARCH=$$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/') \
		$(GOLANG) sh -c 'mkdir /s && cd /s && tar xz --strip-components=1 && cd src/cmd/linuxkit && \
		go build -trimpath -ldflags "-s -w -X github.com/linuxkit/linuxkit/src/cmd/linuxkit/version.GitCommit=$(LINUXKIT_REF) \
		-X github.com/linuxkit/linuxkit/src/cmd/linuxkit/version.Version=master" -o /lk . >&2 && cat /lk' >$@.tmp
	chmod +x $@.tmp && mv $@.tmp $@

clean:
	rm -rf bin .build config/config-*
