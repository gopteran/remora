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

// Clean removes generated files and binaries.
func Clean() error {
	fmt.Println("Cleaning project...")
	_ = os.RemoveAll(distDir)
	_ = os.RemoveAll("tmp")
	return sh.RunV("go", "clean", "-cache", "-modcache", "-testcache")
}

// Deps ensures dependencies are downloaded.
func Deps() error {
	return sh.RunV("go", "mod", "download")
}

// Format formats code and imports.
func Format() error {
	return sh.RunV("go", "fmt", "./...") // Optional: add goimports if desired
}

// Install installs development tools.
func Install() error {
	tools := []string{
		"github.com/go-task/task/v3/cmd/task@v3.55.0",
		"github.com/securego/gosec/v2/cmd/gosec@v2.31.0",
		"github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0",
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
	version := "dev"
	commit := "unknown"
	if out, err := sh.Output("git", "rev-parse", "--short", "HEAD"); err == nil {
		commit = strings.TrimSpace(out)
	}
	date := time.Now().UTC().Format(time.RFC3339)
	return fmt.Sprintf("-X main.version=%s -X main.commit=%s -X main.date=%s", version, commit, date)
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

// Check runs lint, format, and tests.
func Check() error {
	mg.Deps(Install, Format, Test)
	return nil
}

// Security runs gosec scan.
func Security() error {
	gosec := filepath.Join(goBin(), "gosec")
	return sh.RunV(gosec, "-severity", "medium", "./...")
}

// Setup installs dependencies and development tools.
func Setup() {
	mg.Deps(Deps, Tidy, Install)
}

// Tidy cleans up go.mod and go.sum.
func Tidy() error {
	return sh.RunV("go", "mod", "tidy")
}

// goBin returns the directory where `go install` places binaries.
func goBin() string {
	if b, err := sh.Output("go", "env", "GOBIN"); err == nil && strings.TrimSpace(b) != "" {
		return strings.TrimSpace(b)
	}
	p, err := sh.Output("go", "env", "GOPATH")
	if err != nil {
		return ""
	}
	return filepath.Join(strings.TrimSpace(p), "bin")
}
