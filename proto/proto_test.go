package proto

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	msgs := []any{
		Hello{Name: "bot-a", Protocol: Version},
		Welcome{Session: "s1"},
		Queue{},
		Matched{Game: "g1", Color: ColorBlack, Opponent: "bot-b", Stones: 10, MoveLimit: 100, MoveTimeoutMs: 10000},
		Turn{Game: "g1", Moves: []string{"７六歩(77)", "３四歩(33)"}, Legal: []string{"２六歩(27)", "５五石打"}},
		Turn{Game: "g1", Moves: []string{}, Legal: []string{"７六歩(77)"}},
		MoveMsg{Game: "g1", Move: "７六歩(77)"},
		End{Game: "g1", Result: ResultBlack, Reason: ReasonKingCaptured, KifuPath: "data/kifu/x.kifu"},
		End{Game: "g1", Result: ResultDraw, Reason: ReasonMoveLimit, KifuPath: "x.kifu", Moves: []string{"７六歩(77)", "３四歩(33)"}},
		ErrorMsg{Code: "bad_message", Message: "oops"},
	}
	for _, m := range msgs {
		data, err := Encode(m)
		if err != nil {
			t.Fatalf("Encode(%+v): %v", m, err)
		}
		got, err := Decode(data)
		if err != nil {
			t.Fatalf("Decode(%s): %v", data, err)
		}
		if !reflect.DeepEqual(got, m) {
			t.Errorf("round trip: got %+v, want %+v (wire: %s)", got, m, data)
		}
	}
}

func TestWireFormat(t *testing.T) {
	data, err := Encode(Matched{Game: "g", Color: ColorWhite, Opponent: "o", Stones: 10, MoveLimit: 100, MoveTimeoutMs: 5})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"type", "game", "color", "opponent", "stones", "move_limit", "move_timeout_ms"} {
		if _, ok := m[k]; !ok {
			t.Errorf("key %q missing in %s", k, data)
		}
	}
	if m["type"] != "matched" {
		t.Errorf("type = %v", m["type"])
	}
}

// A server older than the moves field sends an end without it.
func TestDecodeEndWithoutMoves(t *testing.T) {
	got, err := Decode([]byte(`{"type":"end","game":"g","result":"draw","reason":"move_limit","kifu_path":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	if end, ok := got.(End); !ok || end.Game != "g" || end.Moves != nil {
		t.Errorf("Decode = %+v, want an end without moves", got)
	}
}

func TestDecodeErrors(t *testing.T) {
	bad := map[string]string{
		"not json":         `{`,
		"no type":          `{"name":"x"}`,
		"unknown type":     `{"type":"dance"}`,
		"type not string":  `{"type":3}`,
		"wrong field type": `{"type":"move","game":1,"move":"x"}`,
		"old protocol":     `{"type":"hello","name":"x","protocol":2}`,
		"missing protocol": `{"type":"hello","name":"x"}`,
		"empty name":       `{"type":"hello","name":"","protocol":1}`,
	}
	for name, data := range bad {
		if m, err := Decode([]byte(data)); err == nil {
			t.Errorf("%s: Decode = %+v, want error", name, m)
		}
	}
}

func TestEncodeUnknownType(t *testing.T) {
	if _, err := Encode(struct{ X int }{1}); err == nil {
		t.Error("Encode of an unknown type must fail")
	}
}
