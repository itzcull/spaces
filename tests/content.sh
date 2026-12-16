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

root="$tmp/writing"
mkdir -p "$root"/{templates,Notes,Archive}
cat > "$root/spaces.json" <<'JSON'
{
  "version":1, "name":"writing",
  "folders":{
    "notes":{"path":"Notes","accepts":["note","import"]},
    "archive":{"path":"Archive","accepts":["note"]}
  },
  "contentTypes":{
    "note":{"extensions":["md"],"name":"([0-9]+-)?[a-z-]+","requires":{"sections":["Findings"]},
      "templates":{
        "plain":{"source":"templates/start.md","filename":"{slug}"},
        "series":{"source":"templates/start.md","filename":"{number}-{slug}"}
      }},
    "import":{"extensions":["pdf"],"name":".+"}
  },
  "exclude":["templates"]
}
JSON
printf '## Findings\n' > "$root/templates/start.md"
cp "$root/templates/start.md" "$root/Notes/10-old.md"
cp "$root/templates/start.md" "$root/Notes/2-other.md"
cp "$root/templates/start.md" "$root/Archive/21-other.md"
create=(content create note 'New note' --config "$root/spaces.json")
expect 2 content create import Report --config "$root/spaces.json"
grep -q 'no templates' "$tmp/err"
expect 2 "${create[@]}"
grep -q -- '--template.*plain.*series' "$tmp/err"
expect 2 "${create[@]}" --template series
grep -q -- '--folder.*archive.*notes' "$tmp/err"
expect 0 "${create[@]}" --template series --folder notes --json
jq -e '.data=="Notes/11-new-note.md"' "$tmp/out"
cmp "$root/templates/start.md" "$root/Notes/11-new-note.md"
expect 0 "${create[@]}" --template plain --folder notes
echo extra >> "$root/Notes/new-note.md"
expect 2 "${create[@]}" --template plain --folder notes
grep -q extra "$root/Notes/new-note.md"
expect 0 check "$root"
expect 2 content create note "Invalid 4" --config "$root/spaces.json" --template plain --folder notes
[[ ! -e $root/Notes/invalid-4.md ]]
echo '{"version":1,"name":"child","folders":{}}' > "$root/Archive/spaces.json"
expect 2 "${create[@]}" --template plain --folder archive
[[ ! -e $root/Archive/new-note.md ]]
jq '.contentTypes.other={"extensions":["md"],"name":"12-new-note"} | .folders.notes.accepts+=["other"]' "$root/spaces.json" > "$tmp/config"
mv "$tmp/config" "$root/spaces.json"
expect 2 "${create[@]}" --template series --folder notes
grep -q ambiguous_type "$tmp/err"
[[ ! -e $root/Notes/12-new-note.md ]]
printf 'modified\n' > "$root/templates/start.md"
expect 2 "${create[@]}" --template series --folder notes
[[ ! -e $root/Notes/12-new-note.md ]]
