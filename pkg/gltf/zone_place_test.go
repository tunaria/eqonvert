package gltf

import (
	"math"
	"testing"

	"github.com/average-bit/eqonvert/pkg/eqoa"
)

// propAsset is a one-triangle static prop.
func propAsset() *eqoa.Asset {
	fg := eqoa.FaceGroup{Indices: []uint32{0, 1, 2}}
	for _, p := range [][3]float32{{1, 0, 0}, {0, 2, 0}, {0, 0, 3}} {
		v := eqoa.Vertex{Pos: p, Normal: [3]float32{0, 1, 0}}
		fg.Vertices = append(fg.Vertices, v)
	}
	return &eqoa.Asset{Meshes: []*eqoa.Mesh{{FaceGroups: []eqoa.FaceGroup{fg}}}}
}

// A baked prop turns the way EulerRotMatrix says, as animated props and the
// collision do. The bake had kept the older matrix with the yaw sine negated.
func TestPlacedPropRotation(t *testing.T) {
	za := NewZoneAssembler()
	rot := [3]float32{math.Pi / 2, 0.3, -0.2}
	za.AddSpriteAtWorldPos(propAsset(), [3]float32{10, 20, 30}, rot, 2, -1)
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
