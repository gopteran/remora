package models

// Container represents a container configuration
type Container struct {
	Name        string            `json:"name"`
	Image       string            `json:"image"`
	Tag         string            `json:"tag"`
	Environment map[string]string `json:"environment,omitempty"`
	Volumes     []string          `json:"volumes,omitempty"`
	Ports       []string          `json:"ports,omitempty"`
	Command     []string          `json:"command,omitempty"`
	WorkingDir  string            `json:"workingDir,omitempty"`
	Network     string            `json:"network,omitempty"`
}

// BuildOptions represents options for building a container
type BuildOptions struct {
	Dockerfile  string            `json:"dockerfile"`
	Context     string            `json:"context"`
	Tags        []string          `json:"tags"`
	BuildArgs   map[string]string `json:"buildArgs,omitempty"`
	NoCache     bool              `json:"noCache,omitempty"`
	PullParent  bool              `json:"pullParent,omitempty"`
	ForceRemove bool              `json:"forceRemove,omitempty"`
}

// PushOptions represents options for pushing a container image
type PushOptions struct {
	Image      string `json:"image"`
	Tag        string `json:"tag"`
	Registry   string `json:"registry,omitempty"`
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	SkipVerify bool   `json:"skipVerify,omitempty"`
}
