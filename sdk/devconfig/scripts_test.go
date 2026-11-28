package devconfig

import (
	"reflect"
	"testing"

	"gopkg.in/yaml.v2"
)

func TestCompareScripts(t *testing.T) {
	running := mustJSON(t, `{
		"sys": {},
		"scripts": {
			"same": {"enable": true, "running": true, "code": "a"},
			"stopped": {"enable": true, "running": false, "code": "b"},
			"edited": {"enable": false, "running": false, "code": "old"},
			"unmanaged": {"enable": true, "running": true, "code": "x"}
		}
	}`)

	r, err := Compare(running, mustJSON(t, `{"scripts": {
		"same": {"enable": true, "code": "a"},
		"stopped": {"enable": true, "code": "b"},
		"edited": {"enable": true, "code": "new"},
		"missing": {"enable": true, "code": "c"}
	}}`))
	if err != nil {
		t.Fatal(err)
	}
	wantDrift := []string{
		"~ scripts.edited.code: " + CodeHash("old") + " -> " + CodeHash("new"),
		"~ scripts.edited.enable: false -> true",
		"~ scripts.edited.running: false -> true",
		"~ scripts.missing: absent -> present",
		"~ scripts.stopped.running: false -> true",
	}
	if !reflect.DeepEqual(r.Drift, wantDrift) {
		t.Errorf("drift\ngot  %q\nwant %q", r.Drift, wantDrift)
	}
	if want := []string{"scripts"}; !reflect.DeepEqual(r.Changed, want) {
		t.Errorf("changed got %q, want %q", r.Changed, want)
	}

	t.Run("in sync", func(t *testing.T) {
		r, err := Compare(running, mustJSON(t, `{"scripts": {"same": {"enable": true, "code": "a"}}}`))
		if err != nil {
			t.Fatal(err)
		}
		if !r.Equal() {
			t.Errorf("got %+v, want equal", r)
		}
	})

	t.Run("disabled script that is not running is in sync", func(t *testing.T) {
		r, err := Compare(running, mustJSON(t, `{"scripts": {"unmanaged": {"enable": false, "code": "x"}}}`))
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"~ scripts.unmanaged.enable: true -> false"}; !reflect.DeepEqual(r.Drift, want) {
			t.Errorf("drift got %q, want %q", r.Drift, want)
		}
	})

	t.Run("unknown key is an error", func(t *testing.T) {
		if _, err := Compare(running, mustJSON(t, `{"scripts": {"same": {"enable": true, "cod": "a"}}}`)); err == nil {
			t.Error("want error")
		}
	})
}

func TestDesiredScriptsFromYAML(t *testing.T) {
	var c Config
	if err := yaml.Unmarshal([]byte("scripts:\n  sync:\n    enable: true\n    code: |\n      let a = 1;\n"), &c); err != nil {
		t.Fatal(err)
	}
	got, err := DesiredScripts(c[ScriptsKey])
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]Script{"sync": {Enable: true, Code: "let a = 1;\n"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
