#!/usr/bin/env bash
# Builds throwaway git repos with a tiny Go module and checks red_first.sh verdicts.
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
RF="$HERE/../red_first.sh"
FX="$HERE/fixtures/red_first"
T=$(mktemp -d "${TMPDIR:-/tmp}/rf-test.XXXXXX")
trap 'rm -rf "$T"' EXIT
FAILS=0
ok()   { echo "PASS $1"; }
bad()  { echo "FAIL $1"; FAILS=$((FAILS+1)); }

new_repo() { # new_repo <dir>: main has go.mod + Add
  rm -rf "$1"; mkdir -p "$1"; cd "$1" || exit 1
  git init -q -b main . && git config user.email t@t && git config user.name t
  cp "$FX/units.yaml" units.yaml
  cp "$FX/go.mod" go.mod; cp "$FX/calc_base.go" calc.go
  git add -A && git commit -q -m base
  git checkout -q -b feat
}
commit() { git add -A && git commit -q -m "$1"; }

# (a) test committed before impl, plus e2e feature before impl -> pass
new_repo "$T/a"
cp "$FX/calc_new_test.go" calc_test.go; mkdir -p platform-e2e/features; cp "$FX/mul.feature" platform-e2e/features/mul.feature
commit "test first"
cp "$FX/calc_impl.go" calc.go; commit "impl"
OUT=$("$RF" 2>&1); RC=$?
echo "$OUT" | sed 's/^/    /'
[ $RC -eq 0 ] && echo "$OUT" | grep -q "red@base=yes" && echo "$OUT" | grep -q "green@head=yes" && echo "$OUT" | grep -q "first-e2e=#1" && ok "(a) test-before-impl passes" || bad "(a) expected exit 0 got $RC"
"$RF" --dry-run >"$T/dry.txt" 2>&1; sed 's/^/    /' "$T/dry.txt"
grep -q "WOULD RUN go: calc_test.go" "$T/dry.txt" && ok "(a) dry-run lists" || bad "(a) dry-run"

# (b) test that already passes at base -> caught
new_repo "$T/b"
cp "$FX/calc_green_test.go" calc_test.go; commit "late test"
OUT=$("$RF" 2>&1); RC=$?
echo "$OUT" | sed 's/^/    /'
[ $RC -eq 1 ] && echo "$OUT" | grep -q "green at base" && ok "(b) green-at-base caught" || bad "(b) expected exit 1 got $RC"

# (c) e2e feature committed AFTER impl -> caught
new_repo "$T/c"
cp "$FX/calc_impl.go" calc.go; commit "impl"
mkdir -p platform-e2e/features; cp "$FX/mul.feature" platform-e2e/features/mul.feature; commit "feature late"
OUT=$("$RF" 2>&1); RC=$?
echo "$OUT" | sed 's/^/    /'
[ $RC -eq 1 ] && echo "$OUT" | grep -q "not after first e2e" && ok "(c) e2e-after-impl caught" || bad "(c) expected exit 1 got $RC"

# (d) test-support file (testdata/) must be copied to base too: test is green at base only with it
new_repo "$T/d"
mkdir -p testdata; echo 5 > testdata/want.txt
cat > calc_data_test.go <<'GO'
package calc

import (
	"os"
	"strings"
	"testing"
)

func TestAddFromData(t *testing.T) {
	b, err := os.ReadFile("testdata/want.txt")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(b)) != "5" || Add(2, 3) != 5 {
		t.Fatal("bad")
	}
}
GO
commit "test with testdata"
OUT=$("$RF" 2>&1); RC=$?
echo "$OUT" | sed 's/^/    /'
[ $RC -eq 1 ] && echo "$OUT" | grep -q "green at base" && ok "(d) support files copied to base" || bad "(d) expected green-at-base (exit 1) got $RC"

# (e) uncommitted code/test changes -> refuse (unless --allow-dirty)
new_repo "$T/e"
cp "$FX/calc_new_test.go" calc_test.go; commit "test first"
cp "$FX/calc_impl.go" calc.go
OUT=$("$RF" 2>&1); RC=$?
echo "$OUT" | sed 's/^/    /'
[ $RC -eq 1 ] && echo "$OUT" | grep -q "uncommitted" && ok "(e) dirty tree refused" || bad "(e) expected exit 1 got $RC"
"$RF" --allow-dirty 2>&1 | grep -q "uncommitted" && bad "(e) --allow-dirty" || ok "(e) --allow-dirty skips the check"
echo "// scratch" > untracked_test.go
"$RF" >/dev/null 2>&1; [ $? -eq 1 ] && ok "(e) untracked test file refused" || bad "(e) untracked"

# (f) impl changed, no tests -> fail; --allow-empty -> 0
new_repo "$T/f"
cp "$FX/calc_impl.go" calc.go; commit "impl only"
OUT=$("$RF" 2>&1); RC=$?
echo "$OUT" | sed 's/^/    /'
[ $RC -eq 1 ] && echo "$OUT" | grep -q "no tests changed" && ok "(f) impl without tests fails" || bad "(f) expected exit 1 got $RC"
"$RF" --allow-empty >/dev/null 2>&1; [ $? -eq 0 ] && ok "(f) --allow-empty ok" || bad "(f) --allow-empty"

# (g) --only python skips go tests
new_repo "$T/g"
cp "$FX/calc_green_test.go" calc_test.go; commit "late go test"
OUT=$("$RF" --only python 2>&1); RC=$?
echo "$OUT" | sed 's/^/    /'
[ $RC -eq 0 ] && echo "$OUT" | grep -q "SKIP go tests" && ok "(g) --only skips go" || bad "(g) expected exit 0 got $RC"

# (h) Red-First-Exempt trailer: green-at-base test passes as EXEMPT; a trailer without reason is ignored
new_repo "$T/h"
cp "$FX/calc_green_test.go" calc_test.go; git add -A && git commit -q -m "adapt test to lib bump" -m "Red-First-Exempt: calc_*.go -- dependency bump, no new behaviour"
OUT=$("$RF" 2>&1); RC=$?
echo "$OUT" | sed 's/^/    /'
[ $RC -eq 0 ] && echo "$OUT" | grep -q "EXEMPT (dependency bump" && ok "(h) exempt trailer honoured" || bad "(h) expected exit 0 got $RC"
new_repo "$T/h2"
cp "$FX/calc_green_test.go" calc_test.go; git add -A && git commit -q -m "late test" -m "Red-First-Exempt: calc_test.go"
OUT=$("$RF" 2>&1); RC=$?
[ $RC -eq 1 ] && echo "$OUT" | grep -q "green at base" && ok "(h) exempt without reason ignored" || bad "(h2) expected exit 1 got $RC"

# (i) gitignored generated proto code: a module with buf.gen.yaml is regenerated in both worktrees
new_repo "$T/i"
mkdir -p "$T/bin"
cat > "$T/bin/buf" <<'SH'
#!/usr/bin/env bash
# fake buf: `buf generate --template <t>` writes the generated package
[ "$1" = generate ] || exit 2
mkdir -p generated && printf 'package generated\n\nconst Factor = 1\n' > generated/gen.go
SH
chmod +x "$T/bin/buf"
printf 'generated/\n' > .gitignore
printf 'version: v2\n' > buf.gen.yaml
commit "buf config"
cat > calc_test.go <<'GO'
package calc

import (
	"testing"

	"example.com/calc/generated"
)

func TestMulGenerated(t *testing.T) {
	if Mul(2, 3)*generated.Factor != 6 {
		t.Fatal("mul")
	}
}
GO
commit "test first"
cp "$FX/calc_impl.go" calc.go; commit "impl"
OUT=$(PATH="$T/bin:$PATH" "$RF" 2>&1); RC=$?
echo "$OUT" | sed 's/^/    /'
[ $RC -eq 0 ] && echo "$OUT" | grep -q "green@head=yes" && ok "(i) generated code built in worktrees" || bad "(i) expected exit 0 got $RC"

# (j) run metrics (metrics/**) are not implementation: no "impl without tests" failure
new_repo "$T/j"
mkdir -p metrics/runs; echo '{"event":"run_done"}' > metrics/runs/x.jsonl; commit "run metrics"
OUT=$("$RF" 2>&1); RC=$?
echo "$OUT" | sed 's/^/    /'
[ $RC -eq 0 ] && echo "$OUT" | grep -q "impl=0" && ok "(j) metrics are non-impl" || bad "(j) expected exit 0 got $RC"

# (k) buf generate failing (e.g. BSR rate limit) is an explicit error, not a misleading "red at head"
rm -rf "$T/k"; cp -R "$T/i" "$T/k"; cd "$T/k" || exit 1
mkdir -p "$T/binfail"
printf '#!/usr/bin/env bash\necho "Failure: too many requests" >&2\nexit 1\n' > "$T/binfail/buf"; chmod +x "$T/binfail/buf"
OUT=$(PATH="$T/binfail:$PATH" "$RF" 2>&1); RC=$?
echo "$OUT" | sed 's/^/    /'
[ $RC -eq 1 ] && echo "$OUT" | grep -q "ERROR buf generate failed in \." && echo "$OUT" | grep -q "FAIL: buf generate failed" &&
  ! echo "$OUT" | grep -q "red at head" && ok "(k) buf generate failure is explicit" || bad "(k) expected exit 1 with buf generate error, got $RC"

# (l) remote BSR plugins are rewritten to local protoc-gen-* binaries on PATH; unmapped remotes are dropped with a note
rm -rf "$T/l"; cp -R "$T/i" "$T/l"; cd "$T/l" || exit 1
mkdir -p "$T/binlocal"
cat > "$T/binlocal/buf" <<SH
#!/usr/bin/env bash
[ "\$1" = generate ] && [ "\$2" = --template ] || exit 2
cat "\$3" >> "$T/l-template.log"
mkdir -p generated && printf 'package generated\n\nconst Factor = 1\n' > generated/gen.go
SH
chmod +x "$T/binlocal/buf"
for p in protoc-gen-go protoc-gen-go-grpc protoc-gen-connect-go; do printf '#!/bin/sh\n' > "$T/binlocal/$p"; chmod +x "$T/binlocal/$p"; done
printf 'version: v2\nplugins:\n  - remote: buf.build/protocolbuffers/go\n    out: generated\n  - remote: buf.build/grpc/go\n    out: generated\n  - remote: buf.build/connectrpc/go:v1.16.2   # pinned\n    out: generated\n  - remote: buf.build/protocolbuffers/python\n    out: py\n' > buf.gen.yaml
commit "remote plugins"
OUT=$(PATH="$T/binlocal:$PATH" "$RF" 2>&1); RC=$?
echo "$OUT" | sed 's/^/    /'; sed 's/^/    tmpl| /' "$T/l-template.log"
[ $RC -eq 0 ] && grep -qx '  - local: protoc-gen-go' "$T/l-template.log" && grep -qx '  - local: protoc-gen-go-grpc' "$T/l-template.log" &&
  grep -qx '  - local: protoc-gen-connect-go' "$T/l-template.log" && ! grep -q 'remote:' "$T/l-template.log" &&
  echo "$OUT" | grep -q 'dropping remote BSR plugins without a local binary in .: buf.build/protocolbuffers/python' &&
  ! grep -qE 'remote: buf.build/(protocolbuffers|grpc|connectrpc)/go' "$T/l-template.log" &&
  ok "(l) remote plugins rewritten to local" || bad "(l) expected local plugins in template, got $RC"

# (m) contract-only impl commits (platform-core/packages/proto/** only) may precede the first e2e commit
new_repo "$T/m"
cp "$FX/calc_new_test.go" calc_test.go; commit "test first"
mkdir -p platform-core/packages/proto/platform/calc/v1
printf 'syntax = "proto3";\npackage platform.calc.v1;\n' > platform-core/packages/proto/platform/calc/v1/calc.proto
commit "contract"
mkdir -p platform-e2e/features; cp "$FX/mul.feature" platform-e2e/features/mul.feature; commit "e2e"
cp "$FX/calc_impl.go" calc.go; commit "impl"
OUT=$("$RF" 2>&1); RC=$?
echo "$OUT" | sed 's/^/    /'
[ $RC -eq 0 ] && echo "$OUT" | grep -q "first-e2e=#3" && echo "$OUT" | grep -q "first-impl=#4" &&
  ok "(m) contract-only commit exempt from e2e order" || bad "(m) expected exit 0 with first-impl=#4, got $RC"

# (n) a commit mixing proto and non-contract impl before the first e2e commit is still caught
new_repo "$T/n"
cp "$FX/calc_new_test.go" calc_test.go; commit "test first"
mkdir -p platform-core/packages/proto/platform/calc/v1
printf 'syntax = "proto3";\npackage platform.calc.v1;\n' > platform-core/packages/proto/platform/calc/v1/calc.proto
cp "$FX/calc_impl.go" calc.go; commit "contract and impl"
mkdir -p platform-e2e/features; cp "$FX/mul.feature" platform-e2e/features/mul.feature; commit "e2e"
OUT=$("$RF" 2>&1); RC=$?
echo "$OUT" | sed 's/^/    /'
[ $RC -eq 1 ] && echo "$OUT" | grep -q "not after first e2e" && ok "(n) mixed contract+impl commit still caught" || bad "(n) expected exit 1 got $RC"

new_repo "$T/p"
cp "$FX/calc_new_test.go" calc_test.go; commit "test first"
mkdir -p fe-platform/packages/contract/src team-calc/internal/proto/platform
printf 'export const y = 2;\n' > fe-platform/packages/contract/src/clients.ts
printf 'syntax = "proto3";\n' > team-calc/internal/proto/platform/x.proto
commit "hand-written client"
mkdir -p platform-e2e/features; cp "$FX/mul.feature" platform-e2e/features/mul.feature; commit "e2e"
cp "$FX/calc_impl.go" calc.go; commit "impl"
OUT=$("$RF" 2>&1); RC=$?
echo "$OUT" | sed 's/^/    /'
[ $RC -eq 1 ] && echo "$OUT" | grep -q "not after first e2e" && ok "(p) non-generated client still impl" || bad "(p) expected exit 1 got $RC"

if command -v node >/dev/null; then
  new_repo "$T/s"
  printf 'node_modules/\ngenerated/\n' > .gitignore
  mkdir -p app/src packages/ui fe-platform/packages/contract
  printf '{"name":"root","private":true,"workspaces":["app","packages/*","fe-platform/packages/*"]}\n' > package.json
  printf '{"name":"app","type":"module","devDependencies":{"vitest":"1"}}\n' > app/package.json
  printf 'version: v2\n' > fe-platform/packages/contract/buf.gen.yaml
  printf '{"name":"@x/contract","type":"module","exports":"./src/generated/gen.mjs"}\n' > fe-platform/packages/contract/package.json
  printf '{"name":"@x/ui","type":"module","exports":"./index.mjs"}\n' > packages/ui/package.json
  printf 'export const one = 1;\n' > packages/ui/index.mjs
  commit "workspace base"
  git branch -f main
  mkdir -p node_modules/.bin node_modules/dep node_modules/@x app/node_modules/.vite "$T/s-bin"
  printf '{"name":"dep","type":"module","exports":"./index.mjs"}\n' > node_modules/dep/package.json
  printf 'export const dep = 1;\n' > node_modules/dep/index.mjs
  ln -s ../../packages/ui node_modules/@x/ui
  ln -s ../../fe-platform/packages/contract node_modules/@x/contract
  ln -s ../app node_modules/app
  printf '#!/bin/sh\ncp "$2" "$2.mjs" && node "$2.mjs"\n' > node_modules/.bin/vitest
  printf '#!/bin/sh\nmkdir -p src/generated && echo "export const gen = 1;" > src/generated/gen.mjs\n' > node_modules/.bin/protoc-gen-es
  printf '#!/bin/sh\nprotoc-gen-es\n' > "$T/s-bin/buf"
  chmod +x node_modules/.bin/vitest node_modules/.bin/protoc-gen-es "$T/s-bin/buf"
  printf 'import * as ui from "@x/ui";\nimport { dep } from "dep";\nimport { gen } from "@x/contract";\nconsole.log("two", ui.two);\nif (ui.two + dep + gen !== 4) process.exit(1);\n' > app/src/x.test.ts
  commit "ts test first"
  printf 'export const one = 1;\nexport const two = 2;\n' > packages/ui/index.mjs; commit "ui impl"
  OUT=$(PATH="$T/s-bin:$PATH" "$RF" 2>&1); RC=$?
  echo "$OUT" | sed 's/^/    /'
  [ $RC -eq 0 ] && echo "$OUT" | grep -q "red@base=yes" && echo "$OUT" | grep -q "green@head=yes" &&
    ok "(s) hoisted node_modules, workspace packages and generated contract from each worktree" || bad "(s) expected exit 0 got $RC"

  new_repo "$T/t"
  printf 'node_modules/\n' > .gitignore
  mkdir -p fe/packages/ui/src node_modules/.bin
  printf '{"name":"root","private":true,"workspaces":["fe","fe/packages/*"]}\n' > package.json
  printf '{"name":"fe","private":true}\n' > fe/package.json
  printf 'export default {};\n' > fe/vitest.config.mjs
  printf '{"name":"@x/ui","type":"module"}\n' > fe/packages/ui/package.json
  printf 'export const one = 1;\n' > fe/packages/ui/src/ui.mjs
  commit "workspace base"
  git branch -f main
  printf '#!/bin/sh\n[ -f vitest.config.mjs ] || { echo "no config in $PWD"; exit 1; }\ncp "$2" "$2.mjs" && node "$2.mjs"\n' > node_modules/.bin/vitest
  chmod +x node_modules/.bin/vitest
  printf 'import * as ui from "./ui.mjs";\nif (ui.two !== 2) process.exit(1);\n' > fe/packages/ui/src/x.test.ts
  printf 'import * as ui from "./ui.mjs";\nif (ui.one !== 1) process.exit(1);\n' > fe/packages/ui/src/late.test.ts
  commit "ts tests"
  printf 'export const one = 1;\nexport const two = 2;\n' > fe/packages/ui/src/ui.mjs; commit "ui impl"
  OUT=$("$RF" 2>&1); RC=$?
  echo "$OUT" | sed 's/^/    /'
  [ $RC -eq 1 ] && echo "$OUT" | grep "ui/src/x.test.ts" | grep -q "red@base=yes *green@head=yes" &&
    echo "$OUT" | grep "ui/src/late.test.ts" | grep -q "green at base" &&
    ok "(t) a package test runs from the directory of the vitest config above it" || bad "(t) expected x OK and late green at base, got $RC"
else
  echo "SKIP (s)(t): no node"
fi

REAL=""
for c in "${REDFIRST_PYTHON:-}" "$HERE/../../../platform-e2e/.venv/bin/python" python3; do
  [ -n "$c" ] && "$c" -c 'import pytest' >/dev/null 2>&1 && { REAL=$(command -v "$c"); break; }
done
if [ -z "$REAL" ]; then
  echo "SKIP (q)(r): no python with pytest"
else
  new_repo "$T/q"
  mkdir -p svc/tests
  printf '.venv/\n' > .gitignore
  printf '[project]\nname = "svc"\nversion = "0"\n' > svc/pyproject.toml
  printf 'def add(a, b):\n    return a + b\n' > svc/calc.py
  commit "py base"
  printf 'from calc import mul\n\n\ndef test_mul():\n    assert mul(2, 3) == 6\n' > svc/tests/test_calc.py; commit "py test first"
  printf 'def add(a, b):\n    return a + b\n\n\ndef mul(a, b):\n    return a * b\n' > svc/calc.py; commit "py impl"
  mkdir -p svc/.venv/bin
  printf '#!/bin/sh\necho "$*" >> "%s"\nexec "%s" "$@"\n' "$T/q-venv.log" "$REAL" > svc/.venv/bin/python
  printf '#!/bin/sh\necho "$*" >> "%s"\nexec "%s" "$@"\n' "$T/q-default.log" "$REAL" > "$T/default-python"
  chmod +x svc/.venv/bin/python "$T/default-python"
  : > "$T/q-venv.log"; : > "$T/q-default.log"
  OUT=$(REDFIRST_PYTHON="$T/default-python" "$RF" 2>&1); RC=$?
  echo "$OUT" | sed 's/^/    /'
  [ $RC -eq 0 ] && grep -q -- "-m pytest" "$T/q-venv.log" && ! grep -q -- "-m pytest" "$T/q-default.log" &&
    ok "(q) module .venv python runs its tests" || bad "(q) expected module venv python, got $RC"
  rm -rf svc/.venv; : > "$T/q-default.log"
  OUT=$(REDFIRST_PYTHON="$T/default-python" "$RF" 2>&1); RC=$?
  echo "$OUT" | sed 's/^/    /'
  [ $RC -eq 0 ] && grep -q -- "-m pytest" "$T/q-default.log" &&
    ok "(r) no module .venv falls back to REDFIRST_PYTHON" || bad "(r) expected REDFIRST_PYTHON, got $RC"
fi

[ $FAILS -eq 0 ] && echo "ALL OK" || echo "$FAILS FAILED"
exit $FAILS
