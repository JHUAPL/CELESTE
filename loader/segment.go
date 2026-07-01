package loader

import (
	"fmt"
)

type Segment struct {
	// In the binary
	Offset uint64

	// Mapping
	Addr uint64
	Size uint64
	Prot uint
	Data []byte
}

func (s Segment) String() string {
	return fmt.Sprintf("Segment at offset 0x%x, addr 0x%x, of size 0x%x", s.Offset, s.Addr, s.Size)
}

func (s Segment) End() uint64 {
	return s.Addr + s.Size
}

func (s Segment) ContainsVirt(addr uint64) bool {
	return s.Addr <= addr && addr < s.Addr+s.Size
}

func (s Segment) Overlaps(o *Segment) bool {
	return (s.Addr >= o.Addr && s.Addr < o.End()) || (o.Addr >= s.Addr && o.Addr < s.End())
}
