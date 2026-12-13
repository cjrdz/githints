#!/bin/sh
# Verify, sign and publish a draft githints release.
#
#   scripts/sign-release.sh v0.7.0 [secret key]
#   scripts/sign-release.sh -check v0.6.0
#
# The release workflow publishes every tag as a draft. This script, run by the
# maintainer on their own machine with the offline minisign key:
#
#   1. downloads the draft's assets and checks every one against checksums.txt;
#   2. checks the build-provenance attestation of checksums.txt;
#   3. rebuilds the binaries in a fresh clone at the tag (they are
#      reproducible) and checks that every binary inside the archives is one
#      of them;
#   4. signs checksums.txt (minisign -S -l: the Ed25519 form `githints update`
#      verifies with the standard library) and checks the signature against
#      the key the install scripts and `githints update` trust;
#   5. uploads checksums.txt.minisig and publishes the release.
#
# -check runs steps 1 to 3 against any release, draft or published, and
# signs nothing: a rehearsal, and a way to check a release someone else
# published.
#
# Needs gh (signed in), minisign, git, tar, unzip, sha256sum or shasum, and
# the GoReleaser version release.yml pins. The rebuild uses the Go toolchain
# the tag's go.mod names (GOTOOLCHAIN, as setup-go does in the workflow), so
# a newer local Go does not change the bytes. GITHINTS_SIGN_NO_REBUILD=1
# skips step 3, and says so; do that only if you have checked the binaries
# another way.
set -eu

REPO="cjrdz/githints"
die() { echo "sign-release: $*" >&2; exit 1; }

check=0
if [ "${1:-}" = "-check" ]; then
	check=1
	shift
fi
tag=${1:-}
key=${2:-"$HOME/.minisign/githints-release.key"}
case "$tag" in
v[0-9]*.[0-9]*.[0-9]*) : ;;
*) die "usage: $0 vX.Y.Z [secret key]  |  $0 -check vX.Y.Z" ;;
esac
case "$tag" in *[!0-9A-Za-z.+-]*) die "invalid tag $tag" ;; esac
[ "$check" = 1 ] || [ -f "$key" ] || die "no secret key at $key"
for tool in gh minisign git tar unzip; do
	command -v "$tool" >/dev/null 2>&1 || die "$tool is not installed"
done
if command -v sha256sum >/dev/null 2>&1; then
	sha() { sha256sum | cut -d' ' -f1; }
	checkall() { sha256sum -c --quiet checksums.txt; }
elif command -v shasum >/dev/null 2>&1; then
	sha() { shasum -a 256 | cut -d' ' -f1; }
	checkall() { shasum -a 256 -c --quiet checksums.txt; }
else
	die "no sha256 tool (sha256sum or shasum)"
fi

gh attestation --help >/dev/null 2>&1 ||
	die "this gh has no 'attestation' command (it arrived in gh 2.49); install a current gh"

root=$(git rev-parse --show-toplevel)
pubkey=$(sed -n 's/^RELEASE_KEY="\(.*\)"$/\1/p' "$root/install.sh")
[ -n "$pubkey" ] || die "install.sh has no RELEASE_KEY"

if [ "$check" = 0 ]; then
	[ "$(gh release view "$tag" --repo "$REPO" --json isDraft --jq .isDraft)" = "true" ] ||
		die "$tag is not a draft release (already published, or not created yet)"
fi

work=$(mktemp -d)
cleanup() { rm -rf "$work"; }
trap cleanup EXIT INT TERM

echo "1/5 download $tag"
gh release download "$tag" --repo "$REPO" --dir "$work/assets"
if [ "$check" = 0 ] && [ -e "$work/assets/checksums.txt.minisig" ]; then
	die "$tag already has a signature"
fi
(cd "$work/assets" && checkall) || die "an asset does not match checksums.txt"
for f in "$work"/assets/*; do
	name=$(basename "$f")
	case "$name" in checksums.txt | checksums.txt.minisig) continue ;; esac
	grep -q "  $name\$" "$work/assets/checksums.txt" || die "$name is not listed in checksums.txt"
done
echo "    every asset matches checksums.txt"

echo "2/5 build provenance"
gh attestation verify "$work/assets/checksums.txt" --repo "$REPO" >/dev/null ||
	die "the provenance attestation of checksums.txt did not verify"
echo "    checksums.txt was built by $REPO's release workflow"

echo "3/5 rebuild and compare"
if [ "${GITHINTS_SIGN_NO_REBUILD:-}" = "1" ]; then
	echo "    SKIPPED (GITHINTS_SIGN_NO_REBUILD=1)"
else
	command -v goreleaser >/dev/null 2>&1 || die "goreleaser is not installed (or set GITHINTS_SIGN_NO_REBUILD=1)"
	want=$(sed -n 's/^ *version: \(v[0-9][0-9.]*\).*/\1/p' "$root/.github/workflows/release.yml" | head -n 1)
	have=$(goreleaser --version 2>/dev/null | sed -n 's/^GitVersion: *\(v*[0-9][0-9.]*\).*/\1/p')
	case "$have" in v*) : ;; *) have="v$have" ;; esac
	[ -n "$want" ] && [ "$have" = "$want" ] ||
		die "goreleaser is $have; the release workflow uses $want, and another version can build other bytes"
	# A clone, as the workflow's checkout is: Go stamps no VCS information
	# (the module version, vcs.revision) in a `git worktree`, so a build
	# there differs from the release by those bytes.
	git clone -q --no-checkout "$root" "$work/src"
	git -C "$work/src" -c advice.detachedHead=false checkout -q "$tag"
	gover=$(sed -n 's/^toolchain go\([0-9.]*\)$/\1/p' "$work/src/go.mod")
	[ -n "$gover" ] || gover=$(sed -n 's/^go \([0-9.]*\)$/\1/p' "$work/src/go.mod")
	[ -n "$gover" ] || die "cannot read the Go version from $tag's go.mod"
	echo "    building with go$gover and goreleaser $have"
	(cd "$work/src" && GOTOOLCHAIN="go$gover" goreleaser build --clean >"$work/build.log" 2>&1) || {
		cat "$work/build.log" >&2
		die "goreleaser build failed"
	}
	find "$work/src/dist" -type f \( -name githints -o -name githints.exe \) -exec sh -c 'for b; do sha256sum "$b" 2>/dev/null || shasum -a 256 "$b"; done' sh {} + |
		cut -d' ' -f1 | sort -u >"$work/built"
	n=0
	for a in "$work"/assets/*.tar.gz "$work"/assets/*.zip; do
		[ -f "$a" ] || continue
		case "$a" in
		*.zip) sum=$(unzip -p "$a" githints.exe | sha) ;;
		*) sum=$(tar -xzOf "$a" githints | sha) ;;
		esac
		grep -qx "$sum" "$work/built" || die "the binary in $(basename "$a") does not match a local build of $tag"
		n=$((n + 1))
	done
	[ "$n" -gt 0 ] || die "no archives found"
	echo "    $n archive(s) hold binaries identical to a local build"
fi

if [ "$check" = 1 ]; then
	echo "checked $tag; -check signs nothing"
	exit 0
fi

echo "4/5 sign"
minisign -S -l -s "$key" -m "$work/assets/checksums.txt" -x "$work/checksums.txt.minisig" \
	-t "githints $tag checksums.txt"
minisign -Vq -m "$work/assets/checksums.txt" -x "$work/checksums.txt.minisig" -P "$pubkey" ||
	die "the new signature does not verify with install.sh's RELEASE_KEY; is this the right key?"

echo "5/5 publish"
gh release upload "$tag" "$work/checksums.txt.minisig" --repo "$REPO"
gh release edit "$tag" --repo "$REPO" --draft=false
echo "published $tag"
