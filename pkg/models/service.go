package models

// Service represents a service configuration
type Service struct {
	Name         string            `json:"name"`
	Type         string            `json:"type"`
	Version      string            `json:"version"`
	Description  string            `json:"description,omitempty"`
	Containers   []Container       `json:"containers,omitempty"`
	Environment  map[string]string `json:"environment,omitempty"`
	Config       map[string]string `json:"config,omitempty"`
	Dependencies []string          `json:"dependencies,omitempty"`
	Enabled      bool              `json:"enabled"`
}

// ServiceStatus represents the status of a service
type ServiceStatus struct {
	Name      string `json:"name"`
	Status    string `json:"status"`           // running, stopped, error
	Health    string `json:"health,omitempty"` // healthy, unhealthy, unknown
	StartTime string `json:"startTime,omitempty"`
	Error     string `json:"error,omitempty"`
}
