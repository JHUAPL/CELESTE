package cel

import (
	"testing"

	"github.com/hexops/autogold/v2"
)

func TestADGSliceSuperset(t *testing.T) {
	s, b := Snippet(t, `
0x0: fake instruction :^)
(unique,0x100,8) = COPY (const,0x4142434445464748,8)
(unique,0x0,4) = COPY (unique,0x100,4)
(register,0x0,8) = COPY (unique,0x0,8)
(unique,0x0,1) = COPY (register,0x0,1)
(unique,0x202,4) = COPY (register,0x2,4)
(unique,0x300,8) = COPY (unique,0x200,8)
		`)

	v := SetLastVarNotEqual(s, b, s.NewConstantADG(ItoB(0x0, 8)))
	s.Trace(0, b)
	s.Solve(NONE)
	autogold.Expect("0x0000464500000000").Equal(t, HexBytes(v.Value))

	s, b = Snippet(t, `
0x0: fake instruction :^)
(register,0x0,8) = COPY (register,0x8,8)
(register,0x0,4) = COPY (register,0x8,4)
(register,0x0,1) = COPY (register,0x8,1)
0x1: fork
(register,0x10,8) = COPY (register,0x8,8)
(register,0x10,4) = COPY (register,0x8,4)
(register,0x10,1) = COPY (register,0x8,1)
(register,0x8,8) = COPY (register,0x10,8)
(register,0x8,4) = COPY (register,0x10,4)
(register,0x8,1) = COPY (register,0x10,1)
0x1: set a past byte
(register,0x0,1) = COPY (const,0x0,1)
0x1: combine
(register,0x20,8) = COPY (register,0x10,8)
		`)
	b2 := AddPCodeBlock(t, s.Context, `
0x0: fake instruction :^)
(register,0x0,8) = COPY (register,0x100,8)
(register,0x0,4) = COPY (register,0x100,4)
(register,0x0,1) = COPY (register,0x100,1)
0x1: fork
(register,0x10,8) = COPY (register,0x100,8)
(register,0x10,4) = COPY (register,0x100,4)
(register,0x10,1) = COPY (register,0x100,1)
(register,0x10,2) = COPY (register,0x100,2)
0x1: set a past byte
(register,0x0,1) = COPY (const,0x0,1)
0x1: combine
(register,0x20,8) = COPY (register,0x10,8)
		`)

	v2 := SetLastVarEqual(s, b2, s.NewConstantADG(ItoB(0x42, 8)))
	s.Trace(0, b2)
	v = SetLastVarEqual(s, b, s.NewConstantADG(ItoB(0x41, 8)))
	s.Trace(1, b)
	s.Solve(NONE)
	autogold.Expect("0x4100000000000000").Equal(t, HexBytes(v.Value))
	autogold.Expect("0x4200000000000000").Equal(t, HexBytes(v2.Value))
}

func TestADGSliceSubset(t *testing.T) {
	s, b := Snippet(t, `
0x0: fake instruction :^)
(register,0x0,8) = COPY (register,0x30,8)
(unique,0x0,8) = INT_ADD (register,0x0,8) (const,0x8,8)
(register,0x0,8) = LOAD (const,0x0,8) (unique,0x0,8)
(unique,0x200,8) = LOAD (const,0x0,8) (register,0x0,8) 
(unique,0x200,1) = COPY (unique,0x200,1) 
(unique,0x300,8) = COPY (unique,0x200,8) 
		`)
	v := SetLastVarEqual(s, b, s.NewConstantADG(ItoB(0x41, 8)))
	s.Trace(0, b)
	MustSolve(t, s, SOLVER_GROUNDED)
	out := s.InitialOpaque[0].Inputs[1].Value
	autogold.Expect("0x4100000000000000").Equal(t, HexBytes(v.Value))
	autogold.Expect("0x41000000000000000000").Equal(t, HexBytes(out[:10]))
}

func TestADGSliceOverlapping(t *testing.T) {
	s, b := Snippet(t, `
0x0: fake instruction :^)
(register,0x0,8) = COPY (const,0x2122232425262728,8)
(register,0x0,2) = COPY (register,0x0,2)
(register,0x0,1) = COPY (register,0x0,1)
(register,0x0,4) = COPY (register,0x0,4)
		`)

	v := SetLastVarNotEqual(s, b, s.NewConstantADG(ItoB(0x0, 4)))
	s.Trace(0, b)
	MustSolve(t, s, NONE)
	autogold.Expect("0x28272625").Equal(t, HexBytes(v.Value))

	s, b = Snippet(t, `
0x0: fake instruction :^)
(register,0x0,8) = COPY (register,0x0,8)
(register,0x0,2) = COPY (register,0x0,2)
(register,0x0,1) = COPY (register,0x0,1)
(register,0x0,4) = COPY (register,0x0,4)
		`)
	v = SetLastVarEqual(s, b, s.NewConstantADG(ItoB(0x41, 4)))
	s.Trace(0, b)
	MustSolve(t, s, NONE)
	autogold.Expect("0x41000000").Equal(t, HexBytes(v.Value))
}

func TestADGSliceInvertOverlapping(t *testing.T) {
	s, b := Snippet(t, `
0x0: fake instruction :^)
(register,0x0,8) = COPY (const,0x2122232425262728,8)
(register,0x0,1) = COPY (register,0x0,1)
(register,0x0,2) = COPY (register,0x0,2)
(register,0x0,8) = COPY (register,0x0,8)
(register,0x0,4) = COPY (register,0x0,4)
		`)

	v := SetLastVarNotEqual(s, b, s.NewConstantADG(ItoB(0x0, 4)))
	s.Trace(0, b)
	s.Solve(NONE)

	autogold.Expect("0x28272625").Equal(t, HexBytes(v.Value))

	// Symbolic version
	s, b = Snippet(t, `
0x0: fake instruction :^)
(register,0x0,1) = COPY (register,0x0,1)
(register,0x0,2) = COPY (register,0x0,2)
(register,0x0,8) = COPY (register,0x0,8)
(register,0x0,4) = COPY (register,0x0,4)
		`)

	v = SetLastVarEqual(s, b, s.NewConstantADG(ItoB(0x41, 4)))
	s.Trace(0, b)
	s.Solve(NONE)
	autogold.Expect("0x41000000").Equal(t, HexBytes(v.Value))
}

func TestMemArgv(t *testing.T) {
	s, b := Snippet(t, `
0x0: rax <-- rsi (argv**); rax++ (argv[1])
(register,0x0,8) = INT_ADD (register,0x30,8) (const,0x8,8)
(register,0x0,8) = LOAD (const,0x0,8) (register,0x0,8)
0x01: load a symbolic value from argv[1]
(register,0x20,8) = LOAD (const,0x0,8) (register,0x0,8)
		`)

	v := SetLastVarEqual(s, b, s.NewConstantADG(ItoB(0x41, 8)))
	s.Trace(0, b)

	_, err := s.Solve(SOLVER_GROUNDED)
	if err != nil {
		t.Error(err)
	}

	autogold.Expect("0x4100000000000000").Equal(t, HexBytes(v.Value))

	out := s.InitialOpaque[0].Inputs[1].Value
	autogold.Expect("0x4100000000000000000000000000000000000000").Equal(t, HexBytes(out[:20]))
}

func TestMemStoreConc(t *testing.T) {
	s := BlankSubContext(t)
	b := AddPCodeBlock(t, s.Context, `
0x0: store successive concrete values to mem
STORE (const,0x0,8) (register,0x0,8) (const,0x11,8)
0x02: load a resolved value
(register,0x20,8) = LOAD (const,0x0,8) (register,0x0,8)
`)

	/*
		(register,0x0,8) = COPY (const,0x1011121314151617,8)
	*/
	v := SetLastVarNotEqual(s, b, s.NewConstantADG(ItoB(0x0, 8)))
	s.Trace(0, b)

	_, err := s.Solve(NONE)
	if err != nil {
		t.Error(err)
	}

	autogold.Expect("0x1100000000000000").Equal(t, HexBytes(v.Value))
}

func TestMemStoreEndianness(t *testing.T) {
	s := BlankSubContext(t)
	b := AddPCodeBlock(t, s.Context, `
0x0: store and read back mem
(unique,0x0,8) = COPY (const,0x44,8)
STORE (const,0x0,8) (unique,0x0,8) (const,0x01,8)
(register,0x0,8) = LOAD (const,0x0,8) (unique,0x0,8)
(register,0x0,8) = INT_ADD (const,0x01,8) (register,0x0,8)
0x1: add one and write it back and it should be, two
STORE (const,0x0,8) (unique,0x0,8) (register,0x0,8)
(register,0x0,8) = LOAD (const,0x0,8) (unique,0x0,8)
(register,0x0,8) = INT_ADD (const,0x01,8) (register,0x0,8)
0x2: make it 3
STORE (const,0x0,8) (unique,0x0,8) (register,0x0,8)
(register,0x0,8) = LOAD (const,0x0,8) (unique,0x0,8)
`)

	v := SetLastVarEqual(s, b, s.NewConstantADG(ItoB(0x03, 8)))
	s.Trace(0, b)

	_, err := s.Solve(NONE)
	if err != nil {
		t.Error(err)
	}
	//println(s.Graph.TemporalDump())
	//WriteGV("a", DrawADG(s.Graph))
	//s.DumpUnsatCore(s.Solver.Assertions...)
	//println(s.Solver.DisplayMemory(s.Solver.GetMemoryFunc("ram2")))
	//println(s.Solver.Graph.DumpPretty())

	autogold.Expect("0x0300000000000000").Equal(t, HexBytes(v.Value))
}

func TestMemResolvedLoad(t *testing.T) {
	s, b := Snippet(t, `
0x0: store and read back mem
(unique,0x0,8) = COPY (const,0x44,8)
STORE (const,0x0,8) (const,0x1337,8) (unique,0x0,8)
(register,0x0,8) = COPY (const,0x1337,8)
(register,0x0,8) = INT_ADD (const,0x01,8) (register,0x0,8)
(register,0x0,8) = INT_SUB (const,0x01,8) (register,0x0,8)
(register,0x20,8) = LOAD (const,0x0,8) (register,0x0,8)
`)

	SetLastVarEqual(s, b, s.NewConstantADG(ItoB(0x44, 8)))
	s.Trace(0, b)
	MustSolve(t, s, NONE)

	autogold.Expect(`
GLUE
  EQUALS
    LOAD (0x0000000000000044) (ram1)
      INT_SUB (0xffffffffffffecc9)
        CONSTANT (0x0000000000000001)
        INT_ADD (0x0000000000000000)
          CONSTANT (0x0000000000000001)
          COPY (0x0000000000000000)
            CONSTANT (0x0000000000001337)
    CONSTANT (0x0000000000000044)
  STORE (ram1)
    CONSTANT (0x0000000000001337)
    COPY (0x0000000000000044)
      CONSTANT (0x0000000000000044)
`).Equal(t, "\n"+s.Graph.DumpStructure())

}

/*
func TestMemSliceResolvedLoad(t *testing.T) {
	s, b := Snippet(t, `
0x0: store and read back mem
(unique,0x0,8) = COPY (const,0x44,8)
STORE (const,0x0,8) (unique,0x0,8) (const,0x1337,4)
(unique,0x0,8) = INT_ADD (unique,0x0,8) (const,0x4,8)
STORE (const,0x0,8) (unique,0x0,8) (const,0xcafe,4)
(unique,0x0,8) = INT_SUB (unique,0x0,8) (const,0x4,8)
(register,0x20,8) = LOAD (const,0x0,8) (unique,0x0,8)
`)

	SetLastVarEqual(s, b, s.NewConstantADG(ItoB(0x0000cafe00001337, 8)))
	s.Trace(0, b)
	MustSolve(t, s, NONE)

	autogold.Expect(`
 GLUE
   EQUALS
     (0x0000cafe00001337) LOAD_RESOLVED
       (0x0000000000000044) INT_SUB
         (0x0000000000000048) INT_ADD
           (0x0000000000000044) COPY
             (0x0000000000000044) CONSTANT
           (0x0000000000000004) CONSTANT
         (0x0000000000000004) CONSTANT
       (0x0000cafe00001337) (out[0:4] = in[0:4], out[4:8] = in[0:4]) SLICE
         (0x00001337) CONSTANT
         (0x00000000) CONSTANT
         (0x00000000) CONSTANT
         (0x00000004) CONSTANT
         (0x0000cafe) CONSTANT
         (0x00000000) CONSTANT
         (0x00000004) CONSTANT
         (0x00000004) CONSTANT
     (0x0000cafe00001337) CONSTANT
   (ram1) STORE
     (0x0000000000000048) INT_ADD
       (0x0000000000000044) COPY
         (0x0000000000000044) CONSTANT
       (0x0000000000000004) CONSTANT
     (0x0000cafe) CONSTANT
   (ram1) STORE
     (0x0000000000000044) COPY
       (0x0000000000000044) CONSTANT
     (0x00001337) CONSTANT
`).Equal(t, "\n"+s.Graph.DumpStructure())
}

func TestMemSlicePartialResolvedLoad(t *testing.T) {
	s, b := Snippet(t, `
0x0: store and read back mem
(unique,0x0,8) = COPY (const,0x44,8)
STORE (const,0x0,8) (unique,0x0,8) (const,0x1112131415161718,8)
(register,0x20,4) = LOAD (const,0x0,8) (unique,0x0,8)
`)

	SetLastVarEqual(s, b, s.NewConstantADG([]byte{0x18, 0x17, 0x16, 0x15}))
	s.Trace(0, b)
	MustSolve(t, s, NONE)

	autogold.Expect(`
 GLUE
   EQUALS
     (0x15161718) LOAD_RESOLVED
       (0x0000000000000044) COPY
         (0x0000000000000044) CONSTANT
       (0x15161718) (out[0:4] = in[0:4]) SLICE
         (0x1112131415161718) CONSTANT
         (0x00000000) CONSTANT
         (0x00000000) CONSTANT
         (0x00000004) CONSTANT
     (0x15161718) CONSTANT
   (ram1) STORE
     (0x0000000000000044) COPY
       (0x0000000000000044) CONSTANT
     (0x1112131415161718) CONSTANT
`).Equal(t, "\n"+s.Graph.DumpStructure())
}
*/

func TestMemSymbolicLoad(t *testing.T) {
	s, b := Snippet(t, `
0x0: ram1
STORE (const,0x0,8) (const,0x4070,8) (const,0x42,8)
STORE (const,0x0,8) (const,0x4078,8) (const,0x9192939495969698,8)
0x1: symbolic load
(unique,0x0,8) = INT_ZEXT (unique,0x0,1) (const,0x8,1)
(register,0x20,8) = INT_ADD (const,0x4000,8) (unique,0x0,8)
(register,0x20,4) = LOAD (const,0x0,8) (register,0x20,8)
`)

	s.Context.Machine.InsertPage(&Page{Begin: 0x4000, End: 0x5000, Data: make([]byte, 0x1000)})
	SetLastVarEqual(s, b, s.NewConstantADG(ItoB(0x42, 4)))
	s.Trace(0, b)
	MustSolve(t, s, SOLVER_GROUNDED)

	s.CleanTerms(s.Graph)
	autogold.Expect(`
GLUE
  EQUALS
    LOAD (0x00000042) (ram1)
      INT_ADD (0x0000000000004070)
        CONSTANT (0x0000000000004000)
        INT_ZEXT (0x0000000000000070)
          NODE (0x70)
          CONSTANT (0x08)
    CONSTANT (0x00000042)
  STORE (ram1)
    CONSTANT (0x0000000000004078)
    CONSTANT (0x9192939495969698)
  STORE (ram1)
    CONSTANT (0x0000000000004070)
    CONSTANT (0x0000000000000042)
  STORE (ram1)
    CONSTANT (0x000055555551ff17)
    NODE (0x00000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000)
`).Equal(t, "\n"+s.Graph.DumpStructure())
}

func TestMemSymbolicStore(t *testing.T) {
	s, b := Snippet(t, `
0x0: ram1
STORE (const,0x0,8) (const,0x4070,8) (const,0x42,8)
STORE (const,0x0,8) (const,0x4078,8) (const,0x9192939495969698,8)
0x1: symbolic store
(unique,0x0,8) = INT_ZEXT (unique,0x0,1) (const,0x8,1)
(register,0x20,8) = INT_ADD (const,0x4000,8) (unique,0x0,8)
STORE (const,0x0,8) (register,0x20,8) (unique,0x100,8)
0x2: symbolic load
(unique,0x10,8) = INT_ZEXT (unique,0x10,1) (const,0x8,1)
(register,0x20,8) = INT_ADD (const,0x4000,8) (unique,0x10,8)
(register,0x20,4) = LOAD (const,0x0,8) (register,0x20,8)
`)

	s.Context.Machine.InsertPage(&Page{Begin: 0x4000, End: 0x5000, Data: make([]byte, 0x1000)})
	SetLastVarEqual(s, b, s.NewConstantADG(ItoB(0x42, 4)))
	s.Trace(0, b)
	MustSolve(t, s, SOLVER_GROUNDED)

	autogold.Expect(`
GLUE
  EQUALS
    LOAD (0x00000042) (ram1)
      INT_ADD (0x0000000000004000)
        CONSTANT (0x0000000000004000)
        INT_ZEXT (0x0000000000000000)
          NODE (0x00)
          CONSTANT (0x08)
    CONSTANT (0x00000042)
  STORE (ram1)
    INT_ADD (0x0000000000004000)
      CONSTANT (0x0000000000004000)
      INT_ZEXT (0x0000000000000000)
        NODE (0x00)
        CONSTANT (0x08)
    NODE (0x0000000000000042)
  STORE (ram1)
    CONSTANT (0x0000000000004078)
    CONSTANT (0x9192939495969698)
  STORE (ram1)
    CONSTANT (0x0000000000004070)
    CONSTANT (0x0000000000000042)
  STORE (ram1)
    CONSTANT (0x000055555551ff17)
    NODE (0x00000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000)
`).Equal(t, "\n"+s.Graph.DumpStructure())
}
