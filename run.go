package cel

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"HOSTINGPLATFORM/cel/cel/log"
	"HOSTINGPLATFORM/cel/cel/pcode"
	"HOSTINGPLATFORM/cel/cel/yices"
)

type Context struct {
	// Subset of CFG that has been explored. Used to determine
	// when path is a duplicate.
	TriedPaths *HistoryBlock
	// When a path fails, add it to the history block for posterity's sake
	HistoryTree *HistoryBlock
	PathCounter int

	// Goal points!
	GoalBlock  *pcode.Block
	EntryBlock *pcode.Block

	// Lemmas are learned "facts" about a program that are qualified by
	// a path
	Lemmas []*Lemma

	// List of all basic blocks
	Blocks []*pcode.Block

	// Indirect Blocks
	Indirects []*pcode.Block

	Machine *Machine

	// Context for canceling
	Context context.Context

	// Tui friends
	Update    chan string
	Listeners []UIListener

	// this is the latest cached solver, which will be replaced/garbage collected at each call to writemodel
	Solution *SubContext

	mutex    *sync.Mutex
	Cancel   context.CancelFunc
	SubCount int

	*log.Log
}

func NewContext(m *Machine) *Context {
	ctx, cancel := context.WithCancel(context.Background())
	c := &Context{
		Machine:     m,
		HistoryTree: &HistoryBlock{},
		TriedPaths:  &HistoryBlock{},
		Log:         m.Log,
		Update:      make(chan string),
		mutex:       &sync.Mutex{},
		Cancel:      cancel,
	}
	c.Context = ctx
	return c
}

type Conflict struct {
	Kind   int
	Values []*ADG
}

type SubContext struct {
	Context       *Context
	Graph         *ADG
	InitialOpaque []*ADG

	// For debugging
	ID         int
	CurrentIns *pcode.Instruction

	// XXX want to get rid of IO
	IO        []*ADG
	Frontier  []map[uint]*ADG
	Path      []*pcode.Edge
	PathIndex int

	// Doesn't necessarily have to be same as context
	SubGoalBlock  *pcode.Block
	SubEntryBlock *pcode.Block

	Solver *Solver

	*log.Log
	Wg *sync.WaitGroup
}

func NewSubContext(c *Context) *SubContext {
	c.mutex.Lock()
	c.SubCount++
	c.mutex.Unlock()
	s := &SubContext{
		Context:       c,
		Log:           log.NewLogger(),
		SubGoalBlock:  c.GoalBlock,
		SubEntryBlock: c.EntryBlock,
		Solver:        NewSolver(),
		Wg:            &sync.WaitGroup{},
		Graph:         &ADG{Op: OP_GLUE},
	}
	s.NewFrontier()

	return s
}

func (s *SubContext) Explore() (*SubContext, error) {
	s.Log.Enter()
	defer s.Log.Leave()

	solve := make(chan *SubContext)
	done := make(chan error)

	s.Fork([]*pcode.Edge{}, solve)

	go func() {
		s.Wg.Wait()
		close(done)
	}()

	select {
	case s := <-solve:
		s.Context.Cancel()
		return s, nil
	case <-done:
		return nil, errors.New("no solution found")
	case <-s.Context.Context.Done():
		s.Context.Cancel()
		return nil, errors.New("interrupted")
	}
}

// Fork forks a path!
func (s *SubContext) Fork(startingPath []*pcode.Edge, solve chan *SubContext) {
	s.Path = startingPath
	s.Wg.Add(1)
	s.Debug("Starting new thread", "path", startingPath)
	go s.Step(solve)
}

func (c *Context) ActiveSubCount() int {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.SubCount
}

func (s *SubContext) Done() {
	s.Wg.Done()
	s.Context.mutex.Lock()
	s.Context.SubCount--
	s.Context.mutex.Unlock()
}

func (s *SubContext) RamNumber(ramstring string) int {
	n, err := strconv.Atoi(ramstring[3:])
	if err != nil {
		s.Error(err.Error())
	}
	return n
}

type UIListener interface {
	SendUpdate()
	Name() string
}

// HistoryBlock composes our CFG subset of traversed paths
type HistoryBlock struct {
	Highway *pcode.Edge
	Taken   []*HistoryBlock
	ID      int
}

func (h *HistoryBlock) String() string {
	return h.PrintTree(0)
}

func (h *HistoryBlock) PrintTree(space int) string {
	var output string
	if h.Highway == nil {
		output += "(root)"
	} else {
		output += h.Highway.String()
	}
	if len(h.Taken) == 1 {
		output += " --> "
		output += h.Taken[0].PrintTree(space + 2)
	} else {
		for _, t := range h.Taken {
			output += "\n"
			for i := 0; i < space; i++ {
				output += " "
			}
			output += t.PrintTree(space + 2)
		}

	}
	return output
}

func (h *HistoryBlock) Add(path []*pcode.Edge) {
	if len(path) == 0 {
		return
	}
	if h == nil {
		h = &HistoryBlock{}
	}
	var found *HistoryBlock
	for _, hb := range h.Taken {
		if hb.Highway == path[0] {
			found = hb
			break
		}
	}
	if found == nil {
		nh := &HistoryBlock{
			Highway: path[0],
		}
		found = nh
		//log.Info("adding to h", nh, h.Taken)
		h.Taken = append(h.Taken, nh)
	}
	found.Add(path[1:])
	//log.Info("h now", h)
}

// AddTruncate adds a path, and removes all children of
// the last node.
func (h *HistoryBlock) AddTruncate(path []*pcode.Edge) {
	if len(path) == 0 {
		// Remove last children
		h.Taken = []*HistoryBlock{}
		return
	}
	if h == nil {
		h = &HistoryBlock{}
	}
	var found *HistoryBlock
	for _, hb := range h.Taken {
		if hb.Highway == path[0] {
			found = hb
			break
		}
	}
	if found == nil {
		nh := &HistoryBlock{
			Highway: path[0],
		}
		found = nh
		//log.Info("adding to h", nh, h.Taken)
		h.Taken = append(h.Taken, nh)
	}
	found.AddTruncate(path[1:])
	//log.Info("h now", h)
}

// useful for selecting a path that has been tried, to debug it
func (h *HistoryBlock) SelectByID(id int, start *HistoryBlock) []*pcode.Edge {
	// tree so dfs ez
	if h.ID == id {
		return []*pcode.Edge{h.Highway}
	}
	for _, t := range h.Taken {
		if found := t.SelectByID(id, start); len(found) > 0 {
			// If we're back at the start
			if h == start {
				slices.Reverse(found)
				return found
			}
			if h.Highway != nil {
				found = append(found, h.Highway)
			}
			return found
		}
	}
	return []*pcode.Edge{}
}

func (c *Context) HasTaken(path []*pcode.Edge) bool {
	//log.Info("Has", path, "been traversed?", c.HistoryTree.Traversal(path))
	return c.HistoryTree.Traversal(path) != nil
}

func (h *HistoryBlock) ContainsPortion(path []*pcode.Edge) bool {
	if h.Highway == nil {
		for _, hb := range h.Taken {
			if hb.Highway == path[0] {
				// First path item is a match
				return hb.ContainsPortion(path[1:])
			}
		}
	} else {
		if len(h.Taken) == 0 {
			// If taken is empty, that means we do not have any
			// further nodes. But we do contain a continuous chain
			// from the root to current node, which means we do have
			// a subset of that path
			return true
		}
		if len(path) == 0 {
			// has to be only supersets, not subsets
			return false
		}
		for _, hb := range h.Taken {
			if hb.Highway == path[0] {
				return hb.ContainsPortion(path[1:])
			}
		}
	}
	return false
}

func (h *HistoryBlock) Traversal(path []*pcode.Edge) *HistoryBlock {
	//log.Info("traversal:", path, "at", h)
	if h.Highway == nil {
		for _, hb := range h.Taken {
			if hb.Highway == path[0] {
				return hb.Traversal(path)
			}
		}
	} else {
		if len(path) == 0 {
			return nil
		}
		if len(path) == 1 && path[0] == h.Highway {
			return h
		}
		for _, hb := range h.Taken {
			if hb.Highway == path[0] {
				return hb.Traversal(path[1:])
			}
		}

	}
	return nil
}

// Surely there is a better solution than visited...
func HugeADGList(a *ADG, list *[]*ADG, visited map[*ADG]struct{}) error {
	for _, i := range a.Inputs {
		if _, ok := visited[i]; ok {
			continue
		} else {
			visited[i] = struct{}{}
		}
		err := HugeADGList(i, list, visited)
		if err != nil {
			return err
		}
	}
	*list = append(*list, a)
	return nil
}

// Debugging function to print in temporal order
func (a *ADG) TemporalDump() string {
	var s strings.Builder
	adgList := []*ADG{}
	colors := true
	HugeADGList(a, &adgList, make(map[*ADG]struct{}))
	// Reverse sort for temporally first
	slices.SortFunc(adgList, func(a *ADG, b *ADG) int {
		return b.ID - a.ID
	})
	var currentIns *pcode.Instruction
	for _, a := range adgList {
		if currentIns != a.Ins {
			currentIns = a.Ins
			if a.Ins != nil {
				s.WriteString(a.Ins.String() + "\n")
			}
		}
		s.WriteString(a.LongString(colors))
		s.WriteString(a.InputsString(colors))
		s.WriteString("\n")
	}
	return s.String()
}

func (a *ADG) Dump() string {
	var out strings.Builder
	visited := make(map[*ADG]struct{})
	a.DumpRecursive(func(n *ADG, space int) {
		out.WriteString(strings.Repeat(" ", space) + n.LongString(true))
		out.WriteString("\n")
	}, 0, visited)
	return out.String()
}

func (a *ADG) DumpStructure() string {
	var out strings.Builder
	visited := make(map[*ADG]struct{})
	a.DumpRecursive(func(n *ADG, space int) {
		out.WriteString(strings.Repeat(" ", space) + n.BriefString(false))
		out.WriteString("\n")
	}, 0, visited)
	return out.String()
}

func (a *ADG) DumpRecursive(run func(n *ADG, space int), space int, visited map[*ADG]struct{}) {
	run(a, space)
	for _, i := range a.Inputs {
		if _, ok := visited[i]; !ok {
			visited[i] = struct{}{}
			i.DumpRecursive(run, space+2, visited)
		}
	}
}

func (c *Context) UpdateTUI(name string) {
	if c.Update != nil {
		//fmt.Println("Updating tui...")
		go func() {
			c.Update <- name
		}()
	}
}

func (s *SubContext) NewFrontier() {
	s.Frontier = []map[uint]*ADG{}
	for range pcode.VARNODE_SPACES {
		s.Frontier = append(s.Frontier, make(map[uint]*ADG))
	}
}

// The best debugging tool. When it WORKS
func (s *SubContext) DumpUnsatCore(assertions ...Term) error {
	solver := yices.NewCheck()
	s.Info("check assuming:", "assertion count", len(assertions))
	err := solver.CheckAssuming(ExtractTerms(assertions)...)
	s.Info("check assuming:", "assertion count", len(assertions), "err", err)
	if err == nil {
		s.Log.Error("Model is sat...", "err", err)
		return err
	}
	unsatcore := solver.UnsatCore()
	bvs := []*ADG{}
	for _, t := range unsatcore {
		b := s.Graph.FindTermYices(t)
		if b == nil {
			b = s.Solver.Graph.FindTermYices(t)
		}
		bvs = append(bvs, b)
	}
	s.Log.Info("unsatcore bvs:", "bvs", bvs, "unsatcore", unsatcore)
	for _, b := range bvs {
		if b != nil {
			println(b.Dump())
		}
	}
	return nil
}

func DumpFrontier(frontier []map[uint]*ADG) {
	for i := range frontier {
		fmt.Println(i)
		keys := []uint{}
		for k := range frontier[i] {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			v := frontier[i][k]
			fmt.Printf("0x%x: %v ", k, v)
		}
	}

}

func DumpModel(m *yices.ModelT) {
	ppModel := yices.ModelToString(*m, 1000, 1000, 1)
	fmt.Println(ppModel)
}

type OpaqueResolve = func(*Context, *ADG) error

/*
func (c *Context) ResolveOpaques(uc bool) error {
	for i := range c.Opaque {
		o := c.Opaque[len(c.Opaque)-i-1]
		log.Info("Resolving", o)
		if o.Item == nil {
			log.Fatal("Unimplemented opaque", o, o.Item)
		}
		if err := o.Item.Resolve(c, uc); err != nil {
			return err
		}
	}
	return nil
}

func (c *Context) DumpSymbolicMemory() {
	fmt.Println("Symbolic memory values:")
	u, err := c.Solver.Model()
	defer c.Solver.CloseModel(u)
	keys := []uint{}
	for k := range c.SymbolicMemory {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i int, j int) bool {
		return keys[i] > keys[j]
	})
	if err != nil {
		log.Fail(err)
		for _, k := range keys {
			fmt.Printf("0x%x: %v\n", k, c.SymbolicMemory[k])
		}
	} else {
		for _, k := range keys {
			v := c.SymbolicMemory[k]
			l := v.GetValue(u)
			if len(l) == 1 && l[0] == 0 {
				// skipping nulls for now
				continue
			}
			fmt.Printf("0x%x: %s %v\n", k, PrettyPrintLE(l), v)
		}
	}
}
*/

/*
func (c *Context) DumpShadowMemory() {
	fmt.Println("Shadow memory values:")
	keys := []uint{}
	for k := range c.ShadowMemory {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i int, j int) bool {
		return keys[i] > keys[j]
	})
	for _, k := range keys {
		v := c.ShadowMemory[k]
		fmt.Printf("0x%x: 0x%x\n", k, v)
	}
}
*/

func (s *SubContext) Guide(pathIndex int, h *pcode.Edge) *ADG {
	j := h.Source.LastIR()
	if len(j.Inputs) < 2 || !pcode.IsJump(j.Op) {
		// just gonna put nothing... which is the same as the cond not being added...
		return nil
	}

	var v *ADG

	jumpCond := j.Inputs[1]
	v = s.GetVar(jumpCond)

	if j.IsIndirectJump() {
		s.Log.Error("Indirect jump, is broken currently, make ADG", "j", j)
		return nil
		// if indirect, we set value of indirect to next block
	} else if j.IsConditionalJump() {
		// if conditional, we guide binary jump
		//log.Info("cond jump:", j)
		// similar to linear register allocation in compilers. maybe
		// we must resolve this variable
		// pcode specific: cbranch will jump iff one byte value is != 0;
		//
		to := j.Inputs[0].Offset
		// log.Info("this 'if' is going to", to, "if reg is nonzero, and we want", h.To())

		// log.Debug("checking if", c.Variables, "has", jumpCond)

		p := s.NewEmptyADG(OP_EQUALS)
		if h.Destination.Start == to {
			// log.Info("that's our jump! byte needs to be nonzero")
			// XXX make this like, IS_EQUAL(const 1) to avoid straight smtlib stringin' it
			p.AddInput(v, s.NewConstantADG([]byte{1}))
		} else {
			// log.Info("not our jump! we need a zero")
			p.AddInput(v, s.NewConstantADG([]byte{0}))
		}

		// Add to context
		s.AddNewRootADG(p)
		return p

	}
	return nil
}

// Trace, traces the instructions of a Block and adds them to the SubContext.
func (s *SubContext) Trace(pathIndex int, b *pcode.Block) error {
	s.Enter()
	defer s.Leave()

	//s.Debug("Trace", "pathindex", pathIndex)
	s.PathIndex = pathIndex
	for j := len(b.IR) - 1; j >= 0; j-- {

		p := b.IR[j]
		s.CurrentIns = p.Ins
		// Otherwise, check if IO/opaque.
		// GetIO will extend variables and such.
		switch p.Op {
		case OP_LOAD:
			// We only care about a load if it is used somewhere.
			if v := s.HasVar(p.Output); v != nil {
				s.Extend(v, p)
				s.IO = append(s.IO, v)
			}
		case OP_STORE:
			// We always care about stores! We never know where it'll
			// store! How exciting.
			//
			// STORE(universe, dst_ptr, src_byte)
			a := s.NewADG(p.Op, nil)
			a.AddInput(s.GetVar(p.Inputs[0]), s.GetVar(p.Inputs[1]))
			s.IO = append(s.IO, a)
			s.AddNewRootADG(a)
		default:
			if p.Output != nil {
				// Don't process CBRANCH or anything with no output and not opaque.
				if v := s.HasVar(p.Output); v != nil {
					s.Extend(v, p)
				}
			}
		}
	}

	return nil
}

// Extend will add output and pcode inputs to ADT tree. It will
// remove the given ADT from the frontier, and add its inputs.
func (s *SubContext) Extend(v *ADG, p *pcode.Pcode) {
	// The IR of the ADT is set to where it is used as an OUTPUT.
	v.Op = p.Op
	err := s.RemoveVar(v)
	if err != nil {
		log.Fatal("Output not on frontier:", p, p.Output, v)
	}
	s.AddInputs(v, p.Inputs)
}

func (s *SubContext) AddInputs(v *ADG, inputs []*pcode.Varnode) {
	if v != nil && len(v.Inputs) != 0 {
		// If we're adding inputs, overwrite the old ones
		// Can happen if push/popping
		// log.Warn("Removing existing inputs:", v.Inputs)
		v.Inputs = []*ADG{}
	}
	for _, i := range inputs {
		v.AddInput(s.GetVar(i))
	}
}

// Apply an initial concrete state, which should be done when you
// reach the "top" of a chain (i.e., main), or another state
func (s *SubContext) ApplyConcrete() {
	// take machine and apply equals constraints lol
	s.Debug("Adding/applying concrete values to regs...")
	for _, r := range s.Context.Machine.SlaSymbols.Regs {
		//log.Info("r", r)
		vn := s.Context.Machine.MakeRegNode(r)
		val := s.Context.Machine.Get(vn)
		if n := s.HasExactWholeVar(vn); n != nil {
			s.Log.Debug("Register on frontier", "reg", r.Name, "size", r.Size, "for", n, "inputs", n.Inputs, "node", n.Node)
			n.Value = val
		}
		// if it's not in the nodes, nobody's using it, so who cares
	}
}

const (
	OP_TYPE_REGULAR = iota
	OP_TYPE_ASSERTION
	OP_TYPE_NODE
	OP_TYPE_MEM
	OP_TYPE_OPAQUE
	OP_TYPE_JUMP
	OP_TYPE_NOP
	OP_TYPE_UNKNOWN
)

// OpType returns an enum value that describes the type of operation. This is how we determine how to handle different types of ADG nodes, which can describe entirely distinct entities.
//
// OP_TYPE_REGULAR describes a specific type of node that:
//  1. Is effectless or non-opaque, meaning its a pure function, and
//  2. Is atomically a function of its inputs. This means it cannot be "partially" filled in. Its value byte array is an indication of concretization.
//
// OP_TYPE_ASSERTION describes nodes that need to be true for a state to be correct or valid, but they do not themselves have an output.
func OpType(op string) int {
	switch op {
	case OP_STORE, OP_LOAD, OP_LOAD_RESOLVED:
		return OP_TYPE_MEM
	case "DOESNTEXST":
		return OP_TYPE_OPAQUE
	case OP_CONSTANT, OP_NODE:
		return OP_TYPE_NODE
	case OP_EQUALS, OP_NOTEQUALS:
		return OP_TYPE_ASSERTION
	case OP_GLUE, OP_NOP:
		return OP_TYPE_NOP
	}
	if pcode.IsJump(op) {
		return OP_TYPE_JUMP
	}
	return OP_TYPE_REGULAR
}
