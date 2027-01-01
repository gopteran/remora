package docker

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gopteran/remora/egg"
	"github.com/gopteran/remora/internal/events"
	"github.com/gopteran/remora/pkg/containers"
	"github.com/gopteran/remora/pkg/logging"
	"github.com/gopteran/remora/server"
)

// eulaEnv names the variable that decides whether the test server is told
// the Minecraft EULA is accepted. Accepting the EULA is a deliberate choice,
// so it is an explicit knob. The default "true" only applies to the stand-in
// server below, which is not Minecraft; anyone pointing this test at a real
// Minecraft image must make that choice themselves.
const eulaEnv = "REMORA_TEST_MINECRAFT_EULA"

// fakeMinecraft mimics the bits of a Minecraft server the daemon cares about:
// it refuses to start without EULA=true, prints the egg's "done" line, answers
// `list`, and exits on `stop`.
const fakeMinecraft = `[ "$EULA" = "true" ] || { echo "You need to agree to the EULA in order to run the server."; exit 1; }
echo "[Server thread/INFO]: Done (0.5s)! For help, type \"help\""
while read -r l; do
  case "$l" in
    list) echo "[Server thread/INFO]: There are 0 of a max of 20 players online:";;
    stop) echo "[Server thread/INFO]: Stopping the server"; exit 0;;
  esac
done`

type quietLogger struct{ logging.LoggerInterface }

func (quietLogger) Debug(string, ...logging.Field) {}
func (quietLogger) Info(string, ...logging.Field)  {}
func (quietLogger) Warn(string, ...logging.Field)  {}
func (quietLogger) Error(string, ...logging.Field) {}

// shellFactory wraps EnvironmentFactory and runs STARTUP through `sh -c`, as
// the yolks images' entrypoint does.
type shellFactory struct{ EnvironmentFactory }

func (f shellFactory) CreateEnvironment(ctx context.Context, cfg *server.ServerConfig) (containers.Environment, error) {
	pc, err := f.ProcessConfig(cfg)
	if err != nil {
		return nil, err
	}
	pc.Command = []string{"sh", "-c", pc.Env["STARTUP"]}
	return NewDockerEnvironment(ctx, pc)
}

func eggConfig(t *testing.T, uuid, dir, eula string) *server.ServerConfig {
	t.Helper()
	f, err := os.Open("../../../egg/testdata/pterodactyl-paper.json")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	e, err := egg.Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Startup) == 0 || e.Config.StopCommand == "" || len(e.Config.StartupDone) == 0 {
		t.Fatalf("egg missing startup/stop/done: %+v", e.Config)
	}
	env := map[string]string{"EULA": eula}
	for _, v := range e.Vars {
		env[v.EnvVariable] = v.DefaultValue
	}
	return &server.ServerConfig{
		UUID:          uuid,
		Name:          e.Name,
		Image:         testImage, // the egg's Java image is too big for a test; the script below replaces java anyway
		Memory:        128,
		Startup:       fakeMinecraft, // stands in for e.Startup[0].Command
		StopCommand:   e.Config.StopCommand,
		Environment:   env,
		FileDirectory: dir,
		EggID:         e.UUID,
	}
}

func newManager(t *testing.T) (*server.Manager, *events.EventBus, string) {
	t.Helper()
	dockerForTest(t)
	root := t.TempDir()
	bus := events.NewEventBus()
	mgr := server.NewManager(bus, quietLogger{}, shellFactory{EnvironmentFactory{DataRoot: root, BindIP: "127.0.0.1"}})
	return mgr, bus, root
}

func waitLine(t *testing.T, ch <-chan events.Event, want string) {
	t.Helper()
	deadline := time.After(30 * time.Second)
	for {
		select {
		case ev := <-ch:
			if ev.Type != events.EventConsoleOutput {
				continue
			}
			if l, _ := ev.Data["line"].(string); strings.Contains(l, want) {
				return
			}
		case <-deadline:
			t.Fatalf("timed out waiting for console line containing %q", want)
		}
	}
}

func TestServerLifecycle(t *testing.T) {
	eula := os.Getenv(eulaEnv)
	if eula == "" {
		eula = "true"
	}
	mgr, bus, root := newManager(t)
	uuid := fmt.Sprintf("it-life-%d", time.Now().UnixNano())
	dir := root + "/" + uuid
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	ch, cancel := bus.SubscribeServer(uuid, 256)
	defer cancel()

	srv, err := mgr.CreateServer(ctx, eggConfig(t, uuid, dir, eula))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mgr.DeleteServer(context.Background(), uuid) })

	if err := mgr.StartServer(ctx, uuid); err != nil {
		t.Fatal(err)
	}
	waitLine(t, ch, "For help, type")

	if err := mgr.SendConsoleCommand(ctx, uuid, "list"); err != nil {
		t.Fatal(err)
	}
	waitLine(t, ch, "players online")

	if err := mgr.StopServer(ctx, uuid, 15); err != nil {
		t.Fatal(err)
	}
	if st := srv.GetState(); st != server.ProcessOffline {
		t.Fatalf("state after stop = %s", st)
	}

	if err := mgr.DeleteServer(ctx, uuid); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.GetServer(uuid); err == nil {
		t.Fatal("server still registered after delete")
	}
	// Container must be gone.
	if st, err := srv.Environment.GetState(ctx); err == nil && st == containers.ProcessRunning {
		t.Fatalf("container still running after delete")
	}
}

// Without the EULA the server must exit on its own and say why.
func TestServerRefusesWithoutEULA(t *testing.T) {
	mgr, bus, root := newManager(t)
	uuid := fmt.Sprintf("it-noeula-%d", time.Now().UnixNano())
	dir := root + "/" + uuid
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	ch, cancel := bus.SubscribeServer(uuid, 256)
	defer cancel()

	if _, err := mgr.CreateServer(ctx, eggConfig(t, uuid, dir, "false")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mgr.DeleteServer(context.Background(), uuid) })
	if err := mgr.StartServer(ctx, uuid); err != nil {
		t.Fatal(err)
	}
	waitLine(t, ch, "agree to the EULA")
}
