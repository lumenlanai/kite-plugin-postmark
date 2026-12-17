#!/bin/sh
set -efu

tag=$1
dist=$2
if gh release view "$tag" >/dev/null 2>&1; then
    printf 'Release %s already exists\n' "$tag" >&2
    exit 1
fi

files=$(jq -er '.artifacts[].url | split("/") | last' "$dist/release.json")
set -- "$dist/release.json" "$dist/plugin.json"
# Release filenames use the manifest's name and version and contain no spaces.
for file in $files; do
    set -- "$@" "$dist/$file"
done
gh release create "$tag" "$@" --verify-tag --generate-notes
