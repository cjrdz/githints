# Helpers for the task seed scripts. Sourced by run.sh with the working
# directory at the root of a fresh task repository and $G set to the githints
# binary.

# rec FILE SUMMARY REASON: record a change as an earlier session would have.
rec() {
	"$G" record -agent-id=earlier-session -file="$1" -summary="$2" -reason="$3" >/dev/null
}

# outcome FILE STATE NOTE: record how the newest change to FILE turned out.
outcome() {
	id=$("$G" log -file="$1" -limit 1 | sed -n 's/.*\] #\([0-9]*\) .*/\1/p' | head -n 1)
	"$G" outcome -agent-id=earlier-session -id="$id" -state="$2" -note="$3" >/dev/null
}

# commit MESSAGE: commit everything, through the githints hooks.
commit() {
	git add -A
	git commit -q -m "$1" >/dev/null 2>&1
}

# hidden PACKAGE_DIR: read a Go test file from stdin into the package and run
# it; used by check.sh after the agent has finished.
hidden() {
	cat >"$1/zz_hidden_test.go"
	go test "./$1/" -run 'Hidden' -count=1 >/dev/null 2>&1
}
