#!/usr/bin/env bash
# Brings the project's conformance suite into .suite/: the hub's conformance/cases/ at the commit
# SUITE_PIN names, as .suite/cases/, and that commit as .suite/PIN, which the reader
# (hub_test.go) holds to SUITE_PIN.
#
# The files come from the sibling checkout ../ltr8-iregex when it holds the commit, read from the
# commit and never from its working tree, and otherwise from GitHub, with no token. A .suite/
# already at the pin is left alone; any other is replaced whole. On failure the .suite/ there was
# stays as it was, and nothing half-fetched is left.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SUITE="$ROOT/.suite"
HUB="$ROOT/../ltr8-iregex"

fail() {
  echo "fetch-suite: $*" >&2
  exit 1
}

pin="$(cat "$ROOT/SUITE_PIN")"
[[ "$pin" =~ ^[0-9a-f]{40}$ ]] || fail "SUITE_PIN does not hold one commit: '$pin'"

if [ -d "$SUITE/cases" ] && [ -f "$SUITE/PIN" ] && [ "$(cat "$SUITE/PIN")" = "$pin" ]; then
  echo "fetch-suite: .suite/ is already at $pin"
  exit 0
fi

# Staged beside .suite/, on the same file system, so that the new suite takes its place by a rename.
stage="$(mktemp -d "$ROOT/.suite.XXXXXX")"
trap 'rm -rf "$stage"' EXIT
mkdir "$stage/tree"

# The archive is written to a file and unpacked from it. In a pipe, macOS's tar stops reading at the
# end of the archive, and a writer that is not done with its padding is then ended by SIGPIPE.
archive="$stage/archive"

if git -C "$HUB" cat-file -e "$pin^{commit}" 2>/dev/null; then
  echo "fetch-suite: taking $pin from $HUB"
  git -C "$HUB" archive --format=tar --output="$archive" "$pin" conformance/cases \
    && tar -xf "$archive" -C "$stage/tree" \
    || fail "could not read conformance/cases at $pin from $HUB"
  cases="$stage/tree/conformance/cases"
else
  url="https://codeload.github.com/ltr8-io/ltr8-iregex/tar.gz/$pin"
  echo "fetch-suite: taking $pin from $url"
  # The tarball's one top directory is the repository's name and the commit.
  curl --fail --silent --show-error --location --retry 3 --output "$archive" "$url" \
    || fail "could not fetch conformance/cases at $pin from GitHub"
  # macOS's tar unpacks an archive that lacks its last few octets, and gzip refuses it.
  gzip -t "$archive" \
    && tar -xzf "$archive" -C "$stage/tree" "ltr8-iregex-$pin/conformance/cases" \
    || fail "the archive of $pin from GitHub is cut short, or holds no conformance/cases of it"
  cases="$stage/tree/ltr8-iregex-$pin/conformance/cases"
fi

shopt -s nullglob
files=("$cases"/*.json)
[ "${#files[@]}" -gt 0 ] || fail "conformance/cases at $pin holds no .json file"

mv "$cases" "$stage/cases"
rm -rf "$stage/tree" "$archive"
printf '%s\n' "$pin" > "$stage/PIN"
chmod 755 "$stage"

rm -rf "$SUITE"
mv "$stage" "$SUITE"
echo "fetch-suite: .suite/ is at $pin, ${#files[@]} files"
