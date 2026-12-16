#!/usr/bin/env bash
source "$(dirname "$0")/harness.sh"
unset SPACES_REGISTRY
root="$tmp/study"
mkdir -p "$root"/{Notes/deep,Notes/closed/sub,private,child,extra,empty,.spaces/cache,.git}
cat > "$root/spaces.json" <<'JSON'
{
  "version":1, "name":"study",
  "folders":{
    "root":{"path":".","accepts":["readme"]},
    "notes":{"path":"Notes","accepts":["note","archive","special"],"subfolders":true},
    "closed":{"path":"Notes/closed","accepts":[]}
  },
  "contentTypes":{
    "readme":{"extensions":["md"],"name":"README"},
    "note":{"extensions":["md","txt"],"name":"[a-z]+|[0-9]+"},
    "special":{"extensions":["md"],"name":"both"},
    "archive":{"extensions":["tar.gz"],"name":"[0-9]+"}
  },
  "exclude":["private","ignored.txt"]
}
JSON
touch "$root"/{README.md,Notes/deep/42.tar.gz,Notes/abc.txt,private/x,ignored.txt,.spaces/cache/x,.git/x}
echo invalid > "$root/child/spaces.json"
touch "$root/child/unknown"
expect 0 check "$root"
touch "$root"/{extra/a.md,Notes/closed/sub/x.md,Notes/both.md,Notes/wrong.pdf,Notes/bad1.md}
expect 1 check "$root" --json
jq -e '[.items[] | [.path,.reason]] == [
  ["Notes/bad1.md","no_matching_type"],
  ["Notes/both.md","ambiguous_type"],
  ["Notes/closed/sub/x.md","undeclared_folder"],
  ["Notes/wrong.pdf","no_matching_type"],
  ["extra/a.md","undeclared_folder"]
]' "$tmp/out"
cp -R "$root" "$tmp/before"
expect 0 sync "$root"
diff -r "$tmp/before" "$root"

jq '.contentTypes.readme.requires={"fields":["owner"],"sections":["Status"]}' "$root/spaces.json" > "$tmp/config"
mv "$tmp/config" "$root/spaces.json"
printf '%s\n' '---' 'private: [secret' '---' '```md' '# Status' '```' > "$root/README.md"
expect 1 check "$root" --json
jq -e '[.items[] | select(.path=="README.md") | [.reason,.name]] ==
  [["invalid_metadata",null],["missing_section","Status"]]' "$tmp/out"
if grep -q secret "$tmp/out" "$tmp/err"; then exit 1; fi
expect 1 check "$root"
grep 'README.md: missing_section: Status' "$tmp/out"
if grep -q secret "$tmp/out" "$tmp/err"; then exit 1; fi
