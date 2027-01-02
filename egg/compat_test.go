package egg

import (
	"strings"
	"testing"
)

// Compat tests against unmodified upstream exports (see testdata/README.md).
// They run without Docker. Each fixture states what it expects, including the
// parts remora does not act on yet; those are listed in docs/compat.md.

var compatCases = []struct {
	file         string
	format       string
	image        string // default image
	installImage string
	entrypoint   string
	stop         string
	done         string
	startupHas   []string
	envWant      map[string]string
	vars         map[string]string // values the egg does not default
	configFile   string
	parser       string
}{
	{
		file: "pterodactyl-paper.json", format: FormatPTDLv2,
		image: "ghcr.io/pterodactyl/yolks:java_25", installImage: "ghcr.io/pterodactyl/installers:alpine", entrypoint: "ash",
		stop: "stop", done: ")! For help, type ",
		startupHas: []string{"{{SERVER_JARFILE}}"},
		envWant:    map[string]string{"MINECRAFT_VERSION": "latest", "SERVER_JARFILE": "server.jar"},
		configFile: "server.properties", parser: "properties",
	},
	{
		file: "pelican-ketting-plcn_v1.json", format: FormatPLCNv1,
		installImage: "ghcr.io/pelican-eggs/installers:debian", entrypoint: "bash",
		startupHas: []string{"{{SERVER_JAR_FILE}}", "{{GAME_VERSION}}"},
		stop:       "stop",
		configFile: "server.properties", parser: "properties",
	},
	{
		file: "pelican-velocity-plcn_v3.json", format: FormatPLCNv3,
		installImage: "ghcr.io/pelican-eggs/installers:alpine", entrypoint: "ash",
		stop: "end", done: "Done (", vars: map[string]string{"USER_AGENT": "remora-test"},
		startupHas: []string{"{{SERVER_MEMORY}}", "{{SERVER_JARFILE}}"},
		configFile: "velocity.toml", parser: "file",
	},
}

func TestCompatFixtures(t *testing.T) {
	for _, tc := range compatCases {
		t.Run(tc.file, func(t *testing.T) {
			e := load(t, tc.file)
			if e.Format != tc.format {
				t.Errorf("format = %s", e.Format)
			}
			res, err := e.Resolve(tc.vars, ResolveOptions{})
			if err != nil {
				t.Fatalf("resolve with defaults: %v", err)
			}
			if tc.image != "" && res.Image != tc.image {
				t.Errorf("image = %q, want %q", res.Image, tc.image)
			}
			if res.Image == "" {
				t.Error("no image picked")
			}
			for _, s := range tc.startupHas {
				if !strings.Contains(res.Startup, s) {
					t.Errorf("startup %q lacks %s", res.Startup, s)
				}
			}
			for k, v := range tc.envWant {
				if res.Env[k] != v {
					t.Errorf("env %s = %q, want %q", k, res.Env[k], v)
				}
			}
			if res.StopCommand != tc.stop {
				t.Errorf("stop = %q, want %q", res.StopCommand, tc.stop)
			}
			if tc.done != "" && (len(e.Config.StartupDone) != 1 || e.Config.StartupDone[0] != tc.done) {
				t.Errorf("done = %q", e.Config.StartupDone)
			}
			if res.Install.Container != tc.installImage || res.Install.Entrypoint != tc.entrypoint || !strings.HasPrefix(res.Install.Script, "#!") {
				t.Errorf("install = %q %q %.20q", res.Install.Container, res.Install.Entrypoint, res.Install.Script)
			}
			// Parsed but not applied yet: config parser files and features.
			var found bool
			for _, f := range e.Config.Files {
				if f.Path == tc.configFile && f.Parser == tc.parser && len(f.Find) > 0 {
					found = true
				}
			}
			if !found {
				t.Errorf("config.files lacks %s (%s parser): %+v", tc.configFile, tc.parser, e.Config.Files)
			}
			if len(e.Features) == 0 {
				t.Error("features not read")
			}
		})
	}
}

// Every variable of every fixture must pass its own rules with its default,
// otherwise a server created without overrides would be rejected.
func TestCompatDefaultsPassRules(t *testing.T) {
	for _, tc := range compatCases {
		e := load(t, tc.file)
		if _, err := e.Resolve(tc.vars, ResolveOptions{}); err != nil {
			t.Errorf("%s: %v", tc.file, err)
		}
		for _, v := range e.Vars {
			for _, r := range v.Rules {
				name, _, _ := strings.Cut(r, ":")
				switch name {
				case "required", "nullable", "string", "integer", "numeric", "boolean", "min", "max", "in", "regex", "between", "alpha_num", "alpha_dash", "url", "email":
				default:
					t.Logf("%s: rule %q on %s is not enforced", tc.file, r, v.EnvVariable)
				}
			}
		}
	}
}
