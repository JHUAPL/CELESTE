package cel

import ()

func (s *SubContext) CleanTerms(a *ADG) {
	a.Term.Value = 0
	for _, i := range a.Inputs {
		s.CleanTerms(i)
	}
}
