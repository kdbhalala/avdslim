---
name: avdslim
description: Optimize, diagnose, launch, and restore Android emulators with avdslim. Use when reducing Android emulator host RAM or CPU, tuning an AVD, creating or restoring a golden snapshot, integrating with Android Studio or VS Code, or changing avdslim itself.
---

# avdslim

Use avdslim for Android Virtual Device (AVD) memory, CPU, snapshot, and host integration tasks. Prefer the CLI's read-only audit before changing emulator or host state.

## Start with this workflow

1. Run `avdslim doctor` and report relevant findings. It is read-only.
2. Resolve the requested outcome using the smallest reversible command.
3. Verify the running emulator with `avdslim list` or `avdslim measure`.
4. On guest-mutating work, preserve the reversal path and run `avdslim off` when the user is finished or when undoing changes.

If `avdslim` is not installed or is not on `PATH`, prefer the official installation documented in this repository. Do not download or execute unofficial binaries.

## Choose the operation

| User goal | Use |
| --- | --- |
| Audit RAM/GPU/AVD environment | `avdslim doctor` |
| Tune one AVD to 1536 MB, host GPU, and 2 vCPUs | `avdslim tune-avd <avd>` |
| Create a recommended Google APIs 4 KB AVD | `avdslim create <name>` |
| Launch slimmed and tuned | `avdslim start <avd>` |
| Launch without snapshot loading | `avdslim start <avd> --cold` |
| Improve CPU further at the cost of 30 FPS rendering | `avdslim start <avd> --low-cpu` |
| Apply guest package/cache optimizations live | `avdslim on <avd>` |
| Undo recorded guest changes | `avdslim off <avd>` |
| Create a clean immutable golden snapshot | `avdslim bake <avd>` |
| Preserve the current live emulator state in the snapshot | `avdslim snapshot <avd>` |
| Remove the golden snapshot | `avdslim unbake <avd>` |
| Auto-slim newly launched emulators | `avdslim watch` |
| Integrate Android Studio launches on macOS/Linux | `avdslim install-shim` |
| Remove the Android Studio shim | `avdslim uninstall-shim` |
| Measure running host memory | `avdslim measure` |
| Repair a package/state mismatch | `avdslim repair <avd>` |

Use AVD names or indexes when the CLI needs a target. Ask the user before destructive snapshot or shim operations only when the exact target or intended preservation is ambiguous.

## Safe defaults

- Treat `doctor`, `list`, and `measure` as non-mutating probes.
- Use Google APIs 4 KB system images. Avoid Google Play and 16 KB page-size images.
- Keep FCM/GMS, Google Sign-In, WebView, network sockets, and local development runtimes available.
- Preserve the one-time `config.ini.bak` and golden snapshot until a replacement succeeds.
- Preserve recorded package and setting state. `off` restores avdslim's journal; it does not reset unrelated user changes.
- Launches use `-no-snapshot-save` with the golden snapshot; never save over `avdslim_clean` during an ordinary dev session.
- Never disable packages outside the project's bloat allowlist.
- Do not add dependencies to the Go CLI.

## Integration behavior

- Android Studio: use `install-shim` on macOS/Linux. Windows is not supported because Studio invokes `emulator.exe` directly.
- VS Code/Flutter: run `avdslim start <avd>`, then run the app, or configure a custom emulator that invokes `avdslim`.
- SDK updates can replace or invalidate the shim and golden snapshot. Re-run `doctor`, `install-shim`, or `bake` as findings indicate.
- Before a live session ends, explain whether guest changes, host configuration, and a golden snapshot are persistent.

## Troubleshooting

- QEMU PID or memory is missing: check `lsof`, `ps`, and `/proc`; preserve PID filtering that excludes avdslim, crashpad, and netsimd.
- 16 KB AVD ignores low RAM: switch to a Google APIs 4 KB image.
- Google Play guest: `adb root` and Play updater trimming may be unavailable.
- Stale heavy Quick Boot state: run `tune-avd` or `start --cold`, and re-bake if necessary.
- Broken Studio shim: restore the SDK binary with `avdslim uninstall-shim`; the original is stored at `emulator.real`.
- Black screen or framework boot failure: run `avdslim repair`, then re-run `doctor`.
- Interrupted guest mutation: re-run `off` after any reported adb failure.

## When modifying avdslim source

Read, in order:

1. `AGENTS.md`
2. `rules/architecture.md`
3. `rules/testing-qa.md`
4. `context/data-model.md`
5. `context/runbook.md`
6. `rules/memory-discipline.md`

Preserve these invariants:

- The module remains `github.com/kdbhalala/avdslim`; there are no Go dependencies.
- Entry point logic stays in `cmd/avdslim/main.go` and domain logic stays in `internal/`.
- Package and guest setting mutations remain exact inverses: `Slim` records originals and `Restore` uses the journal.
- Add guest settings through `internal/adb`'s tweaks table, not raw settings calls.
- QEMU PID detection excludes avdslim itself and helper processes.
- Golden boots use `-snapshot avdslim_clean -no-snapshot-save`.
- `tune-avd` preserves `config.ini.bak` and purges stale runtime snapshot state.
- Keep `hw.cpu.ncore = 2`, `background_process_limit = 4`, and `max_cached_processes = 4` unless a measured requirement changes the project invariant.
- Keep every command's `❌` path exiting with status 1.

### Verification

Run the smallest relevant checks, then the project standard:

```bash
gofmt -l .
go vet ./...
go test ./...
go build ./...
```

For device-mutating code, also run against a real emulator:

```bash
avdslim doctor
avdslim on
avdslim off
avdslim measure
```

State which live-emulator checks were possible in the result. Fake adb tests prove command behavior only; they do not prove that every Android image accepts the mutation.
