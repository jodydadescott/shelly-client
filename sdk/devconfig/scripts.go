package devconfig

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// ScriptsKey is the Config key for scripts. It is not part of Shelly.GetConfig. Its value maps a
// script name to {enable: bool, code: string}; the running config also has running: bool.
// Scripts are matched by name; scripts on the device that the desired config does not name are
// left alone. An enabled script that is not running counts as drift, so setting it starts it.
const ScriptsKey = "scripts"

// Script is one desired script.
type Script struct {
	Enable bool
	Code   string
}

// DesiredScripts decodes the value of ScriptsKey.
func DesiredScripts(v any) (map[string]Script, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s must map a script name to {enable, code}", ScriptsKey)
	}
	out := make(map[string]Script, len(m))
	for name, sv := range m {
		sm, ok := sv.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s.%s must be an object like {enable: true, code: ...}", ScriptsKey, name)
		}
		var s Script
		for k, f := range sm {
			switch k {
			case "enable":
				b, ok := f.(bool)
				if !ok {
					return nil, fmt.Errorf("%s.%s.enable must be true or false", ScriptsKey, name)
				}
				s.Enable = b
			case "code":
				c, ok := f.(string)
				if !ok {
					return nil, fmt.Errorf("%s.%s.code must be a string", ScriptsKey, name)
				}
				s.Code = c
			default:
				return nil, fmt.Errorf("%s.%s: unknown key %q (want enable, code)", ScriptsKey, name, k)
			}
		}
		out[name] = s
	}
	return out, nil
}

// compareScripts adds drift for desired scripts. Code is shown as a short hash.
func compareScripts(running, desired any, r *Result) error {
	want, err := DesiredScripts(desired)
	if err != nil {
		return err
	}
	have, _ := running.(map[string]any)

	for _, name := range sortedKeys(want) {
		w := want[name]
		path := ScriptsKey + "." + name
		h, ok := have[name].(map[string]any)
		if !ok {
			r.Drift = append(r.Drift, "~ "+path+": absent -> present")
			continue
		}
		if code, _ := h["code"].(string); code != w.Code {
			r.Drift = append(r.Drift, "~ "+path+".code: "+CodeHash(code)+" -> "+CodeHash(w.Code))
		}
		if enable, _ := h["enable"].(bool); enable != w.Enable {
			r.Drift = append(r.Drift, fmt.Sprintf("~ %s.enable: %t -> %t", path, enable, w.Enable))
		}
		if isRunning, _ := h["running"].(bool); w.Enable && !isRunning {
			r.Drift = append(r.Drift, "~ "+path+".running: false -> true")
		}
	}
	return nil
}

// CodeHash returns a short hash of script code for drift lines.
func CodeHash(code string) string {
	sum := sha256.Sum256([]byte(code))
	return "sha256:" + hex.EncodeToString(sum[:])[:12]
}
