#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export XDG_STATE_HOME="$tmp/state"
unset SPACES_REGISTRY SPACES_LIB SPACES_RESOLVER
bin="$tmp/spaces"
(cd cli && go build -o "$bin" .)
mkdir "$tmp/study"
cd "$tmp/study"
echo '{"version":1,"name":"study","spaces":{"eng":{},"sales":{}},"layout":{"spaces":"domains"}}' > space.json
"$bin" sync
[[ ! -e domains/eng ]]
jq -n --arg root "$PWD/domains/eng" '{eng:{root:$root,declaration:{version:1,name:"eng",layout:{meetings:"sessions"}}}}' > "$tmp/reg"
if SPACES_REGISTRY="$tmp/reg" "$bin" sync --recursive; then exit 1; fi
[[ ! -e domains/eng ]]
mkdir "$tmp/legacy"
echo '{"templates":[],"files":{"host/private":"bad"}}' > "$tmp/legacy/space.json"
jq --arg root "$tmp/legacy/host" '.eng.root=$root' "$tmp/reg" > "$tmp/hosts"
if SPACES_REGISTRY="$tmp/hosts" "$bin" sync "$tmp/legacy"; then exit 1; fi
[[ ! -e $tmp/legacy/host ]]
"$bin" plan --recursive --diff --json > preview
jq -e '.items[] | select((.root // "")|endswith("/domains/eng")) |
  ([.items[]|select(.status=="mkdir")]|length)==5 and
  ([.items[]|select(.path|startswith(".agents/skills/")) | select(.diff|contains("SKILL.md"))]|length)==3 and
  any(.items[]; .path=="space.json") and any(.items[]; .path==".spaces/snapshot.json")' preview
[[ ! -e domains/eng ]]
if "$bin" check --recursive --json > absent;then exit 1;fi
jq -e '.items[1].code==1 and .items[1].outcome=="drift" and .items[1].items[0].missing' absent
"$bin" sync --recursive --json > receipt
jq -e '.items[] | select(.root|endswith("/domains/eng")) | any(.items[]; .path=="space.json" and .status=="created") and any(.items[]; .path==".spaces/snapshot.json" and .status=="created")' receipt
[[ -f domains/eng/space.json ]]
jq '.spaces={"tools":{}}' domains/eng/space.json > tmp && mv tmp domains/eng/space.json
echo changed > domains/sales/.agents/skills/spaces-cli/SKILL.md
if "$bin" sync --recursive --json > failure; then exit 1; fi
jq -e '.phase=="preflight" and (.root|endswith("domains/sales")) and .outcome=="failure" and .errorCode=="resource_conflict" and .details.path==".agents/skills/spaces-cli/SKILL.md" and .recovery=="review_local_changes"' failure
[[ ! -d domains/eng/spaces/tools ]]
cp .agents/skills/spaces-cli/SKILL.md domains/sales/.agents/skills/spaces-cli/SKILL.md
"$bin" sync --recursive
"$bin" list --recursive --json | jq -e '.items|length==4'
"$bin" check --recursive
"$bin" doctor --json | jq -e '.code==0 and .outcome=="success"'
rmdir domains/eng/scratch
if "$bin" check --recursive --json > drift; then exit 1; fi
jq -e '.outcome=="drift" and .items[1].outcome=="drift"' drift
"$bin" sync --recursive
if "$bin" decision list --recursive; then exit 1; fi
git init -qb main "$tmp/stage"
echo original > "$tmp/stage/note"
git -C "$tmp/stage" add note
git -C "$tmp/stage" -c user.name=test -c user.email=test@example.com commit -qm first
"$bin" repo add "file://$tmp/stage" --branch unavailable --config domains/sales/space.json
rmdir domains/sales/repos
if "$bin" sync --recursive --json > failure; then exit 1; fi
jq -e '.outcome=="partial" and .items[0].outcome=="success" and .items[-1].outcome=="partial" and .errorCode=="repo_clone" and (.error|contains("unavailable")) and (.error|contains("not processed:")|not) and
  (.items[-1] | .errorCode=="repo_clone" and any(.items[];.path=="repos/stage" and .status=="failed") and any(.items[]; .path=="repos" and .status=="created"))' failure
[[ -d domains/sales/repos && ! -e domains/sales/repos/stage ]]
"$bin" repo remove stage --config domains/sales/space.json
"$bin" repo add "file://$tmp/stage" --branch unavailable --config domains/eng/space.json
if "$bin" sync --recursive --json > failure; then exit 1; fi
jq -e '(.notProcessed|length)==2 and (.notProcessed[0]|endswith("eng/spaces/tools")) and (.notProcessed[1]|endswith("domains/sales"))' failure
"$bin" repo remove stage --config domains/eng/space.json
mv domains/eng "$tmp/real"
ln -s "$tmp/real" domains/eng
if "$bin" sync --recursive --json > failure; then exit 1; fi
jq -e '.phase=="discovery" and .errorCode=="child_conflict" and (.root|endswith("/domains/eng"))' failure
if "$bin" doctor; then exit 1; fi

# Unlisted declarations apply to the folders that contain them.
export XDG_STATE_HOME="$tmp/nested-state"
"$bin" init "$tmp/lab"
cd "$tmp/lab"
mkdir -p projects/apollo/rig external "$tmp/outside"
echo '{"version":1,"name":"mission","layout":{"reports":"reports"}}' > projects/apollo/space.json
echo '{"templates":[],"directories":["parts"],"files":{"guide":"first"}}' > projects/apollo/rig/space.json
echo '{"version":1,"name":"outside"}' > "$tmp/outside/space.json"
ln -s "$tmp/outside" external/link
git clone -q "file://$tmp/stage" external/checkout
echo '{"version":1,"name":"checkout"}' > external/checkout/space.json
"$bin" check
if "$bin" check --recursive --json > drift; then exit 1; fi
jq -e '(.items|length)==3 and .items[0].outcome=="success" and
  (.items[1].root|endswith("/projects/apollo")) and any(.items[1].items[]; .path=="reports" and .status=="missing") and
  (.items[2].root|endswith("/projects/apollo/rig")) and .items[2].outcome=="drift"' drift
"$bin" plan --recursive
[[ ! -e projects/apollo/reports ]]
echo local > projects/apollo/rig/guide
if "$bin" sync --recursive --json > failure; then exit 1; fi
jq -e '.phase=="preflight" and (.root|endswith("/apollo/rig")) and .errorCode=="resource_conflict"' failure
[[ ! -e projects/apollo/reports ]]
rm projects/apollo/rig/guide
"$bin" sync --recursive
[[ -d projects/apollo/reports && -d projects/apollo/rig/parts && $(<projects/apollo/rig/guide) == first ]]
[[ ! -e external/checkout/scratch && ! -e $tmp/outside/scratch ]]
"$bin" check --recursive
# A listed child keeps its name rule and appears once.
mkdir spaces/eng
echo '{"version":1,"name":"eng"}' > spaces/eng/space.json
jq '.spaces={"eng":{}}' space.json > next && mv next space.json
"$bin" list --recursive --json | jq -e '[.items[]|select(.name=="eng")]|length==1'
echo '{"version":1,"name":"other"}' > spaces/eng/space.json
if "$bin" list --recursive --json > failure; then exit 1; fi
jq -e '.errorCode=="child_conflict" and (.error|contains("different name"))' failure
