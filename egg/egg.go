// Package egg reads Pterodactyl and Pelican egg exports into an internal model.
//
// Supported formats (meta.version): PTDL_v1, PTDL_v2, PLCN_v1, PLCN_v2, PLCN_v3.
// Only JSON exports are read; Pelican's YAML export is not supported yet.
// Parsing never starts anything; it only validates and converts data.
package egg

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Format identifiers found in meta.version.
const (
	FormatPTDLv1 = "PTDL_v1"
	FormatPTDLv2 = "PTDL_v2"
	FormatPLCNv1 = "PLCN_v1"
	FormatPLCNv2 = "PLCN_v2"
	FormatPLCNv3 = "PLCN_v3"
)

// maxEggSize bounds how much input Parse reads.
const maxEggSize = 8 << 20

// UnsupportedVersionError is returned for a missing or unknown meta.version.
type UnsupportedVersionError struct{ Version string }

func (e *UnsupportedVersionError) Error() string {
	if e.Version == "" {
		return "egg: meta.version is missing"
	}
	return fmt.Sprintf("egg: unsupported egg version %q (supported: PTDL_v1, PTDL_v2, PLCN_v1, PLCN_v2, PLCN_v3)", e.Version)
}

// Egg is the internal, format-independent model.
type Egg struct {
	Format      string
	Name        string
	Author      string
	UUID        string // empty for Pterodactyl eggs
	Description string
	Features    []string
	Tags        []string
	// Images in export order; the first is the default.
	Images       []Image
	FileDenylist []string
	// Startup commands in export order. Pterodactyl and Pelican v1/v2 have one
	// entry named "Default"; Pelican v3 may have several.
	Startup []StartupCommand
	Config  Config
	Install InstallScript
	Vars    []Variable
}

type Image struct {
	Name string
	Ref  string
}

type StartupCommand struct {
	Name    string
	Command string
}

// Config is the egg's process configuration.
type Config struct {
	Files       []ConfigFile
	StartupDone []string // console strings that mean "started"
	StopCommand string
	Logs        json.RawMessage
}

// ConfigFile describes edits to one file in the server directory.
type ConfigFile struct {
	Path   string
	Parser string
	Find   map[string]json.RawMessage
}

type InstallScript struct {
	Script     string
	Container  string
	Entrypoint string
}

type Variable struct {
	Name         string
	Description  string
	EnvVariable  string
	DefaultValue string
	UserViewable bool
	UserEditable bool
	Rules        []string // Laravel-style rules, e.g. "required", "max:20"
	FieldType    string
}

type rawEgg struct {
	Meta struct {
		Version string `json:"version"`
	} `json:"meta"`
	Name         string          `json:"name"`
	Author       string          `json:"author"`
	UUID         string          `json:"uuid"`
	Description  string          `json:"description"`
	Features     []string        `json:"features"`
	Tags         []string        `json:"tags"`
	DockerImages json.RawMessage `json:"docker_images"`
	// PTDL_v1 only: "images" (list) or the older single "image" string.
	LegacyImages []string        `json:"images"`
	LegacyImage  string          `json:"image"`
	FileDenylist []string        `json:"file_denylist"`
	Startup      string          `json:"startup"`
	StartupCmds  json.RawMessage `json:"startup_commands"`
	Config       struct {
		Files   json.RawMessage `json:"files"`
		Startup json.RawMessage `json:"startup"`
		Logs    json.RawMessage `json:"logs"`
		Stop    string          `json:"stop"`
	} `json:"config"`
	Scripts struct {
		Installation struct {
			Script     string `json:"script"`
			Container  string `json:"container"`
			Entrypoint string `json:"entrypoint"`
		} `json:"installation"`
	} `json:"scripts"`
	Variables []struct {
		Name         string          `json:"name"`
		Description  string          `json:"description"`
		EnvVariable  string          `json:"env_variable"`
		DefaultValue json.RawMessage `json:"default_value"`
		UserViewable bool            `json:"user_viewable"`
		UserEditable bool            `json:"user_editable"`
		Rules        json.RawMessage `json:"rules"`
		FieldType    string          `json:"field_type"`
	} `json:"variables"`
}

// Parse reads a JSON egg export.
func Parse(r io.Reader) (*Egg, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxEggSize+1))
	if err != nil {
		return nil, fmt.Errorf("egg: read: %w", err)
	}
	if len(data) > maxEggSize {
		return nil, errors.New("egg: input too large")
	}
	var raw rawEgg
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("egg: invalid JSON: %w", err)
	}

	switch raw.Meta.Version {
	case FormatPTDLv1, FormatPTDLv2, FormatPLCNv1, FormatPLCNv2, FormatPLCNv3:
	default:
		return nil, &UnsupportedVersionError{Version: raw.Meta.Version}
	}
	if strings.TrimSpace(raw.Name) == "" {
		return nil, errors.New("egg: name is missing")
	}

	e := &Egg{
		Format:       raw.Meta.Version,
		Name:         raw.Name,
		Author:       raw.Author,
		UUID:         raw.UUID,
		Description:  raw.Description,
		Features:     raw.Features,
		Tags:         raw.Tags,
		FileDenylist: raw.FileDenylist,
		Config:       Config{StopCommand: raw.Config.Stop, Logs: raw.Config.Logs},
		Install: InstallScript{
			Script:     raw.Scripts.Installation.Script,
			Container:  raw.Scripts.Installation.Container,
			Entrypoint: raw.Scripts.Installation.Entrypoint,
		},
	}

	if raw.Meta.Version == FormatPTDLv1 && len(raw.DockerImages) == 0 {
		// Same fallback as the Pterodactyl panel (EggParserService): "images"
		// if present, else the single "image"; the reference doubles as name.
		refs := raw.LegacyImages
		if raw.LegacyImages == nil {
			refs = []string{raw.LegacyImage}
		}
		for _, r := range refs {
			if r == "" {
				return nil, errors.New("egg: PTDL_v1 image is empty")
			}
			e.Images = append(e.Images, Image{Name: r, Ref: r})
		}
	} else if e.Images, err = parseImages(raw.DockerImages); err != nil {
		return nil, err
	}
	if len(e.Images) == 0 {
		return nil, errors.New("egg: docker_images is empty")
	}

	if raw.Startup != "" {
		e.Startup = append(e.Startup, StartupCommand{Name: "Default", Command: raw.Startup})
	}
	if cmds, err := parseOrdered(raw.StartupCmds); err != nil {
		return nil, fmt.Errorf("egg: startup_commands: %w", err)
	} else {
		for _, c := range cmds {
			e.Startup = append(e.Startup, StartupCommand{Name: c.k, Command: c.v})
		}
	}
	if len(e.Startup) == 0 {
		return nil, errors.New("egg: no startup command (startup or startup_commands)")
	}

	if e.Config.Files, err = parseConfigFiles(raw.Config.Files); err != nil {
		return nil, err
	}
	if e.Config.StartupDone, err = parseDone(raw.Config.Startup); err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	for i, v := range raw.Variables {
		if v.EnvVariable == "" {
			return nil, fmt.Errorf("egg: variables[%d] (%q): env_variable is missing", i, v.Name)
		}
		if seen[v.EnvVariable] {
			return nil, fmt.Errorf("egg: duplicate variable %q", v.EnvVariable)
		}
		seen[v.EnvVariable] = true
		def, err := scalarString(v.DefaultValue)
		if err != nil {
			return nil, fmt.Errorf("egg: variable %q: default_value: %w", v.EnvVariable, err)
		}
		rules, err := parseRules(v.Rules)
		if err != nil {
			return nil, fmt.Errorf("egg: variable %q: rules: %w", v.EnvVariable, err)
		}
		e.Vars = append(e.Vars, Variable{
			Name: v.Name, Description: v.Description, EnvVariable: v.EnvVariable,
			DefaultValue: def, UserViewable: v.UserViewable, UserEditable: v.UserEditable,
			Rules: rules, FieldType: v.FieldType,
		})
	}
	return e, nil
}

type kv struct{ k, v string }

// parseOrdered reads a JSON object of strings, keeping key order.
func parseOrdered(raw json.RawMessage) ([]kv, error) {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, errors.New("expected an object")
	}
	var out []kv
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var v string
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		out = append(out, kv{kt.(string), v})
	}
	return out, nil
}

func parseImages(raw json.RawMessage) ([]Image, error) {
	kvs, err := parseOrdered(raw)
	if err != nil {
		return nil, fmt.Errorf("egg: docker_images: %w", err)
	}
	out := make([]Image, 0, len(kvs))
	for _, p := range kvs {
		if strings.TrimSpace(p.v) == "" {
			return nil, fmt.Errorf("egg: docker_images: %q has an empty image", p.k)
		}
		out = append(out, Image{Name: p.k, Ref: p.v})
	}
	return out, nil
}

// embeddedJSON decodes a field that exports store as a JSON string containing
// JSON, but which may also be a plain object.
func embeddedJSON(raw json.RawMessage, dst any) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return err
		}
		if strings.TrimSpace(s) == "" {
			return nil
		}
		raw = json.RawMessage(s)
	}
	return json.Unmarshal(raw, dst)
}

func parseConfigFiles(raw json.RawMessage) ([]ConfigFile, error) {
	var m map[string]struct {
		Parser string                     `json:"parser"`
		Find   map[string]json.RawMessage `json:"find"`
	}
	if err := embeddedJSON(raw, &m); err != nil {
		return nil, fmt.Errorf("egg: config.files: %w", err)
	}
	paths := make([]string, 0, len(m))
	for p := range m {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	out := make([]ConfigFile, 0, len(paths))
	for _, p := range paths {
		out = append(out, ConfigFile{Path: p, Parser: m[p].Parser, Find: m[p].Find})
	}
	return out, nil
}

// parseDone accepts "done" as a string or a list of strings.
func parseDone(raw json.RawMessage) ([]string, error) {
	var m struct {
		Done json.RawMessage `json:"done"`
	}
	if err := embeddedJSON(raw, &m); err != nil {
		return nil, fmt.Errorf("egg: config.startup: %w", err)
	}
	if len(m.Done) == 0 {
		return nil, nil
	}
	var one string
	if json.Unmarshal(m.Done, &one) == nil {
		return []string{one}, nil
	}
	var many []string
	if err := json.Unmarshal(m.Done, &many); err != nil {
		return nil, errors.New("egg: config.startup.done must be a string or list of strings")
	}
	return many, nil
}

// parseRules accepts "a|b|c" or ["a","b","c"].
func parseRules(raw json.RawMessage) ([]string, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil, nil
	}
	var list []string
	if raw[0] == '[' {
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, err
		}
		return list, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	if s == "" {
		return nil, nil
	}
	// Note: a regex rule containing '|' would be split here; Pterodactyl
	// itself documents the same limitation for string-form rules.
	return strings.Split(s, "|"), nil
}

// scalarString turns a JSON string/number/bool/null into a string.
func scalarString(raw json.RawMessage) (string, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return "", nil
	}
	var s string
	if raw[0] == '"' {
		err := json.Unmarshal(raw, &s)
		return s, err
	}
	if raw[0] == '{' || raw[0] == '[' {
		return "", errors.New("expected a scalar")
	}
	return string(raw), nil
}
