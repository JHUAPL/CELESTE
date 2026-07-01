package cel

import (
	"bytes"
	"errors"
	"fmt"
	"time"

	"HOSTINGPLATFORM/cel/cel/pcode"
)

const (
	UC       = false
	GROUNDED = true
)

func (s *SubContext) SymbolicArgv(argvSize int) {
	// XXX make argv a real thing
	arg := s.CreateSym(argvSize, s.PathIndex)
	stackDest := s.NewConstantADG(ItoB(s.Context.Machine.Argv[1], 8))
	store := &ADG{
		Op: "STORE",
	}
	store.AddInput(stackDest, arg)
	s.InitialOpaque = append(s.InitialOpaque, store)
}

func (s *SubContext) HasBeenEntirelyWritten(mems map[uint]struct{}, addr, size int) bool {
	// XXX little endian
	// XXX Replace this with an iterator on machine! Then everyone can take a map[uint]any and not have
	for i := addr; i < addr+size; i++ {
		if _, ok := mems[uint(i)]; !ok {
			return false
		}
	}
	return true

}

// Resolve memory "in place", meaning adding values to the model.
// Worst case is a search for a certain value, for which we have a
// assisting heuristic.
//
// Two components to ResolveMemory: one deals with the overapproximation
// handed to it from LinConc. This ensures we can represent in-model loads
// and stores without a loss of soundness (but with a loss of precision).
// The second component is actually resolving values from the retrievals
// we have, without loading the entire binary into memory at once. This
// is done by pulling non-symbolically backed loads from our starting state,
// and representing those in SMT wrapped in ITEs.
func (s *SubContext) LazyLoadGroundedMemory(assertions ...Term) (*Model, error) {
	root := s.Graph

	s.Enter()
	defer s.Leave()

	memConds := []*ADG{}
	// Reverse the IO list
	for j := range s.IO {
		i := s.IO[len(s.IO)-1-j]
		memConds = append(memConds, i)
	}

	// Count is a count of how many NEW out-of-model loads were made. We want
	// to continue until we find a satisfiable assignment with zero changes
	// made.
	count := -1
	newlyAddedLoads := make(map[string]map[uint]struct{})
	additionalConditions := 0
	var mo *Model
	var err error

	for count != 0 {
		s.Debug("Going around!")

		count = 0
		t := time.Now()

		// allStores goes inside the loop to be reset, since it is built up each time
		allMyStores := make(map[uint]struct{})

		// Retreiving the same model for each loop run is critical, since
		// we are relying on the same set of assignments for building our
		// tree in memory.

		s.Debug("Solving memory...", "assertions", len(assertions), "io", len(memConds), "mem additional", additionalConditions)
		if mo != nil {
			s.Solver.CloseModel(mo)
		}
		mo, err = s.Solver.Sat()
		if err != nil {
			/*
				s.Debug("dumping...", "err", err)
				all := make([]smt.Term, 0, len(assertions)+len(additionalConditions))
				all = append(all, assertions...)
				all = append(all, additionalConditions...)
				s.DumpUnsatCore(all...)
			*/
			return nil, fmt.Errorf("unsat in mem conc: %w", err)
		}
		s.FillGuessesFromModel(mo, root)

		s.Debug("Starting memory grounding", "memconds", len(memConds), "count", count, "model took", time.Since(t))

		// memConds, as we receive it, is sorted backwards (latest to earliest).
		// Traverse fowards, because it was created backwards.
		//c.Log.Info("Going through memconds", "conds", memConds)
		for _, m := range memConds {
			// If not yet created, add a map to record newly added concrete loads
			if _, ok := newlyAddedLoads[m.Extra]; !ok {
				newlyAddedLoads[m.Extra] = make(map[uint]struct{})
			}
			switch m.Op {
			case OP_LOAD:
				loadAddr := m.Inputs[0]
				s.Debug("Want to load from", "addr", HexBytesLE(loadAddr.GuessValue), "for loadaddr", loadAddr, "ram", m.Extra)
				if len(loadAddr.GuessValue) == 0 {
					s.Error("no addr?")
				}
				addr := BtoI(loadAddr.GuessValue)
				if !s.HasBeenEntirelyWritten(allMyStores, int(addr), int(m.Node.Size)) {
					s.Debug("address is at least partially based on original state", "addr", Hex(addr))

					// If we've already loaded it, skip
					if s.HasBeenEntirelyWritten(newlyAddedLoads[m.Extra], int(addr), int(m.Node.Size)) {
						s.Debug("skipping due to already loading it")
						continue
					}
					s.Debug("addr was not yet loaded!", "addr", Hex(addr), "m", m, "extra", m.Extra)

					d, err := s.Context.Machine.Fetch(addr, m.Node.Size)
					if err != nil {
						// If it's OOB, we care if the path is complete.
						// Otherwise it's just a underconstrained pull :/
						s.Debug("Ignoring OOB fetch", "err", err, "m", m)
						//return err
					} else {
						val := m.GuessValue

						s.Debug("yeehaw a non symbolic load", "addr", Hex(addr), "loadaddr", loadAddr, "to", m, "solver wanted", HexBytesLE(val), "got", HexBytesLE(d))

						count++
						s.Debug("Constraining concrete load from earliest mem +- 1:", "addr", Hex(addr), "for ram", m.Extra)

						for i := addr; i < addr+1; i++ {
							// XXX little endian?
							// Mark as new concrete load, even if we didn't actually load it to the map
							for j := i; j < i+m.Node.Size; j++ {
								s.Debug("Writing to", "addr", Hex(j), "extra", m.Extra)
								newlyAddedLoads[m.Extra][j] = struct{}{}

								// Don't overwrite symbolic memory if it was written
								if s.HasBeenEntirelyWritten(allMyStores, int(j), 1) {
									s.Debug("skipping address due to being symbolic written", "addr", Hex(addr))
									continue
								}

								nd, err := s.Context.Machine.Fetch(j, 1)
								if err != nil {
									s.Debug("error fetching", "addr", Hex(i), "err", err)
									continue
								}

								s.Solver.Assert(
									s.Solver.Equals(
										s.Solver.LOAD(s.Solver.MemFuncs[m.Extra], 1, s.Solver.ConcreteTerm(ItoB(j, 8))),
										s.Solver.ConcreteTerm(nd),
									),
								)

							}
						}

						/*
							// heuristic: if searching for value, can we help?
							var starting uint
							if !bytes.Equal(val, d) && false {
								//log.Info("d is not what val wants", HexBytes(d), HexBytes(val))
								new := false
								var idx uint
								for !new {
									if idx, err = s.Context.SearchMemory(val, starting); err != nil {
										additionalConditions = append(additionalConditions,
											DSL.NotEquals(
												s.LOAD(s.MemFunctions[m.Extra], m.Node.Size, m.Inputs[0].Term),
												ConcreteTerm(val),
											),
										)
										// XXX may have to consider previous conc loads for the same value. could be the correct choice that smt happens to just not take
										s.Info("Could not find val in memory, so it's not gonna happen from concrete", "val", util.HexBytes(val))
										break
									}
									starting = idx
									found := false
									for _, l := range concLoads {
										if l.Addr == idx {
											found = true
											break
										}
									}
									if !found {
										new = true
										break
									}
								}

								if new {
									s.Info("Found value!", "val", Hex(idx))
									concLoads = append(concLoads, &MemTree{
										Addr:  idx,
										Mem:   s.MemFunctions[m.Extra],
										Value: val,
										Var:   m,
									})
									additionalConditions = append(additionalConditions,
										DSL.Equals(
											s.LOAD(s.MemFunctions[m.Extra], m.Node.Size, ConcreteTerm(ItoB(idx, 8))),
											ConcreteTerm(val),
										),
									)
									//c.Log.Info("Constraining concrete load from earliest mem", "cond", cond)
								}
							}
						*/
					}
				} else {
					// If it's been written to by a store, it should be handled already by the memconcretization
					s.Debug("skipping due to being written by a store", "load", m, "term", m.Term)
				}
			case OP_STORE:
				var addr uint
				s.Log.Debug("looking at store", "thing", m, "val", m.Address(), "guess value", HexBytesLE(m.Inputs[0].GuessValue), "store size", m.StoreValue().Node.Size)
				if len(m.Inputs[0].GuessValue) == 0 {
					panic("no guessvalue")
				}
				addr = BtoI(m.Inputs[0].GuessValue)
				s.Log.Debug("Storing at", "addr", Hex(addr), "size", m.StoreValue().Node.Size, "value", HexBytesLE(m.StoreValue().GuessValue))
				//XXX unmapped --> oob write
				for i := addr; i < addr+m.Inputs[1].Node.Size; i++ {
					allMyStores[i] = struct{}{}
				}
			default:
				s.Error("Why is non-io in memory cond:", "m", m)
			}
		}
	}

	return mo, nil
}

// SearchMemory will return the first instance of the search bytes found
func (c *Context) SearchMemory(find []byte, starting uint) (uint, error) {
	for _, p := range c.Machine.Pages {
		if uint(starting) > p.End {
			continue
		}
		idx := bytes.Index(p.Data, find)
		if uint(idx) < starting {
			continue
		}
		if idx > -1 {
			return uint(idx) + p.Begin, nil
		}
	}
	return 0, errors.New("Not found")
}

const (
	MEM_ALL = 1 << iota
	MEM_CONCRETE
)

func (s *SubContext) CreateSym(size int, pathIndex int) *ADG {
	n := s.NewADG(OP_NODE, &pcode.Varnode{
		Size: uint(size),
	})
	return n
}

func (c *Context) PrintStdin(model *Model) {
	fmt.Print("stdin:")
	for _, s := range c.Machine.Stdin {
		fmt.Print(s.GetValue(model))
	}
	fmt.Println()
}
