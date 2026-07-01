package loader

import (
	//"debug/dwarf"
	"encoding/binary"
)

type Loader interface {
	Info() *BaseLoader
	String() string
}

type BaseLoader struct {
	Arch      string
	Base      uint64
	SetBase   uint64
	Bits      int
	ByteOrder binary.ByteOrder
	OS        string
	Entry     uint64
	Type      int
	Name      string
	Interp    string
	Symbols   []Symbol
	//ResolveImport(uint64) (string, error)
	Segments []Segment
	//DataSegment (uint64, uint64)
	//GetSectionData(string, []SegmentData) ([]byte, uint64)
	//GetSymbolBytes(string, []byte, uint64) ([]byte, uint64)
	//DWARF (*dwarf.Data, error)
}

func (b *BaseLoader) EntryPlusBase() uint64 {
	return b.Entry + b.Base
}

func (b *BaseLoader) Info() *BaseLoader {
	return b
}
