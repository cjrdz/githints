#!/bin/sh
# check-dco.sh BASE HEAD
#
# Fails when a non-merge commit in BASE..HEAD lacks a Signed-off-by trailer
# naming its author exactly ("Name <email>"). Commits authored by a GitHub bot
# (an address ending in [bot]@users.noreply.github.com) are skipped.
#
# Only commit hashes are printed at the start of a line. Author names come from
# the PR, and a line starting with "::" would be read by the runner as a
# workflow command.
set -eu

if [ "$#" -ne 2 ]; then
	echo "usage: check-dco.sh BASE HEAD" >&2
	exit 2
fi
base=$1
head=$2

missing=0
checked=0
for c in $(git rev-list --no-merges "$base..$head"); do
	email=$(git log -1 --format='%ae' "$c")
	case "$email" in
	*'[bot]@users.noreply.github.com') continue ;;
	esac
	checked=$((checked + 1))
	author=$(git log -1 --format='%an <%ae>' "$c")
	if ! git log -1 --format='%(trailers:key=Signed-off-by,valueonly,unfold)' "$c" |
		grep -Fqx -- "$author"; then
		echo "$c: no Signed-off-by trailer naming the commit's author"
		missing=$((missing + 1))
	fi
done

if [ "$missing" -ne 0 ]; then
	echo
	echo "$missing of $checked commit(s) are not signed off by their author."
	echo "Sign off with 'git commit -s'; to fix existing commits:"
	echo "  git rebase --signoff $base"
	echo "  git push --force-with-lease"
	echo "See CONTRIBUTING.md#sign-off."
	exit 1
fi
echo "$checked commit(s) signed off."
