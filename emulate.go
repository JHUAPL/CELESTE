// pcodemon_go
package cel

import (
	"bufio"
	"bytes"
	"embed"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"math/bits"
	"strconv"
	"strings"

	"HOSTINGPLATFORM/cel/cel/log"
	"HOSTINGPLATFORM/cel/cel/pcode"
)

//go:embed *_syscall_numbers
var syscallFiles embed.FS

func (m *Machine) InitCPU() {
	m.Log.Enter()
	defer m.Log.Leave()

	m.SlaSymbols = pcode.ReadSpecs(m.Binary.Info().Arch, "x86-64-gcc")
	largestRegister := m.SlaSymbols.Regs[len(m.SlaSymbols.Regs)-1]

	// ARCH_BYTES instead of register size because it's possible that the last register + size is smaller than the max(register+size)
	r := make([]byte, largestRegister.Offset+pcode.ARCH_BYTES)
	m.Regs = r

	// Map syscalls
	// XXX hardcoded 500 syscall names
	var syscallMap = make([]string, 500)
	x64_syscalls := "x64_linux_syscall_numbers"
	f, err := syscallFiles.Open(x64_syscalls)
	if err != nil {
		log.Fatal("Couldn't open file", x64_syscalls)
	}

	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		s := strings.Split(scanner.Text(), " ")
		i, err := strconv.Atoi(s[0])
		if err != nil {
			log.Fatal()
		}
		syscallMap[i] = s[1]
	}
	m.SyscallMap = syscallMap

	// Init Unique
	// XXX this is a ram drain... should we do map instead? uniques all have stupid offsets
	u := make([]byte, 0x100000)
	m.Unique = u

	// Set PC to entrypoint
	if m.Interpreter != nil {
		m.PC = uint(m.Interpreter.Info().Entry + m.Interpreter.Info().Base)
	} else {
		m.PC = uint(m.Binary.Info().Entry + m.Binary.Info().Base)
	}
	m.Log.Debug("Setting PC", "pc", Hex(m.PC))
}

func (m *Machine) PrintRegs() {
	red := "\033[31m"
	white := "\033[0m"
	// XXX sort list by offset of key
	order := []string{"RAX", "RBX", "RCX", "RDX", "RSI", "RDI", "RSP", "RBP", "R8", "R9", "R10", "R11", "R12", "R13", "R14", "R15"}
	v := &pcode.Varnode{
		Space:  pcode.VarnodeSpace(pcode.VARNODE_REGISTER),
		Offset: 0,
		Size:   pcode.ARCH_BYTES,
	}

	for _, reg := range order {
		v.Offset = m.SlaSymbols.GetRegOffset(reg)
		fmt.Printf("%s$%s%s: \t0x%x\n", red, reg, white, BtoI(m.Get(v)))
	}
}

func DumpBytesRaw(addr uint, data []byte, blockSize uint) {
	log.Fatal("unimplemented")
}

func (s *SubContext) DisplayMemory(addr uint, data []byte, blockSize uint, flags int) error {
	cyan := "\033[36m"
	white := "\033[0m"

	var mo *Model
	var err error
	if (flags & MEM_ALL) != 0 {
		mo, err = s.Solver.Sat()
		if err != nil {
			return err
		}
		defer s.Solver.CloseModel(mo)
	}

	for i := uint(0); i < uint(len(data)); i += blockSize {
		var left strings.Builder
		var right strings.Builder

		// Ensure printed offset
		offset := blockSize

		// Address
		fmt.Printf("%s0x%x%s | +0x%0"+strconv.Itoa(len(fmt.Sprintf("%x", len(data))))+
			"x: ", cyan, addr+i, white, i)

		for _, b := range data[i:min(uint(len(data)-1), i+blockSize)] {
			color := log.Au.White
			/*
				if mo != nil {
					if sb, ok := s.SymbolicWrite(addr+i+uint(j), mo); ok {
						color = log.Au.Yellow
						b = sb
					}
				}
			*/

			left.WriteString(color(fmt.Sprintf("%02x", b)).String())
			offset--

			if b < ' ' || b > '~' {
				right.WriteString(color(".").String())
			} else {
				right.WriteString(color(string(b)).String())
			}
		}

		for i := uint(0); i < offset; i++ {
			left.WriteString("  ")
		}

		// Print
		fmt.Print(left.String(), " || ", right.String(), "\n")
	}
	return nil
}

func (m *Machine) MachineContextPrint(ps []*pcode.Pcode) {
	fmt.Println("----------------------------------- regs -------")
	m.PrintRegs()
	fmt.Println("----------------------------------- stack ------")
	fmt.Println("----------------------------------- code -------")
	if len(ps) > 0 {
		fmt.Printf("#0x%x: %s\n", ps[0].Ins.Offset, ps[0].Ins.Disassembled)
		for _, p := range ps {
			fmt.Println(" |____", p.Output, " ", p.Op, " ", p.Inputs)
		}
	}
}

// Step one INSTRUCTION. Which may be many pcode
func (m *Machine) Step() error {
	// XXX want some kind of instruction cache so
	// we can optimize the very common case of linear execution
	// but we don't necessarily need basic blocks. probably replace ps
	// with the cached list of bb if they exist
	ps, err := m.Disassemble(m.PC)
	if err != nil {
		return err
	}
	slog.Debug("Stepping at", "pc", Hex(m.PC), "for ins", ps[0].Ins, "pcode", ps)
	m.MachineContextPrint(ps)
	i := 0

	for i < len(ps) {
		p := ps[i]
		m.ExecutionHistory = append(m.ExecutionHistory, p)

		for _, b := range m.Breakpoints {
			if b == p.Ins.Offset {
				m.DebuggerState = 1
			}
		}

		/*
			m.DebugCommand(dbg)
			if dbg.GoBack {
				if instructionCounter <= 0 {
					fmt.Println("ERROR: can't execute backwards at first instruction!!!")
					continue
				}
				g, i = m.ExecBackwards(opsExecuted[instructionCounter-1], g)
				opsExecuted = opsExecuted[:len(opsExecuted)-1]
				instructionCounter -= 1
				continue
			}
		*/

		// check for control flow change
		switch OpType(p.Op) {
		case OP_TYPE_REGULAR, OP_TYPE_MEM:
			m.EmulateIR(p)
			i++
			if i >= len(ps) {
				m.PC += p.Ins.Length
			}
		case OP_TYPE_JUMP:
			switch p.Op {
			case pcode.BRANCH, pcode.CALL:
				m.PC = p.Inputs[0].Offset
			case pcode.BRANCHIND, pcode.CALLIND, pcode.RETURN:
				m.PC = BtoI(m.Get(p.Inputs[0]))
			case pcode.CBRANCH:
				if BtoI(m.Get(p.Inputs[1])) == 1 {
					if p.Inputs[0].Space == pcode.VARNODE_CONST {
						i += int(p.Inputs[0].Offset)
					} else {
						m.PC = p.Inputs[0].Offset
					}
				}
			default:
				slog.Error("Unhandled jump type:", "op", p)
			}
		case OP_TYPE_OPAQUE:
			slog.Error("need to store opaque")
		default:
			slog.Error("Unhandled op type:", "op", OpType(p.Op))
		}
	}

	return nil
}

func (m *Machine) Continue() error {
	for {
		if err := m.Step(); err != nil {
			return err
		}
	}
}

func (m *Machine) ExecBackwards() {
}

// Run is the helper function for running a given IR statement on a machine.
// This operates only on ADT values, which can be informed by the model, or
// a concretization pass, and does NOT affect the original machine.
func (s *SubContext) EmulateADG(a *ADG, inputs [][]byte) ([]byte, error) {
	if a.Op == "" {
		s.Log.Warn("No Op for ADG", "a", a)
		return []byte{}, errors.New("invalid op")
	}

	//s.Debug("RunIR running:", "a", a, "args", a.Inputs)
	//defer c.handleReflectPanic(a)
	// defer a.PrettyPrint()

	// if opaque, resolve it
	switch OpType(a.Op) {
	case OP_TYPE_MEM:
		switch a.Op {
		case OP_LOAD_RESOLVED:
			return inputs[1], nil
		default:
			//s.Log.Debug("ignoring IO")
		}
		return []byte{}, nil
	case OP_TYPE_OPAQUE:
		// run opaqueRun func. opaquemodel and opaquerun? ie like modelio and runio?
		log.Fatal("support opaques")
	case OP_TYPE_REGULAR:
		if a.Node == nil {
			s.Log.Error("something's messed up, nil node passed to normal emulateadg", "a", a, "inputs", a.Inputs)
			return []byte{}, errors.New("nil node in emulateadg")
		}
		return Emulate(a.Op, a.Node.Size, inputs), nil
	}

	return []byte{}, errors.New("unknown type")
}

// EmulateIR DOES modify the original machine state. This modifies the intial
// concrete state that exploration occurs from.
func (m *Machine) EmulateIR(p *pcode.Pcode) {
	slog.Debug("EmulateIR running", "op", p.Op)
	var inputs [][]byte
	for _, i := range p.Inputs {
		inputs = append(inputs, m.Get(i))
	}
	if p.Output != nil {
		ret := Emulate(p.Op, p.Output.Size, inputs)
		m.Set(p.Output, ret)
	} else {
		Emulate(p.Op, 0, inputs)
	}

	if (p.Op) == CALLOTHER {
		m.SyscallHandler()
	}
}

func (m *Machine) Set(output *pcode.Varnode, data []byte) {
	var cpuUniverse []byte
	offset := output.Offset
	switch output.Space {
	case pcode.VARNODE_UNIQUE:
		cpuUniverse = m.Unique
		// cpu.Unique[offset] = val
	case pcode.VARNODE_RAM:
		log.Fatal("need to use loaded pages rather than ram. Use fetch/write")
	case pcode.VARNODE_REGISTER:
		cpuUniverse = m.Regs
		// cpu.Regs[offset] = val
		switch m.Endianness {
		case LITTLE_ENDIAN:
			offset += uint(len(data))
			for _, val := range data {
				cpuUniverse[offset] = val
				offset -= 1
			}
		case BIG_ENDIAN:
			for _, val := range data {
				cpuUniverse[offset] = val
				offset += 1
			}
		}
	}

	// For all other types: "big endian"
	for _, val := range data {
		cpuUniverse[offset] = val
		offset += 1
	}
	//log.Info("setting output", output, "to writeval", m.Get(output))
}

func (m *Machine) Get(v *pcode.Varnode) []byte {
	var byteArray []byte
	// var err error

	switch v.Space {
	case pcode.VARNODE_REGISTER:
		return m.Regs[v.Offset : v.Offset+v.Size]
	case pcode.VARNODE_RAM:
		log.Fatal("should not call Get on ram varnodes")
	case pcode.VARNODE_UNIQUE:
		return m.Unique[v.Offset : v.Offset+v.Size]
	case pcode.VARNODE_CONST:
		return ItoB(v.Offset, v.Size)
	}

	return byteArray
}

func ItoB(val uint, size uint) []byte {
	byteArray := make([]byte, size)
	switch size {
	case 1:
		return []byte{uint8(val)}
	case 2:
		binary.LittleEndian.PutUint16(byteArray, uint16(val))
	case 4:
		binary.LittleEndian.PutUint32(byteArray, uint32(val))
	case 8:
		binary.LittleEndian.PutUint64(byteArray, uint64(val))
	default:
		log.Fatal("Integer of size", size, "is not valid! If it's 16 or 32, suspect float/VEX")
	}
	return byteArray
}

// byte array to unsigned integer
func BtoI(byteArray []byte) uint {
	switch len(byteArray) {
	case 1:
		return uint(byteArray[0])
	case 2:
		return uint(binary.LittleEndian.Uint16(byteArray))
	case 4:
		return uint(binary.LittleEndian.Uint32(byteArray))
	case 8:
		return uint(binary.LittleEndian.Uint64(byteArray))
	}
	log.Fatal("Byte array of length", len(byteArray), "is not valid! If it's 16 or 32, it's likely some wack x86 float VEX instruction which we need to handle with a custom uint. or something:", byteArray)
	return 0
}

// byte array to signed integer
func BtoSI(byteArray []byte) int {
	switch len(byteArray) {
	case 1:
		return int(byteArray[0])
	case 2:
		return int(int16(binary.LittleEndian.Uint16(byteArray)))
	case 4:
		return int(int32(binary.LittleEndian.Uint32(byteArray)))
	case 8:
		return int(int64(binary.LittleEndian.Uint64(byteArray)))
	}
	log.Fatal("Byte array of length", len(byteArray), "is not valid! If it's 16 or 32, it's likely some wack x86 float VEX instruction which we need to handle with a custom uint")
	return 0
}

func (m *Machine) SetReg(reg pcode.SleighReg, value uint) {
	v := &pcode.Varnode{
		Space:  pcode.VarnodeSpace(pcode.VARNODE_REGISTER),
		Offset: reg.Offset,
		Size:   reg.Size,
	}
	m.Set(v, ItoB(value, v.Size))
}

/*
	func (m *Machine) INT_DIV(out *pcode.Varnode, in []*pcode.Varnode) {
		if in[0].Size != out.Size || in[1].Size != out.Size || in[0].Size != in[1].Size {
			log.Fatal("INT_DIV operation has varnodes sizes that do not match")
			return []byte{0}
		}
		if BtoI(second) == 0 {
			log.Fatal("INT_DIV cannot divide by zero")
		}
		return ItoB(BtoI(first)/BtoI(second), outsz)
	}
*/

/*
func (m *Machine) INT_CARRY(outsz uint, first, second []byte) []byte {
	if len(first) != len(second) {
		slog.Error("INT_CARRY operation performed on input varnodes with different sizes")
		return []byte{0}
	}
	if (BtoI(second) > 0 && BtoI(first) > math.MaxUint-BtoI(second)) || (BtoI(second) < 0 && BtoI(first) < math.MaxUint-BtoI(second)) {
		return []byte{1}
	}
	return []byte{0}
}

func (m *Machine) INT_SCARRY(outsz uint, first, second []byte) []byte {
	if len(first) != len(second) {
		slog.Error("INT_SCARRY operation performed on input varnodes with different sizes")
		return []byte{0}
	}
	if (int(BtoI(second)) > 0 && int(BtoI(first)) > math.MaxInt-int(BtoI(second))) || (int(BtoI(second)) < 0 && int(BtoI(first)) < math.MaxInt-int(BtoI(second))) {
		return []byte{1}
	}
	return []byte{0}
}
*/

func Emulate(op string, outsz uint, in [][]byte) []byte {

	switch op {
	case OP_COPY:
		return in[0]

	case OP_INT_AND:
		return ItoB(BtoI(in[0])&BtoI(in[1]), outsz)

	case OP_INT_OR:
		return ItoB(BtoI(in[0])|BtoI(in[1]), outsz)

	case OP_INT_LEFT:
		if len(in[0]) != int(outsz) {
			log.Fatal("INT_LEFT operation input0 size does not match output size")
			return []byte{0}
		}
		return ItoB(BtoI(in[0])<<BtoI(in[1]), outsz)

	case OP_INT_RIGHT:
		if len(in[0]) != int(outsz) {
			log.Fatal("INT_RIGHT operation input0 size does not match output size")
			return []byte{0}
		}
		return ItoB(BtoI(in[0])>>BtoI(in[1]), outsz)

	case OP_INT_ADD:
		return ItoB(BtoI(in[0])+BtoI(in[1]), outsz)

	case OP_INT_SUB:
		return ItoB(BtoI(in[0])-BtoI(in[1]), outsz)

	case OP_INT_XOR:
		// zero pad if varnodes are different sizes
		if len(in[0]) < len(in[1]) {
			in[0] = append(make([]byte, len(in[1])-len(in[0])), in[0]...)
		} else if len(in[1]) < len(in[0]) {
			in[1] = append(make([]byte, len(in[0])-len(in[1])), in[1]...)
		}

		out := make([]byte, outsz)

		// xor byte by byte
		for i := range out {
			out[i] = in[0][i] ^ in[1][i]
		}

		return out

	case OP_INT_SRIGHT:
		if len(in[0]) != int(outsz) {
			log.Fatal("INT_SRIGHT operation input0 size does not match output size")
			return []byte{0}
		}
		return ItoB(uint(int(BtoI(in[0]))>>int(BtoI(in[1]))), outsz)

	case OP_INT_MULT:
		return ItoB(BtoI(in[0])*BtoI(in[1]), outsz)

	case OP_INT_REM:
		if len(in[0]) != int(outsz) || len(in[1]) != int(outsz) || len(in[0]) != len(in[1]) {
			log.Fatal("INT_REM operation has varnodes sizes that do not match")
			return []byte{0}
		}
		return ItoB(BtoI(in[0])%BtoI(in[1]), outsz)

	case OP_INT_SDIV:
		if len(in[0]) != int(outsz) || len(in[1]) != int(outsz) || len(in[0]) != len(in[1]) {
			log.Fatal("INT_SDIV operation has varnodes sizes that do not match")
			return []byte{0}
		}
		if BtoI(in[1]) == 0 {
			log.Fatal("INT_SDIV cannot divide by zero")
		}
		return ItoB(uint(int(BtoI(in[0]))/int(BtoI(in[1]))), outsz)

	case OP_INT_SREM:
		if len(in[0]) != int(outsz) || len(in[1]) != int(outsz) || len(in[0]) != len(in[1]) {
			log.Fatal("INT_SREM operation has varnodes sizes that do not match")
			return []byte{0}
		}
		return ItoB(uint(int(BtoI(in[0]))%int(BtoI(in[1]))), outsz)

	case OP_INT_EQUAL:
		out := make([]byte, outsz)
		if len(in[0]) != len(in[1]) {
			log.Fatal("INT_EQUAL operation performed on input varnodes with different sizes", "in[0]", in[0], "in[1]", in[1])
		} else if bytes.Equal(in[0], in[1]) {
			out[0] = 1
		}
		return out

	case OP_INT_LESS:
		if len(in[0]) != len(in[1]) {
			slog.Error("INT_LESS operation performed on input varnodes with different sizes")
			return []byte{0}
		}
		if BtoI(in[0]) < BtoI(in[1]) {
			return []byte{1}
		}
		return []byte{0}

	case OP_INT_LESSEQUAL:
		if len(in[0]) != len(in[1]) {
			slog.Error("INT_LESSEQUAL operation performed on input varnodes with different sizes")
			return []byte{0}
		}
		if BtoI(in[0]) <= BtoI(in[1]) {
			return []byte{1}
		}
		return []byte{0}

	case OP_INT_SLESSEQUAL:
		if len(in[0]) != len(in[1]) {
			slog.Error("INT_SLESSEQUAL operation performed on input varnodes with different sizes")
			return []byte{0}
		}
		if int(BtoI(in[0])) <= int(BtoI(in[1])) {
			return []byte{1}
		}
		return []byte{0}

	case OP_INT_NOTEQUAL:
		if len(in[0]) != len(in[1]) {
			slog.Error("INT_EQUAL operation performed on input varnodes with different sizes")
			return []byte{0}
		}
		if !bytes.Equal(in[0], in[1]) {
			return []byte{1}
		}
		return []byte{0}

	case OP_INT_SLESS:
		if len(in[0]) != len(in[1]) {
			slog.Error("INT_SLESS operation performed on input varnodes with different sizes")
			return []byte{0}
		}
		if outsz != 1 {
			log.Fatal("INT_SLESS with non-one byte size output")
		}
		f := int(BtoSI(in[0]))
		s := int(BtoSI(in[1]))
		//log.Info("INT_SLESS: in[0]", f, "in[1]", s, "size", outsz)
		if f < s {
			return []byte{1}
		}
		return []byte{0}
	case OP_INT_SBORROW:
		// (if (distinct (bv-slt (bv-sub in[0] in[1]) in[0]) (bv-sgt in[1] 0)) (= output 0x01) (= output 0x00))

		if len(in[0]) != len(in[1]) {
			log.Fatal("INT_SBORROW operation performed on input varnodes with different sizes")
			return []byte{0}
		}

		f := int(BtoI(in[0]))
		s := int(BtoI(in[1]))

		//log.Info("SBORROW: in[0]", f, "in[1]", s, "f-s", f-s, "s-f", s-f)
		if ((f - s) < f) != (s > 0) {
			//log.Info("=== yes")
			return []byte{1}

		}
		//log.Info("=== no")
		return []byte{0}

	case OP_INT_2COMP:
		return ItoB((^BtoI(in[0]))+1, outsz)

	case OP_INT_NEGATE:
		return ItoB(^BtoI(in[0]), outsz)

	case OP_POPCOUNT:
		return ItoB(uint(bits.OnesCount(BtoI(in[0]))), outsz)

	case OP_INT_ZEXT:
		sz := int(outsz)
		if len(in[0]) > sz {
			log.Fatal("INT_ZEXT error: input size cannot be larger than output", "outsz", outsz, "in", len(in[0]))
		}

		outBytes := make([]byte, sz)
		for i := range sz {
			if i <= len(in[0])-1 {
				outBytes[i] = in[0][i]
			} else {
				outBytes[i] = byte(0)
			}
		}
		return outBytes

	case OP_INT_SEXT:
		sz := int(outsz)
		if len(in[0]) > sz {
			log.Fatal("INT_ZEXT error: input size cannot be larger than output")
		}

		outBytes := make([]byte, sz)
		//log.Info("SEXT:", in[0], HexBytes(in[0]))
		MSB := in[0][len(in[0])-1] & 128
		//log.Info("MSB: ", MSB)

		for i := range sz {
			if i <= len(in[0])-1 {
				outBytes[i] = in[0][i]
			} else {
				if MSB > 0 {
					outBytes[i] = byte(255)
				} else {
					outBytes[i] = byte(0)
				}
			}
		}
		return outBytes

	case OP_BOOL_XOR:
		return ItoB((BtoI(in[0]))^BtoI(in[1]), outsz)

	case OP_BOOL_AND:
		return ItoB((BtoI(in[0]))&BtoI(in[1]), outsz)

	case OP_BOOL_OR:
		return []byte{in[0][0] | in[1][0]}

	case OP_BOOL_NEGATE:
		if BtoI(in[0]) == 1 {
			return []byte{0}
		}
		return []byte{1}

	case OP_SLICE:
		// This is an endianness-specific instruction...?
		out := make([]byte, outsz)
		for i := 0; i < len(in); i += 4 {
			start := BtoI(in[i+1])
			diff := int32(BtoI(in[i+2]))
			slen := BtoI(in[i+3])

			//fmt.Println("out", out, "in", in[i], "slicing from start", start, "diff", diff, "slen", slen)
			for j := start; j < start+slen; j++ {
				out[diff+int32(j)] = in[i][j]
			}
		}
		return out

	case OP_CONCAT:
		out := make([]byte, outsz)
		counter := 0
		for _, i := range in {
			for j := range i {
				out[counter+j] = i[j]
			}
			counter += len(i)
		}
		return out

	case OP_SUBPIECE:
		// This is an endianness-specific instruction
		return in[0][BtoI(in[1]):]
	case CALLOTHER:
		return []byte{0}
	}

	log.Fatal("unimplemented op", "op", op)
	return []byte{}
}

/*
func (m *Machine) FLOAT_EQUAL(out *pcode.Varnode, in []*pcode.Varnode) {
	// if either input is NaN, output is false
	if math.IsNaN(math.Float64frombits(uint64(m.Get(in[0])))) || math.IsNaN(math.Float64frombits(uint64(m.Get(in[1])))) {
		m.Set(out, 0)
		return
	}

	if in[0].Size != in[1].Size {
		log.Fatal("FLOAT_EQUAL inputs must be the same size")
	} else if out.Size != 1 {
		log.Fatal("FLOAT_EQUAL output must be size 1")
	}

	if math.Float64frombits(uint64(m.Get(in[0]))) == math.Float64frombits(uint64(m.Get(in[1]))) {
		m.Set(out, 1)
	} else {
		m.Set(out, 0)
	}
}

func (m *Machine) FLOAT_NOTEQUAL(out *pcode.Varnode, in []*pcode.Varnode) {
	// if either input is NaN, output is false
	if math.IsNaN(math.Float64frombits(uint64(m.Get(in[0])))) || math.IsNaN(math.Float64frombits(uint64(m.Get(in[1])))) {
		m.Set(out, 0)
		return
	}

	if in[0].Size != in[1].Size {
		log.Fatal("FLOAT_NOTEQUAL inputs must be the same size")
	} else if out.Size != 1 {
		log.Fatal("FLOAT_NOTEQUAL output must be size 1")
	}

	if math.Float64frombits(uint64(m.Get(in[0]))) != math.Float64frombits(uint64(m.Get(in[1]))) {
		m.Set(out, 1)
	} else {
		m.Set(out, 0)
	}
}

func (m *Machine) FLOAT_LESS(out *pcode.Varnode, in []*pcode.Varnode) {
	// if either input is NaN, output is false
	if math.IsNaN(math.Float64frombits(uint64(m.Get(in[0])))) || math.IsNaN(math.Float64frombits(uint64(m.Get(in[1])))) {
		m.Set(out, 0)
		return
	}

	if in[0].Size != in[1].Size {
		log.Fatal("FLOAT_LESS inputs must be the same size")
	} else if out.Size != 1 {
		log.Fatal("FLOAT_LESS output must be size 1")
	}

	if math.Float64frombits(uint64(m.Get(in[0]))) < math.Float64frombits(uint64(m.Get(in[1]))) {
		m.Set(out, 1)
	} else {
		m.Set(out, 0)
	}
}

func (m *Machine) FLOAT_LESSEQUAL(out *pcode.Varnode, in []*pcode.Varnode) {
	// if either input is NaN, output is false
	if math.IsNaN(math.Float64frombits(uint64(m.Get(in[0])))) || math.IsNaN(math.Float64frombits(uint64(m.Get(in[1])))) {
		m.Set(out, 0)
		return
	}

	if in[0].Size != in[1].Size {
		log.Fatal("FLOAT_LESSEQUAL inputs must be the same size")
	} else if out.Size != 1 {
		log.Fatal("FLOAT_LESSEQUAL output must be size 1")
	}

	if math.Float64frombits(uint64(m.Get(in[0]))) <= math.Float64frombits(uint64(m.Get(in[1]))) {
		m.Set(out, 1)
	} else {
		m.Set(out, 0)
	}
}

func (m *Machine) FLOAT_ADD(out *pcode.Varnode, in []*pcode.Varnode) {
	if in[0].Size != out.Size || in[1].Size != out.Size || in[0].Size != in[1].Size {
		log.Fatal("FLOAT_ADD operation has varnodes sizes that do not match")
	}
	// if either input is NaN, output is NaN
	if math.IsNaN(math.Float64frombits(uint64(m.Get(in[0])))) || math.IsNaN(math.Float64frombits(uint64(m.Get(in[1])))) {
		m.Set(out, 0x7ff8000000000000)
		return
	}

	writeVal := math.Float64frombits(uint64(m.Get(in[0]))) + math.Float64frombits(uint64(m.Get(in[1])))
	m.Set(out, uint(math.Float64bits(writeVal)))
}

func (m *Machine) FLOAT_MULT(out *pcode.Varnode, in []*pcode.Varnode) {
	if in[0].Size != out.Size || in[1].Size != out.Size || in[0].Size != in[1].Size {
		log.Fatal("FLOAT_MULT operation has varnodes sizes that do not match")
	}
	// if either input is NaN, output is NaN
	if math.IsNaN(math.Float64frombits(uint64(m.Get(in[0])))) || math.IsNaN(math.Float64frombits(uint64(m.Get(in[1])))) {
		m.Set(out, 0x7ff8000000000000)
		return
	}

	writeVal := math.Float64frombits(uint64(m.Get(in[0]))) * math.Float64frombits(uint64(m.Get(in[1])))
	m.Set(out, uint(math.Float64bits(writeVal)))
}

func (m *Machine) FLOAT_DIV(out *pcode.Varnode, in []*pcode.Varnode) {
	if in[0].Size != out.Size || in[1].Size != out.Size || in[0].Size != in[1].Size {
		log.Fatal("FLOAT_DIV operation has varnodes sizes that do not match")
	}
	// if either input is NaN, output is NaN
	if math.IsNaN(math.Float64frombits(uint64(m.Get(in[0])))) || math.IsNaN(math.Float64frombits(uint64(m.Get(in[1])))) {
		m.Set(out, 0x7ff8000000000000)
		return
	}

	writeVal := math.Float64frombits(uint64(m.Get(in[0]))) / math.Float64frombits(uint64(m.Get(in[1])))
	m.Set(out, uint(math.Float64bits(writeVal)))
}

func (m *Machine) FLOAT_NEG(out *pcode.Varnode, in []*pcode.Varnode) {
	if in[0].Size != out.Size {
		log.Fatal("FLOAT_NEG input and output must be the same size")
	}
	// if input0 is NaN, output is NaN
	if math.IsNaN(math.Float64frombits(uint64(m.Get(in[0])))) {
		m.Set(out, 0x7ff8000000000000)
		return
	}

	writeVal := math.Float64frombits(uint64(m.Get(in[0]))) * float64(-1)
	m.Set(out, uint(math.Float64bits(writeVal)))
}

func (m *Machine) FLOAT_ABS(out *pcode.Varnode, in []*pcode.Varnode) {
	if in[0].Size != out.Size {
		log.Fatal("FLOAT_NEG input and output must be the same size")
	}
	// if input0 is NaN, output is NaN
	if math.IsNaN(math.Float64frombits(uint64(m.Get(in[0])))) {
		m.Set(out, 0x7ff8000000000000)
		return
	}

	writeVal := math.Abs(math.Float64frombits(uint64(m.Get(in[0]))))
	m.Set(out, uint(math.Float64bits(writeVal)))
}

func (m *Machine) FLOAT_SQRT(out *pcode.Varnode, in []*pcode.Varnode) {
	if in[0].Size != out.Size {
		log.Fatal("FLOAT_SQRT input and output must be the same size")
	}
	// if input0 is NaN, output is NaN
	if math.IsNaN(math.Float64frombits(uint64(m.Get(in[0])))) {
		m.Set(out, 0x7ff8000000000000)
		return
	}

	writeVal := math.Sqrt(math.Float64frombits(uint64(m.Get(in[0]))))
	m.Set(out, uint(math.Float64bits(writeVal)))
}

func (m *Machine) FLOAT_CEIL(out *pcode.Varnode, in []*pcode.Varnode) {
	if in[0].Size != out.Size {
		log.Fatal("FLOAT_NEG input and output must be the same size")
	}
	// if input0 is NaN, output is NaN
	if math.IsNaN(math.Float64frombits(uint64(m.Get(in[0])))) {
		m.Set(out, 0x7ff8000000000000)
		return
	}

	writeVal := math.Ceil(math.Float64frombits(uint64(m.Get(in[0]))))
	m.Set(out, uint(math.Float64bits(writeVal)))
}

func (m *Machine) FLOAT_FLOOR(out *pcode.Varnode, in []*pcode.Varnode) {
	if in[0].Size != out.Size {
		log.Fatal("FLOAT_NEG input and output must be the same size")
	}
	// if input0 is NaN, output is NaN
	if math.IsNaN(math.Float64frombits(uint64(m.Get(in[0])))) {
		m.Set(out, 0x7ff8000000000000)
		return
	}

	writeVal := math.Floor(math.Float64frombits(uint64(m.Get(in[0]))))
	m.Set(out, uint(math.Float64bits(writeVal)))
}

func (m *Machine) FLOAT_ROUND(out *pcode.Varnode, in []*pcode.Varnode) {
	if in[0].Size != out.Size {
		log.Fatal("FLOAT_NEG input and output must be the same size")
	}
	// if input0 is NaN, output is NaN
	if math.IsNaN(math.Float64frombits(uint64(m.Get(in[0])))) {
		m.Set(out, 0x7ff8000000000000)
		return
	}

	writeVal := math.Round(math.Float64frombits(uint64(m.Get(in[0]))))
	m.Set(out, uint(math.Float64bits(writeVal)))
}

func (m *Machine) FLOAT_NAN(out *pcode.Varnode, in []*pcode.Varnode) {
	if out.Size != 1 {
		log.Fatal("Output size must be 1")
	}

	if math.IsNaN(math.Float64frombits(uint64(m.Get(in[0])))) {
		m.Set(out, 1)
	} else {
		m.Set(out, 0)
	}
}

func (m *Machine) INT2FLOAT(out *pcode.Varnode, in []*pcode.Varnode) {
	m.Set(out, uint(math.Float64frombits(uint64(m.Get(in[0])))))
}

func (m *Machine) FLOAT2FLOAT(out *pcode.Varnode, in []*pcode.Varnode) {
	// if input0 is NaN, output is NaN
	if math.IsNaN(math.Float64frombits(uint64(m.Get(in[0])))) {
		m.Set(out, 0x7ff8000000000000)
		return
	}
	m.Set(out, uint(math.Float64frombits(uint64(m.Get(in[0])))))
}

func (m *Machine) TRUNC(out *pcode.Varnode, in []*pcode.Varnode) {
	m.Set(out, uint(int(math.Float64frombits(uint64(m.Get(in[0]))))))
}

func (m *Machine) PIECE(out *pcode.Varnode, in []*pcode.Varnode) {
	if in[0].Size+in[1].Size > out.Size {
		log.Fatal("PIECE operation perfomed on input varnodes with sizes that don't match output varnode")
	}

	m.Set(out, BtoI(append(m.GetBytes(in[0], in[0].Size), m.GetBytes(in[1], in[1].Size)...)))
}
*/

func (m *Machine) STORE(first, second, third []byte) []byte {
	addr := BtoI(second)
	writeVal := third
	/*
		// need this data for backwards debugging
		origBytes, err := m.Fetch(addr, in[2].Size)
		origVal := BtoI(origBytes)
		if err != nil {
			log.Fatal(err)
		}
		should record differences between bytes rather than both copies
	*/

	slog.Info("Writing to addr", "addr", addr, "val", writeVal)
	_, err := m.Write(addr, writeVal)
	if err != nil {
		log.Fatal(err)
	}

	return []byte{}
}

func (m *Machine) LOAD(outsz uint, first, second []byte) []byte {
	addr := BtoI(second)
	fetchedBytes, err := m.Fetch(addr, outsz)
	if err != nil {
		log.Fatal(err)
	}
	return fetchedBytes
}

func (m *Machine) CALLOTHER(outsz uint, first []byte) []byte {
	if BtoI(first) == 5 {
		m.SyscallHandler()
	}
	return []byte{0}
}
