// Compatability layer so we are not so reliant on the exact semantics of
// the yices language. Now we call functions which give us Terms :)
package cel

import (
	"errors"
	"fmt"

	"HOSTINGPLATFORM/cel/cel/yices"
)

var (
	ErrorUnsat = yices.ErrorUnsat
	ErrorTerm  = yices.NullTerm
)

func init() {
	// Init yices on start
	yices.InitAndCheck()
}

type Model = yices.ModelT

type Term struct {
	ID    int
	Value yices.TermT
}

// Only positive, non-zero IDs are valid (i.e., starting at 1)
func (t Term) IsValid() bool {
	return t.Value > 0 && t.ID > 0
}

func (t Term) String() string {
	return fmt.Sprintf("%d/%d", t.ID, t.Value)
}

func (s *Solver) NewTerm(yt yices.TermT) Term {
	s.TermID++
	return Term{
		ID:    s.TermID,
		Value: yt,
	}
}

func (s *Solver) EmptyTerm() Term {
	return Term{
		ID:    -2,
		Value: -2,
	}
}

func (s *Solver) Assert(fmla ...Term) {
	s.Assertions = append(s.Assertions, fmla...)
}

func (s *Solver) CreateMemoryFunction(name string, inputSize int, outputSize int) (Term, error) {
	yt, err := yices.CreateMemoryFunction(name, inputSize, outputSize)
	t := s.NewTerm(yt)
	s.MemFuncs[name] = t
	s.RecordOp(SMT_MEMORY, t, nil)
	return t, err
}

func ExtractTerms(terms []Term) []yices.TermT {
	out := make([]yices.TermT, 0, len(terms))
	for _, a := range terms {
		out = append(out, a.Value)
	}
	return out
}

func (s *Solver) Sat() (*Model, error) {
	// If no assertions, it's SAT!
	if len(s.Assertions) == 0 {
		return nil, errors.New("no assertions")
	}

	y := yices.NewCheck()
	err := y.Assert(ExtractTerms(s.Assertions)...)
	if err != nil {
		return nil, err
	}

	stat := y.GetStatus()
	err = yices.CheckSat(stat)
	if err != nil {
		return nil, err
	}

	// Clean up check
	defer func() {
		yices.CloseConfig(&y.Cfg)
		yices.CloseParamRecord(&y.Params)
		yices.CloseContext(&y.Ctx)
		//GarbageCollect(nil, nil, 0)
		//Exit()
	}()
	return yices.GetModel(y.Ctx, 1), nil
}

/*
func (s *Solver) StopSearch() {
	yices.StopSearch(s.Backend.Ctx)
}
*/

func (s *Solver) CheckError(term Term) error {
	return yices.CheckError(term.Value)
}

func (s *Solver) CloseModel(m *Model) {
	yices.CloseModel(m)
}

func GarbageCollect(ts []yices.TermT, taus []yices.TypeT, keepNamed int32) {
	yices.GarbageCollect(ts, taus, keepNamed)
}

func (s *Solver) NewBv(size int) Term {
	t := s.NewTerm(yices.NewBv(size))
	s.RecordOp(SMT_VALUE, t, nil)
	return t
}

func (s *Solver) ParseBvhex(in string) Term {
	t := s.NewTerm(yices.ParseBvhex(in))
	s.RecordOp(SMT_VALUE, t, nil)
	return t
}

func (s *Solver) ConcreteTerm(val []byte) Term {
	return s.ParseBvhex(HexBytesLE(val)[2:])
}

func (s *Solver) BvconstOne(bits uint) Term {
	t := s.NewTerm(yices.BvconstOne(uint32(bits)))
	s.RecordOp(SMT_VALUE, t, nil)
	return t
}

func (s *Solver) BvconstZero(bits uint) Term {
	t := s.NewTerm(yices.BvconstZero(uint32(bits)))
	s.RecordOp(SMT_VALUE, t, nil)
	return t
}

/*

Ops

*/

func (s *Solver) Extract(input Term, high uint, low uint) Term {
	t := s.NewTerm(yices.Bvextract(input.Value, uint32(low), uint32(high)))
	s.RecordOp(SMT_EXTRACT, t, []Term{input})
	return t
}

func (s *Solver) Concat(inputs ...Term) Term {
	t := s.NewTerm(yices.Bvconcat(ExtractTerms(inputs)))
	s.RecordOp(SMT_CONCAT, t, inputs)
	return t
}

func (s *Solver) Equals(in, out Term) Term {
	t := s.NewTerm(yices.Eq(in.Value, out.Value))
	s.RecordOp(SMT_EQUALS, t, []Term{in, out})
	return t
}

func (s *Solver) NotEquals(output Term, input Term) Term {
	t := s.NewTerm(yices.Neq(output.Value, input.Value))
	s.RecordOp(SMT_NOTEQUALS, t, []Term{output, input})
	return t
}

func (s *Solver) Not(in Term) Term {
	t := s.NewTerm(yices.Bvnot(in.Value))
	s.RecordOp(SMT_NOT, t, []Term{in})
	return t
}

func (s *Solver) LessThan(in1, in2 Term) Term {
	t := s.NewTerm(yices.BvltAtom(in1.Value, in2.Value))
	s.RecordOp(SMT_LESSTHAN, t, []Term{in1, in2})
	return t
}

func (s *Solver) SignedLessThan(in1, in2 Term) Term {
	t := s.NewTerm(yices.BvsltAtom(in1.Value, in2.Value))
	s.RecordOp(SMT_SIGNEDLESSTHAN, t, []Term{in1, in2})
	return t
}

func (s *Solver) SignedGreaterThan(in1, in2 Term) Term {
	t := s.NewTerm(yices.BvsgtAtom(in1.Value, in2.Value))
	s.RecordOp(SMT_SGREATER, t, []Term{in1, in2})
	return t
}

func (s *Solver) IfThenElse(cond, tr, fa Term) Term {
	t := s.NewTerm(yices.Ite(cond.Value, tr.Value, fa.Value))
	s.RecordOp(SMT_ITE, t, []Term{cond, tr, fa})
	return t
}

/*
No updates for now
func (s *Solver) Update1(fun, idx, val Term) Term {
	t := s.NewTerm(yices.Update1(fun.Value, idx.Value, val.Value))
	s.RecordOp(SMT_UPDATE, t, []Term{fun, idx})
	return t
}
*/

func (s *Solver) Application1(fun, idx Term) Term {
	t := s.NewTerm(yices.Application1(fun.Value, idx.Value))
	s.RecordOp(SMT_APPLICATION, t, []Term{fun, idx})
	return t
}

func (s *Solver) Add(in1, in2 Term) Term {
	t := s.NewTerm(yices.Bvadd(in1.Value, in2.Value))
	s.RecordOp(SMT_ADD, t, []Term{in1, in2})
	return t
}

func (s *Solver) Sub(in1, in2 Term) Term {
	t := s.NewTerm(yices.Bvsub(in1.Value, in2.Value))
	s.RecordOp(SMT_SUB, t, []Term{in1, in2})
	return t
}

func (s *Solver) Mul(in1, in2 Term) Term {
	t := s.NewTerm(yices.Bvmul(in1.Value, in2.Value))
	s.RecordOp(SMT_MUL, t, []Term{in1, in2})
	return t
}

func (s *Solver) And(in1, in2 Term) Term {
	t := s.NewTerm(yices.Bvand2(in1.Value, in2.Value))
	s.RecordOp(SMT_AND, t, []Term{in1, in2})
	return t
}

func (s *Solver) Or(in1, in2 Term) Term {
	t := s.NewTerm(yices.Bvor2(in1.Value, in2.Value))
	s.RecordOp(SMT_OR, t, []Term{in1, in2})
	return t
}

func (s *Solver) Xor(in1, in2 Term) Term {
	t := s.NewTerm(yices.Bvxor2(in1.Value, in2.Value))
	s.RecordOp(SMT_XOR, t, []Term{in1, in2})
	return t

}

func (s *Solver) ShiftLeft(in1, in2 Term) Term {
	t := s.NewTerm(yices.Bvshl(in1.Value, in2.Value))
	s.RecordOp(SMT_SHIFTLEFT, t, []Term{in1, in2})
	return t
}

func (s *Solver) ShiftRightLogical(in1, in2 Term) Term {
	t := s.NewTerm(yices.Bvlshr(in1.Value, in2.Value))
	s.RecordOp(SMT_SHIFTRIGHTLOGICAL, t, []Term{in1, in2})
	return t
}

func (s *Solver) ShiftRightArithmetic(in1, in2 Term) Term {
	t := s.NewTerm(yices.Bvashr(in1.Value, in2.Value))
	s.RecordOp(SMT_SHIFTRIGHTARITHMETIC, t, []Term{in1, in2})
	return t
}

func (s *Solver) ZeroExtend(input Term, size uint) Term {
	t := s.NewTerm(yices.ZeroExtend(input.Value, uint32(size)))
	s.RecordOp(SMT_ZEROEXTEND, t, []Term{input})
	return t
}

func (s *Solver) SignExtend(input Term, size uint) Term {
	t := s.NewTerm(yices.SignExtend(input.Value, uint32(size)))
	s.RecordOp(SMT_SIGNEXTEND, t, []Term{input})
	return t
}

func (s *Solver) LOAD(currRam Term, size uint, offset Term) Term {
	// Lowest address is most significant byte.
	//0    1    2    3
	//0xff 0xff 0xff 0xff

	terms := make([]Term, 0, size)
	// If uint here, will overflow negative to high positive uint
	for n := int(size) - 1; n >= 0; n-- {
		if n == 0 {
			terms = append(terms,
				s.Application1(currRam, offset))
		} else {
			// Value: read from current RAM at bv plus offset. Needs to be a 64 bit constant because bv-add takes BVs of same size. XXX This of course then assumes 64 bit mem.
			terms = append(terms,
				s.Application1(
					currRam,
					s.Add(offset,
						s.ConcreteTerm(ItoB(uint(n), 8)),
					),
				),
			)
		}
	}
	if len(terms) == 1 {
		return terms[0]
	}

	return s.Concat(terms...)
}
