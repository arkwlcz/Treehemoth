#!/usr/bin/env bash
# Set a new application version everywhere it is stored.
#   ./scripts/bump-version.sh 1.1.0
#   ./scripts/bump-version.sh 1.2.0-beta.1
# Then commit and push to main – the Release workflow builds all platforms,
# creates tag vX.Y.Z and publishes the GitHub Release.
set -euo pipefail
cd "$(dirname "$0")/.."

NEW="${1:-}"
if ! [[ "$NEW" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "Usage: $0 X.Y.Z[-suffix]   (current: $(sed -n 's/.*"productVersion": *"\([^"]*\)".*/\1/p' wails.json))" >&2
  exit 1
fi
OLD="$(sed -n 's/.*"productVersion": *"\([^"]*\)".*/\1/p' wails.json)"
if [ "$OLD" = "$NEW" ]; then
  echo "Version is already $NEW" >&2
  exit 1
fi
if git rev-parse -q --verify "refs/tags/v$NEW" >/dev/null; then
  echo "Tag v$NEW already exists" >&2
  exit 1
fi

# perl -pi works the same on macOS and Linux
perl -pi -e "s/(\"productVersion\":\\s*\")[^\"]*\"/\${1}$NEW\"/" wails.json
perl -pi -e "s/^var version = \"[^\"]*\"/var version = \"$NEW\"/" main.go
perl -pi -e "s/^(  \"version\":\\s*\")[^\"]*\"/\${1}$NEW\"/" frontend/package.json
for f in README.md README_PL.md; do
  [ -f "$f" ] && perl -pi -e "s/^# Treehemoth File Explorer .*/# Treehemoth File Explorer $NEW/" "$f"
done

echo "Version: $OLD -> $NEW"
git --no-pager diff --stat
cat <<EOF

Next steps:
  git commit -am "Release v$NEW"
  git push
GitHub Actions will build macOS, Windows and Linux and publish release v$NEW.
EOF
