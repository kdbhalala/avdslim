package shim

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/kdbhalala/avdslim/internal/config"
)

const shimHeader = "# avdslim emulator shim"

func GetEmulatorBinaryPaths() (emuPath, realPath string, err error) {
	sdkDir := config.GetAndroidSdkDir()
	if sdkDir == "" {
		return "", "", fmt.Errorf("android SDK directory not found ($ANDROID_HOME or default SDK path)")
	}

	emuDir := filepath.Join(sdkDir, "emulator")
	binaryName := "emulator"
	realName := "emulator.real"
	if runtime.GOOS == "windows" {
		binaryName = "emulator.exe"
		realName = "emulator.real.exe"
	}

	emuPath = filepath.Join(emuDir, binaryName)
	realPath = filepath.Join(emuDir, realName)

	if _, err := os.Stat(emuDir); os.IsNotExist(err) {
		return "", "", fmt.Errorf("emulator directory %s does not exist", emuDir)
	}
	return emuPath, realPath, nil
}

func IsShimInstalled() (bool, error) {
	emuPath, realPath, err := GetEmulatorBinaryPaths()
	if err != nil {
		return false, err
	}

	if _, err := os.Stat(realPath); err == nil {
		return hasShimHeader(emuPath), nil
	}
	return false, nil
}

// IsShimOverwritten reports whether an emulator update replaced the shim:
// emulator.real is still there but emulator is no longer our wrapper.
func IsShimOverwritten() bool {
	emuPath, realPath, err := GetEmulatorBinaryPaths()
	if err != nil {
		return false
	}
	if _, err := os.Stat(realPath); err != nil {
		return false
	}
	if _, err := os.Stat(emuPath); err != nil {
		return false
	}
	return !isShimOrFragment(emuPath)
}

const BrokenShimWarning = "The avdslim shim is broken, so Android Studio cannot start the emulator. Run: avdslim install-shim"

// IsShimBroken reports a surviving original emulator and a headerless shim fragment.
func IsShimBroken() bool {
	emuPath, realPath, err := GetEmulatorBinaryPaths()
	if err != nil {
		return false
	}
	if _, err := os.Stat(realPath); err != nil {
		return false
	}
	return isShimOrFragment(emuPath) && !hasShimHeader(emuPath)
}

// With emulator.real present, an empty file or a script can be the remains
// of an interrupted refresh. Only a new binary should replace emulator.real.
func isShimOrFragment(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var prefix [2]byte
	_, err = io.ReadFull(f, prefix[:])
	if err != nil {
		return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
	}
	return string(prefix[:]) == "#!" || hasShimHeader(path)
}

// IsShimOutdated reports whether an installed shim predates the defaults file
// (avdslim <= 1.0.5) or the avdslim.* feature markers (avdslim <= 1.0.12), so it
// ignores --ram or `avdslim enable audio|camera` until reinstalled. With
// ANDROID_AVD_HOME set, shims from <= 1.0.13 also look for AVDs in the wrong place.
func IsShimOutdated() bool {
	emuPath, _, err := GetEmulatorBinaryPaths()
	if err != nil || !hasShimHeader(emuPath) {
		return false
	}
	data, err := os.ReadFile(emuPath) // our script, small
	if err != nil {
		return false
	}
	script := string(data)
	return !strings.Contains(script, "DEFAULTS_FILE=") || !strings.Contains(script, "avdslim_flag") ||
		!strings.Contains(script, `ln "$backup" "$CFG.bak"`) ||
		!strings.Contains(script, "avd_dir") || !strings.Contains(script, "fastboot.forceColdBoot") ||
		(os.Getenv("ANDROID_AVD_HOME") != "" && !strings.Contains(script, "ANDROID_AVD_HOME"))
}

// RefreshIfOutdated rewrites an installed but outdated shim script with the
// current one, keeping its --ram. It only touches our script, never
// emulator.real, so it is safe to run after every avdslim upgrade.
func RefreshIfOutdated() (bool, error) {
	if installed, _ := IsShimInstalled(); !installed || !IsShimOutdated() {
		return false, nil
	}
	emuPath, realPath, err := GetEmulatorBinaryPaths()
	if err != nil {
		return false, err
	}
	data, err := os.ReadFile(emuPath)
	if err != nil {
		return false, err
	}
	ram := 1536
	if m := regexp.MustCompile(`(?m)^RAM=(\d+)`).FindSubmatch(data); m != nil {
		ram, _ = strconv.Atoi(string(m[1]))
	} else if m := regexp.MustCompile(`"-memory" "?(\d+)`).FindSubmatch(data); m != nil {
		ram, _ = strconv.Atoi(string(m[1])) // <= 1.0.5 shims baked it into the args
	}
	if err := writeShimScript(emuPath, realPath, ram); err != nil {
		return false, err
	}
	return true, nil
}

// hasShimHeader checks only the first bytes; the real emulator binary is large.
func hasShimHeader(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 256)
	n, _ := f.Read(buf)
	return strings.Contains(string(buf[:n]), shimHeader)
}

func InstallShim(defaultRam int) error {
	if runtime.GOOS == "windows" {
		return fmt.Errorf("install-shim is not supported on Windows: Android Studio runs emulator.exe directly, " +
			"so a script wrapper cannot replace it. Use `avdslim start` and `avdslim tune-avd` instead")
	}

	emuPath, realPath, err := GetEmulatorBinaryPaths()
	if err != nil {
		return err
	}

	if defaultRam <= 0 {
		defaultRam = 1536
	}

	// Preserve the original even when an interrupted refresh lost the header.
	if _, err := os.Stat(realPath); err == nil && isShimOrFragment(emuPath) {
		return writeShimScript(emuPath, realPath, defaultRam)
	}

	// Verify original emulator exists
	if _, err := os.Stat(emuPath); os.IsNotExist(err) {
		return fmt.Errorf("emulator binary not found at %s", emuPath)
	}

	if hasShimHeader(emuPath) {
		return writeShimScript(emuPath, realPath, defaultRam)
	}

	// Move original emulator to emulator.real
	if err := os.Rename(emuPath, realPath); err != nil {
		return fmt.Errorf("failed to backup original emulator: %w", err)
	}

	// Write shim script
	if err := writeShimScript(emuPath, realPath, defaultRam); err != nil {
		// Rollback
		_ = os.Rename(realPath, emuPath)
		return fmt.Errorf("failed to install shim: %w", err)
	}

	return nil
}

func UninstallShim() error {
	emuPath, realPath, err := GetEmulatorBinaryPaths()
	if err != nil {
		return err
	}

	if _, err := os.Stat(realPath); os.IsNotExist(err) {
		return fmt.Errorf("shim is not installed (original %s not found)", realPath)
	}

	// An SDK update replaced the shim: emulator is already the new stock
	// binary and emulator.real is the old one. Swapping would downgrade.
	if IsShimOverwritten() {
		return fmt.Errorf("an emulator update already replaced the shim, so %s is stock and newer than %s; "+
			"nothing to restore. %s is a leftover copy of the old emulator you can delete", emuPath, realPath, realPath)
	}

	// Rename over the shim in one step, so a failure never leaves no emulator.
	if err := os.Rename(realPath, emuPath); err != nil {
		return fmt.Errorf("failed to restore original emulator: %w", err)
	}

	return nil
}

func writeShimScript(emuPath, realPath string, defaultRam int) error {
	// ponytail: --ram in the defaults file wins at launch, so changing it needs no reinstall.
	script := fmt.Sprintf(`#!/bin/bash
%s — transparently injects low-memory flags
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REAL_EMU="$DIR/emulator.real"

if [ ! -f "$REAL_EMU" ]; then
    echo "❌ [avdslim] Error: Real emulator binary not found at $REAL_EMU" >&2
    exit 1
fi

HAS_MEM=0
HAS_LOWRAM=0
NO_LOWRAM=0
NO_SLIM=0
HEADLESS=0
HAS_SNAP=0
AVD_NAME=""

DEFAULTS_FILE=%s
RAM=%d
if [ -f "$DEFAULTS_FILE" ]; then
    FILE_RAM=$(sed 's/#.*//' "$DEFAULTS_FILE" | grep -oE -- '--ram=[0-9]+' | tail -n 1 | cut -d= -f2)
    if [ -n "$FILE_RAM" ]; then RAM="$FILE_RAM"; fi
fi

PREV=""
for arg in "$@"; do
    if [ "$arg" = "-memory" ]; then HAS_MEM=1; fi
    if [ "$arg" = "-lowram" ]; then HAS_LOWRAM=1; fi
    if [ "$arg" = "--no-lowram" ] || [ "$arg" = "-no-lowram" ]; then NO_LOWRAM=1; fi
    if [ "$arg" = "--no-slim" ] || [ "$arg" = "-no-slim" ]; then NO_SLIM=1; fi
    if [ "$arg" = "--headless" ] || [ "$arg" = "-no-window" ]; then HEADLESS=1; fi
    if [ "$arg" = "-snapshot" ] || [ "$arg" = "-no-snapshot" ] || [ "$arg" = "-no-snapshot-load" ] || [ "$arg" = "--cold" ]; then HAS_SNAP=1; fi
    if [ "$PREV" = "-avd" ]; then AVD_NAME="$arg"; fi
    PREV="$arg"
done

# avdslim_flag reads an avdslim.* marker from the AVD's config.ini; "yes" means
# the user re-enabled that feature with `+"`avdslim enable <feature>`"+`.
# The AVD home and folder resolve as config.GetAvdBaseDir and config.iniAvdDir do.
AVD_HOME=""
for c in "${ANDROID_AVD_HOME:-}" "${ANDROID_SDK_HOME:+$ANDROID_SDK_HOME/avd}" "${ANDROID_USER_HOME:+$ANDROID_USER_HOME/avd}"; do
    if [ -n "$c" ] && [ -d "$c" ]; then AVD_HOME="$c"; break; fi
done
if [ -z "$AVD_HOME" ]; then AVD_HOME="$HOME/.android/avd"; fi

# avd_dir prints the folder of AVD $1: its .ini's path=, else path.rel= (relative
# to the AVD home's parent), else <home>/<name>.avd.
avd_dir() {
    ini="$AVD_HOME/$1.ini"
    p=""
    rel=""
    if [ -f "$ini" ]; then
        p=$(sed -n 's/^[[:space:]]*path[[:space:]]*=[[:space:]]*//p' "$ini" | tr -d '\r' | sed 's/[[:space:]]*$//' | tail -n 1)
        rel=$(sed -n 's/^[[:space:]]*path\.rel[[:space:]]*=[[:space:]]*//p' "$ini" | tr -d '\r' | sed 's/[[:space:]]*$//' | tail -n 1)
    fi
    if [ -n "$p" ]; then
        case "$p" in
            "~/"*) echo "$HOME/${p#??}" ;;
            *) echo "$p" ;;
        esac
    elif [ -n "$rel" ]; then
        echo "$(dirname "$AVD_HOME")/$rel"
    else
        echo "$AVD_HOME/$1.avd"
    fi
}

AVD_DIR=""
if [ -n "$AVD_NAME" ]; then AVD_DIR=$(avd_dir "$AVD_NAME"); fi
CFG="$AVD_DIR/config.ini"
avdslim_flag() {
    [ -n "$AVD_NAME" ] && [ -f "$CFG" ] || return 0
    sed -n "s/^[[:space:]]*$1[[:space:]]*=[[:space:]]*//p" "$CFG" | tr -d ' \r' | tail -n 1
}

EXTRA=()
if [ "$NO_SLIM" -ne 1 ]; then
    if [ "$HAS_MEM" -eq 0 ]; then
        EXTRA+=("-memory" "$RAM")
    fi
    if [ "$HAS_LOWRAM" -eq 0 ] && [ "$NO_LOWRAM" -eq 0 ]; then
        EXTRA+=("-lowram")
    fi
    if [ "$HEADLESS" -eq 1 ]; then
        EXTRA+=("-no-window")
    fi
    if [ "$HAS_SNAP" -eq 0 ] && [ -n "$AVD_NAME" ]; then
        SNAP_DIR="$AVD_DIR/snapshots/avdslim_clean"
        if [ -d "$SNAP_DIR" ]; then
            # Older tunes force -no-snapshot even with an explicit -snapshot.
            if [ "$(avdslim_flag 'fastboot[.]forceColdBoot')" = "yes" ]; then
                if [ -L "$CFG.bak" ]; then exit 1; fi
                if [ ! -f "$CFG.bak" ]; then
                    [ ! -e "$CFG.bak" ] || exit 1
                    backup=$(mktemp "$CFG.bak.XXXXXX") || exit 1
                    if ! cp -p "$CFG" "$backup"; then
                        rm -f "$backup"
                        exit 1
                    fi
                    # Another launch may have linked its complete backup first.
                    if ! ln "$backup" "$CFG.bak" 2>/dev/null; then
                        # Fall back on filesystems without hard links.
                        if [ ! -e "$CFG.bak" ] && [ ! -L "$CFG.bak" ]; then
                            mv -n "$backup" "$CFG.bak" || { rm -f "$backup"; exit 1; }
                        fi
                        if [ ! -f "$CFG.bak" ] || [ -L "$CFG.bak" ]; then
                            rm -f "$backup"
                            exit 1
                        fi
                    fi
                    rm -f "$backup"
                fi
                tmp=$(mktemp "$CFG.XXXXXX") || exit 1
                if ! sed 's/^[[:space:]]*fastboot[.]forceColdBoot[[:space:]]*=[[:space:]]*yes[[:space:]]*$/fastboot.forceColdBoot=no/' "$CFG" > "$tmp" || ! mv "$tmp" "$CFG"; then
                    rm -f "$tmp"
                    exit 1
                fi
                echo "Warning: changed fastboot.forceColdBoot to no so the emulator can load the Golden Snapshot." >&2
            fi
            EXTRA+=("-snapshot" "avdslim_clean" "-no-snapshot-save")
        fi
    fi
    if [ "$(avdslim_flag avdslim.audio)" != "yes" ]; then
        EXTRA+=("-no-audio")
    fi
    if [ "$(avdslim_flag avdslim.camera)" != "yes" ]; then
        EXTRA+=("-camera-back" "none" "-camera-front" "none")
    fi
fi

exec "$REAL_EMU" "${EXTRA[@]}" "$@"
`, shimHeader, shellQuote(config.DefaultsFilePath()), defaultRam)

	tmp, err := os.CreateTemp(filepath.Dir(emuPath), "emulator.*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.WriteString(script); err == nil {
		err = tmp.Chmod(0755)
	}
	if closeErr := tmp.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), emuPath)
}

// shellQuote single-quotes s for bash.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
