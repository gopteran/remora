package egg

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

func load(t *testing.T, name string) *Egg {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	e, err := Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestPterodactylPaper(t *testing.T) {
	e := load(t, "pterodactyl-paper.json")
	if e.Format != FormatPTDLv2 || e.Name != "Paper" {
		t.Fatalf("got %s %s", e.Format, e.Name)
	}
	if len(e.Images) < 2 || !strings.HasPrefix(e.Images[0].Name, "Java") || !strings.HasPrefix(e.Images[0].Ref, "ghcr.io/") {
		t.Fatalf("images: %+v", e.Images)
	}
	if len(e.Startup) != 1 || !strings.Contains(e.Startup[0].Command, "{{SERVER_JARFILE}}") {
		t.Fatalf("startup: %+v", e.Startup)
	}
	if len(e.Config.Files) != 1 || e.Config.Files[0].Path != "server.properties" || e.Config.Files[0].Parser != "properties" {
		t.Fatalf("files: %+v", e.Config.Files)
	}
	if len(e.Config.Files[0].Find) != 3 {
		t.Fatalf("find: %+v", e.Config.Files[0].Find)
	}
	if len(e.Config.StartupDone) != 1 || e.Config.StopCommand != "stop" {
		t.Fatalf("config: %+v", e.Config)
	}
	if !strings.Contains(e.Install.Script, "#!/bin/") || e.Install.Container == "" || e.Install.Entrypoint == "" {
		t.Fatalf("install: %.80q %q %q", e.Install.Script, e.Install.Container, e.Install.Entrypoint)
	}
	var found bool
	for _, v := range e.Vars {
		if v.EnvVariable == "MINECRAFT_VERSION" {
			found = true
			if v.DefaultValue != "latest" || len(v.Rules) != 3 || v.Rules[2] != "max:20" || !v.UserEditable {
				t.Fatalf("var: %+v", v)
			}
		}
	}
	if !found {
		t.Fatal("MINECRAFT_VERSION missing")
	}
}

func TestPelicanV1(t *testing.T) {
	e := load(t, "pelican-ketting-plcn_v1.json")
	if e.Format != FormatPLCNv1 || e.UUID == "" || len(e.Tags) == 0 {
		t.Fatalf("%+v", e)
	}
	if len(e.Startup) != 1 || e.Startup[0].Name != "Default" {
		t.Fatalf("startup: %+v", e.Startup)
	}
	// Array-form rules.
	if r := e.Vars[0].Rules; len(r) < 2 || r[0] != "required" {
		t.Fatalf("rules: %+v", r)
	}
}

func TestPelicanV3(t *testing.T) {
	e := load(t, "pelican-velocity-plcn_v3.json")
	if e.Format != FormatPLCNv3 || len(e.Startup) != 1 || !strings.Contains(e.Startup[0].Command, "{{SERVER_MEMORY}}") {
		t.Fatalf("%+v", e.Startup)
	}
	if e.Config.StopCommand != "end" || e.Config.StartupDone[0] != "Done (" {
		t.Fatalf("config: %+v", e.Config)
	}
}

func TestUnsupportedVersion(t *testing.T) {
	for _, in := range []string{
		`{"meta":{"version":"PTDL_v9"},"name":"x"}`,
		`{"name":"x"}`,
	} {
		_, err := Parse(strings.NewReader(in))
		var uv *UnsupportedVersionError
		if !errors.As(err, &uv) {
			t.Fatalf("%s: got %v", in, err)
		}
	}
}

func TestInvalid(t *testing.T) {
	base := `{"meta":{"version":"PTDL_v2"},"name":"x","docker_images":{"A":"img"},"startup":"run"`
	cases := map[string]string{
		"not json":    `{`,
		"no name":     `{"meta":{"version":"PTDL_v2"}}`,
		"no images":   `{"meta":{"version":"PTDL_v2"},"name":"x","startup":"run"}`,
		"no startup":  `{"meta":{"version":"PTDL_v2"},"name":"x","docker_images":{"A":"img"}}`,
		"empty image": `{"meta":{"version":"PTDL_v2"},"name":"x","docker_images":{"A":""},"startup":"r"}`,
		"var no env":  base + `,"variables":[{"name":"a"}]}`,
		"dup var":     base + `,"variables":[{"env_variable":"A"},{"env_variable":"A"}]}`,
		"bad files":   base + `,"config":{"files":"{nope"}}`,
		"object dflt": base + `,"variables":[{"env_variable":"A","default_value":{}}]}`,
	}
	for name, in := range cases {
		if _, err := Parse(strings.NewReader(in)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestMinimalDefaults(t *testing.T) {
	in := `{"meta":{"version":"PTDL_v2"},"name":"x","docker_images":{"A":"img"},"startup":"run",
	"variables":[{"env_variable":"N","default_value":5,"rules":"required|integer"},{"env_variable":"B","default_value":null,"rules":null}]}`
	e, err := Parse(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if e.Vars[0].DefaultValue != "5" || len(e.Vars[0].Rules) != 2 || e.Vars[1].DefaultValue != "" {
		t.Fatalf("%+v", e.Vars)
	}
}

func TestPTDLv1Images(t *testing.T) {
	base := `{"meta":{"version":"PTDL_v1"},"name":"x","startup":"run",%s"variables":[]}`
	cases := map[string]string{
		`"image":"ghcr.io/a/b:1",`:            "ghcr.io/a/b:1",
		`"images":["ghcr.io/a/c:1","d:2"],`:   "ghcr.io/a/c:1",
		`"image":"old:1","images":["new:1"],`: "new:1",
	}
	for frag, want := range cases {
		e, err := Parse(strings.NewReader(fmt.Sprintf(base, frag)))
		if err != nil {
			t.Fatalf("%s: %v", frag, err)
		}
		if e.Images[0].Ref != want || e.Images[0].Name != want {
			t.Errorf("%s: got %+v", frag, e.Images)
		}
	}
	if _, err := Parse(strings.NewReader(fmt.Sprintf(base, ""))); err == nil {
		t.Error("expected error without any image")
	}
}
