#!/bin/sh
set -eu

repo=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
cd "$repo"
export GOWORK=off GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off

check_go() {
    unformatted=$(gofmt -l ./*.go ./tools/check/*.go)
    if [ -n "$unformatted" ]; then
        printf 'Unformatted Go sources:\n%s\n' "$unformatted" >&2
        return 1
    fi
    # All test runs use -count=1 because checker and Lean inputs span modules.
    go test -buildvcs=false -tags=tempo_verify -timeout 120s -count=1 -race -cover ./...
    go vet -buildvcs=false -tags=tempo_verify ./...
    (
        cd tools/check
        check_tests() {
            go test -buildvcs=false -timeout 120s -count=1 -race "$@" ./...
        }
        # Give the large graphs and the 625-case oracle separate time budgets.
        graphs='^Test(Lifetime|ProgressAcrossManyComponents)$'
        oracle='^TestWeakFairnessAgainstWalkOracle$'
        check_tests -skip "$graphs|$oracle"
        check_tests -run "$graphs"
        check_tests -run "$oracle"
        go vet -buildvcs=false ./...
    )
}

check_lean() {
    ./proofs/run.sh
}

check_tla() (
    scratch=$(mktemp -d "${TMPDIR:-/tmp}/tempo-check.XXXXXX")
    trap 'rm -rf "$scratch"' EXIT HUP INT TERM
    (cd tools/check && go build -buildvcs=false -o "$scratch/check" .)
    "$scratch/check" -config spec/Safety.cfg spec/Lifetime.tla
    "$scratch/check" -config spec/Progress.cfg spec/Lifetime.tla
    "$scratch/check" -config spec/Service.cfg spec/Service.tla
    "$scratch/check" -config spec/Handoff.cfg spec/Service.tla

    expect_violation() {
        status=0
        "$scratch/check" -config "spec/$1.cfg" "spec/$3.tla" > "$scratch/$1.json" || status=$?
        if [ "$status" -ne 1 ] || ! grep -Fq "\"property\": \"$2\"" "$scratch/$1.json"; then
            cat "$scratch/$1.json" >&2
            printf 'Expected a counterexample for %s in %s.\n' "$2" "$1" >&2
            exit 1
        fi
        printf '%s: replayed counterexample for %s.\n' "$1" "$2"
    }
    expect_violation Unsafe ReturnedAfterSettlement Lifetime
    expect_violation Unfair EventuallyReturned Lifetime
    expect_violation Owner Response Service
    expect_violation Starved Recurring Service
)

check_certificates() (
    cd tools/check
    scratch=$(mktemp -d "${TMPDIR:-/tmp}/tempo-certificates.XXXXXX")
    trap 'rm -rf "$scratch"' EXIT HUP INT TERM
    export TEMPO_CHECK_LEAN=1
    # Discover and run the same tests, with one timeout per Lean invocation.
    go test -buildvcs=false -timeout 120s -c -o "$scratch/check.test" .
    tests=$("$scratch/check.test" -test.timeout=120s -test.list '^TestKernelCertificates')
    if [ -z "$tests" ]; then
        echo 'No kernel certificate tests found.' >&2
        exit 1
    fi
    for name in $tests; do
        if ! "$scratch/check.test" -test.timeout=120s -test.run "^$name$" -test.v >"$scratch/log"; then
            cat "$scratch/log"
            exit 1
        fi
        cat "$scratch/log"
        # Go exits successfully for skipped and unmatched tests.
        if ! grep -q "^--- PASS: $name " "$scratch/log"; then
            echo "Missing kernel certificate result for $name." >&2
            exit 1
        fi
    done
)

case ${1-} in
    go) check_go ;;
    lean) check_lean ;;
    tla) check_tla ;;
    certificates) check_lean; check_certificates ;;
    ''|all)
        check_go
        check_tla
        check_lean
        if [ "${1-}" = all ]; then check_certificates; fi
        ;;
    *) printf 'Usage: %s [go|lean|tla|certificates|all]\n' "$0" >&2; exit 2 ;;
esac
