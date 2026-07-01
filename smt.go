package cel

import (
	"fmt"
	"strconv"
	"strings"

	"slices"

	"HOSTINGPLATFORM/cel/cel/log"
	"HOSTINGPLATFORM/cel/cel/pcode"
	"HOSTINGPLATFORM/cel/cel/yices"
)

type Solver struct {
	TermID int
	// push/pop. rn just push
	Assertions []Term
	MemFuncs   map[string]Term

	TermMap map[int]*ADG

	//Stack      []int
	Graph     *ADG
	Outsiders []*ADG
	RecordOps bool
	*log.Log
}

// they're good strings brent
const (
	SMT_EQUALS               = "SMT_EQUALS"
	SMT_NOTEQUALS            = "SMT_NOTEQUALS"
	SMT_NOT                  = "SMT_NOT"
	SMT_ITE                  = "SMT_ITE"
	SMT_ADD                  = "SMT_ADD"
	SMT_SUB                  = "SMT_SUB"
	SMT_MUL                  = "SMT_MUL"
	SMT_AND                  = "SMT_AND"
	SMT_OR                   = "SMT_OR"
	SMT_XOR                  = "SMT_XOR"
	SMT_SGREATER             = "SMT_SGREATER"
	SMT_LESSTHAN             = "SMT_LESSTHAN"
	SMT_SIGNEDLESSTHAN       = "SMT_SIGNEDLESSTHAN"
	SMT_SHIFTLEFT            = "SMT_SHIFTLEFT"
	SMT_SHIFTRIGHTLOGICAL    = "SMT_SHIFTRIGHTLOGICAL"
	SMT_SHIFTRIGHTARITHMETIC = "SMT_SHIFTRIGHTARITHMETIC"
	SMT_ZEROEXTEND           = "SMT_ZEROEXTEND"
	SMT_SIGNEXTEND           = "SMT_SIGNEXTEND"
	SMT_CONCAT               = "SMT_CONCAT"
	SMT_EXTRACT              = "SMT_EXTRACT"
	SMT_UPDATE               = "SMT_UPDATE"
	SMT_APPLICATION          = "SMT_APPLICATION"

	SMT_VALUE  = "SMT_VALUE"
	SMT_MEMORY = "SMT_MEMORY"

	// Load is a special annotation that is used to keep track of "writes", in any way we consider those
	SMT_LOAD = "SMT_LOAD"
)

func NewSolver() *Solver {
	s := Solver{
		Graph:    &ADG{Op: OP_GLUE},
		Log:      log.NewLogger(),
		MemFuncs: make(map[string]Term),
		TermMap:  make(map[int]*ADG),
	}
	return &s
}

func (s *Solver) NewSolverADG(op string) *ADG {
	return &ADG{
		Op: op,
	}
}

func (t *ADG) GetValueFromTerm(model *Model) []byte {
	ts := yices.TermBitsize(t.Term.Value)
	if ts <= 0 {
		return []byte{}
	}

	bvResult := make([]int32, ts)
	errcode := yices.GetBvValue(yices.ModelT(*model), t.Term.Value, bvResult)
	if errcode > 0 {
		log.Fatal("GetBvValue error code:", errcode)
	}

	// binary string is little endian?? aka reversed...
	// XXX cringe to load bin from array. inefficient, fix api
	var byteArray []byte
	for i := int(pcode.BYTE_SIZE); i < len(bvResult)+int(pcode.BYTE_SIZE)-1; i += int(pcode.BYTE_SIZE) {
		var activeByte byte
		for j := 0; j < int(pcode.BYTE_SIZE); j++ {
			activeByte = (activeByte << 1) + byte(bvResult[i-j-1])
		}
		byteArray = append(byteArray, activeByte)
	}

	return byteArray
}

func (s *Solver) FillGraphFromModelTerms(model *yices.ModelT, a *ADG) {
	for _, n := range s.TermMap {
		n.Value = n.GetValueFromTerm(model)
	}
}

func (s *Solver) RecordWrite(term Term, in []Term) {
	// New ID for that guy
	t := s.NewTerm(term.Value)
	s.RecordOp(SMT_LOAD, t, in)
}

func (s *Solver) RecordOp(op string, term Term, in []Term) {
	if !s.RecordOps {
		// This mostly useful for debugging
		return
	}

	/*
		s.Enter()
		defer s.Leave()
	*/

	var ok bool
	var a *ADG
	if a, ok = s.TermMap[term.ID]; !ok {
		a = s.NewSolverADG(op)
		a.Term = term
		s.TermMap[term.ID] = a
	}

	switch op {
	case SMT_EQUALS, SMT_NOTEQUALS, SMT_SGREATER, SMT_SIGNEDLESSTHAN, SMT_LESSTHAN:
		// Add assertions to graph
		s.Graph.AddInput(a)
	}

	/*
		pc, _, line, _ := runtime.Caller(3)
		fs := runtime.CallersFrames([]uintptr{pc})
		f, _ := fs.Next()
		_, fn, _ := strings.Cut(f.Function, "cel.")
		s.Debug("Recording op", "op", op, "termid", term, "in", in, "is", a, "fn", fn, "line", line)
	*/
	s.Debug("Recording op", "op", op, "termid", term, "in", in, "is", a)

	if term.Value < 0 {
		panic(s.CheckError(term))
	}

	for _, i := range in {
		var t *ADG
		if t, ok = s.TermMap[i.ID]; !ok {
			s.Error("Term not found", "term", t, "op", op, "i id", i.ID, "i term", i.Value)
			return
		}
		if slices.Contains(a.Inputs, t) {
			// Already a child!
			continue
		}
		a.AddInput(t)
	}
}

func (s *Solver) Clear() {
	s.Assertions = []Term{}
	s.MemFuncs = make(map[string]Term)
}

func (s *Solver) GetMemoryFunc(name string) Term {
	return s.MemFuncs[name]
}

func (s *Solver) RamString(counter int) string {
	return "ram" + strconv.Itoa(counter)
}

// DisplayMemory shows what the model thinks are all the values assigned to each map!
func (s *Solver) DisplayMemory(memoryFunc Term) string {
	var err error
	writes := make(map[uint]*ADG)
	indices := []uint{}

	// Collect all the writes!
	s.Graph.RunGraph(func(n *ADG) *ADG {
		if n.Op == SMT_LOAD && n.Inputs[0].Term.Value == memoryFunc.Value {
			// Make sure index is concrete
			if !n.Inputs[1].IsConcrete() {
				err = fmt.Errorf("non-concrete value: %s", n.Inputs[1])
				return &ADG{}
			}
			idx := BtoI(n.Inputs[1].Value)
			indices = append(indices, idx)
			writes[idx] = n
		}
		return nil
	})
	if err != nil {
		return err.Error()
	}

	var out strings.Builder
	var start uint
	slices.Sort(indices)

	if len(indices) > 0 {
		start = indices[0] - (indices[0] % 0x10)
	} else {
		return "(no indices available to display symbolic mem)"
	}

	out.WriteString(fmt.Sprintf("Display symbolic memory for func %s:\n", memoryFunc))
	// Let's chunk it into 0x10!
	for o, i := range indices {
		ns := i - (i % 0x10)
		if o > 0 {
			if ns < start+0x10 {
				continue
			} else if ns > start+0x10 {
				out.WriteString("... \n")
			}
		}
		start = ns
		out.WriteString(fmt.Sprintf("0x%x | ", start))
		for j := start; j < start+0x10; j++ {
			if v, ok := writes[j]; ok {
				out.WriteString(fmt.Sprintf("%2x ", v.Value))
			} else {
				out.WriteString("-- ")
			}
		}
		out.WriteString("\n")
	}

	return out.String()
}
