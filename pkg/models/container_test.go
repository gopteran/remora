package models

import (
	"testing"
)

func TestContainer(t *testing.T) {
	container := Container{
		Name:  "test-container",
		Image: "nginx",
		Tag:   "latest",
		Environment: map[string]string{
			"ENV_VAR": "value",
		},
		Volumes:    []string{"/host:/container"},
		Ports:      []string{"80:80"},
		Command:    []string{"nginx", "-g", "daemon off;"},
		WorkingDir: "/app",
		Network:    "bridge",
	}

	if container.Name != "test-container" {
		t.Errorf("expected Name 'test-container', got %q", container.Name)
	}

	if container.Image != "nginx" {
		t.Errorf("expected Image 'nginx', got %q", container.Image)
	}

	if container.Tag != "latest" {
		t.Errorf("expected Tag 'latest', got %q", container.Tag)
	}

	if container.Environment["ENV_VAR"] != "value" {
		t.Errorf("expected Environment ENV_VAR 'value', got %q", container.Environment["ENV_VAR"])
	}

	if len(container.Volumes) != 1 || container.Volumes[0] != "/host:/container" {
		t.Errorf("expected Volumes ['/host:/container'], got %v", container.Volumes)
	}

	if len(container.Ports) != 1 || container.Ports[0] != "80:80" {
		t.Errorf("expected Ports ['80:80'], got %v", container.Ports)
	}

	if len(container.Command) != 3 || container.Command[0] != "nginx" {
		t.Errorf("expected Command ['nginx', '-g', 'daemon off;'], got %v", container.Command)
	}

	if container.WorkingDir != "/app" {
		t.Errorf("expected WorkingDir '/app', got %q", container.WorkingDir)
	}

	if container.Network != "bridge" {
		t.Errorf("expected Network 'bridge', got %q", container.Network)
	}
}

func TestBuildOptions(t *testing.T) {
	buildOpts := BuildOptions{
		Dockerfile: "Dockerfile.test",
		Context:    "./app",
		Tags:       []string{"myapp:latest", "myapp:v1.0"},
		BuildArgs: map[string]string{
			"ARG1": "value1",
			"ARG2": "value2",
		},
		NoCache:     true,
		PullParent:  true,
		ForceRemove: true,
	}

	if buildOpts.Dockerfile != "Dockerfile.test" {
		t.Errorf("expected Dockerfile 'Dockerfile.test', got %q", buildOpts.Dockerfile)
	}

	if buildOpts.Context != "./app" {
		t.Errorf("expected Context './app', got %q", buildOpts.Context)
	}

	if len(buildOpts.Tags) != 2 {
		t.Errorf("expected 2 tags, got %d", len(buildOpts.Tags))
	}

	if buildOpts.Tags[0] != "myapp:latest" || buildOpts.Tags[1] != "myapp:v1.0" {
		t.Errorf("expected tags ['myapp:latest', 'myapp:v1.0'], got %v", buildOpts.Tags)
	}

	if buildOpts.BuildArgs["ARG1"] != "value1" {
		t.Errorf("expected BuildArgs ARG1 'value1', got %q", buildOpts.BuildArgs["ARG1"])
	}

	if !buildOpts.NoCache {
		t.Error("expected NoCache to be true")
	}

	if !buildOpts.PullParent {
		t.Error("expected PullParent to be true")
	}

	if !buildOpts.ForceRemove {
		t.Error("expected ForceRemove to be true")
	}
}

func TestPushOptions(t *testing.T) {
	pushOpts := PushOptions{
		Image:      "myapp",
		Tag:        "v1.0",
		Registry:   "docker.io",
		Username:   "testuser",
		Password:   "testpass",
		SkipVerify: true,
	}

	if pushOpts.Image != "myapp" {
		t.Errorf("expected Image 'myapp', got %q", pushOpts.Image)
	}

	if pushOpts.Tag != "v1.0" {
		t.Errorf("expected Tag 'v1.0', got %q", pushOpts.Tag)
	}

	if pushOpts.Registry != "docker.io" {
		t.Errorf("expected Registry 'docker.io', got %q", pushOpts.Registry)
	}

	if pushOpts.Username != "testuser" {
		t.Errorf("expected Username 'testuser', got %q", pushOpts.Username)
	}

	if pushOpts.Password != "testpass" {
		t.Errorf("expected Password 'testpass', got %q", pushOpts.Password)
	}

	if !pushOpts.SkipVerify {
		t.Error("expected SkipVerify to be true")
	}
}

func TestContainerDefaults(t *testing.T) {
	container := Container{
		Name:  "minimal-container",
		Image: "alpine",
	}

	// Test that optional fields can be omitted
	if container.Tag == "" {
		// This is expected - tag is optional
	}

	if container.Environment == nil {
		// This is expected - environment is optional
	}

	if container.Volumes == nil {
		// This is expected - volumes is optional
	}

	if container.Ports == nil {
		// This is expected - ports is optional
	}

	if container.Command == nil {
		// This is expected - command is optional
	}

	if container.WorkingDir == "" {
		// This is expected - workingDir is optional
	}

	if container.Network == "" {
		// This is expected - network is optional
	}
}

func TestBuildOptionsDefaults(t *testing.T) {
	buildOpts := BuildOptions{
		Dockerfile: "Dockerfile",
		Context:    ".",
	}

	// Test that optional fields have expected default values
	if buildOpts.NoCache {
		t.Error("expected NoCache to be false by default")
	}

	if buildOpts.PullParent {
		t.Error("expected PullParent to be false by default")
	}

	if buildOpts.ForceRemove {
		t.Error("expected ForceRemove to be false by default")
	}

	if buildOpts.BuildArgs == nil {
		// This is expected - buildArgs is optional
	}

	if buildOpts.Tags == nil {
		// This is expected - tags is optional
	}
}

func TestPushOptionsDefaults(t *testing.T) {
	pushOpts := PushOptions{
		Image: "myapp",
		Tag:   "latest",
	}

	// Test that optional fields can be omitted
	if pushOpts.Registry == "" {
		// This is expected - registry is optional
	}

	if pushOpts.Username == "" {
		// This is expected - username is optional
	}

	if pushOpts.Password == "" {
		// This is expected - password is optional
	}

	if pushOpts.SkipVerify {
		t.Error("expected SkipVerify to be false by default")
	}
}
