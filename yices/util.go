package yices

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

	"HOSTINGPLATFORM/cel/cel/log"
)

const (
	MAX_BV_SIZE = ^uint32(0)
)

var (
	ErrorUnsat = errors.New("model is unsatisfiable")
	ErrorFail  = errors.New("model failed to produce result")
)

func CheckError(term TermT) error {
	if term == NullTerm {
		var errString string
		if ye := YicesError(); ye != nil {
			errString = ye.String()
		} else {
			errString = "yices error :( no string?"
		}
		return errors.New(errString)
	}
	return nil
}

// stolen helper functions
func NewBv(size int) TermT {
	if size > int(MAX_BV_SIZE) {
		slog.Error("Bv size exceeds max value:", "size", size)
		return NullTerm
	}
	bvT := BvType(uint32(size))
	return NewUninterpretedTerm(bvT)
}

func (s *Solver) GetStatus() SmtStatusT {
	return CheckContext(s.Ctx, s.Params)
}

func CreateMemoryFunction(name string, inputSize int, outputSize int) (TermT, error) {
	// tau is type, of domain. So our input address :)
	tau := BvType(uint32(inputSize))
	if tau == NullType {
		return -1, errors.New("Error creating input tau")
	}

	// range is output type, or a byte! Which is 8 bits for
	// everything we care about.
	//
	// _ BitVec X does not work when using yices ParseType! SMT2
	// parsing is NOT part of the API. Need to use ys bitvector.
	rng := BvType(uint32(outputSize))

	if rng == NullType {
		return -1, errors.New("error creating output rng")
	}

	sigma := FunctionType1(tau, rng)
	if sigma == NullType {
		return -1, errors.New("error creating function sigma")
	}

	t := NewUninterpretedTerm(sigma)
	return t, nil
}

func (s *Solver) Assert(fmla ...TermT) error {
	var errString string
	if len(fmla) == 0 {
		return errors.New("empty term list passed to assert")
	}
	for _, t := range fmla {
		if int(t) > 30000000 {
			return fmt.Errorf("number of term too large, need to fix terms gc: %d", fmla)
		}
	}
	if ret := AssertFormulas(s.Ctx, fmla); ret != 0 {
		if ye := YicesError(); ye != nil {
			errString = ye.String()
		}
		return fmt.Errorf("non-zero return code from AssertFormulas: %d %s %v", ret, errString, fmla)
	}
	return nil
}

type Solver struct {
	Cfg    ConfigT
	Ctx    ContextT
	Params ParamT
}

func InitAndCheck() {
	Init()
	/*
		yices code: 1 is true
			#ifdef THREAD_SAFE
			EXPORTED int32_t yices_is_thread_safe(void) {
			  return 1;
			}
			#else
			EXPORTED int32_t yices_is_thread_safe(void) {
			  return 0;
			}
			#endif
	*/
	if res := IsThreadSafe(); res == 0 {
		PrintError(os.Stderr)
		err := fmt.Errorf("yices was compiled not thread safe! return value: %d", res)
		log.Fatal(err)
	}
}

func NewCheck() *Solver {
	s := Solver{}
	InitConfig(&s.Cfg)
	// Quantifier-free arrays and BV and uninterp functions
	err := DefaultConfigForLogic(s.Cfg, "QF_ABV")
	if err != nil {
		PrintError(os.Stdout)
		log.Fatal("Failed to set logic...")
	}
	SetConfig(s.Cfg, "mode", "one-shot")
	InitContext(s.Cfg, &s.Ctx)
	InitParamRecord(&s.Params)
	DefaultParamsForContext(s.Ctx, s.Params)

	return &s
}

/*
// The model must be satisfiable at the time of pushing
func (s *Solver) Push() error {
	ret := Push(s.Ctx)
	if ret != 0 {
		return errors.New(fmt.Sprintf("Non-zero return code from push: %d, %s", ret, YicesError()))
	}
	return nil
}

func (s *Solver) Pop() error {
	ret := Pop(s.Ctx)
	if ret != 0 {
		return errors.New(fmt.Sprintf("Non-zero return code from pop: %d, %s", ret, YicesError()))
	}
	return nil
}
*/

func CheckSat(stat SmtStatusT) error {
	if stat == StatusUnsat {
		return ErrorUnsat
	} else if stat != StatusSat {
		return ErrorFail
	}
	return nil
}

func (s *Solver) UnsatCore() []TermT {
	return GetUnsatCore(s.Ctx)
}

func (s *Solver) CheckAssuming(assertions ...TermT) error {
	return CheckSat(CheckContextWithAssumptions(s.Ctx, s.Params, assertions))
}
