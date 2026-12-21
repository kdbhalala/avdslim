package shim

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeSdk points ANDROID_HOME and HOME at temp dirs holding an SDK whose
// emulator binary contains content, and returns the emulator dir.
func fakeSdk(t *testing.T, content string) string {
	if runtime.GOOS == "windows" {
		t.Skip("the shim is not supported on Windows")
	}
	sdk := t.TempDir()
	t.Setenv("ANDROID_HOME", sdk)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("ANDROID_AVD_HOME", "")
	t.Setenv("ANDROID_SDK_HOME", "")
	t.Setenv("ANDROID_USER_HOME", "")
	dir := filepath.Join(sdk, "emulator")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "emulator"), content)
	return dir
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0755); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		return "<missing>"
	}
	return string(b)
}

func TestInstallUninstallRoundTrip(t *testing.T) {
	dir := fakeSdk(t, "REAL-EMULATOR-v1")
	emu, real := filepath.Join(dir, "emulator"), filepath.Join(dir, "emulator.real")

	if err := InstallShim(1536); err != nil {
		t.Fatal(err)
	}
	if !hasShimHeader(emu) || readFile(t, real) != "REAL-EMULATOR-v1" {
		t.Fatal("install did not move the real binary aside and write the shim")
	}
	// Reinstalling (e.g. new --ram) must not touch the real binary.
	if err := InstallShim(2048); err != nil {
		t.Fatal(err)
	}
	if readFile(t, real) != "REAL-EMULATOR-v1" {
		t.Fatal("reinstall changed emulator.real")
	}

	if err := UninstallShim(); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, emu); got != "REAL-EMULATOR-v1" {
		t.Errorf("after uninstall emulator = %q, want the original", got)
	}
	if _, err := os.Stat(real); err == nil {
		t.Error("emulator.real left behind")
	}
}

// After an SDK update overwrote the shim, emulator is the new real binary and
// emulator.real the old one. Uninstall must not swap the old one back in.
func TestUninstallAfterSDKUpdateKeepsNewEmulator(t *testing.T) {
	dir := fakeSdk(t, "REAL-EMULATOR-v1")
	emu := filepath.Join(dir, "emulator")
	if err := InstallShim(1536); err != nil {
		t.Fatal(err)
	}
	writeFile(t, emu, "REAL-EMULATOR-v2") // the SDK update
	if !IsShimOverwritten() {
		t.Fatal("IsShimOverwritten = false after the update")
	}

	if err := UninstallShim(); err == nil {
		t.Error("uninstall succeeded; want a refusal explaining the SDK update")
	}
	if got := readFile(t, emu); got != "REAL-EMULATOR-v2" {
		t.Errorf("emulator = %q, want the updated v2 binary kept", got)
	}
}

func TestReinstallAfterSDKUpdateWrapsNewEmulator(t *testing.T) {
	dir := fakeSdk(t, "REAL-EMULATOR-v1")
	emu, real := filepath.Join(dir, "emulator"), filepath.Join(dir, "emulator.real")
	if err := InstallShim(1536); err != nil {
		t.Fatal(err)
	}
	writeFile(t, emu, "REAL-EMULATOR-v2")

	if err := InstallShim(1536); err != nil {
		t.Fatal(err)
	}
	if !hasShimHeader(emu) || readFile(t, real) != "REAL-EMULATOR-v2" {
		t.Errorf("reinstall should wrap v2; emulator.real = %q", readFile(t, real))
	}
}

func TestIsShimOutdated(t *testing.T) {
	dir := fakeSdk(t, "REAL-EMULATOR-v1")
	if err := InstallShim(1536); err != nil {
		t.Fatal(err)
	}
	if IsShimOutdated() {
		t.Fatal("fresh shim reported outdated")
	}
	// A 1.0.13 shim: has the defaults file and markers, but hard-codes $HOME/.android/avd.
	emu := filepath.Join(dir, "emulator")
	current := readFile(t, emu)
	writeFile(t, emu, strings.ReplaceAll(current, `ln "$backup"`, `mv "$backup"`))
	if !IsShimOutdated() {
		t.Error("shim without hard-link backup reported current")
	}
	writeFile(t, emu, strings.ReplaceAll(current, "fastboot.forceColdBoot", "obsolete"))
	if !IsShimOutdated() {
		t.Error("shim without snapshot repair reported current")
	}
	writeFile(t, emu, strings.ReplaceAll(current, "ANDROID_AVD_HOME", "UNUSED"))
	if IsShimOutdated() {
		t.Error("flagged without ANDROID_AVD_HOME set, where the old shim works")
	}
	t.Setenv("ANDROID_AVD_HOME", t.TempDir())
	if !IsShimOutdated() {
		t.Error("not flagged although it ignores ANDROID_AVD_HOME")
	}
}

// After an avdslim upgrade, an outdated shim is rewritten in place: same
// --ram, same emulator.real, current script.
func TestRefreshOutdatedShim(t *testing.T) {
	dir := fakeSdk(t, "REAL-EMULATOR-v1")
	emu, real := filepath.Join(dir, "emulator"), filepath.Join(dir, "emulator.real")
	if err := InstallShim(2048); err != nil {
		t.Fatal(err)
	}
	// Turn it into a pre-1.0.13 shim (no feature markers).
	writeFile(t, emu, strings.ReplaceAll(readFile(t, emu), "avdslim_flag", "old_flag"))
	if !IsShimOutdated() {
		t.Fatal("setup: shim should be outdated")
	}

	refreshed, err := RefreshIfOutdated()
	if err != nil || !refreshed {
		t.Fatalf("RefreshIfOutdated = %v, %v; want true, nil", refreshed, err)
	}
	if IsShimOutdated() {
		t.Error("still outdated after refresh")
	}
	if !strings.Contains(readFile(t, emu), "RAM=2048") {
		t.Error("--ram 2048 from the old shim was not kept")
	}
	if readFile(t, real) != "REAL-EMULATOR-v1" {
		t.Error("emulator.real changed")
	}

	if refreshed, _ := RefreshIfOutdated(); refreshed {
		t.Error("refreshed a current shim again")
	}
}

func TestRefreshLeavesNoShimAlone(t *testing.T) {
	dir := fakeSdk(t, "REAL-EMULATOR-v1")
	if refreshed, err := RefreshIfOutdated(); refreshed || err != nil {
		t.Fatalf("RefreshIfOutdated with no shim = %v, %v", refreshed, err)
	}
	if got := readFile(t, filepath.Join(dir, "emulator")); got != "REAL-EMULATOR-v1" {
		t.Errorf("emulator changed to %q", got)
	}
}

func TestUninstallWithoutShim(t *testing.T) {
	dir := fakeSdk(t, "REAL-EMULATOR-v1")
	if err := UninstallShim(); err == nil {
		t.Error("uninstall with no shim installed succeeded")
	}
	if got := readFile(t, filepath.Join(dir, "emulator")); got != "REAL-EMULATOR-v1" {
		t.Errorf("emulator changed to %q", got)
	}
}

// runShim installs the shim over a fake emulator that prints its arguments,
// runs it with args, and returns what the "real" emulator received.
func runShim(t *testing.T, env []string, args ...string) string {
	t.Helper()
	out, _ := runShimOutput(t, env, args...)
	return out
}

func runShimOutput(t *testing.T, env []string, args ...string) (string, string) {
	t.Helper()
	dir := fakeSdk(t, "#!/bin/bash\necho \"$*\"\n")
	if err := InstallShim(1536); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(filepath.Join(dir, "emulator"), args...)
	cmd.Env = append(os.Environ(), env...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("shim failed: %v\n%s", err, out)
	}
	return strings.TrimSpace(string(out)), stderr.String()
}

func TestShimInjectsLowMemoryFlags(t *testing.T) {
	got := runShim(t, nil, "-avd", "Pixel")
	for _, want := range []string{"-memory 1536", "-lowram", "-no-audio", "-camera-back none", "-avd Pixel"} {
		if !strings.Contains(got, want) {
			t.Errorf("args %q missing %q", got, want)
		}
	}
	if got := runShim(t, nil, "-avd", "Pixel", "--no-slim"); strings.Contains(got, "-lowram") {
		t.Errorf("--no-slim still injected flags: %q", got)
	}
}

// Snapshot and feature markers must be found under ANDROID_AVD_HOME when set,
// as they are everywhere else in avdslim.
func TestShimHonorsAndroidAvdHome(t *testing.T) {
	avdHome := t.TempDir()
	avd := filepath.Join(avdHome, "Pixel.avd")
	if err := os.MkdirAll(filepath.Join(avd, "snapshots", "avdslim_clean"), 0755); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(avd, "config.ini")
	writeFile(t, cfg, "avdslim.audio=yes\nfastboot.forceColdBoot = yes\n")
	env := []string{"ANDROID_AVD_HOME=" + avdHome}
	if cold := runShim(t, env, "-avd", "Pixel", "-no-snapshot-load"); strings.Contains(cold, "avdslim_clean") {
		t.Errorf("cold launch injected snapshot: %q", cold)
	}

	got := runShim(t, []string{"ANDROID_AVD_HOME=" + avdHome}, "-avd", "Pixel")
	if !strings.Contains(readFile(t, cfg), "fastboot.forceColdBoot=no") {
		t.Error("forced cold boot still active")
	}
	if !strings.Contains(got, "-snapshot avdslim_clean -no-snapshot-save") {
		t.Errorf("Golden Snapshot under ANDROID_AVD_HOME not used: %q", got)
	}
	if strings.Contains(got, "-no-audio") {
		t.Errorf("avdslim.audio=yes under ANDROID_AVD_HOME ignored: %q", got)
	}
}

// An AVD whose .ini name differs from its folder (#7) and an AVD home under
// ANDROID_SDK_HOME (#6) must get the same snapshot and feature markers as the
// Go side (config.ResolveAvd) finds for them.
func TestShimResolvesAvdFolderLikeConfig(t *testing.T) {
	cases := []struct {
		name string
		env  func(t *testing.T, home string) []string
		ini  func(folder string) string
		dir  func(home string) string
	}{
		{
			name: "absolute path= with a mismatched folder name",
			env:  func(t *testing.T, home string) []string { return []string{"HOME=" + home} },
			ini:  func(folder string) string { return "path=" + folder + "\n" },
			dir:  func(home string) string { return filepath.Join(home, "Pixel_Real.avd") },
		},
		{
			name: "path.rel= under ANDROID_SDK_HOME",
			env: func(t *testing.T, home string) []string {
				return []string{"HOME=" + home, "ANDROID_SDK_HOME=" + filepath.Join(home, "sdkhome")}
			},
			ini: func(folder string) string { return "path.rel=avd/Pixel_Real.avd\n" },
			dir: func(home string) string { return filepath.Join(home, "sdkhome", "avd", "Pixel_Real.avd") },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			avdHome := filepath.Join(home, ".android", "avd")
			if strings.Contains(tc.name, "path.rel") {
				avdHome = filepath.Join(home, "sdkhome", "avd")
			}
			if err := os.MkdirAll(avdHome, 0755); err != nil {
				t.Fatal(err)
			}
			folder := tc.dir(home)
			if err := os.MkdirAll(filepath.Join(folder, "snapshots", "avdslim_clean"), 0755); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(folder, "config.ini"), "avdslim.audio=yes\n")
			writeFile(t, filepath.Join(avdHome, "Studio_Pixel.ini"), tc.ini(folder))

			got := runShim(t, tc.env(t, home), "-avd", "Studio_Pixel")
			if !strings.Contains(got, "-snapshot avdslim_clean") {
				t.Errorf("Golden Snapshot in the ini's folder not used: %q", got)
			}
			if strings.Contains(got, "-no-audio") {
				t.Errorf("avdslim.audio=yes in the ini's folder ignored: %q", got)
			}
		})
	}
}

func TestShimSnapshotWarning(t *testing.T) {
	for _, setting := range []string{"fastboot.forceColdBoot=yes", "fastboot.forceColdBoot = yes"} {
		home := t.TempDir()
		dir := filepath.Join(home, "Pixel.avd")
		if err := os.MkdirAll(filepath.Join(dir, "snapshots", "avdslim_clean"), 0755); err != nil {
			t.Fatal(err)
		}
		cfg := filepath.Join(dir, "config.ini")
		writeFile(t, cfg, "# keep\n"+setting+"\nx = y\n")
		env := []string{"ANDROID_AVD_HOME=" + home}
		_, warning := runShimOutput(t, env, "-avd", "Pixel")
		if !strings.Contains(warning, "Warning: changed fastboot.forceColdBoot") {
			t.Errorf("stderr: %q", warning)
		}
		if got := readFile(t, cfg); got != "# keep\nfastboot.forceColdBoot=no\nx = y\n" {
			t.Errorf("config: %q", got)
		}
		if _, again := runShimOutput(t, env, "-avd", "Pixel"); again != "" {
			t.Errorf("unexpected stderr: %q", again)
		}
	}
}

func TestShimSnapshotRepairFailure(t *testing.T) {
	for _, tool := range []string{"cp", "mv", "symlink", "dangling"} {
		t.Run(tool, func(t *testing.T) {
			sdk := fakeSdk(t, "#!/bin/bash\ntouch \"$HOME/ran\"\n")
			if err := InstallShim(1536); err != nil {
				t.Fatal(err)
			}
			home := t.TempDir()
			t.Setenv("ANDROID_AVD_HOME", home)
			dir := filepath.Join(home, "Pixel.avd")
			if err := os.MkdirAll(filepath.Join(dir, "snapshots", "avdslim_clean"), 0755); err != nil {
				t.Fatal(err)
			}
			cfg := filepath.Join(dir, "config.ini")
			const original = "fastboot.forceColdBoot=yes\n"
			writeFile(t, cfg, original)
			// Simulate a partial copy or fail only the final config replacement.
			script := `echo partial > "${!#}"; exit 1`
			if tool == "mv" {
				script = `case "${!#}" in */config.ini) exit 1;; esac
exec /bin/mv "$@"`
			}
			if tool == "symlink" || tool == "dangling" {
				target := cfg
				if tool == "dangling" {
					target += ".missing"
				}
				if err := os.Symlink(target, cfg+".bak"); err != nil {
					t.Fatal(err)
				}
			} else {
				writeFile(t, filepath.Join(home, tool), "#!/bin/bash\n"+script+"\n")
			}
			t.Setenv("PATH", home+":"+os.Getenv("PATH"))
			cmd := exec.Command(filepath.Join(sdk, "emulator"), "-avd", "Pixel")
			if err := cmd.Run(); err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() <= 0 {
				t.Fatalf("expected nonzero exit, got %v", err)
			}
			if got := readFile(t, cfg); got != original {
				t.Errorf("config changed: %q", got)
			}
			if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), "ran")); !os.IsNotExist(err) {
				t.Error("emulator ran")
			}
			if tool == "mv" && readFile(t, cfg+".bak") != original {
				t.Error("complete backup lost")
			}
			if tool == "symlink" || tool == "dangling" {
				if _, err := os.Readlink(cfg + ".bak"); err != nil {
					t.Fatal(err)
				}
			}
			files, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range files {
				if tool != "cp" && f.Name() == "config.ini.bak" {
					continue
				}
				if f.Name() != "config.ini" && f.Name() != "snapshots" {
					t.Errorf("leftover %s", f.Name())
				}
			}
		})
	}
}

func TestShimBackupWithoutHardLinks(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "Pixel.avd")
	if err := os.MkdirAll(filepath.Join(dir, "snapshots", "avdslim_clean"), 0755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(home, "ln"), "#!/bin/bash\nexit 1\n")
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	cfg := filepath.Join(dir, "config.ini")
	const original = "fastboot.forceColdBoot=yes\n"
	writeFile(t, cfg, original)
	runShim(t, []string{"ANDROID_AVD_HOME=" + home}, "-avd", "Pixel")
	if got := readFile(t, cfg+".bak"); got != original {
		t.Fatalf("backup: %q", got)
	}
}

func TestFailedShimWritePreservesLauncher(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to read-only folders")
	}
	dir := fakeSdk(t, "original")
	emu := filepath.Join(dir, "emulator")
	if err := os.Chmod(dir, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0755) })
	if err := writeShimScript(emu, filepath.Join(dir, "emulator.real"), 1536); err == nil {
		t.Error("write succeeded in read-only folder")
	}
	if got := readFile(t, emu); got != "original" {
		t.Error("launcher changed")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatalf("unexpected files: %v, %v", files, err)
	}
}

func TestTruncatedShimRecovery(t *testing.T) {
	for name, broken := range map[string]string{"empty": "", "one byte": "#", "shebang": "#!/bin/bash\n"} {
		t.Run(name, func(t *testing.T) {
			const original = "#!/bin/bash\necho \"$*\"\n"
			dir := fakeSdk(t, broken)
			emu, real := filepath.Join(dir, "emulator"), filepath.Join(dir, "emulator.real")
			if IsShimBroken() {
				t.Error("reported a broken shim without emulator.real")
			}
			writeFile(t, real, original)
			if !IsShimBroken() {
				t.Error("missed truncated shim")
			}
			if IsShimOverwritten() {
				t.Error("truncated shim reported as SDK update")
			}
			if err := InstallShim(2048); err != nil {
				t.Fatal(err)
			}
			if IsShimBroken() || readFile(t, real) != original || !hasShimHeader(emu) {
				t.Fatal("repair lost the original or failed to install the shim")
			}
			out, err := exec.Command(emu, "-avd", "Pixel").CombinedOutput()
			if err != nil || !strings.Contains(string(out), "-memory 2048") {
				t.Fatalf("repaired shim: %q, %v", out, err)
			}
			writeFile(t, emu, broken)
			if err := UninstallShim(); err != nil {
				t.Fatal(err)
			}
			if readFile(t, emu) != original {
				t.Error("uninstall did not restore the original")
			}
		})
	}
}

func TestShimReadErrorIsNotFragment(t *testing.T) {
	// Opening a directory succeeds on Unix, but reading its bytes fails.
	if isShimOrFragment(t.TempDir()) {
		t.Fatal("read error mistaken for a short launcher")
	}
}
