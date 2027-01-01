package server

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/gopteran/remora/internal/events"
	"github.com/gopteran/remora/pkg/containers"
)

type fakeEnv struct {
	containers.Environment // unimplemented methods panic if called
	cb                     containers.ConsoleCallback
	started                bool
}

func (f *fakeEnv) Start(context.Context) error { f.started = true; return nil }
func (f *fakeEnv) AttachConsole(_ context.Context, cb containers.ConsoleCallback) error {
	f.cb = cb
	return nil
}
func (f *fakeEnv) GetState(context.Context) (containers.ProcessState, error) {
	return containers.ProcessRunning, nil
}
func (f *fakeEnv) DestroyContainer(context.Context, bool) error  { return nil }
func (f *fakeEnv) GetConsole(context.Context) (io.Reader, error) { return nil, nil }

func TestStartForwardsConsoleToEventBus(t *testing.T) {
	bus := events.NewEventBus()
	ch, cancelSub := bus.SubscribeServer("u1", 10)
	defer cancelSub()
	env := &fakeEnv{}
	s := NewServer("u1", &ServerConfig{UUID: "u1", Name: "n"}, env, nil, bus)
	defer func() { _ = s.Close() }()

	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !env.started || env.cb == nil {
		t.Fatalf("started=%v cb=%v", env.started, env.cb != nil)
	}
	env.cb("hello", true)

	deadline := time.After(2 * time.Second)
	for {
		select {
		case ev := <-ch:
			if ev.Type != events.EventConsoleOutput {
				continue
			}
			if ev.Data["line"] != "hello" || ev.Data["source"] != "stderr" {
				t.Fatalf("data = %v", ev.Data)
			}
			return
		case <-deadline:
			t.Fatal("no console event published")
		}
	}
}
