package pcode

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"HOSTINGPLATFORM/cel/cel/log"
)

var (
	// we are considering calls to be unconditional jumps
	// Return then has a exit to all places it is called
	//
	JUMPS        = []string{BRANCH, CBRANCH, BRANCHIND, RETURN}
	CALLS        = []string{CALL, CALLIND}
	STATIC_JUMPS = []string{BRANCH, CBRANCH, CALL}
	RETS         = []string{RETURN}
	// not including RETURN on IND_JUMPS since we choose to use the subroutine abstraction
	// IND_JUMPS    = []string{"BRANCHIND", "CALLIND", "RETURN"}
	IND_JUMPS = []string{BRANCHIND, CALLIND}
)

var (
	// how many bits in a byte
	BYTE_SIZE   = uint(8)
	NIBBLE_SIZE = BYTE_SIZE / 2
)

var (
	// XXX should harvest from architecture list
	ARCH_BYTES = uint(8)
	ARCH_BITS  = BYTE_SIZE * ARCH_BYTES
)

type Instruction struct {
	Disassembled string
	Offset       uint
	Length       uint
	IRLength     uint
}

func (i *Instruction) String() string {
	return fmt.Sprintf("0x%x (%d): %s", i.Offset, i.Length, i.Disassembled)
}

// "Raw" pcode, in "three-address code (TAC)" form
type Pcode struct {
	// XXX save memory and store as integer
	Op string

	Output *Varnode
	Inputs []*Varnode
	// Address space (for LOAD/STORE)
	Space *Varnode

	Ins *Instruction

	// When we run a pcode instruction that requires some undo functionality,
	// like any opaque, we store the state in a closure within the Pcode struct.
	Undo func() []byte
}

const (
	BRANCH    = "BRANCH"
	BRANCHIND = "BRANCHIND"
	CALL      = "CALL"
	CALLIND   = "CALLIND"
	CBRANCH   = "CBRANCH"
	LOAD      = "LOAD"
	RETURN    = "RETURN"
	STORE     = "STORE"
)

func (p *Pcode) String() string {
	if p.Op == "NOP" {
		return p.Op
	}
	return fmt.Sprintf("0x%x (len %d) @ %s%v --> %s", p.Ins.Offset, p.Ins.Length, p.Op, p.Inputs, p.Output)
}

func (p *Pcode) Brief() string {
	return fmt.Sprintf("0x%x @ %s%v --> %s", p.Ins.Offset, p.Op, p.Inputs, p.Output)
}

func (p *Pcode) IsCall() bool {
	for _, o := range CALLS {
		if p.Op == o {
			return true
		}
	}
	return false
}

func (p *Pcode) IsRet() bool {
	for _, o := range RETS {
		if p.Op == o {
			return true
		}
	}
	return false
}

func IsJump(opCode string) bool {
	for _, o := range JUMPS {
		if opCode == o {
			return true
		}
	}
	return false
}

func (p *Pcode) IsStaticJump() bool {
	for _, o := range STATIC_JUMPS {
		if p.Op == o {
			return true
		}
	}
	/*
		// more ghidra shenanigans. sometimes cbranch has register as second option despite not jumping to it
		// could actually be an artifact of jz/etc that uses eflags idk
		if p.Inputs[0].Universe == VARNODE_REGISTER {
			return false
		}
	*/
	return false
}

func (p *Pcode) IsIndirectJump() bool {
	for _, o := range IND_JUMPS {
		if p.Op == o {
			return true
		}
	}
	return false
}

func (p *Pcode) IsConditionalJump() bool {
	return p.Op == "CBRANCH"
}

const (
	VARNODE_UNIQUE = iota
	VARNODE_RAM
	VARNODE_REGISTER
	VARNODE_CONST
)

var VARNODE_SPACES = []VarnodeSpace{VARNODE_UNIQUE, VARNODE_RAM, VARNODE_REGISTER, VARNODE_CONST}

type VarnodeSpace int

func (u VarnodeSpace) String() string {
	switch u {
	case VARNODE_UNIQUE:
		return "unique"
	case VARNODE_RAM:
		return "ram"
	case VARNODE_REGISTER:
		return "reg"
	case VARNODE_CONST:
		return "const"
	}
	return "unknown"
}

type Varnode struct {
	Space  VarnodeSpace
	Offset uint
	Size   uint
}

func (v *Varnode) String() string {
	return fmt.Sprintf("(%s, 0x%02x, 0x%02x)", v.Space, v.Offset, v.Size)
}

func DumpIR(ir []*Pcode) string {
	var out strings.Builder
	for _, i := range ir {
		out.WriteString(i.String() + "\n")
	}
	return out.String()
}

func ParseIR(pcodeString string) ([]*Pcode, error) {
	output := []*Pcode{}
	var ins *Instruction

	var offset uint
	var disas string
	var addr string

	pcodeSlice := strings.Split(pcodeString, "\n")
	for _, p := range pcodeSlice {
		//fmt.Println("parsing pcode line:", p)
		p = strings.TrimSpace(p)
		if len(p) < 1 {
			continue
		}
		if p[0] == '0' {
			addr, disas, _ = strings.Cut(string(p), ":")
			offsetUint64, err := strconv.ParseUint(strings.TrimSpace(strings.ReplaceAll(addr, "0x", "")), 16, 64)
			if err != nil {
				return output, errors.New("Failed to read instruction offset: " + err.Error())
			}
			offset = uint(offsetUint64)

			// ins.Length = int(offset) - ins.Offset
			ins = &Instruction{
				Disassembled: strings.TrimSpace(disas),
				Offset:       offset,
			}

		} else if strings.HasPrefix(p, "instr_len") {
			_, insLenStr, _ := strings.Cut(p, ":")
			insLen, err := strconv.Atoi(strings.TrimSpace(insLenStr))
			if err != nil {
				return output, err
			}
			ins.Length = uint(insLen)
		} else {
			pcode, err := parsePcode(p)
			if err != nil {
				return output, err
			}
			pcode.Ins = ins
			ins.IRLength++
			output = append(output, pcode)
		}
	}

	if len(output) == 0 {
		// add nop instruction if none exists
		nop := &Pcode{Op: "NOP"}
		nop.Ins = ins
		output = append(output, nop)
		ins.IRLength++
	}

	return output, nil
}

func parsePcode(p string) (*Pcode, error) {
	var varnodeString string
	p = strings.TrimSpace(p)
	pcode := &Pcode{}

	//fmt.Println("pcode parse:", p)

	// get dest
	if p[0] == '(' {
		varnodeString, p, _ = strings.Cut(p, ")")
		pcode.Output = parseVarnode(varnodeString)
		// Remove equals sign
		p = strings.TrimPrefix(strings.TrimSpace(p), "=")
	}

	// get op
	pcode.Op, p, _ = strings.Cut(strings.TrimSpace(p), " ")

	// get inputs
	varnodeInputs := strings.Split(strings.TrimSpace(p), " ")
	for j, i := range varnodeInputs {
		if len(i) < 1 {
			return pcode, errors.New("Invalid varnode: " + i)
		}
		// Parse first part of mem ops as space rather than varnode
		if (pcode.Op == "LOAD" || pcode.Op == "STORE") && j == 0 {
			pcode.Space = parseVarnode(i)
		} else {
			pcode.Inputs = append(pcode.Inputs, parseVarnode(i))
		}
	}

	return pcode, nil
}

func parseVarnode(varnodeString string) *Varnode {
	tmp := varnodeString
	varnodeString = strings.Trim(varnodeString, ")")
	varnodeString = strings.Trim(varnodeString, "(")
	triple := strings.Split(varnodeString, ",")
	if len(triple) != 3 {
		log.Fatal("Invalid varnode:", varnodeString)
	}

	var universe int
	switch triple[0] {
	case "const":
		universe = VARNODE_CONST
	case "ram":
		universe = VARNODE_RAM
	case "register":
		universe = VARNODE_REGISTER
	case "unique":
		universe = VARNODE_UNIQUE
	default:
		log.Fatal("Unknown varnode universe:", triple[0])
		log.Fatal("parsing :", tmp)
	}

	// NOTE: assuming 64 bit max offset (address)!
	offsetUint64, err := strconv.ParseUint(strings.TrimSpace(strings.Replace(triple[1], "0x", "", -1)), 16, 64)
	if err != nil {
		log.Fatal(err)
	}
	offset := uint(offsetUint64)
	size, err := strconv.Atoi(strings.TrimSpace(triple[2]))
	if err != nil {
		log.Fatal(err)
	}
	return &Varnode{
		Space:  VarnodeSpace(universe),
		Offset: offset,
		Size:   uint(size),
	}
}
