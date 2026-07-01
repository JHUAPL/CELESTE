package cel

import (
	"bytes"
	"slices"

	"HOSTINGPLATFORM/cel/cel/pcode"
)

const (
	NONE            = 0
	SOLVER_GROUNDED = iota << 1
	//SOLVER_NO_SIMPLIFY
	//SOLVER_NO_MEM_RESOLUTION
)

func FlagIsSet(flags, desired int) bool {
	return flags&desired == desired
}

const (
	SOLVERLITE_SAT = iota
	SOLVERLITE_UNSURE
	SOLVERLITE_CONCRETE_UNSAT
	SOLVERLITE_SYMBOLIC_UNSAT
	SOLVER_SAT
	SOLVER_UNSAT
)

// SolverLite does what a solverlite does. The bool is sat/unsat and the error is if we couldn't tell and need to defer
func (s *SubContext) SolverLite() *Conflict {
	sat, a, err := s.Context.CheckEQUALS(s.Graph, make(map[*ADG]struct{}))
	if err != nil {
		return &Conflict{
			Kind: SOLVERLITE_UNSURE,
		}
	}
	if sat {
		// Still not sure
		return &Conflict{
			Kind: SOLVERLITE_UNSURE,
		}
	}
	// Don't have symbolic solverlite yet
	return &Conflict{
		Kind:   SOLVERLITE_CONCRETE_UNSAT,
		Values: []*ADG{a},
	}
}

func (c *Context) CheckEQUALS(a *ADG, visited map[*ADG]struct{}) (bool, *ADG, error) {
	// Keep looking until we find something that is not
	for _, i := range a.Inputs {
		if _, ok := visited[i]; ok {
			continue
		} else {
			visited[i] = struct{}{}
		}
		sat, f, err := c.CheckEQUALS(i, visited)
		if !sat || err != nil {
			return sat, f, err
		}
	}
	// If not concrete, that means it lacks a concrete input and we dont know
	if a.Op == OP_EQUALS {
		//c.Log.Debug("checking op equals", "a", a, "in", a.Inputs[0], "in", a.Inputs[1], "val0", a.Inputs[0].Value, "val2", a.Inputs[1].Value)
		if a.ConcreteInputs() {
			if !bytes.Equal(a.Inputs[0].Value, a.Inputs[1].Value) {
				c.Log.Debug("solverlite check did not match!!", "a", a, "in", a.Inputs[0], "in", a.Inputs[1], "val0", a.Inputs[0].Value, "val2", a.Inputs[1].Value)
				return false, a, nil
			}
		}
	}
	// Everything was valid or underconstrained!
	return true, a, nil
}

const (
	LEMMA_PATH_CONTAINS     = iota
	LEMMA_PATH_NOT_CONTAINS = iota
	LEMMA_ADG
)

type Lemma struct {
	LemmaType int

	BlockOfInterest *pcode.Block

	// ADG?
	ADGAssertion *ADG

	// Proof of lemma
	Proof *SubContext
}

type PathAssertion struct {
	Op string
}

// StructuralDominance is a structural check that is useful for proving certain properties
// of a value; namely, is this block dominanted by a given block?
func (c *Context) StructuralDominance(dominator, dominates *pcode.Block) bool {
	paths, _ := pcode.FindPaths(dominates, c.EntryBlock)
	for {
		path := <-paths
		if path == nil {
			break
		}
		blocks := pcode.PathToBlocks(path)
		if !slices.Contains(blocks, dominator) {
			return false
		}
	}
	return true
}
