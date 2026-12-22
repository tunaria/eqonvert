package gltf

import (
	"fmt"
	"math"
	"testing"

	"github.com/average-bit/eqonvert/pkg/eqoa"
)

// propAsset is a one-triangle static prop. Its prim has the given dictID and its
// vertices the given raw color (nil: a vertex format without colors).
func propAsset(dictID uint32, rgba *[4]uint8) *eqoa.Asset {
	fg := eqoa.FaceGroup{Indices: []uint32{0, 1, 2}}
	for _, p := range [][3]float32{{1, 0, 0}, {0, 2, 0}, {0, 0, 3}} {
		v := eqoa.Vertex{Pos: p, Normal: [3]float32{0, 1, 0}}
		if rgba != nil {
			v.RGBA, v.HasRGBA = *rgba, true
		}
		fg.Vertices = append(fg.Vertices, v)
	}
	return &eqoa.Asset{Meshes: []*eqoa.Mesh{{DictID: dictID, FaceGroups: []eqoa.FaceGroup{fg}}}}
}

// A baked prop turns the way EulerRotMatrix says, as animated props and the
// collision do. The bake had kept the older matrix with the yaw sine negated.
func TestPlacedPropRotation(t *testing.T) {
	za := NewZoneAssembler()
	rot := [3]float32{math.Pi / 2, 0.3, -0.2}
	za.AddSpriteAtWorldPos(propAsset(0, nil), [3]float32{10, 20, 30}, rot, 2, -1, nil, RoomLight)
	m := EulerRotMatrix(rot)
	got := za.matGroups[-1].vertices
	for i, p := range [][3]float32{{2, 0, 0}, {0, 4, 0}, {0, 0, 6}} {
		for k := 0; k < 3; k++ {
			want := m[k*3]*p[0] + m[k*3+1]*p[1] + m[k*3+2]*p[2] + []float32{10, 20, 30}[k]
			if math.Abs(float64(got[i].pos[k]-want)) > 1e-4 {
				t.Errorf("vertex %d axis %d = %v, want %v", i, k, got[i].pos[k], want)
			}
		}
	}
}

func TestZoneLight(t *testing.T) {
	for _, c := range []struct{ c, static, want [4]uint8 }{
		{[4]uint8{10, 20, 250, 128}, [4]uint8{1, 2, 30, 255}, [4]uint8{11, 22, 255, 128}},
		{[4]uint8{0, 0, 0, 255}, [4]uint8{5, 5, 5, 100}, [4]uint8{5, 5, 5, 100}},
		{[4]uint8{0, 0, 0, 101}, [4]uint8{0, 0, 0, 101}, [4]uint8{0, 0, 0, 40}},
	} {
		if got := zoneLight(c.c, c.static); got != c.want {
			t.Errorf("zoneLight(%v, %v) = %v, want %v", c.c, c.static, got, c.want)
		}
	}
}

// Baked colors are used when their count fits the prim, else the prim's own; both are
// marked; props of an indoor room get their own node.
func TestZoneLightAndRoomNodes(t *testing.T) {
	defer SetZoneLightAsColor0(false)
	for _, attr := range []string{"_EQOALIGHT", "COLOR_0"} {
		SetZoneLightAsColor0(attr == "COLOR_0")
		za := NewZoneAssembler()
		none := [3]float32{}
		grey := &[4]uint8{9, 9, 9, 255}
		baked := eqoa.BakedLight{7: {1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}, 8: {1, 2, 3, 4}}
		za.AddSpriteAtWorldPos(propAsset(7, grey), none, none, 1, -1, baked, RoomLight)
		za.AddSpriteAtWorldPos(propAsset(8, grey), none, none, 1, -1, baked, [4]uint8{1, 1, 1, 255}) // wrong count
		za.SetRoom(4)
		za.AddSpriteAtWorldPos(propAsset(0, nil), none, none, 1, -1, nil, RoomLight)
		za.SetRoom(-1)
		vs := za.matGroups[-1].vertices
		if vs[1].light != [4]uint8{5, 6, 7, 8} || vs[1].own || vs[3].light != [4]uint8{10, 10, 10, 255} || !vs[3].own {
			t.Errorf("lights: %+v", vs)
		}
		za.FinalizeZoneMesh("zone-0")
		d := za.b.Doc
		if len(d.Nodes) != 2 || d.Nodes[1].Name != "zone-0-room-4" || string(d.Nodes[1].Extras) != `{"eqoaRoom":4}` {
			t.Fatalf("nodes: %+v", d.Nodes)
		}
		p, room := d.Meshes[0].Primitives[0], d.Meshes[1].Primitives[0]
		a, ok := p.Attributes[attr]
		if !ok || d.Accessors[a].ComponentType != 5121 || !d.Accessors[a].Normalized {
			t.Errorf("no %s bytes: %v", attr, p.Attributes)
		}
		if _, ok := p.Attributes["_EQOWN"]; !ok || p.Extras != nil {
			t.Errorf("mixed group: %v %s", p.Attributes, p.Extras)
		}
		if string(room.Extras) != `{"eqoaOwnLight":"all"}` {
			t.Errorf("own group extras: %s", room.Extras)
		}
	}
}

// Terrain vertices of one spot share its position but keep their own texture
// coordinates and light.
func TestWeldKeepsUVAndLight(t *testing.T) {
	v := func(x, u float32, light uint8) accVertex {
		return accVertex{pos: [3]float32{x, 0, 0}, uv: [2]float32{u, 0}, weld: true, light: [4]uint8{light}}
	}
	verts := []accVertex{v(0, 0, 0), v(10, 1, 0), v(20, 2, 0), v(10.1, 5, 0), v(20, 2, 0), v(30, 6, 0), v(10, 1, 9)}
	got, idx := weldVertices(verts, []uint32{0, 1, 2, 3, 4, 5, 1, 3, 5, 6, 2, 5})
	if len(got) != 6 {
		t.Fatalf("%d vertices, want 6", len(got))
	}
	if got[3].uv[0] != 5 || got[3].pos[0] != 10 {
		t.Errorf("split vertex: %+v", got[3])
	}
	// 1,3,5 collapsed: vertices 1 and 3 stand at one spot.
	if s := fmt.Sprint(idx); s != "[0 1 2 3 2 4 5 2 4]" {
		t.Errorf("indices %s", s)
	}
}
