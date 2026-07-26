// Package config captures the configuration-function calls from BLADE_ROOT and
// blade.conf (cc_config, proto_library_config, cc_toolchain_config, ...).
//
// The loader records each call verbatim; interpretation (merge semantics,
// deferred lambda evaluation) is left to later phases. Attribute values may
// include Starlark callables (the `lambda blade: ...` deferred-config idiom),
// stored as-is for evaluation once the build-phase `blade` context exists.
package config

import "fmt"

// Section is one configuration-function call and its keyword arguments.
type Section struct {
	Name  string         // "cc_config", "cc_toolchain_config", ...
	Attrs map[string]any // keyword args (Starlark converted; may hold callables)
	Pos   string         // source location
}

// Config accumulates configuration calls in call order, plus the build variables
// BLADE_ROOT declares (blade.set_variable) and any command-line --define overrides.
type Config struct {
	sections  []Section
	variables map[string]any    // BLADE_ROOT-declared build variables
	defines   map[string]string // command-line --define name=value overrides
}

// New returns an empty Config.
func New() *Config { return &Config{variables: map[string]any{}, defines: map[string]string{}} }

// SetVariable declares a build variable (BLADE_ROOT config phase). Re-declaring a
// name without override is an error, so an accidental double-set across included
// config files is caught rather than silently taking the last value.
func (c *Config) SetVariable(name string, value any, override bool) error {
	if c.variables == nil {
		c.variables = map[string]any{}
	}
	if _, ok := c.variables[name]; ok && !override {
		return fmt.Errorf("variable %q is already set; pass override=True to redefine it", name)
	}
	c.variables[name] = value
	return nil
}

// GetVariable returns a build variable's value. A command-line --define wins over
// the declared value. ok reports whether the name is declared (or --define'd).
func (c *Config) GetVariable(name string) (any, bool) {
	if v, ok := c.defines[name]; ok {
		return v, true
	}
	v, ok := c.variables[name]
	return v, ok
}

// ApplyDefines records command-line `--define name=value` overrides (string
// values). Call before BLADE_ROOT runs so a config-phase get_variable sees them.
func (c *Config) ApplyDefines(defines []string) error {
	if c.defines == nil {
		c.defines = map[string]string{}
	}
	for _, d := range defines {
		name, value, found := splitDefine(d)
		if !found {
			return fmt.Errorf("--define expects name=value, got %q", d)
		}
		c.defines[name] = value
	}
	return nil
}

// ValidateDefines errors on any --define that overrides no declared variable, so
// the variable namespace stays defined solely by BLADE_ROOT. Call after config.
func (c *Config) ValidateDefines() error {
	for name := range c.defines {
		if _, ok := c.variables[name]; !ok {
			return fmt.Errorf("--define %s=... overrides an undeclared variable; declare it in BLADE_ROOT with blade.set_variable(%q, ...)", name, name)
		}
	}
	return nil
}

// Note: unlike Python Blade (which caches per-target ninja and must fold the
// resolved variables into its config digest), blade-go regenerates build.ninja
// wholesale from freshly-evaluated BUILD files every run, so a variable change is
// always reflected -- no fingerprint plumbing is needed here.

func splitDefine(d string) (name, value string, ok bool) {
	for i := 0; i < len(d); i++ {
		if d[i] == '=' {
			if i == 0 {
				return "", "", false
			}
			return d[:i], d[i+1:], true
		}
	}
	return "", "", false
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j-1] > s[j]; j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}

// Record appends a configuration call.
func (c *Config) Record(name string, attrs map[string]any, pos string) {
	c.sections = append(c.sections, Section{Name: name, Attrs: attrs, Pos: pos})
}

// Sections returns all recorded calls in order.
func (c *Config) Sections() []Section { return c.sections }

// Named returns the calls with the given function name (some, like
// cc_toolchain_config, are called more than once).
func (c *Config) Named(name string) []Section {
	var out []Section
	for _, s := range c.sections {
		if s.Name == name {
			out = append(out, s)
		}
	}
	return out
}

// GetItem returns config item `item` from section `section` (the last call
// wins), matching Blade's blade.config.get_item. The boolean reports presence.
func (c *Config) GetItem(section, item string) (any, bool) {
	for i := len(c.sections) - 1; i >= 0; i-- {
		if c.sections[i].Name == section {
			if v, ok := c.sections[i].Attrs[item]; ok {
				return v, true
			}
		}
	}
	return nil, false
}
