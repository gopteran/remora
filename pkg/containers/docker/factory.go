package docker

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/gopteran/remora/pkg/containers"
	"github.com/gopteran/remora/server"
)

// ContainerDataDir is where the server's files are mounted inside the
// container, the same path Pterodactyl/Pelican images expect.
const ContainerDataDir = "/home/container"

// containerPrefix namespaces every container this daemon creates.
const containerPrefix = "remora-"

var (
	uuidPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{0,63}$`)
	envPattern  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	varPattern  = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)
)

// ValidUUID reports whether id is acceptable as a server identifier.
func ValidUUID(id string) bool { return uuidPattern.MatchString(id) }

// EnvironmentFactory builds DockerEnvironments for servers. It implements
// server.EnvironmentFactory.
type EnvironmentFactory struct {
	// DataRoot is the only directory servers may mount from. A server's
	// FileDirectory must be inside it.
	DataRoot string
	// BindIP is the host address published ports are bound to (default 0.0.0.0).
	BindIP string
	// Network is the Docker network mode (default: Docker's default).
	Network string
}

var _ server.EnvironmentFactory = (*EnvironmentFactory)(nil)

// CreateEnvironment validates the server config and returns an environment.
// Nothing is created in Docker until SetupContainer is called.
func (f *EnvironmentFactory) CreateEnvironment(ctx context.Context, cfg *server.ServerConfig) (containers.Environment, error) {
	pc, err := f.ProcessConfig(cfg)
	if err != nil {
		return nil, err
	}
	return NewDockerEnvironment(ctx, pc)
}

// ProcessConfig translates a ServerConfig the way Wings does: the startup
// line (with {{VARS}} substituted) is handed to the image through the
// STARTUP environment variable; we never run it through a shell ourselves.
func (f *EnvironmentFactory) ProcessConfig(cfg *server.ServerConfig) (*containers.ProcessConfig, error) {
	if !uuidPattern.MatchString(cfg.UUID) {
		return nil, fmt.Errorf("invalid server uuid %q", cfg.UUID)
	}
	if strings.TrimSpace(cfg.Image) == "" || strings.HasPrefix(cfg.Image, "-") {
		return nil, fmt.Errorf("invalid image %q", cfg.Image)
	}

	dir, err := f.dataDir(cfg.FileDirectory)
	if err != nil {
		return nil, err
	}

	env := make(map[string]string, len(cfg.Environment)+4)
	for k, v := range cfg.Environment {
		if !envPattern.MatchString(k) {
			return nil, fmt.Errorf("invalid environment variable name %q", k)
		}
		env[k] = v
	}
	env["SERVER_MEMORY"] = strconv.FormatInt(cfg.Memory, 10)
	env["STARTUP"] = substituteVars(cfg.Startup, env)

	pc := &containers.ProcessConfig{
		ID:          containerPrefix + cfg.UUID,
		Name:        cfg.Name,
		Image:       cfg.Image,
		Env:         env,
		WorkingDir:  ContainerDataDir,
		Mounts:      map[string]string{dir: ContainerDataDir},
		MemoryLimit: cfg.Memory * 1024 * 1024,
		Network:     f.Network,
		StopCommand: cfg.StopCommand,
		BindIP:      f.BindIP,
		Ports:       map[uint16]uint16{},
		UDPPorts:    map[uint16]uint16{},
	}

	for _, p := range cfg.Ports {
		if p.Internal < 1 || p.Internal > 65535 || p.External < 1 || p.External > 65535 {
			return nil, fmt.Errorf("invalid port mapping %d:%d", p.External, p.Internal)
		}
		//gosec:disable G115 -- range checked above
		in, out := uint16(p.Internal), uint16(p.External)
		switch strings.ToLower(p.Protocol) {
		case "", "tcp":
			pc.Ports[in] = out
		case "udp":
			pc.UDPPorts[in] = out
		default:
			return nil, fmt.Errorf("invalid port protocol %q", p.Protocol)
		}
	}

	if cfg.Install != nil {
		// Install scripts run in a separate container (Wings does the same);
		// not wired up yet, so refuse rather than silently skip.
		return nil, fmt.Errorf("install scripts are not supported yet")
	}
	return pc, nil
}

// dataDir returns the cleaned host directory, which must be inside DataRoot.
func (f *EnvironmentFactory) dataDir(dir string) (string, error) {
	if f.DataRoot == "" {
		return "", fmt.Errorf("docker environment: data root not configured")
	}
	root, err := filepath.Abs(f.DataRoot)
	if err != nil {
		return "", err
	}
	if dir == "" || !filepath.IsAbs(dir) {
		return "", fmt.Errorf("server file directory must be an absolute path")
	}
	dir = filepath.Clean(dir)
	// Resolve symlinks (when the path exists) so a link inside the data root
	// cannot point the mount somewhere else.
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
		if r, err := filepath.EvalSymlinks(root); err == nil {
			root = r
		}
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("server file directory must be inside %s", root)
	}
	// ':' and ',' would let a path smuggle extra bind options.
	if strings.ContainsAny(dir, ":,\n") {
		return "", fmt.Errorf("server file directory contains forbidden characters")
	}
	return dir, nil
}

func substituteVars(startup string, env map[string]string) string {
	return varPattern.ReplaceAllStringFunc(startup, func(m string) string {
		name := varPattern.FindStringSubmatch(m)[1]
		if v, ok := env[name]; ok {
			return v
		}
		return m
	})
}
