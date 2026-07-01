package cel

import (
	"os"
	"strings"

	"HOSTINGPLATFORM/cel/cel/loader"
	"HOSTINGPLATFORM/cel/cel/log"
	"HOSTINGPLATFORM/cel/cel/pcode"
	"HOSTINGPLATFORM/cel/cel/sleigh"
)

const (
	LITTLE_ENDIAN = iota
	BIG_ENDIAN
)

// Machine state
type Machine struct {
	// Binary holds actual data about the binary from the loader
	Binary loader.Loader
	// and the interpreter i guess
	Interpreter loader.Loader

	// CPU facilities
	Regs []byte
	// Little endian by default
	Endianness int
	// XXX how do threads?
	Stack *Page
	PC    uint

	// Pages and memory
	// populate from pspec, hopefully
	SlaSymbols pcode.SlaInfo
	Bits       int

	// used for pcode unique spaces. can treat like normal memory
	Unique      []byte
	Pages       []*Page
	EntryPoints []*pcode.Block

	Brk uint64

	// OS facilities
	Argv            []uint
	Stdin           []*ADG
	FileDescriptors []*FileDescriptor
	SyscallMap      []string

	// Debugger facilities
	DebuggerState    int
	ExecutionHistory []*pcode.Pcode
	Breakpoints      []uint

	// Sleigh container
	Sleigh *sleigh.SleighContext

	*log.Log
}

func (m *Machine) LittleEndian() bool {
	return m.Endianness == LITTLE_ENDIAN
}

type FileDescriptor struct {
	PathName string
	Fd       *os.File
}

func NewMachine(l loader.Loader) (*Machine, error) {
	// XXX hardcoded 64 bit
	m := &Machine{
		Binary: l,
		Bits:   64,
		// SymbolicMemory: make(map[uint]*ADT),
		Log: log.NewLogger(),
	}
	err := m.MapBinary(l)
	if err != nil {
		return m, err
	}
	m.InitCPU()

	slaFile, err := pcode.GetSpecFile(m.Binary.Info().Arch + ".sla")
	if err != nil {
		return m, err
	}
	pSpecFile, err := pcode.GetSpecFile(m.Binary.Info().Arch + ".pspec")
	if err != nil {
		return m, err
	}
	m.Sleigh, err = sleigh.NewSleighContext(slaFile, pSpecFile, "")

	// XXX hardcoded stack size..
	m.Argv = m.InitStack([]string{"./myprog", strings.Repeat("Z", 0xd0)})

	return m, err
}

// XXX add env
// Returns list of argv offsets on the staack
func (m *Machine) InitStack(argv []string) []uint {
	m.Log.Enter()
	defer m.Log.Leave()
	m.Log.Debug("Initializing CPU")

	// XXX add env
	// XXX break out into os-specific
	stackSize := uint(0x20000)
	stackBase := uint(0x555555500000)

	stack := &Page{
		Begin: stackBase,
		End:   stackBase + stackSize - 1,
		// Prot:  prot,
		Description: "stack",
		// File:  file,
		Data: make([]byte, stackSize),
	}

	m.Pages = append(m.Pages, stack)
	m.Stack = stack

	// fill env variables and any symbolic argv
	//	(platform dependent)

	// push compact list
	// envStrings := strings.Join(argv, "")
	// log.Info("arg strings:", envStrings)

	// Addresses to strings
	argvAddrs := []uint{}

	// Offset from "top" of stack frame
	stackFrame := uint(0)
	//log.Printf("0x%x", stackFrame)

	// Push null byte to end argv string list
	stackFrame += pcode.ARCH_BYTES
	stack.Push(stackFrame, ItoB(0, pcode.ARCH_BYTES))
	//log.Printf("0x%x", stackFrame)

	for _, a := range argv {
		// Push to stack
		stackFrame += uint(len(a))
		stack.Push(stackFrame, []byte(a))
		argvAddrs = append(argvAddrs, m.Stack.End-stackFrame)

		// Round for dword alignment
		stackFrame += uint(len(a) % int(pcode.ARCH_BYTES*2))
		//log.Printf("0x%x", stackFrame)
	}

	// Push null byte to end argv proper
	stackFrame += pcode.ARCH_BYTES
	stack.Push(stackFrame, ItoB(0, pcode.ARCH_BYTES))
	//log.Printf("0x%x", stackFrame)

	// Push argv addresses (reverse order)
	for i := len(argvAddrs) - 1; i >= 0; i-- {
		a := argvAddrs[i]
		stackFrame += pcode.ARCH_BYTES
		stack.Push(stackFrame, ItoB(uint(a), pcode.ARCH_BYTES))
	}

	// Push argc
	stackFrame += pcode.ARCH_BYTES
	stack.Push(stackFrame, ItoB(uint(len(argv)), pcode.ARCH_BYTES))
	//log.Printf("0x%x", stackFrame)

	m.SetReg(m.SlaSymbols.Sp, uint(stack.End-stackFrame))
	// m.SetReg("rbp", uint((1+m.Stack.End)-(stackFrame*pcode.ARCH_BYTES)))
	// m.SetReg("rbp", 0)
	// XXX temporary fix for rbp shenanigans while we're not emulating the start of libc
	rbp, err := m.SlaSymbols.FindRegByName("RBP")
	if err != nil {
		log.Fatal(err)
	}
	m.SetReg(*rbp, uint(stack.End-stackFrame))

	// XXX dont hardcode other regs! libc will set this up when we emulate it
	// rdi == argc
	// rsi == **argv
	m.SetReg(*m.SlaSymbols.DefaultPrototype[0], uint(len(argv)))
	m.SetReg(*m.SlaSymbols.DefaultPrototype[1], uint((stack.End-stackFrame)+pcode.ARCH_BYTES))

	return argvAddrs
}

func (m *Machine) GetReg(reg *pcode.SleighReg) []byte {
	return m.Get(m.MakeRegNode(reg))
}

func (m *Machine) GetStackArg(index uint) []byte {
	val, err := m.Fetch(BtoI(m.GetReg(&m.SlaSymbols.Sp))-(index*pcode.ARCH_BYTES), pcode.ARCH_BYTES)
	if err != nil {
		log.Fatal("Mem fetch error")
	}
	return val
}

// convert Sleigh reg to varnode
func (m *Machine) MakeRegNode(reg *pcode.SleighReg) *pcode.Varnode {
	return &pcode.Varnode{
		Space:  pcode.VARNODE_REGISTER,
		Offset: reg.Offset,
		Size:   reg.Size,
	}
}
