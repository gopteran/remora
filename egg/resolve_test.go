package egg

import (
	"errors"
	"strings"
	"testing"
)

func TestResolveDefaults(t *testing.T) {
	e := load(t, "pterodactyl-paper.json")
	r, err := e.Resolve(nil, ResolveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Image != "ghcr.io/pterodactyl/yolks:java_25" {
		t.Errorf("image = %q", r.Image)
	}
	if !strings.Contains(r.Startup, "{{SERVER_JARFILE}}") {
		t.Errorf("startup = %q", r.Startup)
	}
	if r.StopCommand != "stop" {
		t.Errorf("stop = %q", r.StopCommand)
	}
	if r.Env["MINECRAFT_VERSION"] != "latest" {
		t.Errorf("env = %v", r.Env)
	}
}

func TestResolveOverrideAndSelect(t *testing.T) {
	e := load(t, "pterodactyl-paper.json")
	r, err := e.Resolve(map[string]string{"MINECRAFT_VERSION": "1.21.4"}, ResolveOptions{ImageName: "Java 21"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Env["MINECRAFT_VERSION"] != "1.21.4" || r.Image != "ghcr.io/pterodactyl/yolks:java_21" {
		t.Errorf("got %+v", r)
	}
	if _, err := e.Resolve(nil, ResolveOptions{ImageName: "Java 1"}); err == nil {
		t.Error("unknown image accepted")
	}
	if _, err := e.Resolve(nil, ResolveOptions{StartupName: "nope"}); err == nil {
		t.Error("unknown startup accepted")
	}
}

func TestResolveVariableErrors(t *testing.T) {
	e := load(t, "pterodactyl-paper.json")
	_, err := e.Resolve(map[string]string{
		"MINECRAFT_VERSION": strings.Repeat("x", 21), // max:20
		"SERVER_JARFILE":    "",                      // required
		"NOPE":              "1",
	}, ResolveOptions{})
	var ve *VariableError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v", err)
	}
	for _, want := range []string{"MINECRAFT_VERSION: must be at most 20 characters", "SERVER_JARFILE: is required", "NOPE: unknown variable"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %q", want, err)
		}
	}
}

func TestResolveRegexAndPelican(t *testing.T) {
	e := load(t, "pelican-velocity-plcn_v3.json")
	if _, err := e.Resolve(map[string]string{"SERVER_JARFILE": "evil;rm.sh"}, ResolveOptions{}); err == nil || !strings.Contains(err.Error(), "invalid format") {
		t.Errorf("err = %v", err)
	}
	if _, err := e.Resolve(map[string]string{"SERVER_JARFILE": "my-proxy.jar", "USER_AGENT": "remora-test"}, ResolveOptions{}); err != nil {
		t.Error(err)
	}
}

func TestCheckRules(t *testing.T) {
	cases := []struct {
		rules []string
		val   string
		ok    bool
	}{
		{[]string{"required"}, "", false},
		{[]string{"nullable", "string", "max:3"}, "", true},
		{[]string{"integer", "min:1", "max:10"}, "5", true},
		{[]string{"integer", "min:1", "max:10"}, "11", false},
		{[]string{"integer"}, "abc", false},
		{[]string{"numeric"}, "1.5", true},
		{[]string{"boolean"}, "yes", false},
		{[]string{"boolean"}, "true", true},
		{[]string{"in:a,b"}, "c", false},
		{[]string{"in:a,b"}, "b", true},
		{[]string{"regex:/^a+$/i"}, "AAA", true},
		{[]string{"regex:/^a+$/"}, "b", false},
		{[]string{"someUnknownRule:1"}, "x", true},
	}
	for _, c := range cases {
		if err := checkRules(c.rules, c.val); (err == nil) != c.ok {
			t.Errorf("checkRules(%v, %q) = %v, want ok=%v", c.rules, c.val, err, c.ok)
		}
	}
}
