#!/bin/bash
# Cross-compile locally. Publishing and credentials for the forge stay separate.
set -euo pipefail
umask 022
die() { printf '%s\n' "$*" >&2; exit 1; }
[[ $# == 2 ]] || die "Usage: scripts/release.sh vMAJOR.MINOR.PATCH NEW_DIRECTORY"
tag=$1
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9][a-zA-Z0-9.-]*)?$ ]] || die "Invalid version tag"
case "$2" in
  /*) dest=$2 ;;
  *) dest=$PWD/$2 ;;
esac
cd "$(dirname "$0")/.."
revision=$(git rev-parse HEAD)
identity=${BRONT_SIGN_IDENTITY:-}
profile=${BRONT_NOTARY_PROFILE:-}
unsigned=${BRONT_UNSIGNED:-0}
if [[ $unsigned == 1 ]]; then
  [[ -z $identity && -z $profile ]] || die "Unsigned test requested with signing credentials"
  echo "Unsigned test build. Do not publish." >&2
else
  [[ $(uname -s) == Darwin && $identity =~ ^[[:xdigit:]]{40}$ ]] ||
    die "Set BRONT_SIGN_IDENTITY to a Developer ID Application fingerprint on macOS, or BRONT_UNSIGNED=1 for local tests"
  security find-identity -p codesigning -v | awk -v id="$identity" '
    toupper($2) == toupper(id) && /"Developer ID Application: / { found=1 }
    END { exit !found }' || die "Developer ID Application identity unavailable"
  [[ -z $(git status --porcelain) ]] || die "Commit changes before signing"
  if git show-ref --verify --quiet "refs/tags/$tag"; then
    [[ $(git rev-parse "refs/tags/$tag^{commit}") == "$revision" ]] || die "Existing tag names a different commit"
  fi
fi

mkdir "$dest" || die "Choose a new directory under an existing parent"
dest=$(cd "$dest" && pwd -P)
work=$(mktemp -d "${TMPDIR:-/tmp}/bront-release.XXXXXXXX")
trap 'rm -r -- "$work"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
export GOWORK=off COPYFILE_DISABLE=1
unset GOOS GOARCH
# Only package tracked docs and their explicit helper, never local captures or credentials.
mkdir "$work/common"
git archive "$revision" README.md docs scripts/macos-recovery-plist.sh | tar -xf - -C "$work/common"
printf '%s\n%s\n' "$tag" "$revision" > "$work/common/BUILD.txt"
go run -mod=readonly ./cmd/bront lua > "$work/common/bront.lua"

for system in darwin linux windows; do
  cgo=0
  if [[ $system == darwin ]]; then cgo=1; fi
  for arch in amd64 arm64; do
    name=bront-$tag-$system-$arch
    printf 'Building %s\n' "$name"
    cp -R "$work/common" "$work/$name"
    binary="$work/$name/bront"
    if [[ $system == windows ]]; then binary+=.exe; fi
    GOOS=$system GOARCH=$arch CGO_ENABLED=$cgo go build -mod=readonly -trimpath -buildvcs=true \
      -ldflags "-s -w -X main.version=$tag" -o "$binary" ./cmd/bront
    go version -m "$binary" > "$work/metadata"
    for field in "vcs.revision=$revision" "GOOS=$system" "GOARCH=$arch" "CGO_ENABLED=$cgo"; do
      grep -Fq "build"$'\t'"$field" "$work/metadata" || die "Missing $field in $name"
    done
    if [[ $unsigned != 1 ]]; then
      grep -Fq 'vcs.modified=false' "$work/metadata" || die "Source tree changed during build"
      if [[ $system == darwin ]]; then
        codesign --force --options runtime --timestamp --identifier com.github.hagmonk.bront \
          --sign "$identity" "$binary"
        codesign --verify --strict --verbose=2 "$binary"
      fi
    fi
    if [[ $system == windows ]]; then
      (cd "$work" && zip -q -X -r "$dest/$name.zip" "$name")
    else
      tar -czf "$dest/$name.tar.gz" -C "$work" "$name"
    fi
  done
done

if [[ -n $profile ]]; then
  # Apple issues an online ticket for each Mach-O inside the submission.
  (cd "$work" && zip -q -X submit.zip "bront-$tag-darwin-"{amd64,arm64}/bront)
  xcrun notarytool submit "$work/submit.zip" --keychain-profile "$profile" \
    --wait --timeout 30m --output-format json | tee "$work/response.json"
  [[ $(plutil -extract status raw -o - "$work/response.json") == Accepted ]] ||
    die "Apple did not accept this submission. Check its log before retrying."
elif [[ $unsigned != 1 ]]; then
  echo "Signed only. Set BRONT_NOTARY_PROFILE to notarize before distribution." >&2
fi
(cd "$dest" && shasum -a 256 bront-*.tar.gz bront-*.zip > SHA256SUMS && shasum -a 256 -c SHA256SUMS)
