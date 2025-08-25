package version

import (
	"testing"
)

func TestConstants(t *testing.T) {
	if Version == "" {
		t.Error("Version constant should not be empty")
	}

	if Version != "0.1.0" {
		t.Errorf("expected Version to be '0.1.0', got %q", Version)
	}

	// GitCommit and BuildDate can be empty as they're filled by build system
	// We just test that they are defined
	_ = GitCommit
	_ = BuildDate
}

func TestInfo(t *testing.T) {
	info := Info()
	if info != Version {
		t.Errorf("expected Info() to return %q, got %q", Version, info)
	}
}

func TestDetailedInfo(t *testing.T) {
	details := DetailedInfo()

	expectedKeys := []string{"version", "gitCommit", "buildDate"}
	for _, key := range expectedKeys {
		if _, exists := details[key]; !exists {
			t.Errorf("expected key %q to exist in DetailedInfo", key)
		}
	}

	if details["version"] != Version {
		t.Errorf("expected version to be %q, got %q", Version, details["version"])
	}

	if details["gitCommit"] != GitCommit {
		t.Errorf("expected gitCommit to be %q, got %q", GitCommit, details["gitCommit"])
	}

	if details["buildDate"] != BuildDate {
		t.Errorf("expected buildDate to be %q, got %q", BuildDate, details["buildDate"])
	}
}

func TestDetailedInfoStructure(t *testing.T) {
	details := DetailedInfo()

	if len(details) != 3 {
		t.Errorf("expected DetailedInfo to return 3 fields, got %d", len(details))
	}

	// Test that all values are strings (they already are by definition)
	for key, value := range details {
		if value == "" && key != "gitCommit" && key != "buildDate" {
			t.Errorf("expected non-empty value for key %q", key)
		}
	}
}
