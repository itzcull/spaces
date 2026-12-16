#!/usr/bin/env bash
source "$(dirname "$0")/harness.sh"
root="$tmp/study"
mkdir -p "$root"/{Notes/deep,Notes/closed,private,child,.spaces/cache,.git}
cat > "$root/spaces.json" <<'JSON'
{
  "version":1, "name":"study",
  "namingRules":{"note":"[a-z]+|[0-9]+","number":"[0-9]+"},
  "root":"root", "types":{
    "root":{"kind":"folder","requires":{"Notes":"notes"},"accepts":["readme"]},
    "notes":{"kind":"folder","requires":{"closed":"closed"},"accepts":["note","archive","special","subfolder"]},
    "subfolder":{"kind":"folder","accepts":["note","archive","special","subfolder"]},
    "closed":{"kind":"folder","accepts":[]},
    "readme":{"kind":"file","extensions":["md"],"name":"README"},
    "note":{"kind":"file","extensions":["md","txt"],"namingRule":{"$ref":"#/namingRules/note"}},
    "special":{"kind":"file","extensions":["md"],"name":"both"},
    "archive":{"kind":"file","extensions":["tar.gz"],"namingRule":{"$ref":"#/namingRules/number"}}
  },
  "exclude":["private","ignored.txt"]
}
JSON
touch "$root"/{README.md,Notes/deep/42.tar.gz,Notes/abc.txt,private/x,ignored.txt,.spaces/cache/x,.git/x}
echo invalid > "$root/child/spaces.json"
touch "$root/child/unknown"
expect 0 check "$root"
mkdir "$root"/{extra,empty,Notes/closed/sub}
touch "$root"/{extra/a.md,Notes/closed/sub/x.md,Notes/both.md,Notes/wrong.pdf,Notes/bad1.md}
expect 1 check "$root" --json
jq -e '[.items[] | [.path,.reason]] == [
  ["Notes/bad1.md","no_matching_type"],
  ["Notes/both.md","ambiguous_type"],
  ["Notes/closed/sub","no_matching_type"],
  ["Notes/wrong.pdf","no_matching_type"],
  ["empty","no_matching_type"],
  ["extra","no_matching_type"]
]' "$tmp/out"
cp -R "$root" "$tmp/before"
expect 0 sync "$root"
diff -r "$tmp/before" "$root"

jq '.types.readme.requires={"fields":["owner"],"sections":["Status"]}' "$root/spaces.json" > "$tmp/config"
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
  "namingRules":{"note":"([0-9]+-)?[a-z-]+","nonempty":".+"},
  "root":"root", "types":{
    "root":{"kind":"folder","requires":{"Notes":"notes","Archive":"archive"}},
    "notes":{"kind":"folder","accepts":["note","import"]},
    "archive":{"kind":"folder","accepts":["note"]},
    "note":{"kind":"file","extensions":["md"],"namingRule":{"$ref":"#/namingRules/note"},"requires":{"sections":["Findings"]},
      "templates":{
        "plain":{"source":"templates/start.md","filename":"{slug}"},
        "series":{"source":"templates/start.md","filename":"{number}-{slug}"}
      }},
    "import":{"kind":"file","extensions":["pdf"],"namingRule":{"$ref":"#/namingRules/nonempty"}}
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
grep -q -- '--folder.*Archive.*Notes' "$tmp/err"
expect 0 "${create[@]}" --template series --folder Notes --json
jq -e '.data=="Notes/11-new-note.md"' "$tmp/out"
cmp "$root/templates/start.md" "$root/Notes/11-new-note.md"
expect 0 "${create[@]}" --template plain --folder Notes
echo extra >> "$root/Notes/new-note.md"
expect 2 "${create[@]}" --template plain --folder Notes
grep -q extra "$root/Notes/new-note.md"
expect 0 check "$root"
expect 2 content create note "Invalid 4" --config "$root/spaces.json" --template plain --folder Notes
[[ ! -e $root/Notes/invalid-4.md ]]
echo '{"version":1,"name":"child","root":"root","types":{"root":{"kind":"folder","accepts":[]}}}' > "$root/Archive/spaces.json"
expect 2 "${create[@]}" --template plain --folder Archive
[[ ! -e $root/Archive/new-note.md ]]
jq '.types.other={"kind":"file","extensions":["md"],"name":"12-new-note"} | .types.notes.accepts+=["other"]' "$root/spaces.json" > "$tmp/config"
mv "$tmp/config" "$root/spaces.json"
expect 2 "${create[@]}" --template series --folder Notes
grep -q ambiguous_type "$tmp/err"
[[ ! -e $root/Notes/12-new-note.md ]]
# Select a specific instance when several folders share one type.
mkdir -p "$root/Projects/alpha" "$root/Projects/beta"
jq '.types.root.requires.Projects="projects" |
    .types.projects={kind:"folder",accepts:["archive"]}' "$root/spaces.json" > "$tmp/config"
mv "$tmp/config" "$root/spaces.json"
expect 0 "${create[@]}" --template plain --folder Projects/beta --json
jq -e '.data=="Projects/beta/new-note.md"' "$tmp/out"
[[ ! -e $root/Projects/alpha/new-note.md ]]
printf 'modified\n' > "$root/templates/start.md"
expect 2 "${create[@]}" --template series --folder Notes
[[ ! -e $root/Notes/12-new-note.md ]]
