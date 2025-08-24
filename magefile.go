//go:build mage

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	// "github.com/magefile/mage/mage"
	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
)

// Project structure constants
const (
	cliBinaryName = "remora"
	distDir       = "dist"
	cliDir        = "./cmd/remora"
)

// func main() {
// 	os.Exit(mage.Main())
// }

// Platforms for Release builds
var platforms = []struct {
	goos, goarch, ext string
}{
	{"windows", "amd64", ".exe"},
	{"linux", "amd64", ""},
	{"darwin", "amd64", ""},
	{"darwin", "arm64", ""},
}

// Dev starts the CLI in development mode.
func Dev() error {
	mg.Deps(Install)
	return sh.RunV("go", "run", cliDir)
}

// Clean removes generated files, binaries, and the dist directory.
func Clean() error {
	fmt.Println("Cleaning project...")
	_ = os.RemoveAll(distDir)
	_ = os.RemoveAll("tmp")
	return sh.RunV("go", "clean", "-modcache")
}

// Deps ensures Go module dependencies are downloaded.
func Deps() error {
	return sh.RunV("go", "mod", "download")
}

// Format runs go fmt and goimports on the entire codebase.
func Format() error {
	mg.Deps(FormatGo, FormatImports)
	return nil
}

// FormatGo formats Go source code using go fmt.
func FormatGo() error {
	return sh.RunV("go", "fmt", "./...")
}

// FormatImports organizes Go imports using goimports.
func FormatImports() error {
	return sh.RunV("goimports", "-w", ".")
}

// Install sets up development tools and linters.
func Install() error {
	tools := []string{
		"github.com/go-task/task/v3/cmd/task@latest",
		"github.com/securego/gosec/v2/cmd/gosec@latest",
		"github.com/golangci/golangci-lint/cmd/golangci-lint@latest",
	}
	for _, tool := range tools {
		if err := sh.RunV("go", "install", tool); err != nil {
			return err
		}
	}
	return nil
}

// InstallApp compiles and installs the CLI application.
func InstallApp() error {
	return sh.RunV("go", "install", filepath.Join(cliDir))
}

// Lint runs static code analysis using golangci-lint.
func Lint() error {
	return sh.RunV("golangci-lint", "run")
}

// Build compiles the CLI into the dist directory.

func Build() error {
	_ = os.MkdirAll(distDir, 0755)
	ldflags := buildLdflags()

	goos := runtime.GOOS
	goarch := runtime.GOARCH

	output := fmt.Sprintf("%s-%s", cliBinaryName, goarch)
	if goos == "windows" {
		output += ".exe"
	}

	env := map[string]string{
		"GOOS":   goos,
		"GOARCH": goarch,
	}

	return sh.RunWithV(env, "go", "build",
		"-ldflags", ldflags,
		"-o", filepath.Join(distDir, output),
		cliDir,
	)
}

// Release builds binaries for multiple OS/architectures.
func Release() error {
	mg.Deps(Clean)
	ldflags := buildLdflags()
	for _, platform := range platforms {
		output := fmt.Sprintf("%s-%s-%s%s", cliBinaryName, platform.goos, platform.goarch, platform.ext)
		env := map[string]string{"GOOS": platform.goos, "GOARCH": platform.goarch}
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

// Run executes the CLI application.
func Run() error {
	return sh.RunV(filepath.Join(".", distDir, cliBinaryName))
}

// Test runs unit tests with race detector and coverage analysis.
func Test() error {
	if os.Getenv("SHORT") == "1" {
		return sh.RunV("go", "test", "-short", "./...")
	}
	return sh.RunV("go", "test", "-race", "-coverprofile=coverage.out", "./...")
}

// Check runs all static checks: lint, format, and test.
func Check() error {
	mg.Deps(Lint, Format, Test)
	return nil
}

// Security performs security scans using gosec.
func Security() error {
	return sh.RunV("gosec", "-severity", "medium", "./...")
}

// Setup installs dependencies and development tools.
func Setup() {
	mg.Deps(Deps, Tidy, Install)
}

// Tidy runs go mod tidy to clean up go.mod and go.sum.
func Tidy() error {
	return sh.RunV("go", "mod", "tidy")
}
