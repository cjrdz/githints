#!/bin/sh
# Verify, sign and publish a draft githints release.
#
#   scripts/sign-release.sh v0.7.0 [secret key]
#
# The release workflow publishes every tag as a draft. This script, run by the
# maintainer on their own machine with the offline minisign key:
#
#   1. downloads the draft's assets and checks every one against checksums.txt;
#   2. checks the build-provenance attestation of checksums.txt;
#   3. rebuilds the binaries at the tag (they are reproducible) and checks that
#      every binary inside the archives is one of them;
#   4. signs checksums.txt (minisign -S -l: the Ed25519 form `githints update`
#      verifies with the standard library) and checks the signature against
#      the key the install scripts and `githints update` trust;
#   5. uploads checksums.txt.minisig and publishes the release.
#
# Needs gh (signed in), minisign, git, tar, unzip, sha256sum or shasum, and
# the GoReleaser version release.yml pins. GITHINTS_SIGN_NO_REBUILD=1 skips
# step 3, and says so; do that only if you have checked the binaries another
# way.
set -eu

REPO="cjrdz/githints"
die() { echo "sign-release: $*" >&2; exit 1; }

tag=${1:-}
key=${2:-"$HOME/.minisign/githints-release.key"}
case "$tag" in
v[0-9]*.[0-9]*.[0-9]*) : ;;
*) die "usage: $0 vX.Y.Z [secret key]" ;;
esac
case "$tag" in *[!0-9A-Za-z.+-]*) die "invalid tag $tag" ;; esac
[ -f "$key" ] || die "no secret key at $key"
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

root=$(git rev-parse --show-toplevel)
pubkey=$(sed -n 's/^RELEASE_KEY="\(.*\)"$/\1/p' "$root/install.sh")
[ -n "$pubkey" ] || die "install.sh has no RELEASE_KEY"

[ "$(gh release view "$tag" --repo "$REPO" --json isDraft --jq .isDraft)" = "true" ] ||
	die "$tag is not a draft release (already published, or not created yet)"

work=$(mktemp -d)
cleanup() {
	git -C "$root" worktree remove --force "$work/src" >/dev/null 2>&1 || true
	rm -rf "$work"
}
trap cleanup EXIT INT TERM

echo "1/5 download $tag"
gh release download "$tag" --repo "$REPO" --dir "$work/assets"
[ ! -e "$work/assets/checksums.txt.minisig" ] || die "$tag already has a signature"
(cd "$work/assets" && checkall) || die "an asset does not match checksums.txt"
for f in "$work"/assets/*; do
	name=$(basename "$f")
	[ "$name" = checksums.txt ] && continue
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
	git -C "$root" worktree add --detach "$work/src" "$tag" >/dev/null
	(cd "$work/src" && goreleaser build --clean >/dev/null) || die "goreleaser build failed"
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

echo "4/5 sign"
minisign -S -l -s "$key" -m "$work/assets/checksums.txt" -x "$work/checksums.txt.minisig" \
	-t "githints $tag checksums.txt"
minisign -Vq -m "$work/assets/checksums.txt" -x "$work/checksums.txt.minisig" -P "$pubkey" ||
	die "the new signature does not verify with install.sh's RELEASE_KEY; is this the right key?"

echo "5/5 publish"
gh release upload "$tag" "$work/checksums.txt.minisig" --repo "$REPO"
gh release edit "$tag" --repo "$REPO" --draft=false
echo "published $tag"
