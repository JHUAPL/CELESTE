package cel

import (
	"bytes"
	"testing"

	"HOSTINGPLATFORM/cel/cel/loader"
	"HOSTINGPLATFORM/cel/cel/pcode"
)

var (
	testsPath = "./tests/"
)

func OpenAndLift(t *testing.T, binPath string) *Context {
	c, err := Open(binPath)
	if err != nil {
		t.Fatal(err)
	}
	addr := uint(c.Machine.Binary.Info().EntryPlusBase())
	c.Lift(addr)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func OpenWithGoal(t *testing.T, binPath string, to, from int) *Context {
	c, err := Open(binPath)
	if err != nil {
		t.Fatal(err)
	}

	c.EntryBlock, c.GoalBlock, err = c.PathEnds(int(to), int(from))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func BlankSubContext(t *testing.T) *SubContext {
	// I have two bytes here so that the page size is not max_int...
	someRets := []byte("\xca\xfe")
	l, err := loader.Load(bytes.NewReader(someRets), "test", loader.FORMAT_BLOB, "x86-64")
	if err != nil {
		t.Fatal(err)
	}

	m, err := NewMachine(l)
	if err != nil {
		t.Fatal(err)
	}

	return NewSubContext(NewContext(m))
}

func AddPCodeBlock(t *testing.T, c *Context, code string) *pcode.Block {
	ir, err := pcode.ParseIR(code)
	if err != nil {
		t.Fatal(err)
	}
	b := &pcode.Block{
		IR: ir,
	}
	return b
}

func Snippet(t *testing.T, code string) (*SubContext, *pcode.Block) {
	s := BlankSubContext(t)
	b := AddPCodeBlock(t, s.Context, code)
	return s, b
}

func SetLastVarEqual(s *SubContext, b *pcode.Block, to *ADG) *ADG {
	v := s.GetVar(b.LastIR().Output)
	n := s.NewEmptyADG(OP_EQUALS)
	n.Inputs = []*ADG{v, to}
	s.AddNewRootADG(n)
	return v
}

func SetLastVarNotEqual(s *SubContext, b *pcode.Block, to *ADG) *ADG {
	v := s.GetVar(b.LastIR().Output)
	n := s.NewEmptyADG(OP_NOTEQUALS)
	n.Inputs = []*ADG{v, to}
	s.AddNewRootADG(n)
	return v
}

func MustSolve(t *testing.T, s *SubContext, flags int) *Conflict {
	c, err := s.Solve(flags)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
