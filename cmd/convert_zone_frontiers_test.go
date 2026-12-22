package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/average-bit/eqonvert/pkg/eqoa"
)

// TestFrontiersTileCollision converts RATHE tile 13 of a real Frontiers disc: all 378
// terrain collision blocks are vertex type 3 and must decode. Skips unless
// EQOA_FRONTIERS names the disc image.
func TestFrontiersTileCollision(t *testing.T) {
	iso := os.Getenv("EQOA_FRONTIERS")
	if iso == "" {
		t.Skip("EQOA_FRONTIERS is not set")
	}
	f, err := os.Open(iso)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	files, err := eqoa.ReadISOFiles(f, func(p string) bool { return strings.HasSuffix(p, "/RATHE.ESF") })
	if err != nil || len(files) != 1 {
		t.Fatalf("RATHE.ESF: %v, %v", files, err)
	}
	data, err := files[0].ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	defer func(on bool) { collisionExport = on }(collisionExport)
	collisionExport = true
	dir := t.TempDir()
	c, zones, ok := newZoneConverter(data, "RATHE.ESF", dir, false, spriteLibFromData(data), nil,
		resourceDirFromData(data, func() ([]byte, error) { return data, nil }), nil)
	if !ok || len(zones) <= 13 {
		t.Fatalf("%d zones", len(zones))
	}
	types := map[int32]int{}
	var walk func(o *eqoa.ESFObject)
	walk = func(o *eqoa.ESFObject) {
		switch uint16(o.Header.ObjectType) {
		case 0x2000, 0x2200, 0x2700, 0x2C00:
			return
		case 0x4200:
			if body, err := o.ReadBody(c.r); err == nil {
				types[int32(c.order.Uint32(body))]++
			}
			return
		}
		for _, ch := range o.Children {
			walk(ch)
		}
	}
	walk(zones[13])
	if types[3] != 378 {
		t.Errorf("block types %v, want 378 of type 3", types)
	}
	entry, ok := c.buildZone(13, zones[13])
	if !ok || entry.Collision == "" || len(entry.CollisionSkipped) != 0 {
		t.Fatalf("entry %+v", entry)
	}
	doc := readGLBDoc(t, filepath.Join(dir, entry.GLB))
	verts, tris, rooms, nodes := 0, 0, 0, 0
	for _, n := range doc.Nodes {
		if strings.HasPrefix(n.Name, "rooms-") {
			nodes++
		}
		if strings.Contains(n.Name, "-room-") {
			rooms++
		}
		if n.Mesh != nil && strings.HasPrefix(n.Name, "zone-") {
			for _, p := range doc.Meshes[*n.Mesh].Primitives {
				verts += doc.Accessors[p.Attributes["POSITION"]].Count
				tris += doc.Accessors[*p.Indices].Count / 3
				if _, ok := p.Attributes["_EQOALIGHT"]; !ok {
					t.Error("a zone primitive has no light")
				}
			}
		}
	}
	if nodes != 1 {
		t.Errorf("%d rooms nodes, want 1", nodes)
	}
	coll := readGLBDoc(t, filepath.Join(dir, entry.Collision))
	p := coll.Meshes[0].Primitives[0]
	t.Logf("%s: %d vertices, %d triangles, %d room nodes; collision %d vertices, %d triangles", entry.GLB, verts, tris, rooms,
		coll.Accessors[p.Attributes["POSITION"]].Count, coll.Accessors[*p.Indices].Count/3)
	if keep := os.Getenv("EQOA_KEEP"); keep != "" {
		b, _ := os.ReadFile(filepath.Join(dir, entry.GLB))
		os.WriteFile(filepath.Join(keep, "go_rathe13.glb"), b, 0o644)
	}
}
