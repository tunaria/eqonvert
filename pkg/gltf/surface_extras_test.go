package gltf

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image/color"
	"strings"
	"testing"

	"github.com/average-bit/eqonvert/pkg/eqoa"
)

func TestSurfaceExtras(t *testing.T) {
	// pick one real id from each curated set
	var waterID, lavaID, magicID, iceID uint32
	for id, kind := range animatedSurfaceKind {
		switch kind {
		case "water":
			waterID = id
		case "lava":
			lavaID = id
		case "magic":
			magicID = id
		}
	}
	for id := range iceSurfaceDictIDs {
		iceID = id
		break
	}

	cases := []struct {
		name   string
		mat    *eqoa.Material
		want   []string // substrings that must appear
		absent []string // substrings that must NOT appear
		nilEx  bool
	}{
		{
			name:  "plain static surface -> no extras",
			mat:   &eqoa.Material{Layers: []eqoa.MaterialLayer{{TexID: 0x1234}}},
			nilEx: true,
		},
		{
			name: "scrolling surface -> animated + scroll",
			mat:  &eqoa.Material{Layers: []eqoa.MaterialLayer{{TexID: 0x1234, Scroll: [2]float32{0.2, 0}}}},
			want: []string{`"eqoaAnimated":true`, `"eqoaScroll"`},
		},
		{
			name:   "scrolling water surface -> eqoaWater + animated, not ice",
			mat:    &eqoa.Material{Layers: []eqoa.MaterialLayer{{TexID: waterID, Scroll: [2]float32{0.1, 0}}}},
			want:   []string{`"eqoaWater":true`, `"eqoaAnimated":true`},
			absent: []string{`"eqoaIce"`},
		},
		{
			name:   "water DictID WITHOUT scroll -> NO role tag (static reuse)",
			mat:    &eqoa.Material{Layers: []eqoa.MaterialLayer{{TexID: waterID}}},
			nilEx:  true,
		},
		{
			name:   "scrolling lava surface -> eqoaLava, not water",
			mat:    &eqoa.Material{Layers: []eqoa.MaterialLayer{{TexID: lavaID, Scroll: [2]float32{0, 0.1}}}},
			want:   []string{`"eqoaLava":true`},
			absent: []string{`"eqoaWater"`},
		},
		{
			name:   "scrolling magic surface -> eqoaMagic, not water",
			mat:    &eqoa.Material{Layers: []eqoa.MaterialLayer{{TexID: magicID, Scroll: [2]float32{0.05, 0}}}},
			want:   []string{`"eqoaMagic":true`},
			absent: []string{`"eqoaWater"`},
		},
		{
			name:   "known ice surface -> eqoaIce, not water",
			mat:    &eqoa.Material{Layers: []eqoa.MaterialLayer{{TexID: iceID}}},
			want:   []string{`"eqoaIce":true`},
			absent: []string{`"eqoaWater"`},
		},
		{
			name: "scrolling water -> both animated and water",
			mat:  &eqoa.Material{Layers: []eqoa.MaterialLayer{{TexID: waterID, Scroll: [2]float32{0, 0.5}}}},
			want: []string{`"eqoaAnimated":true`, `"eqoaWater":true`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ex := surfaceExtras(tc.mat)
			if tc.nilEx {
				if ex != nil {
					t.Fatalf("expected nil extras, got %s", ex)
				}
				return
			}
			if ex == nil {
				t.Fatal("expected extras, got nil")
			}
			s := string(ex)
			for _, w := range tc.want {
				if !strings.Contains(s, w) {
					t.Errorf("extras %s missing %q", s, w)
				}
			}
			for _, a := range tc.absent {
				if strings.Contains(s, a) {
					t.Errorf("extras %s should not contain %q", s, a)
				}
			}
		})
	}
}

func TestSurfaceExtrasEmissive(t *testing.T) {
	got := string(surfaceExtras(&eqoa.Material{Emissive: [4]uint8{255, 0, 51, 9}}))
	if got != `{"eqoaEmissive":[1,0,0.2]}` {
		t.Errorf("extras = %s", got)
	}
	if ex := surfaceExtras(&eqoa.Material{Emissive: [4]uint8{0, 0, 0, 255}}); ex != nil {
		t.Errorf("black emissive: %s, want none", ex)
	}
}

func TestMaterialSlotExtras(t *testing.T) {
	table := []eqoa.CSpriteTextureSlot{{Slot: 0, Material: 5, Layer: 1}, {Slot: 7, Material: 2, Layer: 0}, {Slot: 0, Material: 3, Layer: 0}}
	for i, want := range map[int]string{
		1: ``,
		2: `,"eqoaSlots":[{"slot":7,"layer":0}],"eqoaFaceSlot":true`,
		3: `,"eqoaSlots":[{"slot":0,"layer":0}],"eqoaArmorSlot":0`,
		5: `,"eqoaSlots":[{"slot":0,"layer":1}]`,
	} {
		var ex matExtras
		plain := string(mustJSON(ex))
		ex.markSlots(table, i)
		if got := string(mustJSON(ex)); got != plain[:len(plain)-1]+want+"}" {
			t.Errorf("material %d: %s", i, got)
		}
	}
}

// Every extra layer names its own embedded texture, and a 0x2930 entry marks the material.
func TestExtraLayerTextureAndSlots(t *testing.T) {
	var body []byte
	u32 := func(v ...uint32) {
		for _, x := range v {
			body = binary.LittleEndian.AppendUint32(body, x)
		}
	}
	reg := eqoa.NewSurfaceRegistry()
	u32(2) // two layers, version 0: no flags or emissive
	for _, id := range []uint32{0xd88fea71, 0x16c969f6} {
		u32(0, id, 0, 0, 0xffffffff)
		u32(make([]uint32, 12)...)
		pal := make([]color.Color, 256)
		for i := range pal {
			pal[i] = color.RGBA{uint8(id), 1, 2, 255}
		}
		reg.Register(&eqoa.Surface{DictID: id, Width: 1, Height: 1, Palette: pal, Mips: [][]byte{{0}}})
	}
	mat := &eqoa.ESFObject{BodySize: int32(len(body))}
	mat.Header.ObjectType = 0x1100
	arr := &eqoa.ESFObject{Children: []*eqoa.ESFObject{mat}}
	arr.Header.ObjectType = 0x1101
	asset := propAsset(0, nil)
	asset.MatPalObj = &eqoa.ESFObject{Children: []*eqoa.ESFObject{arr}}
	asset.TextureSlots = []eqoa.CSpriteTextureSlot{{Slot: 7, Material: 0, Layer: 1}}
	b := NewBuilder()
	if _, err := ExportAssetToBuilder(b, bytes.NewReader(body), asset, binary.LittleEndian, reg, true); err != nil {
		t.Fatal(err)
	}
	var ex matExtras
	if err := json.Unmarshal(b.Doc.Materials[0].Extras, &ex); err != nil {
		t.Fatal(err)
	}
	if len(ex.ExtraLayers) != 1 || ex.ExtraLayers[0].Texture == nil {
		t.Fatalf("extra layers: %+v", ex.ExtraLayers)
	}
	if ti := *ex.ExtraLayers[0].Texture; ti == b.Doc.Materials[0].PBRMetallicRoughness.BaseColorTexture.Index || ti >= len(b.Doc.Textures) {
		t.Errorf("extra layer texture = %d", ti)
	}
	if len(ex.Slots) != 1 || ex.Slots[0] != (materialSlot{7, 1}) || ex.FaceSlot {
		t.Errorf("slots: %+v face %v", ex.Slots, ex.FaceSlot)
	}
}
