package jsonkeep_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/jsonkeep"
)

func TestMerge(t *testing.T) {
	for name, c := range map[string]struct{ raw, known, after, want string }{
		"no file yet":              {``, `{}`, `{"a":1}`, `{"a":1}`},
		"an unknown key stays":     {`{"a":1,"new":[1,{"b":2}]}`, `{"a":1}`, `{"a":2}`, `{"a":2,"new":[1,{"b":2}]}`},
		"also inside an object":    {`{"e":{"x":{"on":true,"new":5}}}`, `{"e":{"x":{"on":true}}}`, `{"e":{"x":{"on":false}}}`, `{"e":{"x":{"on":false,"new":5}}}`},
		"a reset key goes":         {`{"a":1,"new":2}`, `{"a":1}`, `{}`, `{"new":2}`},
		"a removed object goes":    {`{"e":{"new":5}}`, `{"e":{}}`, `{}`, `{}`},
		"case does not matter":     {`{"Volume":50}`, `{"volume":50}`, `{"volume":60}`, `{"volume":60}`},
		"a large number is intact": {`{"a":1,"id":12345678901234567890}`, `{"a":1}`, `{"a":2}`, `{"a":2,"id":12345678901234567890}`},
		"a key set now wins":       {`{"file":""}`, `{}`, `{"file":"x"}`, `{"file":"x"}`},
	} {
		got, err := jsonkeep.Merge([]byte(c.raw), []byte(c.known), []byte(c.after))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !reflect.DeepEqual(decode(t, got), decode(t, []byte(c.want))) {
			t.Errorf("%s: got %s, want %s", name, got, c.want)
		}
	}
}

type settings struct {
	A       int             `json:"a"`
	Retired json.RawMessage `json:"retired,omitempty"`
}

func TestMarshal(t *testing.T) {
	next := struct {
		A int `json:"a"`
	}{2}
	for name, c := range map[string]struct{ raw, want string }{
		"no file yet":          {``, `{"a":2}`},
		"an unknown key stays": {`{"a":1,"new":3}`, `{"a":2,"new":3}`},
		"a retired key goes":   {`{"a":1,"retired":{"x":1}}`, `{"a":2}`},
	} {
		got, err := jsonkeep.Marshal[settings]([]byte(c.raw), next)
		if err != nil || got[len(got)-1] != '\n' {
			t.Errorf("%s: (%q, %v), want a line end and no error", name, got, err)
			continue
		}
		if !reflect.DeepEqual(decode(t, got), decode(t, []byte(c.want))) {
			t.Errorf("%s: got %s, want %s", name, got, c.want)
		}
	}
	for _, raw := range []string{`{`, `[]`, `{"a":"x"}`} {
		if got, err := jsonkeep.Marshal[settings]([]byte(raw), next); err == nil {
			t.Errorf("Marshal over %s = %s, want an error", raw, got)
		}
	}
}

func TestHasUnknown(t *testing.T) {
	for raw, want := range map[string]bool{``: false, `{`: false, `{"a":1}`: false, `{"a":1,"retired":2}`: false, `{"a":1,"new":2}`: true} {
		if got := jsonkeep.HasUnknown[settings]([]byte(raw)); got != want {
			t.Errorf("HasUnknown(%s) = %v, want %v", raw, got, want)
		}
	}
}

func decode(t *testing.T, raw []byte) map[string]json.RawMessage {
	t.Helper()
	var compact map[string]any
	if err := json.Unmarshal(raw, &compact); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	out := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	for k, v := range out {
		if s := string(v); s[0] == '{' || s[0] == '[' {
			var x any
			_ = json.Unmarshal(v, &x)
			out[k], _ = json.Marshal(x)
		}
	}
	return out
}
