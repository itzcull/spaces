#!/usr/bin/env bash
source "$(dirname "$0")/harness.sh"
unset SPACES_REGISTRY
mkdir "$tmp/study"
resolve() {
  printf '%s\n' "$1" > "$tmp/study/space.json"
  spaces config show "$tmp/study" --json | jq -e '.data'
}
reject() {
  printf '%s\n' "$1" > "$tmp/study/space.json"
  expect 2 config validate "$tmp/study" --json
  jq -e '.code == 2 and .error != null' "$tmp/out" >/dev/null
}
resolve '{"directories":["work"],"templates":[]}' | jq -e '.directories == ["work"]' >/dev/null
reject '{"directories":"work"}'
reject '{"unknown":true}'
reject '{"directories":["../work"]}'
reject '{"files":{"/bad":"x"}}'
reject '{"directories":[".git/objects"]}'
reject '{"skills":{"Bad Name":"x"}}'
reject '{"files":{"notes":"x"},"directories":["notes/sub"]}'
reject '{"files":{"notes":"x","notes/sub":"y"}}'
resolve '{"templates":["domain"]}' | jq -e '.directories | index("meetings")' >/dev/null
reject '{"templates":["missing"]}'
resolve '{"templates":["domain","knowledge"],"directories":["meetings"]}' |
  jq -e '(.directories | length) == 8 and (.directories | index("knowledge/journal"))' >/dev/null
resolve '{"skills":{"note":"abc"},"policies":{"work":"xyz"}}' |
  jq -e '.files[".agents/skills/note/SKILL.md"]=="abc" and .files["policies/work.md"]=="xyz"' >/dev/null
reject '{"skills":{"note":"abc"},"files":{".agents/skills/note/SKILL.md":"x"}}'
resolve '{}' | jq -e '.directories == ["repos","scratch"]' >/dev/null
resolve '{"templates":["maintenance"]}' | jq -e '.files["policies/space.md"] and .files[".agents/skills/space-maintenance/SKILL.md"]' >/dev/null
reject '{"templates":["maintenance"],"policies":{"space":"overwrite"}}'
resolve '{"migrations":[[{"from":"old","to":"new"}]]}' | jq -e '.migrations[0][0].to == "new"' >/dev/null
reject '{"migrations":[[]]}'
reject '{"migrations":[[{"from":"../old","to":"new"}]]}'
reject '{"files":{"Guide":"a","guide":"b"}}'
reject '{"files":{"Docs":"file"},"directories":["docs/topic"]}'
reject '{"directories":["Scratch"]}'
reject '{"templates":["maintenance"],"files":{"Policies/SPACE.md":"different"}}'
