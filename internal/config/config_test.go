package config

import "testing"

func TestConfig(t *testing.T) {
	c := New()
	if len(c.Sections()) != 0 {
		t.Fatal("new config should be empty")
	}
	c.Record("cc_config", map[string]any{"cxxflags": []any{"-std=c++17"}}, "BLADE_ROOT:3")
	c.Record("cc_toolchain_config", map[string]any{"name": "msvc"}, "BLADE_ROOT:10")
	c.Record("cc_toolchain_config", map[string]any{"name": "gcc"}, "BLADE_ROOT:14")

	if got := len(c.Sections()); got != 3 {
		t.Fatalf("Sections=%d, want 3", got)
	}
	if got := c.Named("cc_config"); len(got) != 1 || got[0].Pos != "BLADE_ROOT:3" {
		t.Errorf("Named(cc_config)=%v", got)
	}
	tc := c.Named("cc_toolchain_config")
	if len(tc) != 2 {
		t.Fatalf("Named(cc_toolchain_config)=%d, want 2 (repeated calls)", len(tc))
	}
	if tc[0].Attrs["name"] != "msvc" || tc[1].Attrs["name"] != "gcc" {
		t.Errorf("toolchain order wrong: %v", tc)
	}
	if got := c.Named("absent"); got != nil {
		t.Errorf("Named(absent)=%v, want nil", got)
	}
}

func TestGetItem(t *testing.T) {
	c := New()
	c.Record("cc_config", map[string]any{"opt": "old"}, "p:1")
	c.Record("cc_config", map[string]any{"opt": "new", "flag": int64(2)}, "p:2")
	if v, ok := c.GetItem("cc_config", "opt"); !ok || v != "new" {
		t.Errorf("GetItem opt=%v,%v want new (last wins)", v, ok)
	}
	if v, ok := c.GetItem("cc_config", "flag"); !ok || v != int64(2) {
		t.Errorf("GetItem flag=%v,%v", v, ok)
	}
	if _, ok := c.GetItem("cc_config", "absent"); ok {
		t.Error("absent item should report ok=false")
	}
	if _, ok := c.GetItem("no_section", "x"); ok {
		t.Error("absent section should report ok=false")
	}
}

func TestBuildVariables(t *testing.T) {
	c := New()
	if err := c.SetVariable("x", "1", false); err != nil {
		t.Fatal(err)
	}
	if v, ok := c.GetVariable("x"); !ok || v != "1" {
		t.Errorf("GetVariable x = %v, %v", v, ok)
	}
	// duplicate set without override errors; value unchanged
	if err := c.SetVariable("x", "2", false); err == nil {
		t.Error("duplicate set without override should error")
	}
	if v, _ := c.GetVariable("x"); v != "1" {
		t.Errorf("value changed after failed set: %v", v)
	}
	// override works
	if err := c.SetVariable("x", "2", true); err != nil {
		t.Fatal(err)
	}
	if v, _ := c.GetVariable("x"); v != "2" {
		t.Errorf("override didn't take: %v", v)
	}
	// undeclared read
	if _, ok := c.GetVariable("nope"); ok {
		t.Error("undeclared variable reported present")
	}
}

func TestDefines(t *testing.T) {
	c := New()
	c.SetVariable("flag", "0", false)
	if err := c.ApplyDefines([]string{"flag=1"}); err != nil {
		t.Fatal(err)
	}
	if v, _ := c.GetVariable("flag"); v != "1" {
		t.Errorf("--define didn't win: %v", v)
	}
	if err := c.ValidateDefines(); err != nil {
		t.Errorf("validate rejected a declared override: %v", err)
	}
	// undeclared --define fails validation
	c2 := New()
	c2.ApplyDefines([]string{"undeclared=1"})
	if err := c2.ValidateDefines(); err == nil {
		t.Error("undeclared --define should fail validation")
	}
	// malformed --define
	if err := New().ApplyDefines([]string{"noequals"}); err == nil {
		t.Error("malformed --define should error")
	}
}
