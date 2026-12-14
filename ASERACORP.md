# aseracorp fork — change ledger

Keeps track of **what this fork changes on top of upstream** [`azukaar/Cosmos-Server`](https://github.com/azukaar/Cosmos-Server), feature by feature, so rebases are mechanical instead of archaeological.

**Current baseline:** upstream `v0.24.2` = `5c56c13a` = **`upstream/master` right now** (968 first-parent / 1017 total commits). Rebasing onto the tag and onto `upstream/master` are the same thing at this moment — verify, do not assume: `git rev-parse upstream/master`. Fork adds **12 commits / 29 files** (+1907 / −351; incl. this ledger commit) — **linear, 0 merge commits**. Count the chain with `git rev-list --count v0.24.2..HEAD`, never by hand: this line said 11 until the ledger commit itself landed and made it 12. Previous baseline `v0.24.1` = `75f3622a`, fork tip then `0cd813cc` (10 commits / 25 files), kept as `backup/pre-rebase-master-20261214`.

Rebase 2026-12-14: `git rebase --onto v0.24.2 v0.24.1` → **10 of 11 commits applied with zero conflicts**; the 11th **deliberately dropped** (F9, upstreamed). `v0.24.2` is a 3-commit release (`cd912e72` the HTTP/2 handoff fix + `197e7c80` + `5c56c13a` version bumps). Its only overlap with fork-edited files: `src/proxy/handoff.go` + `src/proxy/handoff_http2_test.go` (F9 — the fix itself, the one conflict, resolved by `--skip`) and `go-sdk/client.gen.go` (upstream edited the base64 `swaggerSpec` blob near line 56881; our hand-patched `ShmSize` fields are at 552/645 — no textual overlap, merged clean).

**Net-diff equality check passed exactly:** `diff` of `git diff --numstat v0.24.1 backup/pre-rebase-master-20261214` (31 files) against `git diff --numstat v0.24.2 HEAD` (29 files) → the **only** differing lines are the two F9 files, which the fork no longer owns. That, not "it compiles", is the rebase verdict.

## How to use this during a rebase

```bash
git fetch upstream --prune
git checkout -b rebase/master-<ver> upstream/master
# 1. our net diff vs the OLD merge-base, applied 3-way:
git diff <old-merge-base> backup/pre-rebase-master-YYYYMMDD > /tmp/fork-net.patch
git apply -3 --exclude=.circleci/config.yml /tmp/fork-net.patch
git rm -q --ignore-unmatch .circleci/config.yml docker.sh
# 2. commit in the same 6 groups as below, then run the checklist at the bottom.
```

Do **not** replay **pre-squash** fork commits with `git cherry-pick` — see [History](#history--why-a-plain-rebase-fails).

⚠️ **That rule is narrower than it reads.** It exists because old `master` sat on upstream's *pre-squash* commits (`merge-base 69c53038` = v0.23.4 → 145 phantom commits). Since the 2026-11-29 rewrite the merge-base **is** the release tag, so plain `git rebase --onto <new-tag> <old-tag>` is correct and mechanical — that is exactly how v0.24.1 → v0.24.2 was done (11 commits, 1 conflict, 1 deliberate drop). The net-diff-patch recipe above is the fallback for when the base has drifted off a tag, not the default. Check which world you are in first: `git merge-base origin/master <old-tag>` **must** equal the old tag.

## The ledger

| # | Feature / fix | Files | Upstream status |
|---|---|---|---|
| F1 | GitHub Actions CI + auto upstream-sync (replaces CircleCI) | `.github/workflows/build.yml`, `.github/workflows/upstream-sync.yml`, −`.circleci/config.yml`, −`docker.sh` | upstream has **no** GH workflows; CircleCI is upstream's release path |
| F2 | Static/musl-safe builds, upx compression | `build.sh`, `build-dev.sh` | **absorbed upstream** (they now set `CGO_ENABLED=0`); our extras: `-trimpath -s -w`, `upx -9`, `-linkmode external` |
| F3 | Canonical `nebula` / `nebula-cert` names on every arch | `src/constellation/nebula.go`, `build.sh`, `build-dev.sh`, 2 tests | **not upstream** — re-verified vs v0.24.2: `binaryToRun`/`certBinaryToRun` still return `./nebula-arm` / `./nebula-arm-cert` |
| F4 | `iptables -m conntrack --ctstate` (deprecation fix) | `src/constellation/nebula.go` | **not upstream** — re-verified vs v0.24.2: `-m state --state` **1**, `-m conntrack --ctstate` **0**. Re-apply every rebase |
| F5 | `shm_size` support (create + export + compose import) | `src/docker/api_blueprint.go`, `src/docker/export.go`, `client/.../docker-compose.jsx`, `go-sdk/client.gen.go` | **not upstream** |
| F6 | OIDC discovery + ID-token issuer from `req.Host` (+ tests) | `src/authorizationserver/oauth2.go`, `oauth2_auth.go`, `oauth2_discover.go`, `oauth2_discover_test.go`, `oauth2_session_test.go` | **not upstream** |
| F7 | Update check points at `aseracorp` | `src/update.go` | **not upstream** |
| F8 | Cosmetic demo-data cleanup | `client/src/api/backup.demo.ts` | n/a — drops 2 `nebula-arm` sample entries (F3 fallout) + one indentation glitch |
| ~~F9~~ | ~~HTTP/2 survives the socket-proxy handoff (`startHTTP2`)~~ | ~~`src/proxy/handoff.go`, `src/proxy/handoff_http2_test.go`~~ | **UPSTREAMED — not a fork change any more.** Merged upstream as [azukaar#638](https://github.com/azukaar/Cosmos-Server/pull/638) = `cd912e72`, shipped in **v0.24.2**. Fork commit `65503abe` (fork PR #77) **dropped** in the 2026-12-14 rebase. Read **F9** before re-adding anything |
| F10 | Never report negative network traffic from a decumulated counter | `src/metrics/index.go`, `src/metrics/api.go`, + `decumulate_test.go`, `store_test.go` | **partially upstream** — v0.24.1 already clamps `DecumulatePos && value < 0` to 0. The fork's `counterDelta` adds the rest; see **F10**. No upstream PR yet |
| F11 | Lighthouse: keep the **hostname** alongside the resolved IP in nebula's `static_host_map` | `src/constellation/config-manip.go`, + `config-manip_dns_test.go`, `config-manip_lighthouse_test.go`, `nebula_lighthouse_integration_test.go` | **not upstream** — re-verified vs v0.24.2: `AdjustDNS` still writes `dnsRecord+":"+port`. Offered upstream as [azukaar#639](https://github.com/azukaar/Cosmos-Server/pull/639) (fork PR #75, the same commit on both `master` and `unstable`) |

**Dead-key audit 2026-12-14** — every hex token in this file checked with `git cat-file -e`. Unresolved: `20261112`/`20261129`/`20261214` (dates inside branch names, never SHAs) and `355e3a88`/`66d79767` (the pre-v0.24.1 backup + rebase branch, deleted — now flagged in the refs table instead of silently dangling). Re-run after any rewrite:

```bash
git show HEAD:ASERACORP.md | grep -oE '\b[0-9a-f]{7,40}\b' | sort -u \
  | while read s; do git cat-file -e "$s^{commit}" 2>/dev/null || echo "UNRESOLVED: $s"; done
```

⚠️ **Never write a commit's own SHA into the commit that ships it** — the next amend re-keys it dead. That is exactly what happened to the `rebase/master-v0.24.2` refs row during this cycle; it names no SHA on purpose. Resolve it with `git rev-parse origin/rebase/master-v0.24.2`.

## Feature details + verification anchors

For each feature, the grep that proves it survived a rebase. All expected values verified against the current tree.

### F1 — CI (`ec3871a0`)
- `.github/workflows/build.yml` (216 lines): builds amd64+arm64, publishes GHCR images, GitHub Release `v${VERSION}` (from `package.json`), `.zip` packages. Downloads nebula v1.8.2 + restic v0.17.3, `upx -9`, needs `MAX_TOKEN` secret (MaxMind GeoLite2).
- `.github/workflows/upstream-sync.yml` (137 lines): hourly cron `17 * * * *` for `master` + `unstable`; ancestor check → merge on a `sync-upstream-*` branch → land via direct push (`GH_BOT_TOKEN`) else PR; dispatches `build.yml` after PR merges.
- ⚠️ The commit deletes upstream's release path: `.circleci/config.yml` (237 lines) and `docker.sh` (23 lines). Upstream keeps editing `.circleci/config.yml`, so a rebase always produces a **delete/modify conflict** — resolve by keeping our deletion (`git rm -q .circleci/config.yml docker.sh`).
- ⚠️ `build.yml` runs on **push to `master`/`unstable` only**, and it **publishes a release**. A PR shows **0 check-runs** — expected, and NOT a dead-Actions signal. Measured 2026-12-14: `master` carries `build.yml` + `upstream-sync.yml` and has **no `test.yml`**, so **no PR into `master` can ever get a check-run**; the PR gate (`test.yml`, fork PR #57) lives only on `unstable`, which conversely has no `upstream-sync.yml` — the two channels are asymmetric. Run the checklist locally for master-side PRs. On `unstable`, 0 check-runs *is* suspicious: prove it against a control PR that did get one.

### F2 — build flags (`43933f10`)
`build.sh`: `env GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" ...` ×4, then `upx -9 build/*` ×4.
`build-dev.sh`: `CGO_ENABLED=0 go build -ldflags "-linkmode 'external' -extldflags '-static'"`.
- ⚠️ `-linkmode external` **requires cgo**; with `CGO_ENABLED=0` Go errors `-linkmode requires external (cgo) linking, but cgo is not enabled`. Pre-existing on dev builds; `build.yml` uses `build.sh`, so CI is unaffected. Not fixed (out of scope) — if you fix it, drop `-linkmode/-extldflags`.
- anchors: `grep -c trimpath build.sh` = **4** · `grep -c 'upx -9 build/' build.sh` = **4**

### F3 — nebula binary naming (`3fdce7ee` code, `43933f10` scripts)
`binaryToRun()` → `"./nebula"`, `certBinaryToRun()` → `"./nebula-cert"`, no `runtime.GOARCH` branch (removes the `runtime` import usage). `build.sh` copies `nebula-arm64-cert nebula-cert nebula-arm64 nebula`; `build.yml` renames the downloaded arm64 pair into canonical names and keeps the per-arch split at *package* level.
- anchor: `grep -c nebula-arm src/constellation/nebula.go` = **0**
- When rebasing: if upstream re-adds arch-specific names, re-delete the two `if runtime.GOARCH ...` blocks.

### F4 — iptables conntrack (`3fdce7ee`)
In `populateIPTableMasquerade()`, third FORWARD rule:
`iptables -A FORWARD -i %s -o nebula1 -m conntrack --ctstate RELATED,ESTABLISHED ...`
- anchor: `grep -c -- '-m conntrack --ctstate' src/constellation/nebula.go` = **1**
- anchor: `grep -c -- '-m state --state' src/constellation/nebula.go` = **0**
- Upstream v0.24.0 line ~1076 still has the old form → **this fix must be re-applied every rebase** until upstream takes it. Exit nodes break on iptables 1.8+ without it.

### F5 — shm_size (`79d562a7` + `8aadca34`)
- `api_blueprint.go`: `ShmSize int64 \`json:"shm_size,omitempty"\`` in `ContainerCreateRequestContainer` (after `Isolation`), and `ShmSize: container.ShmSize` in `CreateService` (after `Isolation: conttype.Isolation(...)`).
- `export.go`: `ShmSize: detailedInfo.HostConfig.ShmSize` in `ExportContainer` (after `Isolation`).
- `docker-compose.jsx`: converts string `shm_size` (e.g. `"256m"`) to bytes on import via `parse()`. Coexists cleanly with upstream's newer `rootProtocol` state.
- ⚠️ `api-docs/*` **never** documented `shm_size` (adjacent `isolation`/`sysctls` are), so `go-sdk/client.gen.go`'s `ShmSize` fields (2 of them) are a **hand-patch**. `scripts/generate-api.sh` (run by the pre-commit hook) **overwrites** `client.gen.go` and will drop it.
  - anchors: `grep -c shm_size go-sdk/client.gen.go` = **2** · `grep -c shm_size api-docs/openapi.json` = **0**

### F8 — demo data (`3fdce7ee`)
`client/src/api/backup.demo.ts`: deletes the two sample file entries named `nebula-arm` / `nebula-arm-cert` (they no longer exist after F3) and re-indents the following entry. **Zero functional effect** — pure noise in the diff; safe to drop the hunk on a rebase (it keeps upstream's newer `repoStats`/`unlockRepository`/`subfolderRestoreSize` demo fns intact, which is the part that matters).
  - Proper fix (upstream-able): add the swagger annotation so codegen emits it, then the hand-patch disappears.

### F6 — OIDC issuer from request Host (`ae58aecb`)
`discoverEndpoint()` and the `openid.DefaultSession` issuer in `oauth2.go` both resolve via
`utils.FindRouteByReqHost(req.Host)` instead of `utils.GetMainConfig().HTTPConfig.Hostname`, so a host that serves Cosmos (incl. proxy routes) advertises an issuer matching what the client called. `oauth2_auth.go` loses its now-unused `hostname` block (7 lines). `oauth2.go` guards: `if route == nil && hostname != ...HTTPConfig.Hostname { error; return nil }`.
- anchors: `grep -c FindRouteByReqHost src/authorizationserver/oauth2_discover.go` = **1** · `.../oauth2.go` = **2** · `grep -c HTTPConfig.Hostname src/authorizationserver/oauth2_auth.go` = **0**
- **Rebase-critical dependency:** upstream rewrote `src/utils/middleware.go` (+81/−15) between v0.23.4 and v0.24.0. `FindRouteByReqHost` lives in `src/utils/utils.go` (line ~1403) and its signature `(hostname string) (string, *ProxyRouteConfig)` was byte-identical — **verify it on every rebase**: `grep -rn 'func FindRouteByReqHost' src/utils/`
- Tests: `oauth2_discover_test.go`, `oauth2_session_test.go` are **fork-only files** (new files, never conflict).

### F7 — update channel (`ae58aecb`)
`src/update.go`: `updateURL = "https://api.github.com/repos/aseracorp/cosmos-server/releases"` (was `azukaar`). Note the Pro branch (`api.cosmos-cloud.io/proupdates`) is untouched.
- anchor: `grep -c 'aseracorp/cosmos-server/releases' src/update.go` = **1**

### F9 — HTTP/2 handoff: **upstreamed, do not re-apply** (`65503abe` dropped 2026-12-14)

The fix (name `h2` on `TLSConfig` before any `Serve` can settle the server) is
**baseline code as of v0.24.2**, via [azukaar#638](https://github.com/azukaar/Cosmos-Server/pull/638)
= `cd912e72`. Proof it is identical, not merely similar:

```
git show backup/pre-rebase-master-20261214:src/proxy/handoff.go | sed 's|//.*||' | grep -v '^\s*$' > /tmp/a.go
git show v0.24.2:src/proxy/handoff.go      | sed 's|//.*||' | grep -v '^\s*$'   > /tmp/b.go
diff /tmp/a.go /tmp/b.go     # → empty: identical ignoring comments
```

Two divergences upstream introduced, both **accepted deliberately** — do not
"re-fix" them, they are upstream's file now:

- **Comment shortened.** Upstream collapsed the 8-line rationale to one line. Cosmetic.
- **Weaker test.** Fork asserted `slices.Contains(srv.TLSConfig.NextProtos, "h2")` right after `StartHTTPHandoff(srv, true)` — synchronous and race-free. Upstream ships `StartHTTPHandoff(srv, false)` + `time.Sleep(100ms)` instead. Upstream's version **passes here** (measured: `go test -run TestHandoff ./src/proxy/` green), so it is not broken, just timing-based and slower to react to a real regression.

**Rebase trap:** `--skip` is the only correct resolution of the handoff conflict.
Resolving it "by hand" in favour of either side risks silently re-adding the fork
version of the test file and re-introducing the fork/upstream drift.

- anchor: `grep -c startHTTP2 src/proxy/handoff.go` = **3** (from upstream; was **0** on v0.24.1)
- anchor: `git log --oneline v0.24.2..HEAD -- src/proxy/handoff.go` = **empty** (F9 must stay gone)

### F10 — negative traffic (`b081d694`, fork PR #62)

**Read this before claiming the fork is the only one clamping.** Upstream v0.24.1
**already** contains `if def.DecumulatePos && value < 0 { value = 0 }`
(`src/metrics/index.go:221`) — so `DecumulatePos` metrics were never negative on
master, and never were by the fork's doing alone either. What upstream does **not**
handle, and what `counterDelta` + `seenKeys` add:

| case | upstream v0.24.2 | fork (F10) |
|---|---|---|
| first sample ever | `lastInserted[key] != 0` → treated as "no baseline" | `seenKeys` → explicit, so a **legitimate counter value of 0** is distinguishable from "no sample yet" |
| counter goes backwards (veth/docker bridge/tailscale link disappears, NIC reload, container restart, agent re-register) | `Decumulate` → **negative delta, still summed**; `DecumulatePos` → clamped to 0 | returns 0 for **both**, and rebases the baseline to the new reading so the next interval measures from the reset point |

Live symptom that prompted it: `day_2026-11-18` showing **−1.4 TB** received and
hour buckets at −225 GB.

- files: `src/metrics/index.go`, `src/metrics/api.go`, `src/metrics/decumulate_test.go`, `src/metrics/store_test.go`
- anchor: `grep -c counterDelta src/metrics/index.go` = **3** · `grep -c seenKeys src/metrics/index.go` = **5** · upstream v0.24.2: both **0**
- **Upstream-able.** The `Decumulate` (not just `DecumulatePos`) negative-sum hole is still open upstream; no upstream PR exists for it yet (verified 2026-12-14 via search API).

### F11 — keep the hostname in `static_host_map` (`117ad303`, fork PR #75 / upstream #639)

`AdjustDNS` (upstream's own, added v0.19.0) resolves every name in
`static_host_map` **once** at tunnel start and writes the **IP** back
(`newIP = append(newIP, dnsRecord+":"+originalPort)`). Nebula ≥ v1.7.0 re-resolves
those hostnames itself on `static_map.cadence` (30s) and re-dials — Cosmos
destroying the name defeats that, so a lighthouse whose public IP moved stays
unreachable until Cosmos restarts. The fork adds **one line** in the non-IP branch
that appends the **name as well** (`newIP = append(newIP, destStr)`) and keeps the
existing DNS lookup + IP append. So the fork map holds **both** the hostname and
the IP first resolved: dial-by-name survives an address change via nebula's own
re-resolution, and the stale IP stays as a second (harmless, eventually-dead)
candidate. Do not describe this as "name instead of IP" — it is name **and** IP.

Re-verified vs v0.24.2: the IP-replacing line is **still there** → this hunk must be
re-applied every rebase until upstream takes
[#639](https://github.com/azukaar/Cosmos-Server/pull/639).

⚠️ `src/constellation/config-manip.go` is **not gofmt-clean upstream** — never run
`gofmt -w` on it, the diff will drown in reindentation.

- anchor: `grep -c 'Keep the name' src/constellation/config-manip.go` = **1** (fork) vs **0** (upstream v0.24.2) ← use this one
- anchor: `grep -c 'newIP = append(newIP, destStr)' src/constellation/config-manip.go` = **2** (fork) vs **1** (upstream) — the extra hit is the fork's line; **not** a clean 0/1 discriminator
- ⚠️ `grep -c 'dnsRecord+":"+originalPort'` = **1 on both** sides: the fork keeps the lookup, so that grep proves nothing. The earlier version of this file listed it as the fork/upstream discriminator. It was wrong.
- verified live on this mesh 2026-12-11 (see the `unstable` ledger): remote agent followed a moved lighthouse IP within 1s of a cadence tick, nothing restarted

## Rebase checklist

```bash
export PATH=/usr/simplify/tools/go/bin:$PATH     # go 1.27.3, matches go.mod
cp src/update.go src/launcher/update.go          # gitignored; build.sh does this
go build -o /tmp/b/cosmos src/*.go                                   # F2
env GOARCH=arm64 CGO_ENABLED=0 go build -o /tmp/b/arm64 src/*.go     # F2/F3
go build -o /tmp/b/launcher ./src/launcher/launcher.go ./src/launcher/update.go
go test ./src/...                       # F6 tests, must be 10/10 ok
cd go-sdk && go build ./... && cd ..    # F5 hand-patch compiles
npm install && npm run client-build     # F5 client side
# 2026-12-14 note (v0.24.2): `go test -count=1 ./src/...` = **10/10 ok**;
# `go build src/*.go` amd64 + `GOARCH=arm64 CGO_ENABLED=0`, launcher, `go-sdk`
# all exit 0; `npm run client-build` passes (vite 4.5.9, ~32s).
# The real verdict is the net-diff equality check, not the build:
#   git diff --numstat <old-tag> backup/pre-rebase-master-<date> | sort > /tmp/old.txt
#   git diff --numstat <new-tag> HEAD                            | sort > /tmp/new.txt
#   diff /tmp/old.txt /tmp/new.txt   # only upstreamed-then-dropped rows may differ
# then every anchor above
```

**Known failures that are NOT regressions** (identical on clean `upstream/master`):
- `go build ./...` → `src/launcher/launcher.go: undefined: GetLatestVersion` (the gitignored `update.go` copy step, see above).
- `go vet ./src/utils/...` → 3 struct-tag warnings in `src/utils/types.go` (265, 269, 597).
- `scripts/pre-commit` (upstream's own, installed by `scripts/install-hooks.sh`) blocks **every** commit on v0.24.0: its regex `isPro\s*:\s*false` rejects upstream's own stub `isPro: ()=> false,`. Fix: `isPro\s*:\s*(\(\)\s*=>\s*)?false`. Workaround for rebasing: `git commit --no-verify` (or `git config core.hooksPath /tmp/nohooks`, then **unset it** — it lives in the shared `.git/config` and silently disables the safety gate for the main clone too).

## History — why a plain rebase fails

Upstream **force-pushed a squashed history**: `upstream/master` is only 42 commits, and our old master sits on upstream's *pre-squash* commits (`merge-base 69c53038` = v0.23.4). So `upstream/master..old-master` = **145 commits**, of which **102 are ghosts** — authored by Yann Stepienik (`azukaar@gmail.com`), i.e. upstream's own discarded history. Only **24 non-merge commits are ours** (+1 merge commit `cc01138a`). A 145-commit `cherry-pick` dies on commit 1 with add/add conflicts across all of `src/`.

**Rule (the applicable half):** never merge upstream into a linear fork history, never cherry-pick **pre-squash** ghosts. Rebuilding from the net diff is only required when the merge-base has drifted off a tag — while the merge-base *is* the previous release tag, a plain `git rebase --onto <new-tag> <old-tag>` is correct, and that has been the case for both cycles since 2026-11-29 (`v0.24.0`→`v0.24.1`: zero conflicts; `v0.24.1`→`v0.24.2`: one conflict, resolved by dropping the upstreamed commit).

| ref | what |
|---|---|
| `upstream/master` = `v0.24.2` = `5c56c13a` | **current baseline** (968 first-parent / 1017 total). Previous: `v0.24.1` = `75f3622a` (965 / 1014) — the old cell said "44 commits", which was never true of either count |
| `rebase/master-v0.24.1` | master rebased onto v0.24.1 (10 commits / 25 files) → **PR #64** |
| `backup/pre-rebase-master-20261129` | `master` before the v0.24.1 rebase (v0.24.0 baseline) — **branch deleted, SHA does not resolve**; that net diff is gone, only the resulting tree survives |
| `backup/pre-rebase-master-20261112` | master before the v0.24.0 rebase (`3011b41e`) — source of that net diff |
| PR #51 | `rebase/master-v0.24.0` → master (previous cycle) |
| `rebase/master-v0.24.2` | master rebased onto v0.24.2 — **12 commits / 29 files**, `65503abe` dropped → **PR #90** (review record; lands by force-push, which publishes a release). **No SHA here on purpose:** this row ships inside the ledger commit, so any SHA naming it re-keys itself dead on the next amend — resolve it as `git rev-parse origin/rebase/master-v0.24.2` |
| `backup/pre-rebase-master-20261214` = `0cd813cc` | `master` before this rebase (v0.24.1 baseline, 10 commits) — source of this cycle's net diff |
| PR #64 | `rebase/master-v0.24.1` → master. **Landed directly on `master` by force-push 2026-11-29**; PR closed unmerged (a fork-internal rebase cannot merge into the branch it rewrites) |
| tags `v0.23.4`, `v0.23.1`, `v0.23.0-unstable013`, `v0.22.35` | fall off master (upstream squash); reachable only via the backup branch |

The 25 old fork commits (`a9a7099b`, `48afe423`, `f337db0f`, `e7e5fa81`, `e183377b`, `ef626eae`, `fa06e09f`, `3519a679`, `4d3284ff`, `703c5e3d`, `a6f1295f`, `7041daa8`, `e7455e39`, `f78707c6`, `cb2a88a4`, `7f353d9f`, `81aeb33f`, `529b26d2`, `af638a53`, `bbb0e50a`, `c25c12a0`, `8a26d051`, `cc01138a`, `14536ac4`, `3011b41e`) are superseded by the 6 commits in the table.

*Update this file in the same PR/commit as every rebase — the ledger is only useful if it stays true.*

**Pushing to `master` publishes a release.** `build.yml` triggers on `push: [master, unstable]` and has **no `concurrency` group**, so two pushes in a row run in parallel and both touch the release. The release step uses `ncipollo/release-action` with `allowUpdates: true` + `tag: v${VERSION}` (from `package.json`), so a second push of the same version **overwrites** the existing release/tag instead of failing. Docs-only commits (like this one) should carry `[skip ci]` to avoid republishing.
