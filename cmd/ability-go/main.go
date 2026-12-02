// Command ability-go cross-compiles an OpenHarmony Go application into a
// ready-to-bundle N-API shared library (libentry.so) using the Go module cache
// for both openharmony-ability-go and openharmony-ability-c — no manual git
// clones or hand-written CGO_CFLAGS required.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	_ "github.com/harmony-contrib/openharmony-ability-c"
)

const (
	abilityGoMod = "github.com/harmony-contrib/openharmony-ability-go"
	abilityCMod  = "github.com/harmony-contrib/openharmony-ability-c"
)

var abilityCPlugins = []string{
	"window",
	"files",
	"url",
	"notification",
	"system-state",
	"app-control",
	"contract",
	"accessibility",
	"autostart",
	"deep-link",
	"global-shortcut",
	"menu",
	"navigation",
	"statusbar",
	"webview",
	"permission",
	"process",
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "ability-go: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		usage()
		return errors.New("missing subcommand (expected: build)")
	}
	switch args[0] {
	case "build":
		return runBuild(args[1:])
	case "-h", "--help", "help":
		usage()
		return nil
	default:
		usage()
		return fmt.Errorf("unknown subcommand %q (expected: build)", args[0])
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `Usage:
  ability-go build [flags] [package]

Builds a Go OpenHarmony application into libentry.so by compiling a Go
c-archive with the go-patch toolchain and linking it with openharmony-ability-c
via the OpenHarmony Native SDK CMake toolchain.

Both openharmony-ability-go and openharmony-ability-c are resolved automatically
from the Go module cache (no manual source-repo clones required).`)
}

type buildConfig struct {
	arch          string
	tags          string
	output        string
	buildDir      string
	goRoot        string
	ndkHome       string
	abilityGoRoot string
	abilityCRoot  string
	pkg           string
}

func runBuild(args []string) error {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	var cfg buildConfig
	fs.StringVar(&cfg.arch, "arch", "arm64", "target Go architecture: arm64 (arm64-v8a) or amd64 (x86_64)")
	fs.StringVar(&cfg.tags, "tags", "", "comma-separated Go build tags (auto-detected from go.mod if empty)")
	fs.StringVar(&cfg.output, "o", "", "output shared library path (default: ./libentry.so)")
	fs.StringVar(&cfg.buildDir, "build-dir", "", "intermediate build directory (default: ./.ability-go-build/<abi>)")
	fs.StringVar(&cfg.goRoot, "go-root", "", "packaged go-patch toolchain directory (default: $OHOS_GO_ROOT or current GOROOT)")
	fs.StringVar(&cfg.ndkHome, "ndk", "", "OpenHarmony native SDK directory (default: $OHOS_NDK_HOME or DevEco Studio SDK)")
	fs.StringVar(&cfg.abilityGoRoot, "ability-go-root", "", "override openharmony-ability-go path (default: $ABILITY_GO_ROOT or Go module cache)")
	fs.StringVar(&cfg.abilityCRoot, "ability-c-root", "", "override openharmony-ability-c path (default: $ABILITY_C_ROOT or Go module cache)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 1 {
		return fmt.Errorf("expected at most one package argument, got %d", fs.NArg())
	}
	cfg.pkg = "."
	if fs.NArg() == 1 {
		cfg.pkg = fs.Arg(0)
	}

	abi, err := abiForArch(cfg.arch)
	if err != nil {
		return err
	}
	goRoot, err := resolveGoRoot(cfg.goRoot)
	if err != nil {
		return err
	}
	ndkHome, err := resolveNDKHome(cfg.ndkHome)
	if err != nil {
		return err
	}
	goBin := filepath.Join(goRoot, "bin", "go")

	abilityGoRoot, err := resolveModuleDir(cfg.abilityGoRoot, "ABILITY_GO_ROOT", goBin, abilityGoMod, filepath.Join("native", "CMakeLists.txt"))
	if err != nil {
		return err
	}
	abilityCRoot, err := resolveModuleDir(cfg.abilityCRoot, "ABILITY_C_ROOT", goBin, abilityCMod, filepath.Join("ability", "include", "oh_ability.h"))
	if err != nil {
		return err
	}

	tags := strings.TrimSpace(cfg.tags)
	if tags == "" {
		tags = detectBuildTags(goBin)
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	buildDir := cfg.buildDir
	if buildDir == "" {
		buildDir = filepath.Join(cwd, ".ability-go-build", abi)
	}
	buildDir, err = filepath.Abs(buildDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		return err
	}

	outputPath := cfg.output
	if outputPath == "" {
		outputPath = filepath.Join(cwd, "libentry.so")
	}
	outputPath, err = filepath.Abs(outputPath)
	if err != nil {
		return err
	}

	cgoCFlags, err := buildCGOCFlags(abilityCRoot)
	if err != nil {
		return err
	}
	archive := filepath.Join(buildDir, "libgoapp.a")
	cc := filepath.Join(goRoot, "ohos-scripts", "cc-"+cfg.arch)
	cxx := filepath.Join(goRoot, "ohos-scripts", "cxx-"+cfg.arch)
	if _, err := os.Stat(cc); err != nil {
		return fmt.Errorf("missing %s: %w", cc, err)
	}

	goEnv := withEnv(os.Environ(), map[string]string{
		"GOROOT":        goRoot,
		"GOTOOLCHAIN":   "local",
		"GOOS":          "openharmony",
		"GOARCH":        cfg.arch,
		"CGO_ENABLED":   "1",
		"OHOS_NDK_HOME": ndkHome,
		"CC":            cc,
		"CXX":           cxx,
		"CGO_CFLAGS":    cgoCFlags,
	})
	goArgs := []string{"build", "-trimpath", "-buildmode=c-archive", "-o", archive}
	if tags != "" {
		goArgs = append(goArgs, "-tags="+tags)
	}
	goArgs = append(goArgs, cfg.pkg)
	if err := execStreaming(cwd, goEnv, goBin, goArgs...); err != nil {
		return fmt.Errorf("go build c-archive failed: %w", err)
	}

	cmakeBin := filepath.Join(ndkHome, "build-tools", "cmake", "bin", "cmake")
	ninjaBin := filepath.Join(ndkHome, "build-tools", "cmake", "bin", "ninja")
	toolchainFile := filepath.Join(ndkHome, "build", "cmake", "ohos.toolchain.cmake")
	nativeBuildDir := filepath.Join(buildDir, "native")

	cmakeArgs := []string{
		"-S", filepath.Join(abilityGoRoot, "native"),
		"-B", nativeBuildDir,
		"-G", "Ninja",
		"-DCMAKE_TOOLCHAIN_FILE=" + toolchainFile,
		"-DCMAKE_MAKE_PROGRAM=" + ninjaBin,
		"-DOHOS_ARCH=" + abi,
		"-DOHOS_PLATFORM=OHOS",
		"-DOHOS_STL=c++_shared",
		"-DOHOS_COMPATIBLE_SDK_VERSION=20.0.0",
		"-DABILITY_C_ROOT=" + abilityCRoot,
		"-DABILITY_GO_ARCHIVE=" + archive,
	}
	if err := execStreaming(cwd, os.Environ(), cmakeBin, cmakeArgs...); err != nil {
		return fmt.Errorf("cmake configure failed: %w", err)
	}
	if err := execStreaming(cwd, os.Environ(), cmakeBin, "--build", nativeBuildDir, "--target", "entry", "--parallel"); err != nil {
		return fmt.Errorf("cmake build entry failed: %w", err)
	}

	builtLib := filepath.Join(nativeBuildDir, "libentry.so")
	if err := copyFile(builtLib, outputPath); err != nil {
		return err
	}
	info, err := os.Stat(outputPath)
	if err != nil {
		return err
	}
	fmt.Printf("Built %s (%d bytes)\n", outputPath, info.Size())
	return nil
}

func abiForArch(arch string) (string, error) {
	switch arch {
	case "arm64":
		return "arm64-v8a", nil
	case "amd64":
		return "x86_64", nil
	default:
		return "", fmt.Errorf("unsupported -arch %q (expected arm64 or amd64)", arch)
	}
}

func resolveGoRoot(flagVal string) (string, error) {
	candidates := []string{flagVal, os.Getenv("OHOS_GO_ROOT"), runtime.GOROOT()}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		abs, err := filepath.Abs(c)
		if err != nil {
			continue
		}
		if fileExists(filepath.Join(abs, "BUILD-INFO.json")) && fileExists(filepath.Join(abs, "bin", "go")) {
			return abs, nil
		}
	}
	return "", errors.New("packaged go-patch toolchain not found (missing BUILD-INFO.json); set OHOS_GO_ROOT or pass -go-root")
}

func resolveNDKHome(flagVal string) (string, error) {
	var candidates []string
	if flagVal != "" {
		candidates = append(candidates, flagVal)
	}
	if v := os.Getenv("OHOS_NDK_HOME"); v != "" {
		candidates = append(candidates, v)
	}
	if v := os.Getenv("DEVECO_STUDIO_HOME"); v != "" {
		candidates = append(candidates, filepath.Join(v, "sdk", "default", "openharmony", "native"))
	}
	candidates = append(candidates, "/Applications/DevEco-Studio.app/Contents/sdk/default/openharmony/native")
	if home, err := os.UserHomeDir(); err == nil {
		matches, _ := filepath.Glob(filepath.Join(home, ".meat", "ide", "DevEco-Studio*.app", "Contents", "sdk", "default", "openharmony", "native"))
		sort.Sort(sort.Reverse(sort.StringSlice(matches)))
		candidates = append(candidates, matches...)
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		abs, err := filepath.Abs(c)
		if err != nil {
			continue
		}
		if fileExists(filepath.Join(abs, "native", "build", "cmake", "ohos.toolchain.cmake")) {
			abs = filepath.Join(abs, "native")
		}
		if fileExists(filepath.Join(abs, "build", "cmake", "ohos.toolchain.cmake")) {
			return abs, nil
		}
	}
	return "", errors.New("OpenHarmony native SDK not found; set OHOS_NDK_HOME or DEVECO_STUDIO_HOME (or pass -ndk)")
}

func resolveModuleDir(flagVal, envKey, goBin, modPath, marker string) (string, error) {
	for _, c := range []string{flagVal, os.Getenv(envKey)} {
		if c == "" {
			continue
		}
		abs, err := filepath.Abs(c)
		if err != nil {
			return "", err
		}
		if !fileExists(filepath.Join(abs, marker)) {
			return "", fmt.Errorf("%s (%s) does not contain %s", envKey, abs, marker)
		}
		return abs, nil
	}
	// Ensure the module is downloaded into GOMODCACHE before querying its Dir.
	dl := exec.Command(goBin, "mod", "download", modPath)
	dl.Env = withEnv(os.Environ(), map[string]string{"GOTOOLCHAIN": "local"})
	_ = dl.Run()

	listCmd := exec.Command(goBin, "list", "-m", "-f", "{{.Dir}}", modPath)
	listCmd.Env = withEnv(os.Environ(), map[string]string{"GOTOOLCHAIN": "local"})
	out, err := listCmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("resolve Go module %s: %v (%s)", modPath, err, strings.TrimSpace(string(out)))
	}
	dir := strings.TrimSpace(string(out))
	if dir == "" {
		return "", fmt.Errorf("Go module %s resolved to empty directory; run `go mod download` first", modPath)
	}
	if !fileExists(filepath.Join(dir, marker)) {
		return "", fmt.Errorf("Go module %s at %s is missing %s", modPath, dir, marker)
	}
	return dir, nil
}

func detectBuildTags(goBin string) string {
	cmd := exec.Command(goBin, "list", "-m", "all")
	cmd.Env = withEnv(os.Environ(), map[string]string{"GOTOOLCHAIN": "local"})
	out, err := cmd.Output()
	if err != nil {
		return "mygo_noinspector,mygo_host,viva_host"
	}
	text := string(out)
	var tags []string
	if strings.Contains(text, abilityGoMod+"/adapters/mygo") {
		tags = append(tags, "mygo_noinspector", "mygo_host")
	}
	if strings.Contains(text, abilityGoMod+"/adapters/viva") {
		tags = append(tags, "viva_host")
	}
	if len(tags) == 0 {
		return "mygo_noinspector,mygo_host,viva_host"
	}
	return strings.Join(tags, ",")
}

func buildCGOCFlags(abilityCRoot string) (string, error) {
	flags := []string{
		"-I" + filepath.Join(abilityCRoot, "ability", "include"),
		"-I" + filepath.Join(abilityCRoot, "plugins", "clipboard", "include"),
		"-DOH_ABILITY_ENABLE_IME",
		"-DOH_ABILITY_ENABLE_DISPLAY",
		"-DOH_ABILITY_PLUGIN_NODE",
	}
	for _, plugin := range abilityCPlugins {
		flags = append(flags, "-I"+filepath.Join(abilityCRoot, "plugins", plugin, "include"))
	}
	hash, err := hashAbilityCHeaders(abilityCRoot)
	if err != nil {
		return "", err
	}
	flags = append(flags, "-DABILITY_GO_ABI_"+hash+"=1")
	return strings.Join(flags, " "), nil
}

func hashAbilityCHeaders(abilityCRoot string) (string, error) {
	var paths []string
	patterns := []string{
		filepath.Join(abilityCRoot, "ability", "include", "*.h"),
		filepath.Join(abilityCRoot, "plugins", "clipboard", "include", "*.h"),
		filepath.Join(abilityCRoot, "plugins", "*", "include", "*.h"),
	}
	for _, pat := range patterns {
		matches, err := filepath.Glob(pat)
		if err != nil {
			return "", err
		}
		paths = append(paths, matches...)
	}
	sort.Strings(paths)
	h := sha256.New()
	seen := make(map[string]struct{}, len(paths))
	for _, p := range paths {
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		data, err := os.ReadFile(p)
		if err != nil {
			return "", err
		}
		h.Write([]byte(filepath.Base(p)))
		h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func withEnv(base []string, overrides map[string]string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		key, _, ok := strings.Cut(kv, "=")
		if ok {
			if _, replaced := overrides[key]; replaced {
				continue
			}
		}
		out = append(out, kv)
	}
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}

func execStreaming(dir string, env []string, name string, args ...string) error {
	fmt.Printf("+ %s %s\n", name, strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
