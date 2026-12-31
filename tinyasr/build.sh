#!/bin/sh
# This Source Code Form is subject to the terms of the Mozilla Public
# License, v. 2.0. If a copy of the MPL was not distributed with this
# file, You can obtain one at https://mozilla.org/MPL/2.0/.

# Builds TinyASR's library for the systems the engine runs on into lib/, from the commit pinned
# here: it has no builds of its own. Needs Docker (or Podman), nothing else; about two minutes.
#   sh tinyasr/build.sh
# After raising COMMIT: compare include/tinyasr.h and tinylid.h with tinyasr.go, put its LICENSE
# beside this file, and measure again (TestTinyASR in pipeline, docs/live-models.md).
set -e
COMMIT=c2e03f26442ab2e4b9e14c3919a85eede2f86d84
IMAGE=${IMAGE:-messense/cargo-zigbuild@sha256:e98041d7748fa23021dc2ceabd710cf86548bdec7e934da7cc6c152f15566e69}
cd "$(dirname "$0")"
# the container's output comes over its standard output, so that no folder has to be shared with it
MSYS_NO_PATHCONV=1 docker run --rm -i -e COMMIT=$COMMIT "$IMAGE" sh -s > lib.tar <<'IN'
set -e
exec 3>&1 1>&2
git init -q /src && cd /src
git fetch -q --depth 1 https://github.com/dkaraush/tinyasr "$COMMIT" && git checkout -q FETCH_HEAD
sed -i 's/^crate-type = .*/crate-type = ["cdylib"]/' Cargo.toml
rustc --version
mkdir /out
one() { # target, name of the file, system
	rustup target add "${1%.2.17}" >/dev/null 2>&1 || true
	RUSTFLAGS="-C strip=symbols --remap-path-prefix=/src=tinyasr" \
		cargo zigbuild -q --release --features c-api --target "$1" --target-dir "/build/$3"
	gzip -9 -n -c "/build/$3/${1%.2.17}/release/$2" > "/out/$3.gz"
}
one x86_64-pc-windows-gnu tinyasr.dll windows_amd64 & a=$!
one x86_64-unknown-linux-gnu.2.17 libtinyasr.so linux_amd64 & b=$!
one aarch64-unknown-linux-gnu.2.17 libtinyasr.so linux_arm64 & c=$!
one aarch64-apple-darwin libtinyasr.dylib darwin_arm64 & d=$!
one x86_64-apple-darwin libtinyasr.dylib darwin_amd64 & e=$!
for p in $a $b $c $d $e; do wait $p; done
tar -C /out -cf - . >&3
IN
mkdir -p lib && tar -C lib -xf lib.tar && rm lib.tar
ls -l lib
