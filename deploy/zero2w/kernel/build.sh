#!/bin/sh
# Build linuxkit/kernel:<version>-lk for the docker daemon's architecture from LinuxKit's kernel packaging and
# config/lk.config + config/lk-<uname -m>.config [+ config/lk-<flavor>.config]: a complete option list over
# allnoconfig; LinuxKit's own config is not used. The resolved config is left in config/config-<uname -m>.
#
#   ./build.sh [KERNEL_VERSION]        the version defaults to the VERSION.stable file
#   FLAVOR=zero2w ./build.sh           a board flavor: config/lk-<flavor>.config alone, a complete list over allnoconfig
#                                      in place of lk.config + lk-<arch>.config (a board kernel has only what it needs);
#                                      the image is linuxkit/kernel:<version>-lk-<flavor>, the config
#                                      config/config-<flavor>-<uname -m>
#
# A version whose series LinuxKit doesn't package yet borrows the newest series' packaging (Dockerfile,
# build-args); olddefconfig gives new options their defaults. Review the resolved config after that.
# Needs docker and LINUXKIT (default bin/linuxkit, see the Makefile); 15-25 min.
set -eu

DIR=$(cd "$(dirname "$0")" && pwd)
F=$DIR/config
KERNEL_VERSION=${1:-$(cat "$DIR/VERSION.stable")}
# linuxkit/linuxkit master: its kernel packaging here and, through the Makefile, the linuxkit binary. Renovate bumps
# it; being in build.sh, it is part of the image hash (CI).
LINUXKIT_REF=04831a0082a79ab11166d2b679df5edeb5a61c1e
LINUXKIT=$(cd "$(dirname "${LINUXKIT:-bin/linuxkit}")" && pwd)/$(basename "${LINUXKIT:-bin/linuxkit}")
SERIES=$(echo "$KERNEL_VERSION" | cut -d. -f1-2).x
SRC=$DIR/.build/linuxkit
case $(docker version -f '{{.Server.Arch}}') in
arm64 | aarch64) PLATFORM=linux/arm64 KARCH=arm64 UNAME=aarch64 ;;
amd64 | x86_64) PLATFORM=linux/amd64 KARCH=x86_64 UNAME=x86_64 ;;
*) echo "unsupported docker server arch" >&2 && exit 1 ;;
esac
FLAVOR=${FLAVOR:-}
HASH=lk CONF=$UNAME WANT="/f/lk.config /f/lk-$UNAME.config" STRICT=
if [ -n "$FLAVOR" ]; then
	[ -f "$F/lk-$FLAVOR.config" ] || { echo "no config/lk-$FLAVOR.config" >&2 && exit 1; }
	HASH=lk-$FLAVOR CONF=$FLAVOR-$UNAME WANT=/f/lk-$FLAVOR.config STRICT=KCONFIG_ALLCONFIG=/tmp/want
fi

# 1. LinuxKit's kernel packaging at a pinned commit
if [ ! -d "$SRC/.git" ]; then
	git clone -q https://github.com/linuxkit/linuxkit.git "$SRC"
fi
git -C "$SRC" fetch -q --depth 1 origin "$LINUXKIT_REF"
git -C "$SRC" checkout -q --force "$LINUXKIT_REF"
K=$SRC/kernel

# 2. series dir; for a series LinuxKit doesn't have, copy the newest one
if [ ! -d "$K/$SERIES" ]; then
	BASE=$(cd "$K" && printf '%s\n' [0-9]*.x | grep -v -- -rt | sort -V | tail -n 1)
	echo "LinuxKit has no $SERIES; starting from $BASE"
	cp -R "$K/$BASE" "$K/$SERIES"
	rm -rf "$K/$SERIES/patches" # patches are series-specific
fi
# this directory's own patches: LinuxKit's Dockerfile applies the series' patches/ in name order
mkdir -p "$K/$SERIES/patches"
cp "$DIR"/patches/*.patch "$K/$SERIES/patches/"
sed -i.bak -e "s/^KERNEL_VERSION=.*/KERNEL_VERSION=$KERNEL_VERSION/" -e "s/^KERNEL_SERIES=.*/KERNEL_SERIES=$SERIES/" "$K/$SERIES/build-args"
rm -f "$K/$SERIES/build-args.bak"

# 3. allnoconfig + lk.config + lk-<arch>.config, normalized with olddefconfig (LinuxKit's build rejects a config that
#    isn't), in LinuxKit's own builder image: the config records the compiler and pahole versions
BUILD_IMAGE=$(sed -n 's/^BUILD_IMAGE=//p' "$K/$SERIES/build-args")
# BTF (CONFIG_DEBUG_INFO_BTF, e.g. Cilium's) needs pahole, and python3 for resolve_btfids' libbpf headers; neither
# is in the builder's package mirror: take them from Alpine (the builder's release, 3.21 for BUILD_IMAGE
# linuxkit/alpine:35b33c6b). pahole writes the BTF, so its version is pinned (and so part of the image hash): when
# Alpine replaces it, or LinuxKit moves the builder to another release, the apk add fails instead of building a
# different kernel under the same hash; set the version that release has. python3 only runs build scripts.
PAHOLE_VERSION=1.27-r0
PAHOLE='v=v$(cut -d. -f1,2 /etc/alpine-release) && apk add -q --repository https://dl-cdn.alpinelinux.org/alpine/$v/main --repository https://dl-cdn.alpinelinux.org/alpine/$v/community pahole='$PAHOLE_VERSION' python3'
grep -q pahole "$K/common/Dockerfile" ||
	awk -v run="RUN $PAHOLE" '{print} /^    zlib-dev$/ && !done {print run; done=1}' "$K/common/Dockerfile" >"$K/common/Dockerfile.new" &&
	mv "$K/common/Dockerfile.new" "$K/common/Dockerfile"
docker run --rm --platform "$PLATFORM" -v "$F:/f" "$BUILD_IMAGE" sh -euc "
	apk add -q bash build-base bc bison flex perl linux-headers openssl-dev elfutils-dev curl xz >/dev/null
	$PAHOLE >/dev/null
	cd /tmp && curl -fsSL https://cdn.kernel.org/pub/linux/kernel/v${KERNEL_VERSION%%.*}.x/linux-$KERNEL_VERSION.tar.xz | tar xJ
	# one line per option; the last one given wins
	cat $WANT | grep '^CONFIG_' |
		awk -F= '!(\$1 in v) {k[++n] = \$1} {v[\$1] = \$0} END {for (i = 1; i <= n; i++) print v[k[i]]}' >/tmp/want
	# a flavor is strict (KCONFIG_ALLCONFIG): an option it doesn't list is off even inside a menu allnoconfig left
	# closed (NET, ...), where olddefconfig would otherwise give it its default (IPV6 and the like)
	cd linux-$KERNEL_VERSION && make ARCH=$KARCH allnoconfig $STRICT >/dev/null
	while IFS== read -r o v; do scripts/config --set-val \"\${o#CONFIG_}\" \"\$v\"; done </tmp/want
	# plain make (the native ARCH: x86, not x86_64): LinuxKit's build diffs the config's header line too
	make olddefconfig >/dev/null
	# a select/depends chain that isn't met silently drops an option: fail instead
	# (=n also holds when the symbol is absent: its menu is off). A symbol no Kconfig defines any more (a newer series
	# folded it into another or made it unconditional, as 7.x did with NFS_V4_1) is only reported: check those
	find . -name 'Kconfig*' -exec cat {} + >/tmp/kconfig
	while read -r l; do
		case \"\$l\" in
		*=n) ! grep -q \"^\${l%=n}=\" .config ;;
		*) grep -qx \"\$l\" .config ;;
		esac && continue
		s=\${l%%=*}
		grep -qE \"^[[:space:]]*(menu)?config \${s#CONFIG_}[[:space:]]*\$\" /tmp/kconfig ||
			{ echo \"not in linux-$KERNEL_VERSION's Kconfig, skipped: \$l\"; continue; }
		echo \"not applied: \$l\"; exit 1
	done </tmp/want
	cp .config /f/config-$CONF"
cp "$F/config-$CONF" "$K/$SERIES/config-$UNAME"

# 4. build with LinuxKit's own kernel packaging (same as kernel/Makefile buildplainkernel-%)
(cd "$K" && "$LINUXKIT" pkg build . --docker --force --force-dirty --platforms "$PLATFORM" \
	--build-yml ./common/build-kernel.yml --hash "$HASH" --tag "$KERNEL_VERSION-{{.Hash}}" \
	--build-arg-file "$SERIES/build-args" --progress plain)
echo "built linuxkit/kernel:$KERNEL_VERSION-$HASH ($PLATFORM)"
