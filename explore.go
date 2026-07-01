package cel

import (
	"errors"
	"fmt"
	//"math/rand"

	//"runtime"
	"time"

	"HOSTINGPLATFORM/cel/cel/pcode"
)

var (
	ErrContendedPath = errors.New("contended path; dying")
	ErrNoNextWalk    = errors.New("couldn't find a possible next walk")
)

// from a* next step. min cost plus estimate
func (s *SubContext) NextWalk(path []*pcode.Edge) ([]*pcode.Edge, error) {
	pathLen := len(path)
	c := s.Context

	// If there is no existing path, we start from our goal block
	last := s.SubGoalBlock
	if pathLen > 0 {
		last = path[len(path)-1].Source
	}

	// If no source for the path, we've hit a dead end
	if last == nil {
		return nil, errors.New("no further blocks")
	}

	// A* HERE: should select basd on Cost() and Estimate()
	// see https://github.com/pietv/astar/blob/13238fe3acae/astar.go
	// Right now we are essentially just randomly guessing

	// Shuffle them for randomization B)
	//j := rand.Intn(len(last.Entries))

	contended := false

	for _, e := range last.Entries {
		//e := last.Entries[(i+j)%len(last.Entries)]

		wholePath := make([]*pcode.Edge, len(path), len(path)+1)
		copy(wholePath, path)
		wholePath = append(wholePath, e)

		// Add all direct dominators
		for e.Source != nil && len(e.Source.Entries) == 1 {
			e = e.Source.Entries[0]
			if e.Source != nil {
				wholePath = append(wholePath, e)
			}
		}

		//c.Log.Debug("Has path been taken?", "path", wholePath, "history", c.TriedPaths.PrintTree(0))
		c.mutex.Lock()
		tried := c.TriedPaths.ContainsPortion(wholePath)
		c.mutex.Unlock()

		if tried {
			c.Log.Info("Skipping taken path", "path", wholePath)
			continue
		}

		// Skip if currently under processing
		c.mutex.Lock()
		tried = c.HasTaken(wholePath)
		c.mutex.Unlock()

		if tried {
			c.Log.Info("Joining contended path", "path", wholePath)
			contended = true
			continue
		}

		c.Log.Info("We're taking", "len", len(wholePath), "path", wholePath)
		return wholePath, nil
	}

	// If we are contended, and there's no other possible walk, we just die, so that new threads can explore ahead
	if contended {
		return nil, ErrContendedPath
	}

	return nil, ErrNoNextWalk
}

func (s *SubContext) AnalyzeConflictAndBacktrack(c *Conflict, sizeOfWalk int) error {
	s.Log.Debug("Adding failed path:", "path", s.Path)

	if c != nil {
		// Smorgasbord of progressive enhancement techniques starts here
		// If concrete, we can work with that
		if c.Kind == SOLVERLITE_CONCRETE_UNSAT && false {
			// For each unique arc between latest and latest-1. Or more generically, source of concrete conflict and block before it. For now let's just say n and n-1
			// XXX potential to crash -- you should actually find the block and its source
			blocks := pcode.PathToBlocks(s.Path)
			paths, _ := pcode.FindPaths(blocks[len(blocks)-2], blocks[len(blocks)-1])
			// lemma = ...
			for {
				path := <-paths
				if path == nil {
					break
				}
				blocks = pcode.PathToBlocks(path)

				// New subcontext to trace
				ns := NewSubContext(s.Context)
				newPath := make([]*pcode.Edge, len(path)+len(s.Path))
				copy(newPath, s.Path)
				newPath = append(newPath, path...)
				ns.Path = newPath

				// Add all blocks to the model from scratch
				s.Trace(0, s.SubGoalBlock)
				for i, bh := range s.Path {
					s.Guide(i, bh)
					s.Trace(i, bh.Source)
				}

				// All resolved loads are legitimate
			}

			// if lemma != nil

		}

	}

	// Add to failed paths tree
	s.Context.mutex.Lock()
	s.Context.TriedPaths.AddTruncate(s.Path)
	s.Context.HistoryTree.Add(s.Path)
	s.Context.mutex.Unlock()

	// Lemma pulldown
	//failedPath := s.Path[len(s.Path)-size:]
	//find assertations in these blocks and add them to a block lemma

	if len(s.Path) > 0 {
		s.Path = s.Path[:len(s.Path)-sizeOfWalk]
	} else {
		fmt.Println(s.Context.HistoryTree.PrintTree(0))
		return errors.New("iz not possible :(")
	}
	return nil
}

// the whole logical guy. SMT solving including block structure
// SMT%CFG
func (c *Context) Explore() (*SubContext, error) {
	c.Enter()
	defer c.Leave()

	solve := make(chan *SubContext)
	done := make(chan error)

	s := NewSubContext(c)
	s.Fork([]*pcode.Edge{}, solve)

	go func() {
		s.Wg.Wait()
		close(done)
	}()

	select {
	case s := <-solve:
		c.Cancel()
		return s, nil
	case <-done:
		return nil, errors.New("no solution found")
	case <-c.Context.Done():
		c.Cancel()
		return nil, errors.New("interrupted")
	}
}

func (s *SubContext) Step(solve chan *SubContext) {
	s.Enter()
	defer s.Leave()
	defer s.Done()

	for {
		// Exit if canceled
		select {
		case <-s.Context.Context.Done():
			s.Info("exiting explore due to interrupt")
		default:
		}

		// NextWalk grabs node(s)
		pathLen := len(s.Path)
		path, err := s.NextWalk(s.Path)
		if err != nil {
			// No next walk found... Keep backtracking!
			s.Log.Debug("Nextwalk couldn't return anything", "err", err)
			if err := s.AnalyzeConflictAndBacktrack(nil, 1); err != nil {
				s.Log.Error("Analyze conflict error", "err", err)
				return
			}
			continue
		}

		s.Path = path
		size := len(s.Path) - pathLen

		// Garbage collection! This probably shouldn't be global
		GarbageCollect(nil, nil, 0)

		// Nuke the subcontext state
		// Yes this is not efficient, but we do it because we can have cross-block optimizations. We'll fix it when it becomes a bottleneck
		// Alternative is a diff tree, which I think is also a good idea to undo the conc's
		s.Graph = &ADG{Op: OP_GLUE}
		s.IO = []*ADG{}
		s.NewFrontier()

		// Add all blocks to the model from scratch
		s.Trace(0, s.SubGoalBlock)
		for i, bh := range s.Path {
			s.Guide(i, bh)
			s.Trace(i, bh.Source)
		}

		done := false
		copyFlags := 0
		// Reached the start
		if s.Path[len(s.Path)-1].Source == s.SubEntryBlock {
			// Now have a potentially valid whole path
			done = true
			copyFlags |= SOLVER_GROUNDED
		}

		// Solve with no concrete starting state
		if c, err := s.Solve(copyFlags); err != nil {
			if !errors.Is(err, ErrorUnsat) {
				s.Log.Error("non-unsat smt error", "err", err)
				return
			}
			s.Log.Debug("path unsat", "err", err)

			//s.DumpUnsatCore()
			if err := s.AnalyzeConflictAndBacktrack(c, size); err != nil {
				return
			}
			continue
		}

		if done {
			// solved!
			s.Log.Info("Found solution!")
			solve <- s
			break
		}
	}

}

func (c *Context) EdgesToBlocks(path []*pcode.Edge) ([]*pcode.Block, []*pcode.Edge) {
	// Build list of blocks rather than block paths
	pathBlocks := []*pcode.Block{}
	bhList := []*pcode.Edge{}
	for i, p := range path {
		pathBlocks = append(pathBlocks, p.Destination)
		bhList = append(bhList, p)
		// If last block, add source
		if i == len(path)-1 {
			pathBlocks = append(pathBlocks, p.Source)
			bhList = append(bhList, p)
		}
	}
	return pathBlocks, bhList
}

// Solve determines if the current state is valid.
func (s *SubContext) Solve(flags int) (*Conflict, error) {
	c := s.Context
	s.Enter()
	defer s.Leave()

	if FlagIsSet(flags, SOLVER_GROUNDED) {

		s.SymbolicArgv(0xd0)

		s.Debug("Grounded, i.e., Reached entry block, applying concrete", "block", s.SubEntryBlock)
		s.ApplyConcrete()

		s.Debug("Adding initial memory conditions...", "conds", s.InitialOpaque)
		// Add initial conditions
		for _, i := range s.InitialOpaque {

			s.ID++
			i.ID = s.ID

			s.AddNewRootADG(i)
			// Annoying to forget this
			s.IO = append(s.IO, i)
		}
	} else {
		// Stackskip!
		r, err := c.Machine.SlaSymbols.FindRegByName("RBP")
		if err != nil {
			return nil, err
		}
		vn := c.Machine.MakeRegNode(r)
		if n := s.HasExactWholeVar(vn); n != nil {
			c.Log.Debug("Applying rbp stackskip", "reg", r.Name, "size", r.Size, "for", n, "inputs", n.Inputs, "node", n.Node)
			n.Value = []byte{0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41}
		}
	}

	err := s.SimplifyADG()
	if err != nil {
		return nil, err
	}

	assertions := []Term{}
	s.Debug("Running memory operations...")
	err = s.MemoryConcretize()
	if err != nil {
		return nil, err
	}

	conflict := s.SolverLite()
	switch conflict.Kind {
	case SOLVERLITE_UNSURE:
		s.Log.Info("Solverlite couldn't tell")
	case SOLVERLITE_SAT:
		s.Log.Info("Solverlite found consistency")
		return conflict, nil
	case SOLVERLITE_CONCRETE_UNSAT:
		// Attempt to learn a lemma
		c.Log.Info("Solverlite found inconsistency")
		return conflict, ErrorUnsat
	default:
		c.Log.Info("Solverlite found inconsistency")
		return conflict, ErrorUnsat
	}

	s.Debug("Writing model...")
	s.Solver.Clear()
	s.NukeTerms(s.Graph)

	err = s.BuildConditions(s.Graph, &assertions)
	if err != nil {
		return nil, err
	}

	err = s.ModelMemory(&assertions)
	if err != nil {
		return nil, err
	}

	s.Solver.Assert(assertions...)

	var mo *Model
	start := time.Now()
	if FlagIsSet(flags, SOLVER_GROUNDED) {
		s.Log.Debug("Solving in concrete memory starting state (grounded)...")
		mo, err = s.LazyLoadGroundedMemory(assertions...)
	} else {
		s.Debug("Solving...", "assertions", len(assertions), "mem ops", len(s.IO))
		mo, err = s.Solver.Sat()
	}

	s.Info("Solving done", "time", time.Since(start), "err", err, "mo", mo)
	if err == nil {
		s.FillGraphFromModel(mo, s.Graph)
		// Teehee
		s.Solver.FillGraphFromModelTerms(mo, s.Solver.Graph)
		conflict = nil
	} else {
		// Solving failed
		//s.Graph.PrettyPrintDump()
		//s.Warn("Solving failed, generating unsat core...")
		//s.DumpUnsatCore()
		conflict = &Conflict{
			Kind: SOLVER_UNSAT,
		}
	}

	//s.Solver.CleanUp()
	return conflict, err
}

func (c *Context) SolveOpaque() error {
	//log.Info("Solve opaque!")
	// fill all concrete opaques in sequence?
	return nil
}

func (c *Context) SolveFunctional() error {
	//log.Info("Solve functional...")
	// no functioanl requirememts yet
	// do smt lite solve (do they exist and not concrete?) on this
	//	then pass to sat solver

	/*
		md5(symbolic)
		<--
		uf(md5([concretize])) == [XXX]
	*/
	return nil
}

func (c *Context) SolveLite() error {
	// lgtm! lol

	// randomly select condition and test
	// (need to put conditions in golang rather than just
	// chucking to smt)
	return nil
}

// InitPath analyzes the page and finds a path between two blocks
func (c *Context) PathEnds(startAddr, goalAddr int) (*pcode.Block, *pcode.Block, error) {
	c.Log.Enter()
	defer c.Log.Leave()

	c.Log.Debug(fmt.Sprintf("Finding blocks from 0x%x to 0x%x", goalAddr, startAddr))

	err := c.Lift(uint(startAddr))
	if err != nil {
		return nil, nil, err
	}

	//c.Machine.DumpAllBlocks()

	entry, err := c.FindBlock(uint(startAddr))
	if err != nil {
		return nil, nil, err
	}

	c.Log.Debug("EntryBlock: ", "block", entry)

	goal, err := c.FindBlock(uint(goalAddr))
	if err != nil {
		return nil, nil, err
	}

	c.Log.Debug("GoalBlock: ", "block", goal)

	return entry, goal, err
}

func CountLoops(path []*pcode.Edge) map[string]int {
	loops := make(map[string]int)
	buffer := make(map[*pcode.Edge]int)
	for i, e := range path {
		if p, ok := buffer[e]; ok {
			// If we've seen it before, it's a loop B)
			chain := ""
			for _, c := range path[p:i] {
				chain += c.String()
			}
			if l, ok := loops[chain]; ok {
				loops[chain] = l + 1
			} else {
				loops[chain] = 1
			}
			// Reset buffer
			buffer = make(map[*pcode.Edge]int)
		}
		buffer[e] = i
	}
	return loops
}

func HasLoopsGreaterThan(path []*pcode.Edge, limit int) bool {
	loops := CountLoops(path)
	for _, c := range loops {
		if c > limit {
			return true
		}
	}
	return false
}
