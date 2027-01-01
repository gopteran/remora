//go:build mage

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
)

const (
	cliBinaryName = "remora"
	distDir       = "dist"
	cliDir        = "."
	gosecPkg      = "github.com/securego/gosec/v2/cmd/gosec@v2.31.0"
	golangciPkg   = "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0"
)

var platforms = []struct {
	goos, goarch, ext string
}{
	// The podman package currently does not compile for windows..
	// {"windows", "amd64", ".exe"},
	{"linux", "amd64", ""},
	{"darwin", "amd64", ""},
	{"darwin", "arm64", ""},
}

// Dev starts the CLI in development mode.
func Dev() error {
	mg.Deps(Install)
	return sh.RunV("go", "run", cliDir)
}

// Clean removes this project's generated files and binaries. It leaves the
// shared Go module and build caches alone.
func Clean() error {
	fmt.Println("Cleaning project...")
	for _, path := range []string{distDir, "tmp", "coverage.out"} {
		if err := os.RemoveAll(path); err != nil {
			return err
		}
	}
	matches, err := filepath.Glob(cliBinaryName + "-*-*")
	if err != nil {
		return err
	}
	for _, m := range matches {
		if err := os.Remove(m); err != nil {
			return err
		}
	}
	return nil
}

// Deps ensures dependencies are downloaded.
func Deps() error {
	return sh.RunV("go", "mod", "download")
}

// Fmt rewrites all Go files in the canonical format.
func Fmt() error {
	return sh.RunV("gofmt", "-l", "-w", ".")
}

// FmtCheck fails when a Go file is not formatted. It never changes files.
func FmtCheck() error {
	out, err := sh.Output("gofmt", "-l", ".")
	if err != nil {
		return err
	}
	if out != "" {
		return fmt.Errorf("these files are not formatted, run `mage fmt`:\n%s", out)
	}
	return nil
}

// Lint runs golangci-lint (pinned version, config in .golangci.yml).
func Lint() error {
	mg.Deps(Install)
	return sh.RunV("golangci-lint", "run", "./...")
}

// Install installs development tools.
func Install() error {
	tools := []string{
		gosecPkg,
		golangciPkg,
	}
	for _, tool := range tools {
		if err := sh.RunV("go", "install", tool); err != nil {
			return err
		}
	}
	return nil
}

// Build compiles the CLI for the current OS/ARCH.
func Build() error {
	_ = os.MkdirAll(distDir, 0755)
	output := cliBinaryName
	if runtime.GOOS == "windows" {
		output += ".exe"
	}

	env := map[string]string{
		"GOOS":   runtime.GOOS,
		"GOARCH": runtime.GOARCH,
	}

	return sh.RunWithV(env, "go", "build",
		"-ldflags", buildLdflags(),
		"-o", filepath.Join(distDir, output),
		cliDir,
	)
}

// ReleaseBuild builds one release binary, named remora-<os>-<arch>[.exe], in
// the working directory. Set TARGET_OS, TARGET_ARCH and optionally VERSION,
// COMMIT and BUILD_DATE. (GOOS/GOARCH are not used: they would also change how
// mage itself is compiled.)
func ReleaseBuild() error {
	goos := os.Getenv("TARGET_OS")
	goarch := os.Getenv("TARGET_ARCH")
	if goos == "" || goarch == "" {
		return fmt.Errorf("TARGET_OS and TARGET_ARCH must be set")
	}
	output := fmt.Sprintf("%s-%s-%s", cliBinaryName, goos, goarch)
	if goos == "windows" {
		output += ".exe"
	}
	env := map[string]string{"GOOS": goos, "GOARCH": goarch, "CGO_ENABLED": "0"}
	return sh.RunWithV(env, "go", "build", "-ldflags", buildLdflags(), "-o", output, cliDir)
}

// Release builds binaries for all platforms.
func Release() error {
	mg.Deps(Clean)
	ldflags := buildLdflags()
	for _, p := range platforms {
		output := fmt.Sprintf("%s-%s-%s%s", cliBinaryName, p.goos, p.goarch, p.ext)
		env := map[string]string{"GOOS": p.goos, "GOARCH": p.goarch}
		if err := sh.RunWithV(env, "go", "build", "-ldflags", ldflags, "-o", filepath.Join(distDir, output), cliDir); err != nil {
			return err
		}
	}
	return nil
}

func buildLdflags() string {
	version := envOr("VERSION", "dev")
	commit := envOr("COMMIT", "unknown")
	if os.Getenv("COMMIT") == "" {
		if out, err := sh.Output("git", "rev-parse", "--short", "HEAD"); err == nil {
			commit = strings.TrimSpace(out)
		}
	}
	date := envOr("BUILD_DATE", time.Now().UTC().Format(time.RFC3339))
	return fmt.Sprintf("-X main.version=%s -X main.commit=%s -X main.date=%s", version, commit, date)
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// Test runs all unit tests with race detector and coverage.
func Test() error {
	args := []string{"test", "-coverprofile=coverage.out", "./..."}
	if os.Getenv("SHORT") == "1" {
		args = []string{"test", "-short", "./..."}
	}
	if os.Getenv("CGO_ENABLED") == "1" {
		args = append(args, "-race")
	}
	return sh.RunV("go", args...)
}

// Run executes the compiled CLI.
func Run() error {
	return sh.RunV(filepath.Join(distDir, cliBinaryName))
}

// Check verifies formatting, runs the linter and the tests. It fails on the
// first problem and never rewrites files; this is what CI runs.
func Check() error {
	mg.SerialDeps(FmtCheck, Lint, Test)
	return nil
}

// Security runs gosec scan.
func Security() error {
	return sh.RunV("go", "run", gosecPkg, "-severity", "medium", "./...")
}

// Setup installs dependencies and development tools.
func Setup() {
	mg.Deps(Deps, Tidy, Install)
}

// Tidy cleans up go.mod and go.sum.
func Tidy() error {
	return sh.RunV("go", "mod", "tidy")
}
