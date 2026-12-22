package eqoa

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
)

// ZoneActor represents a single actor placement in a zone (0x6000).
// Confirmed layout via Ghidra decompile of ParseZoneActor (FUN_0040ff78), which
// reads the body as id · pos[3] · rot[3] · scale · color[4] and passes them to
// the actor instantiation FUN_00437c50(scale, …, &pos, &rot, id, &color):
//
//	[0:4]   uint32      InstanceID — placement-record id (FUN_003ce058)
//	[4:16]  [3]float32  Position   — world X, Y, Z
//	[16:28] [3]float32  Rotation   — Euler angles (NOT quaternion): [0] yaw about
//	                                 Height, [1]/[2] pitch/roll (terrain-slope tilt)
//	[28:32] float32     Scale      — the 7th float; typically 1.0 (NOT a SpriteID —
//	                                 the sprite is the ZoneActor object's DictID)
//	[32:36] [4]uint8    Color      — RGBA tint; typically [r,g,b,0xFF]
type ZoneActor struct {
	InstanceID uint32
	Position   [3]float32
	Rotation   [3]float32
	Scale      float32
	Color      [4]uint8
}

// ParseZoneActor parses the 36-byte ZoneActor object body.
func ParseZoneActor(data []byte, order binary.ByteOrder) (*ZoneActor, error) {
	if len(data) < 36 {
		return nil, fmt.Errorf("ZoneActor data too short: %d", len(data))
	}

	a := &ZoneActor{
		InstanceID: order.Uint32(data[0:4]),
	}
	for i := range a.Position {
		a.Position[i] = math.Float32frombits(order.Uint32(data[4+i*4:]))
	}
	for i := range a.Rotation {
		a.Rotation[i] = math.Float32frombits(order.Uint32(data[16+i*4:]))
	}
	// Bytes 28-31: the actor's uniform scale (7th float), typically 1.0.
	a.Scale = math.Float32frombits(order.Uint32(data[28:32]))
	copy(a.Color[:], data[32:36])

	return a, nil
}

// ZoneRoom is one room of a zone (0x3240, object version 2, the only version on the
// Frontiers disc). Checked on all 108,814 rooms of RATHE, TUNARIA and ODUS.ESF; every
// body is consumed exactly:
//
//	+0  u32 id     +4  u32 unknown (the same for every room of a zone)
//	+8  u32 flag   (0 or 1; 0 on the small irregular rooms, the ones room visibility culls)
//	+12 f32[3] box min   +24 f32[3] box max (world space)
//	+36 i32 portal count +40 i32 total portal vertex count, then per portal:
//	    i32 vertex count, i32 destination (index of a room in the same 0x3230
//	    list; every link is two-way), vertex count x f32[3] (world space)
type ZoneRoom struct {
	DictID   uint32       `json:"id"`
	Unknown1 uint32       `json:"-"`
	Flag     uint32       `json:"flag"`
	Min      [3]float32   `json:"min"`
	Max      [3]float32   `json:"max"`
	Portals  []ZonePortal `json:"portals"`
}

// ZonePortal is an opening from a room to room To of the same list.
type ZonePortal struct {
	To    int32        `json:"to"`
	Verts [][3]float32 `json:"verts"`
}

func ParseZoneRoom(data []byte, order binary.ByteOrder) (*ZoneRoom, error) {
	if len(data) < 44 {
		return nil, fmt.Errorf("ZoneRoom data too short: %d", len(data))
	}
	u := func(o int) uint32 { return order.Uint32(data[o:]) }
	v3 := func(o int) (v [3]float32) {
		for k := range v {
			v[k] = math.Float32frombits(u(o + k*4))
		}
		return v
	}
	r := &ZoneRoom{DictID: u(0), Unknown1: u(4), Flag: u(8), Min: v3(12), Max: v3(24), Portals: []ZonePortal{}}
	count, total := int32(u(36)), int32(u(40))
	if count < 0 || int64(count)*8 > int64(len(data)-44) {
		return nil, fmt.Errorf("ZoneRoom: bad portal count %d", count)
	}
	p, seen := 44, 0
	for i := int32(0); i < count; i++ {
		if p+8 > len(data) {
			return nil, fmt.Errorf("ZoneRoom portal header past end")
		}
		n, to := int32(u(p)), int32(u(p+4))
		p += 8
		if n < 0 || int64(n)*12 > int64(len(data)-p) {
			return nil, fmt.Errorf("ZoneRoom portal %d: bad vertex count %d", i, n)
		}
		portal := ZonePortal{To: to, Verts: make([][3]float32, 0, n)}
		for k := int32(0); k < n; k++ {
			portal.Verts = append(portal.Verts, v3(p))
			p += 12
		}
		r.Portals = append(r.Portals, portal)
		seen += int(n)
	}
	if seen != int(total) {
		return nil, fmt.Errorf("ZoneRoom vertex total %d != %d", seen, total)
	}
	return r, nil
}

// ParseZoneRooms reads every room of a 0x3230 ZoneRooms object in list order, which
// ZonePortal.To indexes. A room that does not decode is nil, so the indexes hold.
func ParseZoneRooms(r io.ReadSeeker, rooms *ESFObject, order binary.ByteOrder) []*ZoneRoom {
	out := []*ZoneRoom{}
	for _, c := range rooms.Children {
		if uint16(c.Header.ObjectType) != 0x3240 {
			continue
		}
		var room *ZoneRoom
		if body, err := c.ReadBody(r); err == nil {
			room, _ = ParseZoneRoom(body, order)
		}
		out = append(out, room)
	}
	return out
}

// BakedLight holds one actor's baked colors: prim DictID -> RGBA per vertex, in file order.
type BakedLight map[uint32][]byte

// RoomActor names an actor by its room's index and its own index in that room.
type RoomActor struct{ Room, Actor int32 }

// ZoneLighting reads a zone's baked static lighting: 0x32B0 > one 0x3290 per room >
// 0x32A0 room index + 0x6030 > one 0x6010 per actor > 0x6020 actor index in the room +
// 0x1220 color buffers. Each 0x1220 is u32 prim DictID, u32 count, count x RGBA; on
// RATHE zones 5, 9 and 13 all 1,188 buffers have their prim's vertex count.
func ZoneLighting(r io.ReadSeeker, zone *ESFObject, order binary.ByteOrder) map[RoomActor]BakedLight {
	out := map[RoomActor]BakedLight{}
	child := func(o *ESFObject, t uint16) *ESFObject {
		for _, c := range o.Children {
			if uint16(c.Header.ObjectType) == t {
				return c
			}
		}
		return nil
	}
	index := func(o *ESFObject) (int32, bool) {
		if o == nil {
			return 0, false
		}
		b, err := o.ReadBody(r)
		if err != nil || len(b) < 4 {
			return 0, false
		}
		return int32(order.Uint32(b)), true
	}
	top := child(zone, 0x32B0)
	if top == nil {
		return out
	}
	for _, g := range top.Children {
		room, ok := index(child(g, 0x32A0))
		list := child(g, 0x6030)
		if !ok || list == nil {
			continue
		}
		for _, l := range list.Children {
			if uint16(l.Header.ObjectType) != 0x6010 {
				continue
			}
			actor, ok := index(child(l, 0x6020))
			if !ok {
				continue
			}
			light := BakedLight{}
			for _, c := range l.Children {
				if uint16(c.Header.ObjectType) != 0x1220 {
					continue
				}
				b, err := c.ReadBody(r)
				if err != nil || len(b) < 8 {
					continue
				}
				if n := int64(order.Uint32(b[4:])); int64(len(b)) >= 8+n*4 {
					light[order.Uint32(b)] = b[8 : 8+n*4]
				}
			}
			if len(light) > 0 {
				out[RoomActor{room, actor}] = light
			}
		}
	}
	return out
}

// For returns the baked colors of a mesh, or nil when there are none or their count is
// not the mesh's vertex count.
func (b BakedLight) For(m *Mesh) []byte {
	if m.DictID == 0 {
		return nil
	}
	n := 0
	for _, fg := range m.FaceGroups {
		n += len(fg.Vertices)
	}
	if c := b[m.DictID]; len(c) == n*4 {
		return c
	}
	return nil
}
