package docker

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/client"

	"github.com/gopteran/remora/pkg/containers"
)

const testImage = "busybox:1.36"

// dockerForTest skips unless a Docker daemon is reachable and the image can
// be pulled. CI runners have Docker; sandboxes without it just skip.
func dockerForTest(t *testing.T) {
	t.Helper()
	if os.Getenv("REMORA_SKIP_DOCKER_TESTS") != "" {
		t.Skip("REMORA_SKIP_DOCKER_TESTS set")
	}
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		t.Skipf("no docker client: %v", err)
	}
	defer func() { _ = cli.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if _, err := cli.Ping(ctx); err != nil {
		t.Skipf("docker not reachable: %v", err)
	}
	if _, err := cli.ImageInspect(ctx, testImage); err != nil {
		rc, err := cli.ImagePull(ctx, testImage, image.PullOptions{})
		if err != nil {
			t.Skipf("cannot pull %s: %v", testImage, err)
		}
		_, _ = io.Copy(io.Discard, rc)
		_ = rc.Close()
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

type lines struct {
	mu sync.Mutex
	v  []string
}

func (l *lines) add(s string) { l.mu.Lock(); l.v = append(l.v, s); l.mu.Unlock() }
func (l *lines) has(s string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, x := range l.v {
		if x == s {
			return true
		}
	}
	return false
}

func newTestEnv(t *testing.T, script, stopCmd string) *DockerEnvironment {
	t.Helper()
	dockerForTest(t)
	name := fmt.Sprintf("remora-test-%d", time.Now().UnixNano())
	env, err := NewDockerEnvironment(context.Background(), &containers.ProcessConfig{
		ID:          name,
		Image:       testImage,
		Command:     []string{"sh", "-c", script},
		StopCommand: stopCmd,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = env.DestroyContainer(context.Background(), true)
	})
	return env
}

func TestEnvironmentConsoleAndStop(t *testing.T) {
	script := `echo ready; echo oops >&2; while read l; do echo "got:$l"; [ "$l" = stop ] && exit 0; done`
	env := newTestEnv(t, script, "stop")
	ctx := context.Background()

	if err := env.SetupContainer(ctx); err != nil {
		t.Fatal(err)
	}
	var out lines
	var errs lines
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := env.AttachConsole(cctx, func(l string, isErr bool) {
		if isErr {
			errs.add(l)
		} else {
			out.add(l)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := env.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "ready line", func() bool { return out.has("ready") })
	waitFor(t, "stderr line", func() bool { return errs.has("oops") })

	if err := env.Write(ctx, []byte("hello\n")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "echo of stdin", func() bool { return out.has("got:hello") })

	if st, _ := env.GetState(ctx); st != containers.ProcessRunning {
		t.Fatalf("state = %v, want running", st)
	}

	// Graceful stop via the stop command, well within the timeout.
	begin := time.Now()
	if err := env.Stop(ctx, 15); err != nil {
		t.Fatal(err)
	}
	if time.Since(begin) > 10*time.Second {
		t.Errorf("stop took %v; stop command was probably not used", time.Since(begin))
	}
	waitFor(t, "stopped", func() bool {
		st, _ := env.GetState(ctx)
		return st == containers.ProcessStopped
	})

	r, err := env.GetConsole(ctx)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r)
	if !strings.Contains(string(b), "got:stop") {
		t.Errorf("console buffer missing stop echo: %q", b)
	}
}

func TestEnvironmentKillAndWriteWhenStopped(t *testing.T) {
	env := newTestEnv(t, "sleep 300", "")
	ctx := context.Background()
	if err := env.SetupContainer(ctx); err != nil {
		t.Fatal(err)
	}
	if err := env.Write(ctx, []byte("x\n")); err == nil {
		t.Error("write to a stopped container should fail")
	}
	if err := env.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := env.Kill(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "stopped after kill", func() bool {
		st, _ := env.GetState(ctx)
		return st == containers.ProcessStopped
	})
	if err := env.DestroyContainer(ctx, false); err != nil {
		t.Fatal(err)
	}
}
