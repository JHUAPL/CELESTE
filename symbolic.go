package cel

import (
	"fmt"
	"log/slog"
	"slices"
	"sort"

	"HOSTINGPLATFORM/cel/cel/log"
	"HOSTINGPLATFORM/cel/cel/pcode"
)

func (s *SubContext) Model(a *ADG, assertions *[]Term) error {
	switch OpType(a.Op) {
	case OP_TYPE_NODE:
		// You're symbolic, you get a bv. Bvs are garbage collected
		if a.Term.Value < 0 && a.Node != nil {
			a.Term = s.Solver.NewBv(int(a.Node.Size * pcode.BYTE_SIZE))
			//c.Log.Debug("New symbolic bv", "label", a.Term, "is root", a.IsRootChild(), "inputs", len(a.Inputs))
		}
	case OP_TYPE_REGULAR:
		prevA := a.Term
		a.Term = s.ModelInSMT(a)
		// It's possible that we needed to reference the result of a value earlier...
		// If we DID have a previous term, set equal
		if prevA.Value >= 0 {
			*assertions = append(*assertions, s.Solver.Equals(prevA, a.Term))
			s.Error("hey this guy was already defined", "prevA", prevA, "a", a.Term)
		}
	case OP_TYPE_ASSERTION:
		a.Term = s.ModelInSMT(a)
		// Assert it, because, assertion
		*assertions = append(*assertions, a.Term)
	case OP_TYPE_MEM:
		switch a.Op {
		case OP_LOAD_RESOLVED:
			// Load resolved is LOAD(addr, storeArg)
			s.Debug("Modeling resolved load", "a", a, "inputs", a.Inputs, "t1", a.Term, "t2", a.Inputs[1].Term)
			a.Term = a.StoreValue().Term
		case OP_LOAD:
			// Symbolic loads are handled during mem processing, which is after this, so let's assign terms if needed
			if a.Term.IsValid() {
				s.Error("hey this guy was already defined", "that shouldn't happen", a, "a", a.Term)
			}
			a.Term = s.Solver.NewBv(int(a.Node.Size * pcode.BYTE_SIZE))
		case OP_STORE:
			// Stores are handled by creating the solver memory maps, before modeling operations state. They don't have any output
			return nil
		}
	case OP_TYPE_NOP:
		// do nothing
		return nil
	default:
		//c.Log.Debug("io condition", "cond", a.ComputedCondition)
		s.Log.Error("attempting to model type that has not been implemented", "adg", a, "op", a.Op)
	}

	if a.Term.Value == -1 {
		fmt.Println("term in question... something was missed?", a, a.Node.Size, a.Inputs, a.Ins)
		fmt.Println(a.Dump())
	}

	return s.Solver.CheckError(a.Term)
}

// AddSlice will correctly order the SLICE inputs! It does not remove overlaps because there should be
// no overlaps by design.
func (s *SubContext) AddSlice(dest *ADG, source *ADG, start int, diff int32, length int) {
	dest.Op = OP_SLICE

	//s.Debug("Adding slice...", "dest", dest.PrettyPrint(), "source", source.PrettyPrint())

	// Add it
	dest.AddInput(source)
	dest.Inputs = append(dest.Inputs, []*ADG{
		s.NewConstantADG(ItoB(uint(start), 4)),  // source start
		s.NewConstantADG(ItoB(uint(diff), 4)),   // diff
		s.NewConstantADG(ItoB(uint(length), 4)), // len
	}...)

	// Sort groups of four based on the start index
	dest.Extra = ""
	type group struct {
		values []*ADG
		index  uint
	}
	groups := make([]group, 0, len(dest.Inputs)/4)
	for i := 0; i < len(dest.Inputs); i += 4 {
		// Indexing on start + diff
		groups = append(groups, group{
			values: dest.Inputs[i : i+4],
			index:  BtoI(dest.Inputs[i+1].Value) + BtoI(dest.Inputs[i+2].Value),
		})
	}
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].index < groups[j].index
	})

	sortedInputs := make([]*ADG, 0, len(dest.Inputs))
	for _, g := range groups {
		sortedInputs = append(sortedInputs, g.values...)
		// Compute new extra string
		if dest.Extra != "" {
			dest.Extra += ", "
		}
		curStart := BtoI(g.values[1].Value)
		curDiff := int32(BtoI(g.values[2].Value))
		curLen := BtoI(g.values[3].Value)
		dest.Extra += fmt.Sprintf("out[%d:%d] = in[%d:%d]", int32(curStart)+curDiff, int(curStart)+int(curDiff)+int(curLen), curStart, curStart+curLen)
	}
	dest.Inputs = sortedInputs
}

func (s *SubContext) ModelInSMT(a *ADG) Term {
	switch a.Op {

	// just some extra smtlib helpers
	// bytewise only :^)
	case OP_EQUALS:
		return s.Solver.Equals(a.Inputs[0].Term, a.Inputs[1].Term)

	case OP_NOTEQUALS:
		return s.Solver.NotEquals(a.Inputs[0].Term, a.Inputs[1].Term)

	case OP_CONCAT:
		labels := []Term{}
		size := uint(0)
		for _, i := range a.Inputs {
			labels = append(labels, i.Term)
			size += i.Node.Size
		}
		if size == a.Node.Size {
			return s.Solver.Equals(a.Term, s.Solver.Concat(labels...))
		}
		fmt.Println("concat?", a.Inputs, "size", size)
		return s.Solver.ZeroExtend(s.Solver.Concat(labels...), (a.Node.Size-size)*pcode.BYTE_SIZE)

	case OP_INT_EQUAL:
		return s.Solver.IfThenElse(s.Solver.Equals(a.Inputs[0].Term, a.Inputs[1].Term), s.Solver.BvconstOne(8), s.Solver.BvconstZero(8))

	case OP_INT_NOTEQUAL:
		return s.Solver.IfThenElse(s.Solver.NotEquals(a.Inputs[0].Term, a.Inputs[1].Term), s.Solver.BvconstOne(8), s.Solver.BvconstZero(8))

	case OP_INT_LESS:
		return s.Solver.IfThenElse(s.Solver.LessThan(a.Inputs[0].Term, a.Inputs[1].Term), s.Solver.BvconstOne(8), s.Solver.BvconstZero(8))

	case OP_INT_SLESS:
		return s.Solver.IfThenElse(s.Solver.SignedLessThan(a.Inputs[0].Term, a.Inputs[1].Term), s.Solver.BvconstOne(8), s.Solver.BvconstZero(8))

	case OP_INT_ZEXT:
		if a.Node.Size < a.Inputs[0].Node.Size {
			log.Fatal("Attempted zero extend to a smaller sized node:", a)
		}
		in := a.Inputs[0].Term
		size := (a.Node.Size - a.Inputs[0].Node.Size) * pcode.BYTE_SIZE
		//fmt.Println("int zext:", len(a.Inputs), a.Inputs, size, a, "parent len", len(a.Parents))
		t := s.Solver.ZeroExtend(in, uint(size))
		return t

	case OP_INT_SEXT:
		if a.Node.Size < a.Inputs[0].Node.Size {
			log.Fatal("Attempted zero extend to a smaller sized node:", a)
		}
		in := a.Inputs[0].Term
		size := (a.Node.Size - a.Inputs[0].Node.Size) * pcode.BYTE_SIZE
		return s.Solver.SignExtend(in, uint(size))

	case OP_INT_ADD:
		return s.Solver.Add(a.Inputs[0].Term, a.Inputs[1].Term)

	case OP_INT_SUB:
		return s.Solver.Sub(a.Inputs[0].Term, a.Inputs[1].Term)

	// this is SIGNED! and pretty complex
	case OP_INT_SBORROW:
		zero := a.Inputs[0].Term
		one := a.Inputs[1].Term
		return s.Solver.IfThenElse(
			s.Solver.NotEquals(
				s.Solver.SignedLessThan(s.Solver.Sub(zero, one), zero),
				s.Solver.SignedGreaterThan(one, s.Solver.ConcreteTerm(ItoB(0, a.Inputs[1].Node.Size))),
			),
			s.Solver.BvconstOne(8),
			s.Solver.BvconstZero(8))

	case OP_INT_XOR:
		return s.Solver.Xor(a.Inputs[0].Term, a.Inputs[1].Term)

	case OP_INT_OR, OP_BOOL_OR:
		return s.Solver.Or(a.Inputs[0].Term, a.Inputs[1].Term)

	case OP_INT_AND, OP_BOOL_AND:
		return s.Solver.And(a.Inputs[0].Term, a.Inputs[1].Term)

	case OP_INT_LEFT:
		// shift left, padding with 0
		return s.Solver.ShiftLeft(a.Inputs[0].Term, s.Solver.Extract(a.Inputs[1].Term, (a.Inputs[0].Node.Size*pcode.BYTE_SIZE)-1, 0))

	case OP_INT_RIGHT:
		// logical (unsigned) shift right
		// XXX not sure what will happen if the varnode actually has a size larger than the bits in inputs[0].... Because we truncate it. pcode doesn't give
		// a hoot if the sizes are different but SMTLIB sure does
		return s.Solver.ShiftRightLogical(a.Inputs[0].Term, s.Solver.Extract(a.Inputs[1].Term, (a.Inputs[0].Node.Size*pcode.BYTE_SIZE)-1, 0))

	case OP_INT_SRIGHT:
		// arithmetic shift right
		// XXX not sure what will happen if the varnode actually has a size larger than the bits in inputs[0].... Because we truncate it. pcode doesn't give
		// a hoot if the sizes are different but SMTLIB sure does
		//log.Info(a, a.Inputs[0], a.Inputs[1], a.IR)
		return s.Solver.ShiftRightArithmetic(a.Inputs[0].Term, s.Solver.Extract(a.Inputs[1].Term, (a.Inputs[0].Node.Size*pcode.BYTE_SIZE)-1, 0))

	case OP_INT_MULT:
		return s.Solver.Mul(a.Inputs[0].Term, a.Inputs[1].Term)

	case OP_BOOL_NEGATE:
		return s.Solver.ZeroExtend(
			s.Solver.Not(s.Solver.Extract(a.Inputs[0].Term, 0, 0)),
			a.Node.Size*pcode.ARCH_BYTES-1)

	case OP_COPY:
		return a.Inputs[0].Term

	// SUBPIECE takes the X MSB of data. It's supposed to be endianness-aware, but by the time we are in yices land, everything is already encoded into a bv, so I don't know if that matters for us.
	//
	// From Pcode docs:
	//
	//	This is a truncation operator that understands the endianess of the data. Input1 indicates the number of least significant bytes of input0 to be thrown away. Output is then filled with any remaining bytes of input0 up to the size of output. If the size of output is smaller than the size of input0 plus the constant input1, then the additional most significant bytes of input0 will also be truncated.
	case OP_SUBPIECE:
		start := BtoI(a.Inputs[1].Value) * pcode.BYTE_SIZE
		end := min((a.Inputs[0].Node.Size*pcode.BYTE_SIZE)-1, (a.Node.Size*pcode.BYTE_SIZE)-1) + start
		return s.Solver.Extract(a.Inputs[0].Term, end, start)

	// SLICE is an additional helper method that makes slicing easier than subpiece/piece. It must be aware of endian-ness.
	//
	// SLICE has the following parameters:
	//
	//	node: the source buffer
	//	startIndex: the start of the slice for the source buf
	//	diffIndex: the difference in start index from source to dest buf
	//	sliceLen: the length of the slice
	case OP_SLICE:
		cond := []Term{}
		curr := int32(0)
		end := int32(a.Node.Size)

		for i := 0; i < len(a.Inputs); i += 4 {
			startIndex := int32(BtoI(a.Inputs[i+1].Value))
			diff := int32(BtoI(a.Inputs[i+2].Value))
			sliceLen := int32(BtoI(a.Inputs[i+3].Value))
			sourceStart := startIndex * int32(pcode.BYTE_SIZE)
			sourceEnd := ((sliceLen + startIndex) * int32(pcode.BYTE_SIZE)) - 1

			// If we have a gap, pad with zeroes
			if diff+startIndex != curr {
				//fmt.Println("bruther", "diff", diff, "start", startIndex, "Curr", curr, "node", a, "in", a.Inputs)
				cond = append(cond, s.Solver.ConcreteTerm(make([]byte, diff+startIndex)))
			}
			curr = diff + startIndex + sliceLen

			//fmt.Println("extracting", sourceEnd, sourceStart, "from", a.Inputs[i].PrettyPrint())
			what := s.Solver.Extract(a.Inputs[i].Term, uint(sourceEnd), uint(sourceStart))
			if what.Value == -1 {
				panic(s.Solver.CheckError(what))
			}
			cond = append(cond, what)
		}

		// If we have a gap in the back, pad with zeroes
		// We want slice to be equal to the output node. So we pad with a value-- either zero or symbolic.
		// I think we always want to do zero... in the case that there is no other slice. Means nobody used it.
		if end > curr {
			cond = append(cond, s.Solver.ConcreteTerm(make([]byte, end-curr)))
		}
		if len(cond) > 1 {
			// XXX little endian
			slices.Reverse(cond)
			return s.Solver.Concat(cond...)
		}
		return cond[0]

	}

	return s.Solver.EmptyTerm()
}

/* The IO */

func (s *SubContext) VarLOAD(a *ADG) Term {
	size := a.Node.Size
	offset := a.Inputs[0]
	currRam := s.Solver.MemFuncs[a.Extra]
	s.Debug("load value:", "currRam", currRam, "offset", offset)
	return s.Solver.LOAD(currRam, size, offset.Term)
}

/*
// VarSTORE is implemented by asserting an equivalence to an application of the memory
// function as set in the solver's mem.
func (s *SubContext) VarSTORE(a *ADG) smt.Term {
	curr := a.Extra
	ramNum, err := strconv.Atoi(strings.TrimPrefix(curr, "ram"))
	if err != nil {
		s.Log.Error("invalid ram number", "ramnum", ramNum, "on", a)
	}
	s.Debug("store value:", "currRam", a.Extra, "a", a, "val", a.StoreValue(), "offset", a.Address())
	offset := a.Inputs[0].Term
	size := a.Inputs[1].Node.Size
	return DSL.Equals(s.LOAD(s.MemFunctions[a.Extra], size, offset), a.StoreValue().Term)
}

func (s *SubContext) STORE(currRam, prevRam string, val, offset smt.Term, size uint) smt.Term {
	prev := s.MemFunctions[prevRam]
	out := s.MemFunctions[currRam]

	// Bitvectors are indexed in the SMT solver from 0 as LSB to len(bv) as MSB.
	// So, N goes from 0 (lowest) to highest, while the bv index starts at size and goes to 0.

	for n := range uint(size) {
		//s.Debug("writing", "n", n, "offset", offsets[i], "out", out)
		out = s.Solver.Update1(out,
			s.Solver.Add(offset, s.ConcreteTerm(ItoB(n, 8))),
			s.Solver.Extract(val, ((n+1)*8)-1, n*8),
		)
	}

	//s.Debug("setting prevram", "pram", prevRam, "out", out)
	//s.Debug("ram map", "map", s.Solver.Mem)
	return s.Solver.Equals(prev, out)
}
*/

/* The OPAQUES */

// opaque functions, inputs don't exist so we delay execution. is that 100% legit. same as load/stores really
func (c *Context) SyscallHandler(num int) {
	log.Fatal("syscall handler input:", num)
}

// kernel: temporary home for "symbolic" linux syscalls lol
// these act in the same way the above do
func (m *Machine) SyscallWrite() {
}

func (c *Context) SyscallRead(fd, buf, count uint) {
	// if reading from stdin, it's symbolic
	// otherwise should reference files open?
	//	same issue as load/store from stack really. how do you keep state in
	//	backwards slicing? you should only add the value if you're sure it's static
	// XXX
	if fd == 0 {
		for i := uint(0); i < count; i++ {
			// add to initial conditions

			//c.SymbolicMemory[buf+i] = &ADT{Bv: yices.NewBv(fmt.Sprintf("read%d", i), 1)}
		}
	} else {
		slog.Error("symbolic syscall read from non-stdin not yet supported")
	}
}
