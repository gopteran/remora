package daemon

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetDaemonManager_Singleton(t *testing.T) {
	// Reset the singleton for testing
	originalManager := daemonManager
	originalOnce := once
	once = sync.Once{}
	daemonManager = nil
	defer func() {
		daemonManager = originalManager
		once = originalOnce
	}()

	// Get first instance
	dm1 := GetDaemonManager()
	assert.NotNil(t, dm1)

	// Get second instance - should be the same
	dm2 := GetDaemonManager()
	assert.Equal(t, dm1, dm2)
}

func TestDaemonManager_StartStop(t *testing.T) {
	// Create a new daemon manager for testing (not using singleton)
	ctx, cancel := context.WithCancel(context.Background())
	dm := &DaemonManager{
		isRunning:       false,
		ctx:             ctx,
		cancel:          cancel,
		systemdNotifier: &mockSystemdNotifier{},
	}

	// Test initial state
	assert.False(t, dm.IsRunning())
	assert.Equal(t, time.Duration(0), dm.GetUptime())

	// Start daemon
	err := dm.Start()
	require.NoError(t, err)
	assert.True(t, dm.IsRunning())

	// Small delay to ensure uptime is non-zero
	time.Sleep(1 * time.Millisecond)
	assert.Greater(t, dm.GetUptime(), time.Duration(0))

	// Try to start again - should fail
	err = dm.Start()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "daemon is already running")

	// Stop daemon
	err = dm.Stop()
	require.NoError(t, err)
	assert.False(t, dm.IsRunning())
	assert.Equal(t, time.Duration(0), dm.GetUptime())

	// Try to stop again - should fail
	err = dm.Stop()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "daemon is not running")
}

func TestDaemonManager_GetUptime(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	dm := &DaemonManager{
		isRunning:       false,
		ctx:             ctx,
		cancel:          cancel,
		systemdNotifier: &mockSystemdNotifier{},
	}

	// Uptime should be 0 when not running
	assert.Equal(t, time.Duration(0), dm.GetUptime())

	// Start daemon
	err := dm.Start()
	require.NoError(t, err)

	// Wait a bit
	time.Sleep(10 * time.Millisecond)

	// Check uptime
	uptime := dm.GetUptime()
	assert.Greater(t, uptime, time.Duration(0))
	assert.Less(t, uptime, 1*time.Second) // Should be small

	// Stop daemon
	dm.Stop()

	// Uptime should be 0 when not running
	assert.Equal(t, time.Duration(0), dm.GetUptime())
}

func TestDaemonManager_UpdateStatus(t *testing.T) {
	dm := &DaemonManager{
		systemdNotifier: &mockSystemdNotifier{},
	}

	err := dm.UpdateStatus("Test status")
	assert.NoError(t, err)
}

func TestIsDaemonRunning(t *testing.T) {
	// Reset singleton
	originalManager := daemonManager
	originalOnce := once
	once = sync.Once{}
	daemonManager = nil
	defer func() {
		daemonManager = originalManager
		once = originalOnce
	}()

	// Initially not running
	assert.False(t, IsDaemonRunning())

	// Get manager and start it
	dm := GetDaemonManager()
	dm.systemdNotifier = &mockSystemdNotifier{}
	dm.Start()

	// Should be running
	assert.True(t, IsDaemonRunning())

	// Stop it
	dm.Stop()

	// Should not be running
	assert.False(t, IsDaemonRunning())
}

func TestDaemonManager_StartWatchdog(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	dm := &DaemonManager{
		isRunning:       true,
		systemdNotifier: &mockSystemdNotifier{watchdogInterval: 2 * time.Second},
		ctx:             ctx,
		cancel:          cancel,
	}

	// Start watchdog
	dm.StartWatchdog()

	// Wait a bit for watchdog to start
	time.Sleep(100 * time.Millisecond)

	// Watchdog should be running (we can't easily test the ticker without more complex mocking)
	// But at least ensure no panic
}

func TestDaemonManager_StartWatchdog_NoWatchdog(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	dm := &DaemonManager{
		isRunning:       true,
		systemdNotifier: &mockSystemdNotifier{watchdogInterval: 0}, // Disabled
		ctx:             ctx,
		cancel:          cancel,
	}

	dm.Start()
	defer dm.Stop()

	// Should not panic when watchdog is disabled
	dm.StartWatchdog()
}

func TestDaemonManager_SetupGracefulShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	dm := &DaemonManager{
		isRunning:       true,
		systemdNotifier: &mockSystemdNotifier{},
		ctx:             ctx,
		cancel:          cancel,
	}

	dm.Start()

	// Setup graceful shutdown
	dm.SetupGracefulShutdown()

	// Send SIGTERM signal
	pid := os.Getpid()
	_, err := os.FindProcess(pid)
	require.NoError(t, err)

	// Note: In a real test environment, this would cause the process to exit
	// For testing purposes, we just ensure the setup doesn't panic
	// The actual signal handling would need integration testing

	// Clean up
	dm.Stop()
}

// mockSystemdNotifier is a mock implementation for testing
type mockSystemdNotifier struct {
	watchdogInterval time.Duration
	shouldFail       bool
}

func (m *mockSystemdNotifier) NotifyReady() error {
	if m.shouldFail {
		return assert.AnError
	}
	return nil
}

func (m *mockSystemdNotifier) NotifyStatus(status string) error {
	if m.shouldFail {
		return assert.AnError
	}
	return nil
}

func (m *mockSystemdNotifier) NotifyStopping() error {
	if m.shouldFail {
		return assert.AnError
	}
	return nil
}

func (m *mockSystemdNotifier) NotifyWatchdog() error {
	if m.shouldFail {
		return assert.AnError
	}
	return nil
}

func (m *mockSystemdNotifier) GetWatchdogInterval() (time.Duration, error) {
	if m.shouldFail {
		return 0, assert.AnError
	}
	return m.watchdogInterval, nil
}

func TestDaemonManager_ConcurrentAccess(t *testing.T) {
	dm := &DaemonManager{
		systemdNotifier: &mockSystemdNotifier{},
	}

	// Test concurrent access to IsRunning
	done := make(chan bool, 10)
	for i := 0; i < 10; i++ {
		go func() {
			_ = dm.IsRunning()
			_ = dm.GetUptime()
			done <- true
		}()
	}

	// Wait for all goroutines
	for i := 0; i < 10; i++ {
		<-done
	}
}

func TestDaemonManager_Start_FailedSystemdNotification(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	dm := &DaemonManager{
		isRunning: false,
		systemdNotifier: &mockSystemdNotifier{
			shouldFail: true,
		},
		ctx:    ctx,
		cancel: cancel,
	}

	// Should still start even if systemd notification fails
	err := dm.Start()
	assert.NoError(t, err)
	assert.True(t, dm.IsRunning())

	dm.Stop()
}

func TestDaemonManager_Stop_FailedSystemdNotification(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	dm := &DaemonManager{
		isRunning: true,
		systemdNotifier: &mockSystemdNotifier{
			shouldFail: true,
		},
		ctx:    ctx,
		cancel: cancel,
	}

	// Should still stop even if systemd notification fails
	err := dm.Stop()
	assert.NoError(t, err)
	assert.False(t, dm.IsRunning())
}
