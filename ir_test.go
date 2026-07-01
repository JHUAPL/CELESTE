package cel

import (
	"fmt"
	"testing"

	"HOSTINGPLATFORM/cel/cel/pcode"

	"github.com/hexops/autogold/v2"
)

func TestSleighContainer(t *testing.T) {
	s, err := pcode.NewSleighContextFindFiles("x86-64.sla", "x86-64.pspec")
	if err != nil {
		t.Error(err)
		return
	}
	data := make([]byte, 100)
	copy(data, []byte("\xc3\xc3\xc3\xc3\xc3\xc3"))
	s.Load(data, 10)
	got, err := pcode.ParseIR(s.Disassemble(10))
	if err != nil {
		t.Fatal(err)
	}

	autogold.Expect("RET").Equal(t, got[0].Ins.Disassembled)

	// Test out of bounds
	got, err = pcode.ParseIR(s.Disassemble(10000))
	if err != nil {
		t.Fatal(err)
	}
	autogold.Expect("ADD byte ptr [RAX],AL").Equal(t, got[0].Ins.Disassembled)
}

func TestSleighPageLift(t *testing.T) {
	binPath := Sample(M04)
	elf, err := LoadBinary(binPath)
	if err != nil {
		t.Error(err)
		return
	}
	m, err := NewMachine(elf)
	if err != nil {
		t.Error(err)
		return
	}
	// Loading into 0x10000 by default for a PIE binary like this
	addr := uint(0x101195)
	p, err := m.FindPage(addr)
	if err != nil {
		t.Error(err)
		return
	}
	m.LoadIR(p)
	irList := []string{}
	for i := addr; i < addr+20; {
		ir, err := pcode.ParseIR(m.Sleigh.Disassemble(i))
		if err != nil {
			t.Fatal(err)
		}
		i += ir[len(ir)-1].Ins.Length
		irList = append(irList, ir[len(ir)-1].Ins.Disassembled)
	}
	autogold.Expect(`[PUSH RBP MOV RBP,RSP SUB RSP,0x30 MOV dword ptr [RBP + -0x24],EDI MOV qword ptr [RBP + -0x30],RSI MOV RAX,qword ptr FS:[0x28]]
`).Equal(t, fmt.Sprintln(irList))
}
