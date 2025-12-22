package server

import "fmt"

// ErrServerAlreadyRunning is returned when trying to start an already running server
var ErrServerAlreadyRunning = fmt.Errorf("server is already running")

// ErrServerNotRunning is returned when trying to stop a server that's not running
var ErrServerNotRunning = fmt.Errorf("server is not running")

// ErrServerNotFound is returned when a server cannot be found
var ErrServerNotFound = fmt.Errorf("server not found")

// ErrInvalidServerConfig is returned when server configuration is invalid
var ErrInvalidServerConfig = fmt.Errorf("invalid server configuration")
