package shelly

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jodydadescott/shelly-client/sdk/devconfig"
	msg_types "github.com/jodydadescott/shelly-client/sdk/msghandlers/types"
)

// putCodeChunk is the most code sent in one Script.PutCode call.
const putCodeChunk = 1024

type scriptInfo struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Enable  bool   `json:"enable"`
	Running bool   `json:"running"`
}

func (t *Client) listScripts(ctx context.Context) ([]scriptInfo, error) {
	raw, err := t.Call(ctx, "Script.List", nil)
	if err != nil {
		return nil, err
	}
	var res struct {
		Scripts []scriptInfo `json:"scripts"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, getErr("Script.List", err)
	}
	return res.Scripts, nil
}

// getScriptCode returns a script's code. A script that has never been given code has no file on
// some firmware (Script.GetCode fails with -113 "Failed to open file"); its code is empty.
func (t *Client) getScriptCode(ctx context.Context, id int) (string, error) {
	var code []byte
	for {
		raw, err := t.Call(ctx, "Script.GetCode", map[string]any{"id": id, "offset": len(code)})
		var rpcErr *msg_types.Error
		if len(code) == 0 && errors.As(err, &rpcErr) && rpcErr.Code == -113 && strings.Contains(rpcErr.Message, "Failed to open file") {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		var res struct {
			Data string `json:"data"`
			Left int    `json:"left"`
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			return "", getErr("Script.GetCode", err)
		}
		code = append(code, res.Data...)
		if res.Left == 0 || res.Data == "" {
			return string(code), nil
		}
	}
}

// getScripts returns the running scripts in the devconfig.ScriptsKey shape. Where two scripts have
// the same name, the one with the lowest id is used.
func (t *Client) getScripts(ctx context.Context) (map[string]any, error) {
	scripts, err := t.listScripts(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	for _, s := range scripts {
		if _, ok := out[s.Name]; ok {
			continue
		}
		code, err := t.getScriptCode(ctx, s.ID)
		if err != nil {
			return nil, err
		}
		out[s.Name] = map[string]any{"enable": s.Enable, "running": s.Running, "code": code}
	}
	return out, nil
}

// setScripts makes each desired script exist with the desired code and enable flag, and runs the
// enabled ones. A script whose code changes is stopped first and restarted after.
func (t *Client) setScripts(ctx context.Context, desired any) error {
	want, err := devconfig.DesiredScripts(desired)
	if err != nil {
		return err
	}
	scripts, err := t.listScripts(ctx)
	if err != nil {
		return err
	}
	byName := map[string]scriptInfo{}
	for _, s := range scripts {
		if _, ok := byName[s.Name]; !ok {
			byName[s.Name] = s
		}
	}

	for name, w := range want {
		s, ok := byName[name]
		if !ok {
			raw, err := t.Call(ctx, "Script.Create", map[string]any{"name": name})
			if err != nil {
				return fmt.Errorf("create script %s: %w", name, err)
			}
			if err := json.Unmarshal(raw, &s); err != nil {
				return getErr("Script.Create", err)
			}
			s.Name = name
		}

		// A script created just now has no code yet.
		code := ""
		if ok {
			if code, err = t.getScriptCode(ctx, s.ID); err != nil {
				return err
			}
		}
		if code != w.Code {
			if s.Running {
				if _, err := t.Call(ctx, "Script.Stop", map[string]any{"id": s.ID}); err != nil {
					return fmt.Errorf("stop script %s: %w", name, err)
				}
				s.Running = false
			}
			if err := t.putScriptCode(ctx, s.ID, w.Code); err != nil {
				return fmt.Errorf("put code for script %s: %w", name, err)
			}
		}

		if s.Enable != w.Enable {
			params := map[string]any{"id": s.ID, "config": map[string]any{"enable": w.Enable}}
			if _, err := t.Call(ctx, "Script.SetConfig", params); err != nil {
				return fmt.Errorf("set config for script %s: %w", name, err)
			}
		}

		switch {
		case w.Enable && !s.Running:
			if _, err := t.Call(ctx, "Script.Start", map[string]any{"id": s.ID}); err != nil {
				return fmt.Errorf("start script %s: %w", name, err)
			}
		case !w.Enable && s.Running:
			if _, err := t.Call(ctx, "Script.Stop", map[string]any{"id": s.ID}); err != nil {
				return fmt.Errorf("stop script %s: %w", name, err)
			}
		}
	}
	return nil
}

// putScriptCode replaces a script's code, in chunks split on character boundaries.
func (t *Client) putScriptCode(ctx context.Context, id int, code string) error {
	appendCode := false
	for first := true; first || code != ""; first = false {
		n := min(len(code), putCodeChunk)
		for n < len(code) && !utf8.RuneStart(code[n]) {
			n--
		}
		params := map[string]any{"id": id, "code": code[:n], "append": appendCode}
		if _, err := t.Call(ctx, "Script.PutCode", params); err != nil {
			return err
		}
		code = code[n:]
		appendCode = true
	}
	return nil
}
