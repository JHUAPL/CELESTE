package sleigh

// #cgo LDFLAGS: -lstdc++ -lm -lsleigh -lz
// #include "sleigh-lift.h"
// #include "stdlib.h"
import "C"

import (
	"errors"
	"unsafe"
)

type SleighContext struct {
	CSpec string
	PSpec string
	SLA   string

	Container unsafe.Pointer
}

func NewSleighContext(sla string, pspec string, cspec string) (*SleighContext, error) {
	s := &SleighContext{
		SLA:   sla,
		PSpec: pspec,
	}
	cSla := C.CString(s.SLA)
	cPspec := C.CString(s.PSpec)
	s.Container = C.cInit(cSla, cPspec)
	if s.Container == nil {
		return nil, errors.New("SLEIGH initialization failed")
	}
	return s, nil
}

// The reason we do not have an explicit pagesize is because
// it's a simple memcpy on the C++ side. So we force the go side to
// actually have the requisite null bytes. We could solve this by
// having a buffsize vs pagesize field but I don't think that's worth
// the complexity.
func (s *SleighContext) Load(bytes []byte, addr uint) {
	cBytes := C.CBytes([]byte(bytes))
	cAddr := C.uint(addr)
	C.cLoadBytes(s.Container, (*C.char)(cBytes), C.uint(len(bytes)), cAddr)
}

func (s *SleighContext) Disassemble(addr uint) string {
	cAddr := C.uint(addr)
	text := C.cDisassembleAt(s.Container, cAddr)
	goString := C.GoString(text)
	return goString
}

func (*SleighContext) End() {
	// XXX free sleigh structure
	//C.cFreeEnd()
}
