package cel

/*
import (
	"testing"

	"github.com/hexops/autogold/v2"
)

func TestSS2PureSMT(t *testing.T) {
	// How fast can raw SMT solve stacksmash2?
	// Turns out at about 0.5 * 1.01^{0.86x} where x is input size and y is seconds
	s := BlankSubContext(t)

	argv := s.Solver.NewBv(64)
	f, err := s.Solver.CreateMemoryFunction("test", 64, 8)
	if err != nil {
		t.Fatal(err)
	}

	counter := s.Solver.ConcreteTerm(ItoB(0, 8))
	addOne := s.Solver.ConcreteTerm(ItoB(1, 8))
	compare := s.Solver.ConcreteTerm(ItoB(0, 8))
	theLetterB := s.Solver.ConcreteTerm(ItoB(0x42, 1))

	upTo := 80
	loads := []Term{}

	// Compare loop
	for range upTo {
		addr := s.Solver.Add(argv, counter)
		load := s.Solver.LOAD(f, 1, addr)
		loads = append(loads, load)
		memCmp := s.Solver.Equals(load, theLetterB)
		compare = s.Solver.IfThenElse(memCmp, s.Solver.Add(compare, addOne), compare)
		counter = s.Solver.Add(counter, addOne)
	}

	success := s.Solver.ConcreteTerm(ItoB(uint(upTo), 8))
	s.Solver.Assert(s.Solver.Equals(compare, success))

	argvDeref := s.Solver.Concat(
		loads...,
	)

	m, err := s.Solver.Sat()
	if err != nil {
		t.Fatal(err)
	}

	s.Solver.FillGraphFromModelTerms(m, s.Solver.Graph)

	autogold.Expect("0x4242424242424242424242424242424242424242424242424242424242424242424242424242424242424242424242424242424242424242424242424242424242424242424242424242424242424242").Equal(t, HexBytesLE(s.Solver.TermMap[argvDeref.ID].Value))

}
*/
