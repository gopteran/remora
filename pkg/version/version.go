package version

// Version information for the application
// This makes version information centralized and easily accessible

// Version constants
const (
	// Version is the current version of the application
	Version = "0.1.0"

	// GitCommit is the git commit that was compiled
	// This will be filled in by the build system
	GitCommit = ""

	// BuildDate is the date the binary was built
	// This will be filled in by the build system
	BuildDate = ""
)

// Info returns version information as a string
func Info() string {
	return Version
}

// DetailedInfo returns detailed version information
func DetailedInfo() map[string]string {
	return map[string]string{
		"version":   Version,
		"gitCommit": GitCommit,
		"buildDate": BuildDate,
	}
}
