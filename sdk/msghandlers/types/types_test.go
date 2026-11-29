package types

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestToAuthResponse(t *testing.T) {
	req := &AuthRequest{
		AuthType: "digest", Nonce: "140976", NonceCount: 1, Realm: "shellypluswdus-3c8a1fec368c",
		Algorithm: "SHA-256", Username: "admin", Password: "secret",
	}
	auth, err := req.ToAuthResponse()
	if err != nil {
		t.Fatal(err)
	}

	ha1 := getSHA256("admin:shellypluswdus-3c8a1fec368c:secret")
	ha2 := getSHA256("dummy_method:dummy_uri")
	want := getSHA256(fmt.Sprintf("%s:140976:1:%d:auth:%s", ha1, auth.Cnonce, ha2))
	if auth.Response != want {
		t.Errorf("response = %s, want %s", auth.Response, want)
	}

	// Shelly's auth object takes nonce and cnonce as JSON numbers.
	b, err := json.Marshal(auth)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(b, &fields); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"nonce", "cnonce"} {
		if _, ok := fields[k].(float64); !ok {
			t.Errorf("%s is %T in %s, want a number", k, fields[k], b)
		}
	}
}

func TestRequestAuthKey(t *testing.T) {
	id, method := 1, "Shelly.GetConfig"
	b, err := json.Marshal(&Request{Auth: &AuthResponse{Realm: "r"}, ID: &id, Method: &method})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(b, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["auth"]; !ok {
		t.Errorf("no lower-case auth key in %s", b)
	}
	b, _ = json.Marshal(&Request{ID: &id, Method: &method})
	if string(b) != `{"id":1,"method":"Shelly.GetConfig"}` {
		t.Errorf("request without auth = %s", b)
	}
}

// Firmware 2.x sends the nonce as an opaque string and no nc. The nonce is hashed as its contents and
// sent back as a string, a 1.x number as a number; a missing nc counts as 1.
func TestNonceForms(t *testing.T) {
	for _, tc := range []struct {
		msg, text string
		isString  bool
	}{
		{`{"auth_type":"digest","nonce":1795982701,"nc":1,"realm":"r","algorithm":"SHA-256"}`, "1795982701", false},
		{`{"auth_type":"digest","nonce":"22gUGJ4vYYx9kwxr2Lp813PDDTjl/hTrE8zP5Tr4Djw=","realm":"r","algorithm":"SHA-256"}`,
			"22gUGJ4vYYx9kwxr2Lp813PDDTjl/hTrE8zP5Tr4Djw=", true},
	} {
		req := &AuthRequest{}
		if err := json.Unmarshal([]byte(tc.msg), req); err != nil {
			t.Fatalf("%s: %v", tc.msg, err)
		}
		if got := req.Nonce.Text(); got != tc.text {
			t.Errorf("Text() = %q, want %q", got, tc.text)
		}
		req.Username, req.Password = "admin", "secret"
		auth, err := req.ToAuthResponse()
		if err != nil {
			t.Fatal(err)
		}
		ha1 := getSHA256("admin:r:secret")
		want := getSHA256(fmt.Sprintf("%s:%s:1:%d:auth:%s", ha1, tc.text, auth.Cnonce, dummyHA2))
		if auth.Response != want {
			t.Errorf("%s: response = %s, want %s", tc.text, auth.Response, want)
		}
		b, err := json.Marshal(auth)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]any
		if err := json.Unmarshal(b, &fields); err != nil {
			t.Fatal(err)
		}
		if _, isString := fields["nonce"].(string); isString != tc.isString {
			t.Errorf("nonce sent back as %T in %s", fields["nonce"], b)
		}
	}
	if err := json.Unmarshal([]byte(`{"nonce":true}`), &AuthRequest{}); err == nil {
		t.Error("a boolean nonce was accepted")
	}
}
