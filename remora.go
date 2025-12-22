package main

import (
	"github.com/gopteran/remora/cmd/remora"
)

// Version variables are set via ldflags during build
var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

func main() {
	remora.InitMain(version, commit, date)
}
