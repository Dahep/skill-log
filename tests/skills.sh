#!/usr/bin/env bash
# Skills suite: verifies templates, document states, audit, adopt, and seed or reset against the built artifact.
# Run: tests/skills.sh
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$HERE/.." && pwd)"
DIST="$ROOT/dist"
BIN="$DIST/skill-log"

SCRATCH="${SCRATCH:-/tmp/opencode/skill-log-skills}"

# shellcheck disable=SC1091  # the harness sits beside the suite, not on PATH
. "$HERE/lib.sh"

require_tools python3

if [ ! -x "$BIN" ]; then
    printf 'skills.sh: %s is missing; run scripts/build.sh first\n' "$BIN" >&2
    exit 1
fi

rm -rf "$SCRATCH"
mkdir -p "$SCRATCH/home" "$SCRATCH/config" "$SCRATCH/state"

export HOME="$SCRATCH/home"
export XDG_CONFIG_HOME="$SCRATCH/config"
export XDG_STATE_HOME="$SCRATCH/state"
unset SKILL_LOG_DB SKILL_LOG_TEMPLATE_DIR
unset SKILL_LOG_ADAPTERS SKILL_LOG_HARNESS SKILL_LOG_SESSION
unset SKILL_LOG_PARENT SKILL_LOG_MODEL SKILL_LOG_REPO SKILL_LOG_WORKTREE
unset SKILL_LOG_PROJECT SKILL_LOG_T3_THREAD SKILL_LOG_MACHINE
unset OPENCODE_SESSION_ID T3CODE_HOME

TPL="$XDG_CONFIG_HOME/skill-log/templates"
SEEDED="$XDG_STATE_HOME/skill-log/seeded-from"

# run <args...>: the binary with the sandbox's environment. Output lands
# in $OUT and $ERR, the status in $STATUS.
run() {
    OUT="$("$BIN" "$@" 2>"$SCRATCH/stderr")"
    STATUS=$?
    ERR="$(cat "$SCRATCH/stderr")"
}

# count_examples <text>: the number of example invocations in a rendered
# help block — the lines under the `examples:` heading.
count_examples() {
    printf '%s\n' "$1" | sed -n '/^examples:$/,$p' | grep -c '^  ' || true
}

# --------------------------------------------------------------- help

run skills --help
check "skills --help exits 0" "$STATUS" "0"
check "skills --help is the verb block" \
    "$(printf '%s\n' "$OUT" | grep -c '^usage:$')" "1"
check_contains "skills --help lists adopt" "$OUT" "skills adopt"
EXAMPLES="$(count_examples "$OUT")"
if [ "$EXAMPLES" -ge 2 ] && [ "$EXAMPLES" -le 4 ]; then
    pass "skills --help ends with 2 to 4 real invocations"
else
    fail "skills --help ends with 2 to 4 real invocations (got $EXAMPLES)"
fi

for sub in "audit" "adopt" "template show" "template seed" "template reset"; do
    # shellcheck disable=SC2086  # $sub is deliberately word-split: "template show" is two args
    run skills $sub --help
    check "skills $sub --help exits 0" "$STATUS" "0"
    check "skills $sub --help is the subcommand block" \
        "$(printf '%s\n' "$OUT" | grep -c '^usage:$')" "1"
    EXAMPLES="$(count_examples "$OUT")"
    if [ "$EXAMPLES" -ge 2 ] && [ "$EXAMPLES" -le 4 ]; then
        pass "skills $sub --help ends with 2 to 4 real invocations"
    else
        fail "skills $sub --help ends with 2 to 4 real invocations (got $EXAMPLES)"
    fi
done

run skills template --help
check "skills template --help exits 0" "$STATUS" "0"
check_contains "skills template --help lists show" "$OUT" "template show"
check_contains "skills template --help lists seed" "$OUT" "template seed"
check_contains "skills template --help lists reset" "$OUT" "template reset"

# --------------------------------------------- template show (shipped)

run skills template show --json
check "template show --json exits 0" "$STATUS" "0"
check "template show --json has the templates key" \
    "$(printf '%s' "$OUT" | python3 -c 'import json,sys; print("templates" in json.loads(sys.stdin.read()))')" "True"
check "template show --json has two templates" \
    "$(printf '%s' "$OUT" | python3 -c 'import json,sys; print(len(json.loads(sys.stdin.read())["templates"]))')" "2"
check "template show --json template keys" \
    "$(printf '%s' "$OUT" | python3 -c 'import json,sys; print(" ".join(sorted(json.loads(sys.stdin.read())["templates"][0].keys())))')" \
    "content content_hash moved name source template_hash"
check "the shipped usage-log source is named shipped" \
    "$(printf '%s' "$OUT" | python3 -c 'import json,sys; t=json.loads(sys.stdin.read())["templates"][0]; print(t["source"])')" "shipped"
check "a shipped default has not moved from itself" \
    "$(printf '%s' "$OUT" | python3 -c 'import json,sys; t=json.loads(sys.stdin.read())["templates"][0]; print(t["moved"])')" "False"

# The snippet is the usage-log template, placeholders included: it is
# what a skill outside the swept directory pastes.
run skills template show
check "template show exits 0" "$STATUS" "0"
check_contains "template show prints the pasteable snippet" "$OUT" \
    "<command> add --skill <name>"
check "template show names the source" \
    "$(printf '%s\n' "$OUT" | grep -c 'source: shipped')" "2"

# ------------------------------------------------------------- seeding

run skills template seed
check "seed writes the copies" "$STATUS" "0"
check "seed writes usage-log.md" \
    "$(test -f "$TPL/usage-log.md" && echo yes || echo no)" "yes"
check "seed writes skill-friction-review.md" \
    "$(test -f "$TPL/skill-friction-review.md" && echo yes || echo no)" "yes"
check "seed records the seeded-from hash under XDG state" \
    "$(test -f "$SEEDED/usage-log.md" && echo yes || echo no)" "yes"
check_absent "the seeded-from record is not in the config dir" \
    "$(ls "$TPL")" "seeded"

run skills template seed
check "seed refuses an existing copy without --force" "$STATUS" "1"
check "seed names the refusal" "$ERR" "skill-log: seed refused an existing copy"

run skills template seed --force
check "seed --force overwrites" "$STATUS" "0"

# A dry run previews the write and writes nothing.
rm -f "$TPL/skill-friction-review.md"
run skills template seed --force --dry-run
check "seed --dry-run exits 0" "$STATUS" "0"
check_contains "seed --dry-run says what it would write" "$OUT" \
    "skill-friction-review.md: would write $TPL/skill-friction-review.md"
check "seed --dry-run writes nothing" \
    "$(test -f "$TPL/skill-friction-review.md" && echo yes || echo no)" "no"
run skills template seed --force
check "seed --force restores the copy" "$STATUS" "0"

# The JSON shape of seed and reset: one object per
# template, with `path` and `action`. The action vocabulary is fixed
# here, so a caller reads a value and never matches prose.
run skills template reset --force
check "reset --force clears the copies for the JSON case" "$STATUS" "0"
run skills template seed --json
check "seed --json exits 0" "$STATUS" "0"
check "seed --json emits one object per template" \
    "$(printf '%s\n' "$OUT" | grep -c '^{')" "2"
check "seed --json object keys are exactly path, action" \
    "$(json_keys "$(printf '%s\n' "$OUT" | head -1)")" "action path"
check "seed --json names the seeded path" \
    "$(json_field "$(printf '%s\n' "$OUT" | head -1)" path)" \
    "$TPL/usage-log.md"
check "seed --json names the seeded action" \
    "$(json_field "$(printf '%s\n' "$OUT" | head -1)" action)" "seeded"
check "seed --json seeds both templates" \
    "$(printf '%s\n' "$OUT" | python3 -c "import json,sys; print(','.join(o['action'] for o in [json.loads(l) for l in sys.stdin if l.strip()]))")" \
    "seeded,seeded"

# A dry run previews the same shape and writes nothing.
run skills template reset --force
rm -f "$TPL/usage-log.md"
run skills template seed --json --dry-run
check "seed --json --dry-run exits 0" "$STATUS" "0"
check "seed --json --dry-run previews the action" \
    "$(json_field "$(printf '%s\n' "$OUT" | head -1)" action)" "would_seed"
check "seed --json --dry-run writes nothing" \
    "$(test -f "$TPL/usage-log.md" && echo yes || echo no)" "no"

# The refusal is a value too, not prose.
run skills template seed --force --json
check "seed --json --force exits 0" "$STATUS" "0"
run skills template seed --json
check "seed --json refuses an existing copy" "$STATUS" "1"
check "seed --json names the refusal action" \
    "$(json_field "$(printf '%s\n' "$OUT" | head -1)" action)" "refused"

run skills template seed --force --json
check "seed --json --force exits 0" "$STATUS" "0"

# reset has the same shape, with its own action vocabulary.
run skills template reset --json
check "reset --json refuses while copies exist" "$STATUS" "1"
check "reset --json names the refusal action" \
    "$(json_field "$(printf '%s\n' "$OUT" | head -1)" action)" "refused"
run skills template reset --json --force
check "reset --json --force exits 0" "$STATUS" "0"
check "reset --json emits one object per template" \
    "$(printf '%s\n' "$OUT" | grep -c '^{')" "2"
check "reset --json object keys are exactly path, action" \
    "$(json_keys "$(printf '%s\n' "$OUT" | head -1)")" "action path"
check "reset --json names the deleted path" \
    "$(json_field "$(printf '%s\n' "$OUT" | head -1)" path)" \
    "$TPL/usage-log.md"
check "reset --json names the deleted action" \
    "$(json_field "$(printf '%s\n' "$OUT" | head -1)" action)" "deleted"

# A template that is not there is reported as absent, not as a deletion.
run skills template reset --json --force
check "reset --json on absent copies exits 0" "$STATUS" "0"
check "reset --json names the absent action" \
    "$(json_field "$(printf '%s\n' "$OUT" | head -1)" action)" "absent"

# The copies are back for the cases that follow.
run skills template seed --force
check "seed restores the copies for the later cases" "$STATUS" "0"

# ------------------------------------------------- moved default report

# Point the seeded-from record at a hash that is not the current shipped
# default: the copy is then "seeded from a default that has moved".
printf '0000000000000000\n' > "$SEEDED/usage-log.md"
run skills template show
check "a moved default exits 0" "$STATUS" "0"
check "a moved default is reported" \
    "$(printf '%s\n' "$OUT" | grep -c 'moved: true')" "1"
check "a moved default names seed --force" \
    "$(printf '%s\n' "$OUT" | grep -c 'skills template seed --force')" "1"
check "a moved default names adopt" \
    "$(printf '%s\n' "$OUT" | grep -c 'skills adopt')" "1"
check_absent "a moved default is never applied to the copy" \
    "$(cat "$TPL/usage-log.md")" "0000000000000000"

run skills template show --json
check "a moved default is reported in JSON" \
    "$(printf '%s' "$OUT" | python3 -c 'import json,sys; t=json.loads(sys.stdin.read())["templates"][0]; print(t["moved"])')" "True"

AUDITDIR="$SCRATCH/audit-moved"
rm -rf "$AUDITDIR"
mkdir -p "$AUDITDIR/alpha"
printf 'name: alpha\n' > "$AUDITDIR/alpha/SKILL.md"
# The skill is conformant, so the moved default is the only reason the
# audit fails.
run skills adopt --dir "$AUDITDIR"
check "the audit fixture is conformant" "$STATUS" "0"
run skills audit --dir "$AUDITDIR"
check "audit exits 1 on a moved default" "$STATUS" "1"
check_contains "audit names the moved default" "$ERR" "the shipped default moved"
check_contains "audit names seed --force" "$ERR" "skills template seed --force"
check_contains "audit names adopt" "$ERR" "skills adopt"
check_one_line "the moved-default note is one line" "$ERR"

run skills audit --dir "$AUDITDIR" --json
check "audit --json exits 1 on a moved default" "$STATUS" "1"
check_contains "audit --json names the moved default" "$ERR" \
    "the shipped default moved"
check "audit --json still emits one object per skill" \
    "$(printf '%s\n' "$OUT" | grep -c '^{')" "1"

# The record is removed, so the copy is no longer known to be behind
# and the audit is clean again.
rm -f "$SEEDED/usage-log.md"
run skills audit --dir "$AUDITDIR"
check "audit is clean again without the record" "$STATUS" "0"

# --------------------------------------------------------------- reset

run skills template reset
check "reset refuses while copies exist without --force" "$STATUS" "1"
check "reset names the refusal" "$ERR" "skill-log: reset refused while copies exist"

run skills template reset --force --dry-run
check "reset --dry-run exits 0" "$STATUS" "0"
check_contains "reset --dry-run says what it would delete" "$OUT" \
    "usage-log.md: would delete $TPL/usage-log.md"
check "reset --dry-run deletes nothing" \
    "$(test -f "$TPL/usage-log.md" && echo yes || echo no)" "yes"

run skills template reset --force
check "reset --force deletes the copies" "$STATUS" "0"
check "reset deletes usage-log.md" \
    "$(test -f "$TPL/usage-log.md" && echo yes || echo no)" "no"
check "reset deletes skill-friction-review.md" \
    "$(test -f "$TPL/skill-friction-review.md" && echo yes || echo no)" "no"
check "reset clears the seeded-from record" \
    "$(test -f "$SEEDED/usage-log.md" && echo yes || echo no)" "no"

run skills template show
check "after reset the source is shipped again" \
    "$(printf '%s\n' "$OUT" | grep -c 'source: shipped')" "2"

# ------------------------------------------------------- template dir

# A --template-dir wins over the user directory and the shipped default.
mkdir -p "$SCRATCH/custom"
printf 'custom usage-log for <name> via <command> add\n' > "$SCRATCH/custom/usage-log.md"
printf 'review for <command>\n' > "$SCRATCH/custom/skill-friction-review.md"
run skills template show --json --template-dir "$SCRATCH/custom"
check "--template-dir wins" \
    "$(printf '%s' "$OUT" | python3 -c 'import json,sys; t=json.loads(sys.stdin.read())["templates"][0]; print(t["source"])')" \
    "$SCRATCH/custom/usage-log.md"

# SKILL_LOG_TEMPLATE_DIR is the next source.
export SKILL_LOG_TEMPLATE_DIR="$SCRATCH/custom"
run skills template show --json
check "SKILL_LOG_TEMPLATE_DIR wins when no flag" \
    "$(printf '%s' "$OUT" | python3 -c 'import json,sys; t=json.loads(sys.stdin.read())["templates"][0]; print(t["source"])')" \
    "$SCRATCH/custom/usage-log.md"
unset SKILL_LOG_TEMPLATE_DIR

# -------------------------------------------- placeholder validation

# A usage-log template missing <name> is refused by name.
mkdir -p "$SCRATCH/broken"
printf 'run <command> add\n' > "$SCRATCH/broken/usage-log.md"
run skills template show --template-dir "$SCRATCH/broken"
check "a template missing <name> is refused" "$STATUS" "1"
check_contains "the refusal names <name>" "$ERR" \
    "skill-log: usage-log.md has no <name> placeholder"

# A usage-log template missing the <command> add invocation is refused.
printf 'for <name> only\n' > "$SCRATCH/broken/usage-log.md"
run skills template show --template-dir "$SCRATCH/broken"
check "a template missing <command> add is refused" "$STATUS" "1"
check_contains "the refusal names <command> add" "$ERR" \
    "skill-log: usage-log.md has no <command> add invocation"

# The review template needs <command>.
printf 'review with no command\n' > "$SCRATCH/broken/skill-friction-review.md"
printf 'for <name> via <command> add\n' > "$SCRATCH/broken/usage-log.md"
run skills template show --template-dir "$SCRATCH/broken"
check "a review template missing <command> is refused" "$STATUS" "1"
check_contains "the refusal names the review's <command>" "$ERR" \
    "skill-log: skill-friction-review.md has no <command> placeholder"

# The resolved binary the block names: the tool resolves its own path,
# so the suite computes the same answer independently. The current
# render embeds it, so the fixtures need it too.
EXPECTED_CMD="$(python3 -c 'import os,sys; print(os.path.realpath(sys.argv[1]))' "$BIN")"

# ------------------------------------------------------- the fixtures

SKILLS="$SCRATCH/skills"
rm -rf "$SKILLS"
for s in ok missing stale edited vendored; do
    mkdir -p "$SKILLS/$s"
    printf 'name: %s\n' "$s" > "$SKILLS/$s/SKILL.md"
done

TEMPLATE_JSON="$("$BIN" skills template show --json)"
USAGE_TEMPLATE="$(printf '%s' "$TEMPLATE_JSON" | python3 -c 'import json,sys; print(json.loads(sys.stdin.read())["templates"][0]["content"])')"

render_block() {
    python3 - "$1" "$2" "$3" <<'PY'
import re, sys
name, command, template = sys.argv[1], sys.argv[2], sys.argv[3]

def shell_quote(text):
    return "'" + text.replace("'", "'\\''") + "'"

def is_command_line(line):
    text = line.strip()
    if not text:
        return False
    if text.startswith("<name>") or text.startswith("<command>"):
        return True
    if not text.startswith(("- ", "* ", "+ ")):
        return False
    if ":" not in text:
        return False
    rest = text.split(":", 1)[1].strip()
    return rest.startswith("<name>") or rest.startswith("<command>")

def substitute_line(line):
    quoted = is_command_line(line)
    def one(match):
        value = name if match.group(1) == "name" else command
        return shell_quote(value) if quoted else value
    return re.sub(r"<(name|command)>", one, line)

content = "\n".join(substitute_line(line) for line in template.split("\n"))
def fnv1a64(s):
    h = 0xcbf29ce484222325
    for b in s.encode():
        h = ((h ^ b) * 0x100000001b3) & 0xFFFFFFFFFFFFFFFF
    return "%016x" % h
th = fnv1a64(template)
ch = fnv1a64(content)
print("<!-- skill-log:usage-log template=%s hash=%s -->" % (th, ch))
print(content)
print("<!-- /skill-log:usage-log -->")
PY
}

render_block ok "$EXPECTED_CMD" "$USAGE_TEMPLATE" > "$SCRATCH/block.txt"
cat "$SCRATCH/block.txt" >> "$SKILLS/ok/SKILL.md"

# stale: an older render — a different template's block.
render_block ok "$EXPECTED_CMD" '## Usage log

old wording
' > "$SCRATCH/block_stale.txt"
cat "$SCRATCH/block_stale.txt" >> "$SKILLS/stale/SKILL.md"

# edited: a current render whose content was changed after the fence.
cat "$SCRATCH/block.txt" >> "$SKILLS/edited/SKILL.md"
sed -i 's/silent write/quiet write/' "$SKILLS/edited/SKILL.md"

# vendored: the vendor stamp plus a block (which must be skipped entirely).
{
    printf -- '---\n'
    printf 'name: vendored\n'
    printf 'metadata:\n'
    printf '  source: https://example.com/upstream\n'
    printf -- '---\n'
} > "$SKILLS/vendored/SKILL.md"
cat "$SCRATCH/block_stale.txt" >> "$SKILLS/vendored/SKILL.md"

# missing, with stale unfenced usage-log text nearby — which the tool must
# never read or touch. `missing` is the state even though the text is
# there, and the text survives the audit untouched.
UNFENCED='## Usage log

this is old unfenced usage-log text that must never be matched or rewritten'
printf '%s\n' "$UNFENCED" >> "$SKILLS/missing/SKILL.md"
BEFORE_MISSING="$(md5sum < "$SKILLS/missing/SKILL.md")"

# ------------------------------------------------------------- audit

run skills audit --dir "$SKILLS"
check "audit exits 1 on a dirty directory" "$STATUS" "1"
check "audit reports five states" \
    "$(printf '%s\n' "$OUT" | grep -c 'ok\|missing\|stale\|edited\|vendored')" "5"
check "audit reports ok" \
    "$(printf '%s\n' "$OUT" | grep -c '^ok  ok')" "1"
check "audit reports missing" \
    "$(printf '%s\n' "$OUT" | grep -c '^missing  missing')" "1"
check "audit reports stale" \
    "$(printf '%s\n' "$OUT" | grep -c '^stale  stale')" "1"
check "audit reports edited" \
    "$(printf '%s\n' "$OUT" | grep -c '^edited  edited')" "1"
check "audit reports vendored" \
    "$(printf '%s\n' "$OUT" | grep -c '^vendored  vendored')" "1"

check "the missing skill's unfenced text is untouched" \
    "$(md5sum < "$SKILLS/missing/SKILL.md")" "$BEFORE_MISSING"

run skills audit --dir "$SKILLS" --json
check "audit --json exits 1 on a dirty directory" "$STATUS" "1"
check "audit --json emits one object per skill" \
    "$(printf '%s\n' "$OUT" | grep -c '^{')" "5"
check "audit --json object keys are exactly skill, path, state" \
    "$(printf '%s\n' "$OUT" | head -1 | python3 -c 'import json,sys; print(" ".join(sorted(json.loads(sys.stdin.read()).keys())))')" \
    "path skill state"
check "audit --json classifies all five states" \
    "$(printf '%s\n' "$OUT" | python3 -c 'import json,sys; s={json.loads(l)["state"] for l in sys.stdin if l.strip()}; print(" ".join(sorted(s)))')" \
    "edited missing ok stale vendored"

# A clean directory (only ok and vendored) exits 0.
CLEAN="$SCRATCH/clean"
rm -rf "$CLEAN"
mkdir -p "$CLEAN/ok" "$CLEAN/vendored"
render_block ok "$EXPECTED_CMD" "$USAGE_TEMPLATE" > "$SCRATCH/block_clean.txt"
cat "$SCRATCH/block_clean.txt" >> "$CLEAN/ok/SKILL.md"
{
    printf -- '---\nname: vendored\nmetadata:\n  source: https://example.com\n---\n'
} > "$CLEAN/vendored/SKILL.md"
cat "$SCRATCH/block_stale.txt" >> "$CLEAN/vendored/SKILL.md"
printf 'name: ok\n' > "$CLEAN/ok/SKILL.md.bak"

run skills audit --dir "$CLEAN"
check "a clean directory exits 0" "$STATUS" "0"

# An empty directory (no SKILL.md subdirectories) is refused.
EMPTY="$SCRATCH/empty"
rm -rf "$EMPTY"
mkdir -p "$EMPTY"
run skills audit --dir "$EMPTY"
check "an empty directory is refused" "$STATUS" "1"
check "the refusal names the directory" "$ERR" \
    "skill-log: no skills in $EMPTY (no subdirectory holds a SKILL.md)"

# The audit writes nothing: no state directory, no store, nothing in the
# skills dir. The state dir is removed first so its absence is meaningful.
rm -rf "$XDG_STATE_HOME"
AFTER_BEFORE="$(md5sum < "$SKILLS/edited/SKILL.md")"
run skills audit --dir "$SKILLS" --json >/dev/null 2>&1
run skills audit --dir "$SKILLS" >/dev/null 2>&1
check "the audit does not create a state directory" \
    "$(test -e "$XDG_STATE_HOME" && echo yes || echo no)" "no"
check "the audit does not change a skill file" \
    "$(md5sum < "$SKILLS/edited/SKILL.md")" "$AFTER_BEFORE"

# --dry-run is accepted and changes nothing.
run skills audit --dir "$SKILLS" --dry-run
check "audit --dry-run is accepted" "$STATUS" "1"
check "the audit still writes nothing with --dry-run" \
    "$(test -e "$XDG_STATE_HOME" && echo yes || echo no)" "no"

# ------------------------------------------------------------- adopt

cp -r "$SKILLS" "$SCRATCH/skills.orig"

strip_block() {
    python3 - "$1" <<'PY'
import sys
lines = open(sys.argv[1], encoding="utf-8").readlines()
out, inside = [], False
for line in lines:
    if line.startswith("<!-- skill-log:usage-log"):
        inside = True
        continue
    if inside:
        if line.startswith("<!-- /skill-log:usage-log -->"):
            inside = False
        continue
    out.append(line)
sys.stdout.write("".join(out))
PY
}

# adopt's dry run previews every action and writes nothing.
run skills adopt --dir "$SKILLS" --json --dry-run
check "adopt --dry-run exits 1 when a skill would be refused" "$STATUS" "1"
check "adopt --dry-run emits one object per skill" \
    "$(printf '%s\n' "$OUT" | grep -c '^{')" "5"
check "adopt --json object keys are exactly skill, path, state, action" \
    "$(printf '%s\n' "$OUT" | head -1 | python3 -c 'import json,sys; print(" ".join(sorted(json.loads(sys.stdin.read()).keys())))')" \
    "action path skill state"
check "adopt --json classifies all five states" \
    "$(printf '%s\n' "$OUT" | python3 -c 'import json,sys; s={json.loads(l)["state"] for l in sys.stdin if l.strip()}; print(" ".join(sorted(s)))')" \
    "edited missing ok stale vendored"
check "adopt --dry-run previews all five actions" \
    "$(printf '%s\n' "$OUT" | python3 -c 'import json,sys; s={json.loads(l)["action"] for l in sys.stdin if l.strip()}; print(" ".join(sorted(s)))')" \
    "appended refused rewritten skipped unchanged"
check "adopt --dry-run writes nothing" \
    "$(diff -r "$SCRATCH/skills.orig" "$SKILLS" >/dev/null 2>&1 && echo same || echo differ)" "same"

# The real run does what the dry run said and prints the same lines,
# and exits 1 because the edited block was refused without --force.
run skills adopt --dir "$SKILLS" --dry-run
DRY_TEXT="$OUT"
run skills adopt --dir "$SKILLS"
check "adopt without --force exits 1 on a refused skill" "$STATUS" "1"
check "adopt names the refusal on stderr" "$ERR" \
    "skill-log: some skills were refused (an edited block is rewritten only with --force)"
check "adopt prints what its dry run printed" "$OUT" "$DRY_TEXT"
check_contains "adopt reports the append" "$OUT" "appended  missing  missing  $SKILLS/missing"
check_contains "adopt reports the rewrite" "$OUT" "rewritten  stale  stale  $SKILLS/stale"
check_contains "adopt reports the refusal" "$OUT" "refused  edited  edited  $SKILLS/edited"
check_contains "adopt reports the skip" "$OUT" "skipped  vendored  vendored  $SKILLS/vendored"
check_contains "adopt reports the unchanged skill" "$OUT" "unchanged  ok  ok  $SKILLS/ok"

# missing: the block is appended at the end, rendered for the skill —
# <name> from its frontmatter (absent here: the directory name), and
# <command> the resolved binary path.
check "the missing skill got exactly one block appended" \
    "$(grep -c '^<!-- skill-log:usage-log' "$SKILLS/missing/SKILL.md")" "1"
check_contains "the appended block names the skill" \
    "$(cat "$SKILLS/missing/SKILL.md")" "add --skill 'missing'"
check_contains "the appended block names the resolved binary" \
    "$(cat "$SKILLS/missing/SKILL.md")" "'$EXPECTED_CMD' add --skill 'missing'"
{
    cat "$SCRATCH/skills.orig/missing/SKILL.md"
    render_block missing "$EXPECTED_CMD" "$USAGE_TEMPLATE"
} > "$SCRATCH/missing.expected"
check "the appended block is exactly the current render" \
    "$(md5sum < "$SKILLS/missing/SKILL.md")" \
    "$(md5sum < "$SCRATCH/missing.expected")"
check "the append changed no byte outside the fence" \
    "$(strip_block "$SKILLS/missing/SKILL.md" | md5sum)" \
    "$(md5sum < "$SCRATCH/skills.orig/missing/SKILL.md")"
check_contains "the unfenced usage-log text survives beyond the block" \
    "$(cat "$SKILLS/missing/SKILL.md")" "$UNFENCED"
check_absent "the unfenced text was not folded into the block" \
    "$(strip_block "$SKILLS/missing/SKILL.md")" "skill-log:usage-log"

# The rendered <name> is the skill's frontmatter name, not its
# directory name.
FRONT="$SCRATCH/front"
rm -rf "$FRONT"
mkdir -p "$FRONT/dirname"
printf -- '---\nname: frontname\ndescription: a fixture\n---\n\n# Fixture\n' \
    > "$FRONT/dirname/SKILL.md"
run skills adopt --dir "$FRONT"
check "adopt renders a skill with frontmatter" "$STATUS" "0"
check_contains "the block names the frontmatter name" \
    "$(cat "$FRONT/dirname/SKILL.md")" "add --skill 'frontname'"
check_absent "the block does not fall back to the directory name" \
    "$(cat "$FRONT/dirname/SKILL.md")" "add --skill 'dirname'"

# stale: the block is rewritten inside its fence and the file is exactly
# the original outside of it. The expected file is the untouched prefix
# plus the render the current template produces for that skill.
{
    printf 'name: stale\n'
    render_block stale "$EXPECTED_CMD" "$USAGE_TEMPLATE"
} > "$SCRATCH/stale.expected"
check "the stale skill's block is exactly the current render" \
    "$(md5sum < "$SKILLS/stale/SKILL.md")" \
    "$(md5sum < "$SCRATCH/stale.expected")"
check "the rewrite changed no byte outside the fence" \
    "$(strip_block "$SKILLS/stale/SKILL.md" | md5sum)" \
    "$(strip_block "$SCRATCH/skills.orig/stale/SKILL.md" | md5sum)"
check_contains "the rewritten block carries the current render" \
    "$(cat "$SKILLS/stale/SKILL.md")" "add --skill 'stale'"

# edited: left untouched without --force, rewritten with it.
check "the edited skill is untouched without --force" \
    "$(md5sum < "$SKILLS/edited/SKILL.md")" \
    "$(md5sum < "$SCRATCH/skills.orig/edited/SKILL.md")"

# ok and vendored are never written, even under --force.
check "the ok skill is untouched" \
    "$(md5sum < "$SKILLS/ok/SKILL.md")" \
    "$(md5sum < "$SCRATCH/skills.orig/ok/SKILL.md")"
check "the vendored skill is untouched" \
    "$(md5sum < "$SKILLS/vendored/SKILL.md")" \
    "$(md5sum < "$SCRATCH/skills.orig/vendored/SKILL.md")"

run skills adopt --dir "$SKILLS" --force
check "adopt --force exits 0 when the directory ends conformant" "$STATUS" "0"
{
    printf 'name: edited\n'
    render_block edited "$EXPECTED_CMD" "$USAGE_TEMPLATE"
} > "$SCRATCH/edited.expected"
check "adopt --force rewrites the edited block" \
    "$(md5sum < "$SKILLS/edited/SKILL.md")" \
    "$(md5sum < "$SCRATCH/edited.expected")"
check "the forced rewrite changed no byte outside the fence" \
    "$(strip_block "$SKILLS/edited/SKILL.md" | md5sum)" \
    "$(strip_block "$SCRATCH/skills.orig/edited/SKILL.md" | md5sum)"
check "the vendored skill stays untouched under --force" \
    "$(md5sum < "$SKILLS/vendored/SKILL.md")" \
    "$(md5sum < "$SCRATCH/skills.orig/vendored/SKILL.md")"

# Idempotent: a second run changes nothing and every skill is
# unchanged or skipped.
cp -r "$SKILLS" "$SCRATCH/skills.adopted"
run skills adopt --dir "$SKILLS" --json
check "a second adopt exits 0" "$STATUS" "0"
check "a second adopt changes nothing" \
    "$(diff -r "$SCRATCH/skills.adopted" "$SKILLS" >/dev/null 2>&1 && echo same || echo differ)" "same"
check "a second adopt reports only unchanged and skipped" \
    "$(printf '%s\n' "$OUT" | python3 -c 'import json,sys; s={json.loads(l)["action"] for l in sys.stdin if l.strip()}; print(" ".join(sorted(s)))')" \
    "skipped unchanged"

# ------------------------------------------------ the vendor stamp's shape
#
# The stamp is a `source:` key inside the frontmatter's top-level
# `metadata:` block, recognised by shape. A `source:` outside the block,
# and a block the closing `---` never ends, are no stamp.
STAMP="$SCRATCH/stamp"
rm -rf "$STAMP"
mkdir -p "$STAMP/inline" "$STAMP/closed" "$STAMP/unterminated"
{
    printf -- '---\n'
    printf 'name: inline\n'
    printf 'metadata:\n'
    printf '  source: https://example.com/upstream\n'
    printf -- '---\n'
} > "$STAMP/inline/SKILL.md"
{
    printf -- '---\n'
    printf 'name: closed\n'
    printf 'metadata: {license: MIT}\n'
    printf 'source: https://example.com/upstream\n'
    printf -- '---\n'
} > "$STAMP/closed/SKILL.md"
{
    printf -- '---\n'
    printf 'name: unterminated\n'
    printf 'metadata:\n'
    printf '  source: https://example.com/upstream\n'
} > "$STAMP/unterminated/SKILL.md"

run skills audit --dir "$STAMP" --json
check "the stamp is the source: key inside the metadata: block" \
    "$(printf '%s\n' "$OUT" | python3 -c 'import json,sys; print(" ".join(o["skill"]+":"+o["state"] for o in map(json.loads, sys.stdin)))')" \
    "closed:missing inline:vendored unterminated:missing"

cp -r "$STAMP" "$STAMP.orig"
run skills adopt --dir "$STAMP"
check_contains "a vendored skill is skipped" "$OUT" \
    "skipped  vendored  inline  $STAMP/inline"
check "the vendored skill is untouched" \
    "$(md5sum < "$STAMP/inline/SKILL.md")" \
    "$(md5sum < "$STAMP.orig/inline/SKILL.md")"
check_contains "a source: outside the metadata: block is no stamp" \
    "$(cat "$STAMP/closed/SKILL.md")" "add --skill 'closed'"
check_contains "an unterminated frontmatter block is no stamp" \
    "$(cat "$STAMP/unterminated/SKILL.md")" "add --skill 'unterminated'"

# ------------------------------------------------- a documented block example
#
# Skill-log fence lines inside a markdown code fence are documentation,
# not the block. The example is never read, matched, rewritten or deleted;
# only the real block outside any code fence is adopted.
example_region() {
    python3 - "$1" <<'PY'
import sys
out, inside = [], False
for line in open(sys.argv[1], encoding="utf-8").readlines():
    if not inside and line.startswith("```markdown"):
        inside = True
    if inside:
        out.append(line)
        if len(out) > 1 and line.strip() == "```":
            break
sys.stdout.write("".join(out))
PY
}

DOC="$SCRATCH/documented"
rm -rf "$DOC"
mkdir -p "$DOC/exampledoc"
{
    printf 'name: exampledoc\n\n'
    printf 'The usage block looks like this:\n\n'
    printf '```markdown\n'
    render_block exampledoc "$EXPECTED_CMD" '## Usage log

example text that must survive'
    printf '```\n\n'
    printf 'Real body below.\n\n'
    render_block exampledoc "$EXPECTED_CMD" '## Usage log

old wording
'
} > "$DOC/exampledoc/SKILL.md"
BEFORE_EXAMPLE="$(example_region "$DOC/exampledoc/SKILL.md" | md5sum)"

run skills adopt --dir "$DOC"
check "the documented example is not the block" "$STATUS" "0"
check "the example block is byte-identical" \
    "$(example_region "$DOC/exampledoc/SKILL.md" | md5sum)" "$BEFORE_EXAMPLE"
check "the example's text survives the adoption" \
    "$(grep -c 'example text that must survive' "$DOC/exampledoc/SKILL.md")" "1"
check_contains "the real block was the one updated" \
    "$(cat "$DOC/exampledoc/SKILL.md")" "add --skill 'exampledoc'"
check_absent "the stale render is gone from the real block" \
    "$(cat "$DOC/exampledoc/SKILL.md")" "old wording"

# --force rewrites an edited block; the example's text is still not
# deleted with it.
sed -i 's/silent write/quiet write/' "$DOC/exampledoc/SKILL.md"
run skills adopt --dir "$DOC" --force
check "adopt --force rewrites the edited real block" "$STATUS" "0"
check "adopt --force does not delete the example's text" \
    "$(grep -c 'example text that must survive' "$DOC/exampledoc/SKILL.md")" "1"
check "adopt --force keeps the example block byte-identical" \
    "$(example_region "$DOC/exampledoc/SKILL.md" | md5sum)" "$BEFORE_EXAMPLE"

# ---------------------------------------------- a truncated close is edited
#
# An opening fence whose close never matches is an orphan: edited, never
# missing. adoption refuses it without --force and never appends a second
# block below it.
ORPHAN="$SCRATCH/orphan"
rm -rf "$ORPHAN"
mkdir -p "$ORPHAN/orphandoc"
{
    printf 'name: orphandoc\n\n'
    printf '<!-- skill-log:usage-log template=0000000000000000 hash=0000000000000000 -->\n'
    printf '## Usage log\n\norphan content\n'
    printf '<!-- /skill-log:usage-log\n'
} > "$ORPHAN/orphandoc/SKILL.md"
BEFORE_ORPHAN="$(md5sum < "$ORPHAN/orphandoc/SKILL.md")"

run skills audit --dir "$ORPHAN" --json
check "an opening fence with a truncated close is edited" \
    "$(json_field "$OUT" state)" "edited"
run skills adopt --dir "$ORPHAN"
check "adopt refuses an orphaned fence without --force" "$STATUS" "1"
check "the refused run appends no second block" \
    "$(grep -c '^<!-- skill-log:usage-log' "$ORPHAN/orphandoc/SKILL.md")" "1"
check "the refused run leaves the file alone" \
    "$(md5sum < "$ORPHAN/orphandoc/SKILL.md")" "$BEFORE_ORPHAN"

run skills adopt --dir "$ORPHAN" --force
check "adopt --force rewrites the orphaned fence" "$STATUS" "0"
check "the rewritten file has exactly one opening fence" \
    "$(grep -c '^<!-- skill-log:usage-log' "$ORPHAN/orphandoc/SKILL.md")" "1"
check_contains "the rewritten orphan is the current render" \
    "$(cat "$ORPHAN/orphandoc/SKILL.md")" "add --skill 'orphandoc'"

# ------------------------------------ a code fence inside the block is content
#
# The close line belongs to the block, not to a markdown code fence: an
# unclosed fence inside the block must not turn the real close into content.
# Everything after the close is user-owned, and --force must not delete it.
INFENCE="$SCRATCH/fence-in-block"
rm -rf "$INFENCE"
mkdir -p "$INFENCE/fencedoc"
printf 'name: fencedoc\n' >"$INFENCE/fencedoc/SKILL.md"
run skills adopt --dir "$INFENCE"
python3 - "$INFENCE/fencedoc/SKILL.md" <<'PY'
import sys
path = sys.argv[1]
lines = open(path).read().split("\n")
close = [i for i, line in enumerate(lines) if line.startswith("<!-- /skill-log")][0]
lines[close:close] = ["```sh", "sample"]
lines.append("USER TEXT AFTER THE CLOSE.")
open(path, "w").write("\n".join(lines))
PY
run skills adopt --dir "$INFENCE" --force
check "a forced rewrite keeps the text after the close" \
    "$(grep -c 'USER TEXT AFTER THE CLOSE' "$INFENCE/fencedoc/SKILL.md")" "1"
check "a code fence inside the block does not duplicate the block" \
    "$(grep -c '^<!-- skill-log:usage-log' "$INFENCE/fencedoc/SKILL.md")" "1"

# ------------------------------------------ an unclosed code fence is no fence
#
# A document that opens a code fence it never closes is a typo, not a fence:
# the real block stays visible and a second run changes nothing.
UNCLOSED="$SCRATCH/unclosed-fence"
rm -rf "$UNCLOSED"
mkdir -p "$UNCLOSED/uncloseddoc"
printf 'name: uncloseddoc\n' >"$UNCLOSED/uncloseddoc/SKILL.md"
run skills adopt --dir "$UNCLOSED"
printf '```sh\nsample\n' >>"$UNCLOSED/uncloseddoc/SKILL.md"
BEFORE_UNCLOSED="$(md5sum <"$UNCLOSED/uncloseddoc/SKILL.md")"
run skills audit --dir "$UNCLOSED" --json
check "an unclosed code fence does not hide the block" \
    "$(json_field "$OUT" state)" "ok"
run skills adopt --dir "$UNCLOSED"
check "an unclosed code fence: the second run changes nothing" \
    "$(md5sum <"$UNCLOSED/uncloseddoc/SKILL.md")" "$BEFORE_UNCLOSED"

# A four-space indented sample is an indented code block, not a fence.
INDENTED="$SCRATCH/indented-sample"
rm -rf "$INDENTED"
mkdir -p "$INDENTED/indenteddoc"
{
    printf 'name: indenteddoc\n\n'
    printf '# Doc\n\n'
    printf '    ```\n'
    printf '    sample\n\n'
} >"$INDENTED/indenteddoc/SKILL.md"
run skills adopt --dir "$INDENTED"
run skills audit --dir "$INDENTED" --json
check "a four-space indented sample is not a fence" \
    "$(json_field "$OUT" state)" "ok"
check "a four-space indented sample: one block" \
    "$(grep -c '^<!-- skill-log:usage-log' "$INDENTED/indenteddoc/SKILL.md")" "1"

# ------------------------------------------------ a moved binary is stale
MOVEDBIN="$SCRATCH/moved-bin"
rm -rf "$MOVEDBIN"
mkdir -p "$MOVEDBIN"
cp -r "$DIST/lib" "$MOVEDBIN/lib"
cp "$BIN" "$MOVEDBIN/skill-log"
chmod +x "$MOVEDBIN/skill-log"
MOVED_CMD="$(python3 -c 'import os,sys; print(os.path.realpath(sys.argv[1]))' "$MOVEDBIN/skill-log")"

MOVE="$SCRATCH/moved-cmd"
rm -rf "$MOVE"
mkdir -p "$MOVE/beta"
printf 'name: beta\n' > "$MOVE/beta/SKILL.md"

# The block is written by the moved binary, so it names the moved path.
"$MOVEDBIN/skill-log" skills adopt --dir "$MOVE" >/dev/null
check "the moved binary writes the block" \
    "$(grep -c '^<!-- skill-log:usage-log' "$MOVE/beta/SKILL.md")" "1"
check_contains "the block names the moved binary" \
    "$(cat "$MOVE/beta/SKILL.md")" "$MOVED_CMD"

# The installed binary resolves to a different path, so the same block
# is an older render: stale, not ok.
run skills audit --dir "$MOVE" --json
check "audit exits 1 when the block names a moved binary" "$STATUS" "1"
check "the moved-binary block is stale" \
    "$(printf '%s\n' "$OUT" | python3 -c 'import json,sys; print(json.loads(sys.stdin.read())["state"])')" \
    "stale"

run skills adopt --dir "$MOVE" --json
check "adopt rewrites the moved-binary block" "$STATUS" "0"
check "the rewrite reports the stale state" \
    "$(printf '%s\n' "$OUT" | python3 -c 'import json,sys; o=json.loads(sys.stdin.read()); print(o["state"], o["action"])')" \
    "stale rewritten"
check_contains "the rewritten block names the installed binary" \
    "$(cat "$MOVE/beta/SKILL.md")" "$EXPECTED_CMD"
run skills audit --dir "$MOVE" --json
check "the rewritten block audits ok" "$STATUS" "0"
check "the rewritten block is ok" \
    "$(printf '%s\n' "$OUT" | python3 -c 'import json,sys; print(json.loads(sys.stdin.read())["state"])')" \
    "ok"

# A renamed skill is stale too: the block names the skill it was
# rendered for.
RENAME="$SCRATCH/renamed"
rm -rf "$RENAME"
mkdir -p "$RENAME/before"
printf 'name: before\n' > "$RENAME/before/SKILL.md"
run skills adopt --dir "$RENAME"
check "the first adopt writes the block" "$STATUS" "0"
mv "$RENAME/before" "$RENAME/after"
run skills audit --dir "$RENAME" --json
check "a renamed skill audits stale" \
    "$(printf '%s\n' "$OUT" | python3 -c 'import json,sys; print(json.loads(sys.stdin.read())["state"])')" \
    "stale"
run skills adopt --dir "$RENAME" --json
check "adopt rewrites the renamed skill's block" "$STATUS" "0"
check_contains "the rewritten block names the new skill" \
    "$(cat "$RENAME/after/SKILL.md")" "add --skill 'after'"


# A file with no trailing newline still gets its block on its own line;
# the original bytes survive as a prefix and the second run is a no-op.
NONL="$SCRATCH/nonl"
rm -rf "$NONL"
mkdir -p "$NONL/gamma"
printf 'name: gamma' > "$NONL/gamma/SKILL.md"
cp "$NONL/gamma/SKILL.md" "$SCRATCH/gamma.orig"
run skills adopt --dir "$NONL"
check "adopt appends to a file without a trailing newline" "$STATUS" "0"
check "the no-newline file kept its bytes as a prefix" \
    "$(head -c "$(wc -c < "$SCRATCH/gamma.orig")" "$NONL/gamma/SKILL.md" | md5sum)" \
    "$(md5sum < "$SCRATCH/gamma.orig")"
check "the no-newline file's block is on its own line" \
    "$(grep -c '^<!-- skill-log:usage-log' "$NONL/gamma/SKILL.md")" "1"
cp "$NONL/gamma/SKILL.md" "$SCRATCH/gamma.adopted"
run skills adopt --dir "$NONL"
check "the no-newline file is idempotent" \
    "$(diff "$SCRATCH/gamma.adopted" "$NONL/gamma/SKILL.md" >/dev/null 2>&1 && echo same || echo differ)" "same"

# An empty directory (no SKILL.md subdirectories) is refused, exactly as
# the audit refuses it.
run skills adopt --dir "$EMPTY"
check "adopt refuses an empty directory" "$STATUS" "1"
check "the refusal names the directory" "$ERR" \
    "skill-log: no skills in $EMPTY (no subdirectory holds a SKILL.md)"

# ------------------------------- a moved user template makes blocks stale

# The block was written from the shipped default; a user copy that
# differs is the current render, so the block is an older one — stale —
# and adopt rewrites it from the user copy.
run skills template seed
check "seed writes a user copy for the adopt fixtures" "$STATUS" "0"
MOVED="$SCRATCH/moved"
rm -rf "$MOVED"
mkdir -p "$MOVED/alpha"
printf 'name: alpha\n' > "$MOVED/alpha/SKILL.md"
run skills adopt --dir "$MOVED"
check "the first adopt writes the block" "$STATUS" "0"
cp "$MOVED/alpha/SKILL.md" "$SCRATCH/alpha.before"

printf '\nthe user added this line\n' >> "$TPL/usage-log.md"
run skills adopt --dir "$MOVED" --json
check "a moved template is adopted as a rewrite" "$STATUS" "0"
check "the rewrite reports the stale state" \
    "$(printf '%s\n' "$OUT" | head -1 | python3 -c 'import json,sys; o=json.loads(sys.stdin.read()); print(o["state"], o["action"])')" \
    "stale rewritten"
check_contains "the rewritten block carries the user's wording" \
    "$(cat "$MOVED/alpha/SKILL.md")" "the user added this line"
check "the rewrite changed no byte outside the fence" \
    "$(strip_block "$MOVED/alpha/SKILL.md" | md5sum)" \
    "$(strip_block "$SCRATCH/alpha.before" | md5sum)"
cp "$MOVED/alpha/SKILL.md" "$SCRATCH/alpha.adopted"
run skills adopt --dir "$MOVED" --json
check "the rewritten block is idempotent" \
    "$(diff "$SCRATCH/alpha.adopted" "$MOVED/alpha/SKILL.md" >/dev/null 2>&1 && echo same || echo differ)" "same"

# Back to the shipped defaults for whatever runs next.
run skills template reset --force
check "reset returns to the shipped defaults" "$STATUS" "0"

# ------------------------------- a rendered command line is shell source

# The block is copied out of a skill and run, so a substituted value is
# one shell word. A skill named with a command separator must stay a
# name: running the rendered line creates no file.
INJECT="$SCRATCH/injected"
rm -rf "$INJECT"
mkdir -p "$INJECT/evil"
printf -- "---\nname: alpha; touch $SCRATCH/pwned\n---\n\nbody\n" \
    > "$INJECT/evil/SKILL.md"
run skills adopt --dir "$INJECT"
check "adopt renders a name with a command separator" "$STATUS" "0"
check_contains "the injected name is quoted" \
    "$(cat "$INJECT/evil/SKILL.md")" "'alpha; touch $SCRATCH/pwned'"
INJECTED_LINE="$(grep -m1 " add --skill " "$INJECT/evil/SKILL.md")"
rm -f "$SCRATCH/pwned"
OUT="$(sh -c "$INJECTED_LINE" 2>"$SCRATCH/stderr")"
STATUS=$?
check "running the rendered line exits 0" "$STATUS" "0"
check "running the rendered line creates no file" \
    "$(test -e "$SCRATCH/pwned" && echo created || echo none)" "none"

# A single-backtick code span whose content starts with `<command>` is a
# command line too: its substituted values are shell-quoted exactly as on
# an indented command line, and the span is never a refusal case.
SPAN="$SCRATCH/span"
rm -rf "$SPAN"
mkdir -p "$SPAN/tpl" "$SPAN/injected/alpha"
printf 'Run `<command> add --skill <name>` at the end.\n\n    <command> add --skill <name>\n' \
    > "$SPAN/tpl/usage-log.md"
printf -- '---\nname: alpha; touch %s/span-pwned\n---\n\nbody\n' "$SCRATCH" \
    > "$SPAN/injected/alpha/SKILL.md"
run skills template show --template-dir "$SPAN/tpl"
check "a command span is not a quoted-placeholder refusal" "$STATUS" "0"
run skills adopt --dir "$SPAN/injected" --template-dir "$SPAN/tpl"
check "the command span renders" "$STATUS" "0"
SPAN_LINE="$(grep -m1 ' at the end' "$SPAN/injected/alpha/SKILL.md")"
check_contains "the rendered span contains the quoted value" "$SPAN_LINE" \
    "add --skill 'alpha; touch $SCRATCH/span-pwned'"
check_contains "the rendered span quotes the binary too" "$SPAN_LINE" \
    "'$EXPECTED_CMD' add --skill"
check_absent "the span's name value never runs unquoted" "$SPAN_LINE" "skill alpha;"
check_contains "the indented command line still matches" \
    "$(cat "$SPAN/injected/alpha/SKILL.md")" \
    "    '$EXPECTED_CMD' add --skill 'alpha; touch $SCRATCH/span-pwned'"

# ------------------------------------------------- a symlinked skill file
#
# dotfiles-style: SKILL.md is a link to the shared source. adopt writes the
# resolved target and never replaces the link, and the target's own mode
# survives the write.
LINK="$SCRATCH/linked"
rm -rf "$LINK"
mkdir -p "$LINK/skills/alpha" "$LINK/shared"
printf 'name: alpha\n' > "$LINK/shared/foo.md"
chmod 0644 "$LINK/shared/foo.md"
ln -s ../../shared/foo.md "$LINK/skills/alpha/SKILL.md"

run skills adopt --dir "$LINK/skills"
check "adopt writes through a symlinked skill" "$STATUS" "0"
check "the symlink stays a link" \
    "$([ -L "$LINK/skills/alpha/SKILL.md" ] && echo yes || echo no)" "yes"
check_contains "the target carries the new fenced block" \
    "$(cat "$LINK/shared/foo.md")" "add --skill 'alpha'"
check "the target keeps its mode" "$(stat -c %a "$LINK/shared/foo.md")" "644"

# A binary path carrying a space is one word too.
SPACED="$SCRATCH/spaced dir"
rm -rf "$SPACED"
mkdir -p "$SPACED"
cp "$BIN" "$SPACED/skill-log"
SPACED_CMD="$(python3 -c 'import os,sys; print(os.path.realpath(sys.argv[1]))' "$SPACED/skill-log")"
SPACED_SKILLS="$SCRATCH/spaced-skills"
rm -rf "$SPACED_SKILLS"
mkdir -p "$SPACED_SKILLS/x"
printf 'name: x\n' > "$SPACED_SKILLS/x/SKILL.md"
OUT="$("$SPACED/skill-log" skills adopt --dir "$SPACED_SKILLS" 2>"$SCRATCH/stderr")"
STATUS=$?
check "a binary path with a space renders its own block" "$STATUS" "0"
check_contains "the spaced binary is quoted" \
    "$(cat "$SPACED_SKILLS/x/SKILL.md")" "'$SPACED_CMD' add --skill 'x'"
SPACED_LINE="$(grep -m1 " add --skill " "$SPACED_SKILLS/x/SKILL.md")"
OUT="$(sh -c "$SPACED_LINE" 2>"$SCRATCH/stderr")"
STATUS=$?
check "the spaced binary's command line exits 0" "$STATUS" "0"

# The same path inside a command span: the span quotes it, so a reader who
# copies the span still runs one word.
SPAN_SPACED="$SCRATCH/span-spaced"
rm -rf "$SPAN_SPACED"
mkdir -p "$SPAN_SPACED/tpl" "$SPAN_SPACED/skills/y"
printf 'Run `<command> add --skill <name>` at the end.\n' \
    >"$SPAN_SPACED/tpl/usage-log.md"
printf 'name: y\n' >"$SPAN_SPACED/skills/y/SKILL.md"
"$SPACED/skill-log" skills adopt --dir "$SPAN_SPACED/skills" \
    --template-dir "$SPAN_SPACED/tpl" >/dev/null 2>"$SCRATCH/stderr"
check "a command span renders with a spaced binary" "$?" "0"
SPAN_SPACED_LINE="$(grep -m1 ' at the end' "$SPAN_SPACED/skills/y/SKILL.md")"
check_contains "a command span quotes a spaced binary" "$SPAN_SPACED_LINE" \
    "'$SPACED_CMD' add --skill 'y'"

# Prose is read, not run: the placeholder stays plain there.
check_contains "a prose placeholder stays unquoted" \
    "$(cat "$SKILLS/ok/SKILL.md")" "run $EXPECTED_CMD once"

# A template that quotes the placeholder itself is refused: the tool
# quotes the value, and nesting the two hands it back to the shell.
printf 'run "<command>" add --skill <name>\n' > "$SCRATCH/broken/usage-log.md"
run skills template show --template-dir "$SCRATCH/broken"
check "a quoted placeholder is refused" "$STATUS" "1"
check_contains "the refusal names the quoting rule" "$ERR" \
    "quotes <command>"
printf 'run <command> add --skill <name>\n' > "$SCRATCH/broken/usage-log.md"

# ---------------------------------------------------- --include-vendored
#
# By default vendored skills are skipped. Passing --include-vendored opts them
# into classification and fenced adoption while preserving every byte outside
# the fence (including the vendor stamp).
VOPT="$SCRATCH/vendored-opt-in"
rm -rf "$VOPT"
mkdir -p "$VOPT/v-missing" "$VOPT/v-stale" "$VOPT/v-edited"
for s in v-missing v-stale v-edited; do
    {
        printf -- '---\n'
        printf 'name: %s\n' "$s"
        printf 'metadata:\n'
        printf '  source: https://example.com/upstream/%s\n' "$s"
        printf -- '---\n\n# %s\n' "$s"
    } > "$VOPT/$s/SKILL.md"
done
render_block v-stale "$EXPECTED_CMD" '## Usage log

old wording
' >> "$VOPT/v-stale/SKILL.md"
render_block v-edited "$EXPECTED_CMD" "$USAGE_TEMPLATE" >> "$VOPT/v-edited/SKILL.md"
sed -i 's/silent write/quiet write/' "$VOPT/v-edited/SKILL.md"
cp -r "$VOPT" "$VOPT.orig"

# Default behaviour stays unchanged: all three report vendored and are skipped.
run skills audit --dir "$VOPT" --json
check "without --include-vendored, vendored skills audit clean" "$STATUS" "0"
check "without --include-vendored, all report vendored" \
    "$(printf '%s\n' "$OUT" | python3 -c 'import json,sys; print(" ".join(o["skill"]+":"+o["state"] for o in map(json.loads, sys.stdin)))')" \
    "v-edited:vendored v-missing:vendored v-stale:vendored"

# With --include-vendored, audit classifies them by their fence.
run skills audit --dir "$VOPT" --include-vendored --json
check "audit --include-vendored exits 1 on dirty vendored skills" "$STATUS" "1"
check "audit --include-vendored classifies vendored skills by fence" \
    "$(printf '%s\n' "$OUT" | python3 -c 'import json,sys; print(" ".join(o["skill"]+":"+o["state"] for o in map(json.loads, sys.stdin)))')" \
    "v-edited:edited v-missing:missing v-stale:stale"

# adopt --include-vendored --dry-run previews actions and writes nothing.
run skills adopt --dir "$VOPT" --include-vendored --dry-run --json
check "adopt --include-vendored --dry-run exits 1 when edited is refused" "$STATUS" "1"
check "adopt --include-vendored --dry-run previews actions" \
    "$(printf '%s\n' "$OUT" | python3 -c 'import json,sys; print(" ".join(o["skill"]+":"+o["action"] for o in map(json.loads, sys.stdin)))')" \
    "v-edited:refused v-missing:appended v-stale:rewritten"
check "adopt --include-vendored --dry-run writes nothing" \
    "$(diff -r "$VOPT.orig" "$VOPT" >/dev/null 2>&1 && echo same || echo differ)" "same"

# adopt --include-vendored appends missing, rewrites stale, refuses edited.
run skills adopt --dir "$VOPT" --include-vendored
check "adopt --include-vendored without --force exits 1 on edited" "$STATUS" "1"
check_contains "adopt --include-vendored appends to vendored missing" "$OUT" \
    "appended  missing  v-missing  $VOPT/v-missing"
check_contains "adopt --include-vendored rewrites vendored stale" "$OUT" \
    "rewritten  stale  v-stale  $VOPT/v-stale"
check_contains "adopt --include-vendored refuses vendored edited" "$OUT" \
    "refused  edited  v-edited  $VOPT/v-edited"
check_contains "vendored missing now has the fenced block" \
    "$(cat "$VOPT/v-missing/SKILL.md")" "add --skill 'v-missing'"
check "vendored missing preserved every byte outside the fence" \
    "$(strip_block "$VOPT/v-missing/SKILL.md" | md5sum)" \
    "$(md5sum < "$VOPT.orig/v-missing/SKILL.md")"
check "vendored stale preserved every byte outside the fence" \
    "$(strip_block "$VOPT/v-stale/SKILL.md" | md5sum)" \
    "$(strip_block "$VOPT.orig/v-stale/SKILL.md" | md5sum)"
check "vendored edited stayed untouched without --force" \
    "$(md5sum < "$VOPT/v-edited/SKILL.md")" \
    "$(md5sum < "$VOPT.orig/v-edited/SKILL.md")"

# --force rewrites the edited vendored block, preserving everything outside.
run skills adopt --dir "$VOPT" --include-vendored --force
check "adopt --include-vendored --force exits 0" "$STATUS" "0"
check "vendored edited preserved every byte outside the fence" \
    "$(strip_block "$VOPT/v-edited/SKILL.md" | md5sum)" \
    "$(strip_block "$VOPT.orig/v-edited/SKILL.md" | md5sum)"

# Audit and adopt are now clean and idempotent with --include-vendored.
run skills audit --dir "$VOPT" --include-vendored --json
check "audit --include-vendored is clean after adoption" "$STATUS" "0"
check "audit --include-vendored reports all ok" \
    "$(printf '%s\n' "$OUT" | python3 -c 'import json,sys; print(" ".join(o["skill"]+":"+o["state"] for o in map(json.loads, sys.stdin)))')" \
    "v-edited:ok v-missing:ok v-stale:ok"
run skills adopt --dir "$VOPT" --include-vendored --json
check "second adopt --include-vendored exits 0" "$STATUS" "0"
check "second adopt --include-vendored reports all unchanged" \
    "$(printf '%s\n' "$OUT" | python3 -c 'import json,sys; print(" ".join(o["skill"]+":"+o["action"] for o in map(json.loads, sys.stdin)))')" \
    "v-edited:unchanged v-missing:unchanged v-stale:unchanged"

# ---------------------------------------------------- usage errors

run skills
check "skills with no subcommand is a usage error" "$STATUS" "2"
run skills adopt
check "adopt with no --dir is a usage error" "$STATUS" "2"
run skills adopt --dir
check "adopt --dir with no value is a usage error" "$STATUS" "2"
run skills audit
check "audit with no --dir is a usage error" "$STATUS" "2"
run skills audit --dir
check "audit --dir with no value is a usage error" "$STATUS" "2"
run skills template
check "template with no subcommand is a usage error" "$STATUS" "2"
run skills template nope
check "an unknown template subcommand is refused" "$STATUS" "2"
run skills template show --include-vendored
check "--include-vendored on template is a usage error" "$STATUS" "2"
run skills --nope
check "an unknown skills flag is a usage error" "$STATUS" "2"

# ------------------------------------------------------------- report

tally
