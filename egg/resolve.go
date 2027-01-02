package egg

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// VariableError lists every problem found while resolving variables, so a
// caller can report them all at once.
type VariableError struct{ Problems []string }

func (e *VariableError) Error() string { return "invalid variables: " + strings.Join(e.Problems, "; ") }

// Resolved is what a server needs from an egg once variables are applied.
type Resolved struct {
	Image       string
	Startup     string // still contains {{VAR}} placeholders; the environment factory substitutes them
	StopCommand string
	Env         map[string]string
	// Install is the egg's install script with its container image and
	// entrypoint; Script is empty when the egg has none. Running it is not
	// implemented yet (see docs/compat.md).
	Install InstallScript
}

// ResolveOptions selects between the egg's images and startup commands.
// Empty values pick the first (default) entry.
type ResolveOptions struct {
	ImageName   string
	StartupName string
}

// Resolve picks the image and startup command and validates vars against the
// egg's variable rules. Unset variables fall back to the egg's default.
// Unknown variable names are an error. Only a subset of the Laravel rules is
// enforced (see checkRules); other rules are ignored.
func (e *Egg) Resolve(vars map[string]string, opt ResolveOptions) (*Resolved, error) {
	img, err := pickImage(e.Images, opt.ImageName)
	if err != nil {
		return nil, err
	}
	startup, err := pickStartup(e.Startup, opt.StartupName)
	if err != nil {
		return nil, err
	}

	known := make(map[string]bool, len(e.Vars))
	for _, v := range e.Vars {
		known[v.EnvVariable] = true
	}
	var problems []string
	for name := range vars {
		if !known[name] {
			problems = append(problems, fmt.Sprintf("%s: unknown variable", name))
		}
	}

	env := make(map[string]string, len(e.Vars))
	for _, v := range e.Vars {
		val, given := vars[v.EnvVariable]
		if !given {
			val = v.DefaultValue
		}
		if err := checkRules(v.Rules, val); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", v.EnvVariable, err))
			continue
		}
		env[v.EnvVariable] = val
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return nil, &VariableError{Problems: problems}
	}
	return &Resolved{Image: img, Startup: startup, StopCommand: e.Config.StopCommand, Env: env, Install: e.Install}, nil
}

func pickImage(imgs []Image, name string) (string, error) {
	if name == "" {
		return imgs[0].Ref, nil
	}
	for _, i := range imgs {
		if i.Name == name {
			return i.Ref, nil
		}
	}
	return "", fmt.Errorf("egg has no image named %q", name)
}

func pickStartup(cmds []StartupCommand, name string) (string, error) {
	if name == "" {
		return cmds[0].Command, nil
	}
	for _, c := range cmds {
		if c.Name == name {
			return c.Command, nil
		}
	}
	return "", fmt.Errorf("egg has no startup command named %q", name)
}

// checkRules enforces required, nullable, string, integer, numeric, boolean,
// min, max, in and regex. An empty value passes unless "required" is set;
// any other rule is skipped for empty values, like Laravel's nullable.
func checkRules(rules []string, val string) error {
	var required bool
	for _, r := range rules {
		if r == "required" {
			required = true
		}
	}
	if val == "" {
		if required {
			return errors.New("is required")
		}
		return nil
	}

	var numeric bool
	for _, r := range rules {
		if r == "integer" || r == "numeric" {
			numeric = true
		}
	}
	for _, r := range rules {
		name, arg, _ := strings.Cut(r, ":")
		switch name {
		case "integer":
			if _, err := strconv.ParseInt(val, 10, 64); err != nil {
				return errors.New("must be an integer")
			}
		case "numeric":
			if _, err := strconv.ParseFloat(val, 64); err != nil {
				return errors.New("must be a number")
			}
		case "boolean":
			switch val {
			case "0", "1", "true", "false":
			default:
				return errors.New("must be true, false, 0 or 1")
			}
		case "min", "max":
			limit, err := strconv.ParseFloat(arg, 64)
			if err != nil {
				continue // malformed rule in the egg; ignore it
			}
			var size float64
			if numeric {
				size, err = strconv.ParseFloat(val, 64)
				if err != nil {
					continue // already reported by the type rule
				}
			} else {
				size = float64(utf8.RuneCountInString(val))
			}
			if name == "min" && size < limit {
				return fmt.Errorf("must be at least %s%s", arg, unit(numeric))
			}
			if name == "max" && size > limit {
				return fmt.Errorf("must be at most %s%s", arg, unit(numeric))
			}
		case "in":
			ok := false
			for _, a := range strings.Split(arg, ",") {
				if a == val {
					ok = true
					break
				}
			}
			if !ok {
				return fmt.Errorf("must be one of: %s", strings.ReplaceAll(arg, ",", ", "))
			}
		case "regex":
			re, err := compileLaravelRegex(arg)
			if err != nil {
				continue // Go's RE2 cannot express every PCRE pattern; do not block on those
			}
			if !re.MatchString(val) {
				return errors.New("has an invalid format")
			}
		}
	}
	return nil
}

func unit(numeric bool) string {
	if numeric {
		return ""
	}
	return " characters"
}

// compileLaravelRegex handles "/pattern/flags" as used in regex: rules.
func compileLaravelRegex(s string) (*regexp.Regexp, error) {
	if len(s) < 2 || s[0] != '/' {
		return nil, errors.New("not a delimited pattern")
	}
	end := strings.LastIndexByte(s, '/')
	if end < 1 {
		return nil, errors.New("not a delimited pattern")
	}
	pat, flags := s[1:end], s[end+1:]
	for _, f := range flags {
		if f != 'i' && f != 'm' && f != 's' {
			return nil, errors.New("unsupported flag")
		}
	}
	if flags != "" {
		pat = "(?" + flags + ")" + pat
	}
	return regexp.Compile(pat)
}
