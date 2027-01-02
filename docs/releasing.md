# Release from a Mac

Build all six archives on one Mac. GitHub stores the finished release. This process uses no hosted runners, remote builders or signing keys in CI.

## Check the source

Use a clean checkout of the exact review commit, Go 1.27 or newer, Lua, Rex, jq, uv and the Xcode command line tools. Run from the repository root.

```sh
scripts/check.sh
```

The installation, scratch and mouse tests use disposable Rex servers. Cross-compilation checks linking and target metadata. Run a native smoke test on each destination platform before declaring support for a new feature.

## Build

Pick a new tag and a new output directory. For local packaging tests only, use `BRONT_UNSIGNED=1 scripts/release.sh v0.1.0-test.1 /tmp/bront-test`. This skips Developer ID signing and notarization, and allows uncommitted changes. The packaged docs always come from HEAD.

For distribution, select the fingerprint printed by `security find-identity -v -p codesigning` for the **Developer ID Application** certificate. Use an existing [notarytool Keychain profile](https://developer.apple.com/documentation/security/customizing-the-notarization-workflow) or create one with `xcrun notarytool store-credentials`. Keep credentials out of the repository.

```sh
tag=v0.1.0
out=$(mktemp -d)/"$tag"
BRONT_SIGN_IDENTITY='REPLACE_WITH_40_HEX_DIGITS' \
BRONT_NOTARY_PROFILE='REPLACE_WITH_PROFILE_NAME' \
  scripts/release.sh "$tag" "$out"
(cd "$out" && shasum -a 256 -c SHA256SUMS)
```

The script builds `darwin`, `linux` and `windows` for `amd64` and `arm64`. Both Mac targets use cgo to inspect open files through the system libproc API. Linux and Windows builds keep cgo disabled. Each archive contains the executable, matching Lua bundle, README, guides and a `BUILD.txt` with the version and Git revision. Windows uses ZIP. macOS and Linux use tar.gz.

The Mac binaries get hardened runtime signatures and secure timestamps. With the profile supplied, the script sends both binaries to Apple in a single ZIP and requires an accepted response. Apple issues online tickets for standalone binaries. First launch may require network access because these tickets cannot be stapled. Without a profile the script signs only. Keep such builds for testing.

Save the submission ID from the output and check `xcrun notarytool log ID --keychain-profile PROFILE` for warnings. If the wait times out, use `xcrun notarytool history --keychain-profile PROFILE` and check the existing submission before retrying. A failed run can leave partial archives. Never publish those.

## Publish

Check the destination repository and the revision in `BUILD.txt`. Push the reviewed commit before creating a release. Open a draft with [GitHub CLI](https://cli.github.com/manual/gh_release_create) and attach only the archives and their checksum file.

```sh
gh release create "$tag" --repo hagmonk/bront --target "$(git rev-parse HEAD)" \
  --draft --title "Bront $tag" --generate-notes \
  "$out"/bront-*.tar.gz "$out"/bront-*.zip "$out"/SHA256SUMS
```

Review the release notes, installation steps, six downloads and checksums before publishing the draft. Mark preview builds as prereleases. Keep the repository private until public release is approved.
