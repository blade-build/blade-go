package bladectx

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/blade-build/blade-go/internal/config"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

// eval runs a Starlark expression with `blade` bound to m and returns the result.
func eval(t *testing.T, m starlark.Value, expr string) starlark.Value {
	t.Helper()
	thread := &starlark.Thread{Name: "test"}
	v, err := starlark.EvalOptions(&syntax.FileOptions{}, thread, "t.star", expr, starlark.StringDict{"blade": m})
	if err != nil {
		t.Fatalf("eval(%q): %v", expr, err)
	}
	return v
}

func TestHostInfo(t *testing.T) {
	if HostOS() == "" || HostArch() == "" {
		t.Fatal("HostOS/HostArch must be non-empty")
	}
	m := ConfigModule(config.New())
	if got := eval(t, m, "blade.host_os"); string(got.(starlark.String)) != HostOS() {
		t.Errorf("blade.host_os=%v", got)
	}
}

func TestPathModule(t *testing.T) {
	m := ConfigModule(config.New())
	cases := map[string]string{
		`blade.path.join('a', 'b', 'c')`:    "a/b/c",
		`blade.path.dirname('a/b/c.cc')`:    "a/b",
		`blade.path.basename('a/b/c.cc')`:   "c.cc",
		`blade.path.normpath('a/./b/../c')`: "a/c",
	}
	for expr, want := range cases {
		if got := eval(t, m, expr); string(got.(starlark.String)) != want {
			t.Errorf("%s = %v, want %q", expr, got, want)
		}
	}
	// splitext returns a (root, ext) tuple.
	tup := eval(t, m, `blade.path.splitext('a/b.proto')`).(starlark.Tuple)
	if string(tup[0].(starlark.String)) != "a/b" || string(tup[1].(starlark.String)) != ".proto" {
		t.Errorf("splitext=%v", tup)
	}
}

func TestGetenv(t *testing.T) {
	os.Setenv("BLADE_GO_TEST_ENV", "yes")
	defer os.Unsetenv("BLADE_GO_TEST_ENV")
	m := ConfigModule(config.New())
	if got := eval(t, m, `blade.getenv('BLADE_GO_TEST_ENV')`); string(got.(starlark.String)) != "yes" {
		t.Errorf("getenv set=%v", got)
	}
	if got := eval(t, m, `blade.getenv('BLADE_GO_NOPE', 'def')`); string(got.(starlark.String)) != "def" {
		t.Errorf("getenv default=%v", got)
	}
	if got := eval(t, m, `blade.getenv('BLADE_GO_NOPE')`); got != starlark.None {
		t.Errorf("getenv missing=%v, want None", got)
	}
}

func TestBuildModule(t *testing.T) {
	m := BuildModule("flare/base", "build_release", nil)
	if got := eval(t, m, `blade.cc_toolchain.target_os`); string(got.(starlark.String)) != HostOS() {
		t.Errorf("cc_toolchain.target_os=%v", got)
	}
	if got := eval(t, m, `blade.current_source_dir()`); string(got.(starlark.String)) != "flare/base" {
		t.Errorf("current_source_dir=%v", got)
	}
	if got := eval(t, m, `blade.current_target_dir()`); string(got.(starlark.String)) != "build_release/flare/base" {
		t.Errorf("current_target_dir=%v", got)
	}
}

func TestPathExistsRelAbs(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/f.txt", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	m := ConfigModule(config.New())
	bind := starlark.StringDict{"blade": m, "d": starlark.String(dir)}
	thread := &starlark.Thread{Name: "t"}
	run := func(expr string) starlark.Value {
		v, err := starlark.EvalOptions(&syntax.FileOptions{}, thread, "t.star", expr, bind)
		if err != nil {
			t.Fatalf("%s: %v", expr, err)
		}
		return v
	}
	if run(`blade.path.exists(d + '/f.txt')`) != starlark.True {
		t.Error("exists(existing) should be True")
	}
	if run(`blade.path.exists(d + '/nope')`) != starlark.False {
		t.Error("exists(missing) should be False")
	}
	if got := run(`blade.path.relpath('a/b/c', 'a')`); string(got.(starlark.String)) != "b/c" {
		t.Errorf("relpath=%v", got)
	}
	// abspath returns a native absolute path (Blade parity: os.path.abspath),
	// which is drive-lettered on Windows (C:\...\x), so check absoluteness
	// platform-neutrally rather than assuming a leading '/'.
	if got := run(`blade.path.abspath('x')`); !filepath.IsAbs(string(got.(starlark.String))) {
		t.Errorf("abspath not absolute: %v", got)
	}
}

func TestPathJoinRejectsNonString(t *testing.T) {
	thread := &starlark.Thread{Name: "t"}
	_, err := starlark.EvalOptions(&syntax.FileOptions{}, thread, "t.star",
		`blade.path.join('a', 3)`, starlark.StringDict{"blade": ConfigModule(config.New())})
	if err == nil {
		t.Fatal("expected join to reject a non-string argument")
	}
}

func starlarkStrHasPrefix(v starlark.Value, p string) bool {
	s, ok := v.(starlark.String)
	return ok && len(s) >= len(p) && string(s)[:len(p)] == p
}

func TestConfigModuleHasNoToolchain(t *testing.T) {
	// Mirrors Blade: cc_toolchain is not available in the config phase.
	thread := &starlark.Thread{Name: "test"}
	_, err := starlark.EvalOptions(&syntax.FileOptions{}, thread, "t.star",
		"blade.cc_toolchain", starlark.StringDict{"blade": ConfigModule(config.New())})
	if err == nil {
		t.Fatal("expected cc_toolchain to be absent in the config phase")
	}
}

type fakeConfig map[string]any

func (f fakeConfig) GetItem(section, item string) (any, bool) {
	v, ok := f[section+"."+item]
	return v, ok
}

func TestConfigGetItem(t *testing.T) {
	cfg := fakeConfig{
		"proto_library_config.protoc":        "MYPROTOC",
		"proto_library_config.protobuf_libs": []any{"#protobuf", "#pthread"},
	}
	m := BuildModule("pkg", "build_release", cfg)
	if got := eval(t, m, `blade.config.get_item('proto_library_config', 'protoc')`); string(got.(starlark.String)) != "MYPROTOC" {
		t.Errorf("get_item protoc=%v", got)
	}
	got := eval(t, m, `blade.config.get_item('proto_library_config', 'protobuf_libs')`).(*starlark.List)
	if got.Len() != 2 {
		t.Errorf("protobuf_libs len=%d", got.Len())
	}
	if v := eval(t, m, `blade.config.get_item('x', 'y')`); v != starlark.None {
		t.Errorf("absent get_item=%v, want None", v)
	}
}

func TestGoToStarlark(t *testing.T) {
	cases := []struct {
		in   any
		expr string
		want string
	}{
		{nil, "v == None", "True"},
		{true, "v == True", "True"},
		{int64(5), "v == 5", "True"},
		{3.5, "v == 3.5", "True"},
		{"hi", "v == 'hi'", "True"},
		{[]any{"a", int64(1)}, "v == ['a', 1]", "True"},
		{map[string]any{"k": "val"}, "v['k'] == 'val'", "True"},
	}
	for _, c := range cases {
		thread := &starlark.Thread{Name: "t"}
		out, err := starlark.EvalOptions(&syntax.FileOptions{}, thread, "t.star", c.expr,
			starlark.StringDict{"v": GoToStarlark(c.in)})
		if err != nil {
			t.Errorf("GoToStarlark(%v): %v", c.in, err)
			continue
		}
		if out.String() != c.want {
			t.Errorf("GoToStarlark(%v): %s = %s, want %s", c.in, c.expr, out, c.want)
		}
	}
}

func evalRaw(m starlark.Value, expr string) (starlark.Value, error) {
	return starlark.EvalOptions(&syntax.FileOptions{}, &starlark.Thread{Name: "t"}, "t.star", expr,
		starlark.StringDict{"blade": m})
}

func TestBuildVariables(t *testing.T) {
	cfg := config.New()
	cm := ConfigModule(cfg)
	bm := BuildModule("pkg", "build_release", cfg)

	// Config phase: set, then read (in both modules -- same store).
	if _, err := evalRaw(cm, "blade.set_variable('x', '1')"); err != nil {
		t.Fatalf("config set_variable: %v", err)
	}
	if got := eval(t, cm, "blade.get_variable('x')"); got.(starlark.String) != "1" {
		t.Errorf("config get = %v", got)
	}
	if got := eval(t, bm, "blade.get_variable('x')"); got.(starlark.String) != "1" {
		t.Errorf("build get = %v", got)
	}

	// set_variable is config-phase only: absent from the BUILD module.
	if _, err := evalRaw(bm, "blade.set_variable('y', '1')"); err == nil {
		t.Error("set_variable should be unavailable in BUILD phase")
	}

	// undeclared read: error without default, value with default.
	if _, err := evalRaw(bm, "blade.get_variable('nope')"); err == nil {
		t.Error("undeclared get without default should error")
	}
	if got := eval(t, bm, "blade.get_variable('nope', 'dflt')"); got.(starlark.String) != "dflt" {
		t.Errorf("default not honored: %v", got)
	}

	// --define wins over the declared value.
	cfg.ApplyDefines([]string{"x=99"})
	if got := eval(t, bm, "blade.get_variable('x')"); got.(starlark.String) != "99" {
		t.Errorf("--define did not win: %v", got)
	}
}

func TestGetenvIsConfigPhaseOnly(t *testing.T) {
	cfg := config.New()
	// config phase: getenv works
	if _, err := evalRaw(ConfigModule(cfg), "blade.getenv('PATH', 'x')"); err != nil {
		t.Errorf("config-phase getenv errored: %v", err)
	}
	// build phase: getenv errors (points to variables)
	if _, err := evalRaw(BuildModule("p", "b", cfg), "blade.getenv('PATH', 'x')"); err == nil {
		t.Error("build-phase getenv should error")
	}
}
