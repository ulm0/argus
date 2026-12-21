# CLAUDE.md

## This project

Argus turns a Raspberry Pi (Zero 2 W first) into the USB drive a Tesla records TeslaCam to, and serves a web UI the
owner opens from a phone, over home Wi-Fi or the Pi's own offline access point. One Go binary does both: it drives the
USB mass storage gadget, the disk images, Samba, Wi-Fi/AP and Bluetooth, and embeds the Next.js UI.

| Path | What |
|---|---|
| `cmd/argus/` | Entrypoint and CLI (`run`, `setup`, `generate`, `upgrade`, `remove`, …) |
| `internal/api/` | HTTP router, handlers, middleware (session auth, anti-DNS-rebinding) |
| `internal/services/` | Features: video, chime, lightshow, music, archive, cleanup, telegram, webhook, wifi, ap, mode… |
| `internal/system/` | The OS: USB gadget (configfs), loop/mount, samba, wifi, ap (hostapd/dnsmasq), bluetooth, watchdog |
| `internal/config/` | `config.yaml` schema and defaults (`config.yaml` at the root is the annotated reference) |
| `web/` | Next.js static export, embedded in the binary (read `web/AGENTS.md` first: this Next.js differs from training data) |
| `internal/platform/` | Raspberry Pi OS (systemd, NetworkManager) vs the LinuxKit image (`ARGUS_PLATFORM=linuxkit`) |
| `deploy/zero2w/` | The LinuxKit image for the Zero 2 W; `kernel/` builds its kernel (`.github/workflows/kernel.yml`) |

Commands:

```sh
go vet ./... && go test -race ./...   # what CI runs on every PR (.github/workflows/ci.yml)
cd web && pnpm install --frozen-lockfile && pnpm build
make all                              # web export + arm64 binary in bin/
```

Where decisions live: `PRODUCT.md` (who it is for, tone), `DESIGN.md` (the UI's design system; UI work goes through
the Impeccable skill), `README.md` (user-facing behavior and config), `docs/linuxkit-image.md` (the image's plan and
phases).

Standing rules:

- No GitHub Actions workflow without a clear purpose; prefer a job in an existing workflow.
- Hardware paths cannot be tested here: say what was not run on a Pi.
- On the LinuxKit image, everything that can be is Go in Argus: no shell scripts or wrappers in the image (no restart
  or wait loops, no onboot scripts). Argus runs and supervises its helper daemons; only what Go cannot do (e2fsck,
  resize2fs, the daemons' own binaries) is an exec.
- The sample credentials in the config template (web, Samba, AP) must never be what a new install uses.

## Working guidelines

Behavioral guidelines to reduce common LLM coding mistakes.

**Tradeoff:** These guidelines bias toward caution over speed. For trivial tasks, use judgment.

### 1. Think Before Coding

**Don't assume. Don't hide confusion. Surface tradeoffs.**

Before implementing:
- State your assumptions explicitly. If uncertain, ask.
- If multiple interpretations exist, present them - don't pick silently.
- If a simpler approach exists, say so. Push back when warranted.
- If something is unclear, stop. Name what's confusing. Ask.

### 2. Simplicity First

**Minimum code that solves the problem. Nothing speculative.**

- No features beyond what was asked.
- No abstractions for single-use code.
- No "flexibility" or "configurability" that wasn't requested.
- No error handling for impossible scenarios.
- If you write 200 lines and it could be 50, rewrite it.

Ask yourself: "Would a senior engineer say this is overcomplicated?" If yes, simplify.

### 3. Surgical Changes

**Touch only what you must. Clean up only your own mess.**

When editing existing code:
- Don't "improve" adjacent code, comments, or formatting.
- Don't refactor things that aren't broken.
- Match existing style, even if you'd do it differently.
- If you notice unrelated dead code, mention it - don't delete it.

When your changes create orphans:
- Remove imports/variables/functions that YOUR changes made unused.
- Don't remove pre-existing dead code unless asked.

The test: Every changed line should trace directly to the user's request.

### 4. Goal-Driven Execution

**Define success criteria. Loop until verified.**

Transform tasks into verifiable goals:
- "Add validation" → "Write tests for invalid inputs, then make them pass"
- "Fix the bug" → "Write a test that reproduces it, then make it pass"
- "Refactor X" → "Ensure tests pass before and after"

For multi-step tasks, state a brief plan:
```
1. [Step] → verify: [check]
2. [Step] → verify: [check]
3. [Step] → verify: [check]
```

Strong success criteria let you loop independently. Weak criteria ("make it work") require constant clarification.

---

**These guidelines are working if:** fewer unnecessary changes in diffs, fewer rewrites due to overcomplication, and clarifying questions come before implementation rather than after mistakes.