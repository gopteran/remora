package docker

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gopteran/remora/egg"
	"github.com/gopteran/remora/server"
)

func testCfg(t *testing.T) (*EnvironmentFactory, *server.ServerConfig) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "srv1")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	return &EnvironmentFactory{DataRoot: root, BindIP: "127.0.0.1"}, &server.ServerConfig{
		UUID:          "11111111-2222-3333-4444-555555555555",
		Name:          "test",
		Image:         "busybox",
		Memory:        128,
		FileDirectory: dir,
		Startup:       "java -Xmx{{SERVER_MEMORY}}M -jar {{JAR}}",
		Environment:   map[string]string{"JAR": "server.jar"},
		Ports:         []server.PortMapping{{Internal: 25565, External: 25570}, {Internal: 19132, External: 19133, Protocol: "udp"}},
		StopCommand:   "stop",
	}
}

func TestProcessConfig(t *testing.T) {
	f, cfg := testCfg(t)
	pc, err := f.ProcessConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pc.Env["STARTUP"], "java -Xmx128M -jar server.jar"; got != want {
		t.Errorf("STARTUP = %q, want %q", got, want)
	}
	if pc.ID != "remora-"+cfg.UUID {
		t.Errorf("ID = %q", pc.ID)
	}
	if pc.Mounts[cfg.FileDirectory] != ContainerDataDir {
		t.Errorf("mounts = %v", pc.Mounts)
	}
	if pc.Ports[25565] != 25570 || pc.UDPPorts[19132] != 19133 {
		t.Errorf("ports tcp=%v udp=%v", pc.Ports, pc.UDPPorts)
	}
	if pc.MemoryLimit != 128*1024*1024 || pc.StopCommand != "stop" || pc.BindIP != "127.0.0.1" {
		t.Errorf("unexpected config: %+v", pc)
	}
}

func TestProcessConfigRejects(t *testing.T) {
	f, base := testCfg(t)
	outside := t.TempDir()
	link := filepath.Join(f.DataRoot, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}

	cases := map[string]func(c *server.ServerConfig){
		"uuid with slash":     func(c *server.ServerConfig) { c.UUID = "../x" },
		"empty uuid":          func(c *server.ServerConfig) { c.UUID = "" },
		"image flag":          func(c *server.ServerConfig) { c.Image = "--privileged" },
		"relative dir":        func(c *server.ServerConfig) { c.FileDirectory = "data/x" },
		"dir outside root":    func(c *server.ServerConfig) { c.FileDirectory = outside },
		"dir is root":         func(c *server.ServerConfig) { c.FileDirectory = f.DataRoot },
		"dir traversal":       func(c *server.ServerConfig) { c.FileDirectory = f.DataRoot + "/../etc" },
		"symlink escape":      func(c *server.ServerConfig) { c.FileDirectory = link },
		"bind option smuggle": func(c *server.ServerConfig) { c.FileDirectory = f.DataRoot + "/a:/etc" },
		"bad env name":        func(c *server.ServerConfig) { c.Environment = map[string]string{"A=B": "x"} },
		"port zero":           func(c *server.ServerConfig) { c.Ports = []server.PortMapping{{Internal: 0, External: 1}} },
		"port too big":        func(c *server.ServerConfig) { c.Ports = []server.PortMapping{{Internal: 1, External: 70000}} },
		"bad protocol": func(c *server.ServerConfig) {
			c.Ports = []server.PortMapping{{Internal: 1, External: 2, Protocol: "sctp"}}
		},
		"install unsupported": func(c *server.ServerConfig) { c.Install = &server.InstallConfiguration{Script: "echo hi"} },
	}
	for name, mut := range cases {
		t.Run(name, func(t *testing.T) {
			c := *base
			mut(&c)
			if _, err := f.ProcessConfig(&c); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestProcessConfigNoDataRoot(t *testing.T) {
	_, cfg := testCfg(t)
	f := &EnvironmentFactory{}
	if _, err := f.ProcessConfig(cfg); err == nil || !strings.Contains(err.Error(), "data root") {
		t.Fatalf("err = %v", err)
	}
}

func TestCreateEnvironmentDoesNotTouchDocker(t *testing.T) {
	f, cfg := testCfg(t)
	env, err := f.CreateEnvironment(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if env == nil {
		t.Fatal("nil environment")
	}
}

// A real egg export, resolved with its defaults, must end up as a filled-in
// STARTUP line without any leftover placeholders.
func TestProcessConfigFromEgg(t *testing.T) {
	for name, want := range map[string]string{
		"pterodactyl-paper.json":        "-Xms128M -XX:MaxRAMPercentage=95.0 -Dterminal.jline=false -Dterminal.ansi=true -jar server.jar",
		"pelican-ketting-plcn_v1.json":  "-jar server.jar -minecraftVersion 1.20.1",
		"pelican-velocity-plcn_v3.json": "-Xms128M -Xmx128M",
	} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("..", "..", "..", "egg", "testdata", name)) //nolint:gosec // fixed fixture names
			if err != nil {
				t.Fatal(err)
			}
			e, err := egg.Parse(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			vars := map[string]string{}
			if strings.Contains(name, "velocity") {
				vars["USER_AGENT"] = "remora-test" // required, no default
			}
			res, err := e.Resolve(vars, egg.ResolveOptions{})
			if err != nil {
				t.Fatal(err)
			}
			f, cfg := testCfg(t)
			cfg.Image, cfg.Startup, cfg.Environment, cfg.StopCommand = res.Image, res.Startup, res.Env, res.StopCommand
			pc, err := f.ProcessConfig(cfg)
			if err != nil {
				t.Fatal(err)
			}
			got := pc.Env["STARTUP"]
			if strings.Contains(got, "{{") || !strings.Contains(got, want) {
				t.Errorf("STARTUP = %q, want it to contain %q", got, want)
			}
		})
	}
}
