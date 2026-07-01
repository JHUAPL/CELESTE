package cel

/*
import (
	"testing"

	"github.com/hexops/autogold/v2"
)

func TestSMTAdd(t *testing.T) {
	s := BlankSubContext(t)

	t1 := s.Solver.ConcreteTerm([]byte{0x10})
	t2 := s.Solver.ConcreteTerm([]byte{0x10})
	o := s.Solver.Add(t1, t2)
	t3 := s.Solver.ConcreteTerm([]byte{0x20})
	s.Solver.Assert(s.Solver.Equals(o, t3))

	m, err := s.Solver.Sat()
	if err != nil {
		t.Fatal(err)
	}
	s.Solver.FillGraphFromModelTerms(m, s.Solver.Graph)
	s.Solver.FillGraphFromModelTerms(m, s.Solver.Graph)
	DrawADG("a", s.Solver.Graph)

	autogold.Expect(`
GLUE
  SMT_EQUALS
    SMT_ADD (0x20)
      SMT_VALUE (0x10)
      SMT_VALUE (0x10)
    SMT_VALUE (0x20)
`).Equal(t, "\n"+s.Solver.Graph.DumpStructure())
}

func TestSMTSub(t *testing.T) {
	s := BlankSubContext(t)

	t1 := s.Solver.ConcreteTerm([]byte{0x30})
	t2 := s.Solver.NewBv(8)
	o := s.Solver.Sub(t1, t2)
	t3 := s.Solver.ConcreteTerm([]byte{0x20})
	s.Solver.Assert(s.Solver.Equals(o, t3))

	m, err := s.Solver.Sat()
	if err != nil {
		t.Fatal(err)
	}
	s.Solver.FillGraphFromModelTerms(m, s.Solver.Graph)

	autogold.Expect(`
 GLUE
   SMT_EQUALS
     (0x20) SMT_SUB
       (0x30) SMT_VALUE
       (0x10) SMT_VALUE
     (0x20) SMT_VALUE
`).Equal(t, "\n"+s.Solver.Graph.DumpStructure())
}

func TestSMTLoad(t *testing.T) {
	s := BlankSubContext(t)
	s.Solver.RecordOps = true

	f, err := s.Solver.CreateMemoryFunction("test", 64, 8)
	if err != nil {
		t.Fatal(err)
	}

	t2 := s.Solver.NewBv(64)
	l := s.Solver.Application1(f, t2)
	t3 := s.Solver.ConcreteTerm([]byte{0x41})
	s.Solver.Assert(s.Solver.Equals(l, t3))

	m, err := s.Solver.Sat()
	if err != nil {
		t.Fatal(err)
	}
	s.Solver.FillGraphFromModelTerms(m, s.Solver.Graph)

	autogold.Expect(`
 GLUE
   SMT_EQUALS
     (0x41) SMT_APPLICATION
       SMT_MEMORY
       (0x0000000000000000) SMT_VALUE
     (0x41) SMT_VALUE
`).Equal(t, "\n"+s.Solver.Graph.DumpStructure())
}

func TestSMTExtract(t *testing.T) {
	s := BlankSubContext(t)

	t1 := s.Solver.ConcreteTerm([]byte{0x41, 0x42, 0x43, 0x44})
	t3 := s.Solver.ConcreteTerm([]byte{0x41, 0x43})
	l := s.Solver.Extract(t1, 15, 0)
	s.Solver.Assert(s.Solver.LessThan(l, t3))

	m, err := s.Solver.Sat()
	if err != nil {
		t.Fatal(err)
	}
	s.Solver.FillGraphFromModelTerms(m, s.Solver.Graph)

	autogold.Expect(`
 GLUE
   SMT_LESSTHAN
     (0x4241) SMT_EXTRACT
       (0x44434241) SMT_VALUE
     (0x4341) SMT_VALUE
`).Equal(t, "\n"+s.Solver.Graph.DumpStructure())
}

func TestSMTCompositeTerm(t *testing.T) {
	s := BlankSubContext(t)

	t1 := s.Solver.NewBv(8)
	t2 := s.Solver.NewBv(8)
	t3 := s.Solver.NewBv(8)
	out := s.Solver.NewBv(8)
	tf := s.Solver.Equals(t1, t2)
	ite1 := s.Solver.IfThenElse(tf, t1, t2)
	ite2 := s.Solver.IfThenElse(tf, ite1, t3)
	s.Solver.Assert(s.Solver.Equals(out, ite2))

	m, err := s.Solver.Sat()
	if err != nil {
		t.Fatal(err)
	}
	s.Solver.FillGraphFromModelTerms(m, s.Solver.Graph)

	autogold.Expect(`
 GLUE
   SMT_EQUALS
     (0x00) SMT_VALUE
     (0x00) SMT_ITE
       SMT_EQUALS
         (0x00) SMT_VALUE
         (0x00) SMT_VALUE
       (0x00) SMT_ITE
         SMT_EQUALS
           (0x00) SMT_VALUE
           (0x00) SMT_VALUE
         (0x00) SMT_VALUE
         (0x00) SMT_VALUE
       (0x00) SMT_VALUE
`).Equal(t, "\n"+s.Solver.Graph.DumpStructure())
}

func TestSMTSymbolicStoreLoad(t *testing.T) {
	s := BlankSubContext(t)

	// We have two addresses, symbolic, which will be used to load/store
	symStoreAddr := s.Solver.NewBv(64)
	symLoadAddr := s.Solver.NewBv(64)

	f, err := s.Solver.CreateMemoryFunction("test", 64, 8)
	if err != nil {
		t.Fatal(err)
	}

	// This is our "concrete store" that is overwritten
	realAddr := s.Solver.ConcreteTerm([]byte{0x41, 0x42, 0x43, 0x44, 0x45, 0x46, 0x47, 0x48})
	theLetterA := s.Solver.ConcreteTerm([]byte{0x41})
	loadConc := s.Solver.LOAD(f, 1, realAddr)
	s.Solver.Assert(s.Solver.Equals(theLetterA, loadConc))

	// This is our "symbolic store" that we store to a secret list
	theLetterB := s.Solver.ConcreteTerm([]byte{0x42})

	// We want to construct an ITE such that the first value is loaded only if the symbolic doesn't
	// clobber it
	tf := s.Solver.Equals(symStoreAddr, symLoadAddr)
	ite := s.Solver.IfThenElse(tf, theLetterB, theLetterA)

	symLoadValue := s.Solver.NewBv(8)
	s.Solver.Graph.FindTerm(symLoadValue.ID).Extra = "result"
	s.Solver.Assert(s.Solver.Equals(ite, symLoadValue))

	// Assertations at the end ensure that this will be resolved symbolically to the same thing
	s.Solver.Assert(s.Solver.Equals(realAddr, symStoreAddr))
	s.Solver.Assert(s.Solver.Equals(realAddr, symLoadAddr))

	m, err := s.Solver.Sat()
	if err != nil {
		t.Fatal(err)
	}
	s.Solver.FillGraphFromModelTerms(m, s.Solver.Graph)

	autogold.Expect(`
 GLUE
   SMT_EQUALS
     (0x41) SMT_VALUE
     (0x41) SMT_APPLICATION
       SMT_MEMORY
       (0x4847464544434241) SMT_VALUE
   SMT_EQUALS
     (0x42) SMT_ITE
       SMT_EQUALS
         (0x4847464544434241) SMT_VALUE
         (0x4847464544434241) SMT_VALUE
       (0x42) SMT_VALUE
       (0x41) SMT_VALUE
     (0x42) (result) SMT_VALUE
   SMT_EQUALS
     (0x4847464544434241) SMT_VALUE
     (0x4847464544434241) SMT_VALUE
   SMT_EQUALS
     (0x4847464544434241) SMT_VALUE
     (0x4847464544434241) SMT_VALUE
`).Equal(t, "\n"+s.Solver.Graph.DumpStructure())
}
*/
