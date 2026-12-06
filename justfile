# Every project command goes through just: just <domain> <subdomain> [targets...]
# Targets are <os>-<arch>, or "all". Tool versions: .tool-versions.

set shell := ["bash", "-euo", "pipefail", "-c"]
# On Windows "bash" resolves to the WSL launcher in System32; "sh" finds the one shipped with Git.
set windows-shell := ["sh", "-euo", "pipefail", "-c"]

targets := "linux-amd64 linux-arm64 darwin-amd64 darwin-arm64 windows-amd64 windows-arm64"
signing_id := "fhosts-proxy"

[doc('List all recipes')]
default:
    @just --list --unsorted

[doc('just lint proxy')]
lint domain:
    #!/usr/bin/env bash
    set -euo pipefail
    [[ "{{ domain }}" == proxy ]] || { echo "usage: just lint proxy" >&2; exit 2; }
    unformatted=$(gofmt -l proxy)
    [[ -z "$unformatted" ]] || { echo "gofmt needed: $unformatted" >&2; exit 1; }
    cd proxy && go vet ./...

[doc('just test proxy [target]  (with a target, exercises the binary built for it)')]
test domain target="":
    #!/usr/bin/env bash
    set -euo pipefail
    [[ "{{ domain }}" == proxy ]] || { echo "usage: just test proxy [target]" >&2; exit 2; }
    if [[ -n "{{ target }}" ]]; then
      ext=""; [[ "{{ target }}" == windows-* ]] && ext=.exe
      export FHOSTS_BIN="../dist/bin/{{ target }}/fhosts-proxy$ext"
    fi
    cd proxy && go test -count=1 ./...

[doc('just build proxy <target...|all>')]
build domain +wanted:
    #!/usr/bin/env bash
    set -euo pipefail
    [[ "{{ domain }}" == proxy ]] || { echo "usage: just build proxy <target...|all>" >&2; exit 2; }
    list="{{ wanted }}"; [[ "$list" == all ]] && list="{{ targets }}"
    for t in $list; do
      ext=""; [[ "$t" == windows-* ]] && ext=.exe
      (cd proxy && CGO_ENABLED=0 GOOS="${t%-*}" GOARCH="${t#*-}" \
        go build -trimpath -buildvcs=false -ldflags="-s -w" -o "../dist/bin/$t/fhosts-proxy$ext" .)
      echo "dist/bin/$t/fhosts-proxy$ext"
    done

[doc('just sign proxy <target...|all>  (code signature for macOS binaries; needs macOS)')]
sign domain +wanted:
    #!/usr/bin/env bash
    set -euo pipefail
    [[ "{{ domain }}" == proxy ]] || { echo "usage: just sign proxy <target...|all>" >&2; exit 2; }
    list="{{ wanted }}"; [[ "$list" == all ]] && list="{{ targets }}"
    for t in $list; do
      if [[ "$t" == darwin-* ]]; then
        codesign --force --sign - --identifier "{{ signing_id }}" "dist/bin/$t/fhosts-proxy"
        echo "$t: ad-hoc code signature applied"
      else
        echo "$t: no OS code signature; the release archive carries signed build provenance"
      fi
    done

[doc('just verify <signature <target...|all> | checksums | provenance <owner/repo>>')]
verify what *args:
    #!/usr/bin/env bash
    set -euo pipefail
    case "{{ what }}" in
      signature)
        list="{{ args }}"; [[ "$list" == all ]] && list="{{ targets }}"
        for t in $list; do
          [[ "$t" == darwin-* ]] || continue
          codesign --verify --strict --verbose=2 "dist/bin/$t/fhosts-proxy"
          codesign --display --verbose=2 "dist/bin/$t/fhosts-proxy"
        done ;;
      checksums)
        cd dist/release
        if command -v sha256sum >/dev/null; then sha256sum --check SHA256SUMS; else shasum -a 256 --check SHA256SUMS; fi ;;
      provenance)
        repo="{{ args }}"; [[ -n "$repo" ]] || { echo "usage: just verify provenance <owner/repo>" >&2; exit 2; }
        for f in dist/release/*; do gh attestation verify "$f" --repo "$repo"; done ;;
      *) echo "usage: just verify <signature <target...|all> | checksums | provenance <owner/repo>>" >&2; exit 2 ;;
    esac

[doc('just package <proxy <target...|all> | checksums>')]
package what *wanted:
    #!/usr/bin/env bash
    set -euo pipefail
    case "{{ what }}" in
      proxy)
        version=${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}
        list="{{ wanted }}"; [[ "$list" == all ]] && list="{{ targets }}"
        [[ -n "$list" ]] || { echo "usage: just package proxy <target...|all>" >&2; exit 2; }
        for t in $list; do
          ext=""; [[ "$t" == windows-* ]] && ext=.exe
          VERSION="$version" scripts/package.sh "$t" "dist/bin/$t/fhosts-proxy$ext" dist/release
        done ;;
      checksums)
        cd dist/release
        rm -f SHA256SUMS
        if command -v sha256sum >/dev/null; then sha256sum -- fhosts-proxy_* >SHA256SUMS; else shasum -a 256 -- fhosts-proxy_* >SHA256SUMS; fi
        cat SHA256SUMS ;;
      *) echo "usage: just package <proxy <target...|all> | checksums>" >&2; exit 2 ;;
    esac

[doc('just publish release <tag>  (creates or refreshes the GitHub release from dist/release)')]
publish what tag:
    #!/usr/bin/env bash
    set -euo pipefail
    [[ "{{ what }}" == release ]] || { echo "usage: just publish release <tag>" >&2; exit 2; }
    if gh release view "{{ tag }}" >/dev/null 2>&1; then
      gh release upload "{{ tag }}" dist/release/* --clobber
    else
      gh release create "{{ tag }}" dist/release/* --verify-tag --title "{{ tag }}" --generate-notes
    fi
