package eqoa

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"testing"
)

func roomBody(total int32) []byte {
	b := new(bytes.Buffer)
	for _, v := range []any{uint32(7), uint32(99), uint32(0), [3]float32{1, 2, 3}, [3]float32{4, 5, 6}, int32(1), total,
		int32(3), int32(2), [3]float32{1, 1, 1}, [3]float32{2, 2, 2}, [3]float32{3, 3, 3}} {
		binary.Write(b, binary.LittleEndian, v)
	}
	return b.Bytes()
}

func TestParseZoneRoom(t *testing.T) {
	r, err := ParseZoneRoom(roomBody(3), binary.LittleEndian)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(r)
	want := `{"id":7,"flag":0,"min":[1,2,3],"max":[4,5,6],"portals":[{"to":2,"verts":[[1,1,1],[2,2,2],[3,3,3]]}]}`
	if string(got) != want {
		t.Errorf("room = %s\nwant   %s", got, want)
	}
	if _, err := ParseZoneRoom(roomBody(4), binary.LittleEndian); err == nil {
		t.Error("wrong vertex total: want an error")
	}
	if _, err := ParseZoneRoom(roomBody(3)[:80], binary.LittleEndian); err == nil {
		t.Error("cut body: want an error")
	}
}
