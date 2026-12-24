#!/usr/bin/env bash
# Signs a release that GitHub has built and publishes it, on your own computer (docs/RELEASING.md):
#
#   tools/release/publish.sh 0.2.1
#
# Your signing key never leaves this computer: only the signature goes to GitHub. Needs gh (signed in), jq and ssh-keygen.
set -euo pipefail
cd "$(dirname "$0")/../.."
v=${1:-}
key=${STYLI_RELEASE_KEY:-$HOME/.config/styli-release/key}
repo=Braydenp006/styli
die() { echo "$*" >&2; exit 1; }
[[ $v =~ ^[0-9]+\.[0-9]+(\.[0-9]+)?$ ]] || die "usage: tools/release/publish.sh VERSION (such as 0.2.1)"
[ -f "$key" ] || die "There is no signing key at $key. Make one first: docs/RELEASING.md."

dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
echo "Downloading what GitHub built for v$v…"
gh release download "v$v" -R "$repo" -D "$dir/files" || die "There is no built release v$v yet. Push the tag, approve the release job on GitHub, and wait for it to finish."
mv "$dir/files/manifest.json" "$dir/manifest.json"

# What is signed is this list, so each file is measured here and not taken on GitHub's word.
[ "$(jq -r .version "$dir/manifest.json")" = "$v" ] || die "The list is for another version. Nothing was signed."
[ "$(jq '.files | length' "$dir/manifest.json")" = "$(find "$dir/files" -type f | wc -l | tr -d ' ')" ] || die "The list and the files don't match. Nothing was signed."
while IFS=$'\t' read -r name size sum; do
  f="$dir/files/$name"
  [ -f "$f" ] && [ "$(wc -c < "$f" | tr -d ' ')" = "$size" ] && [ "$( (sha256sum "$f" 2>/dev/null || shasum -a 256 "$f") | cut -d' ' -f1)" = "$sum" ] ||
    die "$name isn't the file on the list. Nothing was signed."
  printf '  %-46s %10s bytes  %s…\n' "$name" "$size" "${sum:0:16}"
done < <(jq -r '.files[] | [.name, .size, .sha256] | @tsv' "$dir/manifest.json")

echo
echo "Built from $(gh api "repos/$repo/commits/v$v" --jq '.sha[0:10] + "  " + (.commit.message | split("\n")[0])')"
read -r -p "Sign and publish Styli $v for everyone? Type the version to go on: " answer
[ "$answer" = "$v" ] || die "Nothing was signed or published."

ssh-keygen -q -Y sign -f "$key" -n styli-release "$dir/manifest.json"
# The apps only take the keys they were built with: a wrong key would publish an update that nobody can install.
sed '/^#/d; /^[[:space:]]*$/d; s/^/release /' core/internal/update/release-keys.txt > "$dir/signers"
ssh-keygen -q -Y verify -f "$dir/signers" -I release -n styli-release -s "$dir/manifest.json.sig" < "$dir/manifest.json" ||
  die "That key isn't one in core/internal/update/release-keys.txt, so the apps would refuse this release. Nothing was published."
jq -n --rawfile release "$dir/manifest.json" --rawfile signature "$dir/manifest.json.sig" '{release: $release, signature: $signature}' > "$dir/release.json"

# Prereleases, both: the Android app takes GitHub's "latest" release for news of its own.
gh release edit "v$v" -R "$repo" --draft=false --prerelease
gh release view desktop -R "$repo" >/dev/null 2>&1 ||
  gh release create desktop -R "$repo" --prerelease --title "Desktop and server updates" --notes "The signed list that the desktop app and styli update read. The downloads are in each version's own release."
gh release upload desktop "$dir/release.json" -R "$repo" --clobber
echo "Styli $v is out. Apps find it within 12 hours, or at once with Settings, Desktop app, Check now."
