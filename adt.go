package cel

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"HOSTINGPLATFORM/cel/cel/log"
	"HOSTINGPLATFORM/cel/cel/pcode"
	"HOSTINGPLATFORM/cel/cel/yices"

	"github.com/logrusorgru/aurora"
)

const (
	VAR_CONCRETE = iota
	VAR_UNCONSTRAINED
	VAR_PARTIAL
)

const (
	// Data types
	OP_CONSTANT = "CONSTANT"
	OP_NODE     = "NODE"
)

const (
	// Meta
	OP_GLUE = "GLUE"
	OP_NOP  = "NOP"

	// Additional/helper
	OP_EQUALS    = "EQUALS"
	OP_NOTEQUALS = "NOTEQUALS"
	OP_SLICE     = "SLICE"
	OP_CONCAT    = "CONCAT"

	// Groupings
	OP_LOAD_RESOLVED = "LOAD_RESOLVED"

	// Pcode
	OP_BOOL_AND    = "BOOL_AND"
	OP_BOOL_NEGATE = "BOOL_NEGATE"
	OP_BOOL_OR     = "BOOL_OR"
	OP_BOOL_XOR    = "BOOL_XOR"

	OP_BRANCH    = "BRANCH"
	OP_BRANCHIND = "BRANCHIND"
	OP_CALL      = "CALL"
	OP_CALLIND   = "CALLIND"
	OP_CBRANCH   = "CBRANCH"
	OP_COPY      = "COPY"

	OP_INT_OR         = "INT_OR"
	OP_INT_ADD        = "INT_ADD"
	OP_INT_AND        = "INT_AND"
	OP_INT_EQUAL      = "INT_EQUAL"
	OP_INT_LESSEQUAL  = "INT_LESSEQUAL"
	OP_INT_SLESSEQUAL = "INT_SLESSEQUAL"

	OP_INT_LESS     = "INT_LESS"
	OP_INT_MULT     = "INT_MULT"
	OP_INT_DIV      = "INT_DIV"
	OP_INT_SDIV     = "INT_SDIV"
	OP_INT_REM      = "INT_REM"
	OP_INT_SREM     = "INT_SREM"
	OP_INT_NOTEQUAL = "INT_NOTEQUAL"
	OP_INT_SBORROW  = "INT_SBORROW"
	OP_INT_CARRY    = "INT_CARRY"
	OP_INT_SCARRY   = "INT_SCARRY"
	OP_INT_2COMP    = "INT_2COMP"
	OP_INT_NEGATE   = "INT_NEGATE"
	OP_INT_SEXT     = "INT_SEXT"
	OP_INT_SLESS    = "INT_SLESS"
	OP_INT_SUB      = "INT_SUB"
	OP_INT_XOR      = "INT_XOR"
	OP_INT_ZEXT     = "INT_ZEXT"
	OP_INT_LEFT     = "INT_LEFT"
	OP_INT_RIGHT    = "INT_RIGHT"
	OP_INT_SRIGHT   = "INT_SRIGHT"

	OP_LOAD     = "LOAD"
	OP_POPCOUNT = "POPCOUNT"
	OP_RETURN   = "RETURN"
	OP_STORE    = "STORE"

	OP_SUBPIECE = "SUBPIECE"

	CALLOTHER = "CALLOTHER"
)

// Data flow graph. Abstract data graph
type ADG struct {
	Op string

	// For debugging
	ID  int
	Ins *pcode.Instruction

	// Parents and inputs form the graph of ADT values
	Inputs []*ADG

	// Term is significant to the smt solver
	Term Term

	// This may be originally from a specific source node, but it represents this ADG and NOT any original varnode from the code
	Node *pcode.Varnode
	// At which block was this made?
	PathIndex int

	// concrete value
	Value []byte

	// this value is just from a model or guess and should not be construed as meaning that it is concretely defined
	GuessValue []byte

	// Extra is a string providing some context
	Extra string
}

func (s *SubContext) NewADG(op string, node *pcode.Varnode) *ADG {
	s.ID++
	return &ADG{
		ID:        s.ID,
		Ins:       s.CurrentIns,
		Op:        op,
		Node:      node,
		Term:      s.Solver.EmptyTerm(),
		PathIndex: s.PathIndex,
	}
}

func (s *SubContext) NewEmptyADG(op string) *ADG {
	s.ID++
	return &ADG{
		ID: s.ID,
		Op: op,
	}
}

func (a *ADG) GraphNode() string {
	return a.BriefString(false) + "::" + strconv.Itoa(a.Term.ID)
}

func (a *ADG) HeaderString(colors bool) string {
	var s strings.Builder
	au := aurora.NewAurora(colors)
	s.WriteString(fmt.Sprint(a.ID, "!"))
	if !a.Term.IsValid() {
		s.WriteString(au.BrightYellow("⌁").String() + ":")
	} else {
		s.WriteString(au.BrightBlue(a.Term).String() + ":")
	}
	s.WriteString(au.BrightBlack(strconv.Itoa(a.PathIndex)+"i").String() + ":")
	if a.Node == nil {
		s.WriteString(au.BrightYellow("⍿").String())
	} else {
		s.WriteString(au.BrightGreen(strings.ReplaceAll(a.Node.String(), " ", "")).String())
	}
	return s.String()
}

func (a *ADG) InputsString(colors bool) string {
	var s strings.Builder
	if len(a.Inputs) > 0 {
		s.WriteString("(")
		for o, i := range a.Inputs {
			s.WriteString(i.BriefString(true))
			if o != len(a.Inputs)-1 {
				s.WriteString(", ")
			}
		}
		s.WriteString(")")
	}
	return s.String()
}

func (a *ADG) LongString(colors bool) string {
	var s strings.Builder
	/*
		if len(a.GuessValue) > 0 {
			s.WriteString("::guess(" + au.BrightBlue(LabelConstantBytes(a.GuessValue)).String() + ")")
		}
	*/
	s.WriteString(a.HeaderString(colors) + " ")
	s.WriteString(a.BriefString(colors))
	return s.String()
}

func (a *ADG) BriefString(colors bool) string {
	au := aurora.NewAurora(colors)

	var s strings.Builder
	s.WriteString(au.Bold(a.Op).String())
	if len(a.Value) > 0 {
		s.WriteString(" (" + au.Gray(15, HexBytesLE(a.Value)).String() + ")")
	}
	if a.Extra != "" {
		s.WriteString(" (" + a.Extra + ")")
	}
	return s.String()
}

func (a *ADG) String() string {
	return a.BriefString(false)
}

func (a *ADG) FindTerm(id int) *ADG {
	try := func(o *ADG) *ADG {
		if o.Term.ID == id {
			return o
		}
		return nil
	}
	return a.RunGraph(try)
}

func (a *ADG) FindTermYices(term yices.TermT) *ADG {
	try := func(o *ADG) *ADG {
		if o.Term.Value == term {
			return o
		}
		return nil
	}
	return a.RunGraph(try)
}

func (a *ADG) RunGraph(try func(*ADG) *ADG) *ADG {
	return a.RunGraphRecursive(try, make(map[*ADG]struct{}))
}

func (a *ADG) RunGraphRecursive(try func(*ADG) *ADG, visited map[*ADG]struct{}) *ADG {
	r := try(a)
	if r != nil {
		return r
	}
	for _, i := range a.Inputs {
		if _, ok := visited[i]; ok {
			continue
		} else {
			visited[i] = struct{}{}
		}
		r := i.RunGraphRecursive(try, visited)
		if r != nil {
			return r
		}
	}
	return nil
}

func (a *ADG) ConcreteGuessInputs() bool {
	for _, i := range a.Inputs {
		if !i.IsGuessConcrete() {
			return false
		}
	}
	return true
}

func (a *ADG) ConcreteInputs() bool {
	for _, i := range a.Inputs {
		if !i.IsConcrete() {
			return false
		}
	}
	return true
}

func (a *ADG) Address() *ADG {
	if OpType(a.Op) != OP_TYPE_MEM {
		panic("address for non-mem op")
	}
	return a.Inputs[0]
}

func (a *ADG) StoreValue() *ADG {
	if OpType(a.Op) != OP_TYPE_MEM {
		panic("value for non-mem op")
	}
	return a.Inputs[1]
}

// need its own structure in case it inherits from multiple ADTs
type ADGInheritance struct {
	ToStart int
	ToEnd   int
	To      *ADG
	Start   int
	End     int
}

// Replace will replace a node in the ADG tree with the one specified.
/*
func (a *ADG) ReplaceParentsChildren(new *ADG) {
	// Doubly linked list, for our parents and children
	for _, p := range a.Parents {
		for i, c := range p.Inputs {
			if c == a {
				p.Inputs[i] = new
				break
			}
		}
	}
}
*/

func (a *ADG) AddInput(p ...*ADG) {
	for _, n := range p {
		a.Inputs = append(a.Inputs, n)
	}
}

func (s *SubContext) AddNewRootADG(a *ADG) {
	// Op glue accepts all
	//c.Log.Debug("adding new root adg", "a", a, "in", a.Inputs)
	s.Graph.AddInput(a)
}

func (p *ADG) RemoveInput(dontwant *ADG) {
	removed := true
	for removed {
		removed = false
		for i, n := range p.Inputs {
			if n == dontwant {
				p.Inputs[i] = p.Inputs[len(p.Inputs)-1]
				p.Inputs = p.Inputs[:len(p.Inputs)-1]
				break
			}
		}
	}
}

// Surely there is a better solution than visited...
func (s *SubContext) ConcBottomUp(a *ADG, visited map[*ADG]struct{}) error {
	if a.IsConcrete() {
		return nil
	}

	for _, i := range a.Inputs {
		if _, ok := visited[i]; ok {
			continue
		} else {
			visited[i] = struct{}{}
		}
		err := s.ConcBottomUp(i, visited)
		if err != nil {
			return err
		}
	}

	if a.ConcreteInputs() {
		var inputs [][]byte
		for _, i := range a.Inputs {
			inputs = append(inputs, i.Value)
		}
		var err error
		a.Value, err = s.EmulateADG(a, inputs)
		//s.Debug("Running emulateADG!", "a", a, "op", a.Op, "val", a.Value, "err", err)
		if err != nil {
			return err
		}
	}
	return nil
}

func (a *ADG) IsConcrete() bool {
	return len(a.Value) != 0
}

func (a *ADG) IsGuessConcrete() bool {
	return len(a.GuessValue) != 0
}

// BuildConditions builds a string for the model. It only includes what the model needs to know
func (s *SubContext) BuildConditions(a *ADG, assertions *[]Term) error {
	if a.IsConcrete() {
		// If we're concrete, we have already evalutated everything below it, or it's a constant. Either way we don't need to descend
		a.Term = s.Solver.ConcreteTerm(a.Value)
		return nil
	}

	// If we don't have a value, i.e., are not concretely resolved
	for _, n := range a.Inputs {
		// If we already modeled, don't model it again
		if n.Term.IsValid() {
			continue
		}
		err := s.BuildConditions(n, assertions)
		if err != nil {
			return err
		}
	}
	return s.Model(a, assertions)
}

func (t *ADG) GetValue(model *Model) []byte {
	if t.Node == nil {
		return t.Value
	}
	if t.Node.Space == pcode.VARNODE_CONST {
		// XXX do we add to ADT if it's constant? I guess so?
		return t.Value
	}

	// Don't check for nil Nodes here... it shouldn't be called with nil nodes
	bvResult := make([]int32, t.Node.Size*pcode.BYTE_SIZE)
	errcode := yices.GetBvValue(yices.ModelT(*model), t.Term.Value, bvResult)
	if errcode > 0 {
		log.Fatal("GetBvValue error code:", errcode)
	}

	// binary string is little endian?? aka reversed...
	// XXX cringe to load bin from array. inefficient, fix api
	var byteArray []byte
	for i := int(pcode.BYTE_SIZE); i < len(bvResult)+int(pcode.BYTE_SIZE)-1; i += int(pcode.BYTE_SIZE) {
		var activeByte byte
		for j := 0; j < int(pcode.BYTE_SIZE); j++ {
			activeByte = (activeByte << 1) + byte(bvResult[i-j-1])
		}
		byteArray = append(byteArray, activeByte)
	}

	return byteArray
}

func (s *SubContext) NewConstantADG(value []byte) *ADG {
	n := s.NewADG(OP_CONSTANT,
		CreateConstantVarnodeBytes(value),
	)
	n.Value = value
	n.Term = s.Solver.ConcreteTerm(value)
	return n
}

func CreateConstantVarnodeBytes(value []byte) *pcode.Varnode {
	return &pcode.Varnode{
		Space:  pcode.VARNODE_CONST,
		Offset: BtoI(value),
		Size:   uint(len(value)),
	}
}

// does the resolution frontier have a variable at all?
// if even a fraction of it is left, it's valid
func (c *SubContext) HasVar(s *pcode.Varnode) *ADG {
	for i := uint(0); i < s.Size; i++ {
		if _, ok := c.Frontier[s.Space][s.Offset+i]; ok {
			return c.GetVar(s)
		}
	}
	return nil
}

// for when we do not want to pollute the frontier with creating new vars
// eg concreitzing registers at the start. we dont want to create new overlapping vars
func (s *SubContext) HasExactWholeVar(v *pcode.Varnode) *ADG {
	var found *ADG
	for i := uint(0); i < v.Size; i++ {
		if n, ok := s.Frontier[v.Space][v.Offset+i]; ok {
			if n.Node.Size == v.Size && n.Node.Offset == v.Offset {
				found = n
			} else {
				return nil
			}
		} else {
			return nil
		}
	}
	return found
}

// AddVar is GetVar() plus new root adg
func (s *SubContext) AddVar(n *pcode.Varnode) *ADG {
	a := s.GetVar(n)
	s.AddNewRootADG(a)
	return a
}

// GetVar does the var stuff. This includes indicating if a varnode is currently pertinent to the program analysis
//
// # Calls to getvar will create BVs as needed and populate the new resolution frontier
//
// It needs to handle overlapping regions/nodes (e.g., testing on AL means we need to track RAX changes). GetVar will mutate the context, i.e., adding additional SUBPIECE operations as needed, to achieve this.
func (s *SubContext) GetVar(v *pcode.Varnode) *ADG {
	if v == nil {
		log.Fatal("attempted to get nil varnode", v)
		return nil
	}

	// Only unresolved variables (eg not constants) are added to nodes
	// These form the ""resolution frontier"" (c) (TM) (r)
	if v.Space == pcode.VARNODE_CONST {
		// Create ADT for const varnode
		// XXX 64 bit hardcode
		na := s.NewConstantADG(ItoB(v.Offset, v.Size))
		return na
	}

	// Compose a slice of nodes on the frontier
	nodesOnFrontier := make([]*ADG, v.Size)
	for i := uint(0); i < v.Size; i++ {
		off := v.Offset + i
		if o, ok := s.Frontier[v.Space][off]; ok {
			nodesOnFrontier[i] = o
		}
	}

	self := true
	empty := true

	// Determine if entirely self or if the list is empty
	for _, r := range nodesOnFrontier {
		if r == nil {
			self = false
			continue
		} else {
			empty = false
		}
		if *r.Node != *v {
			self = false
		}
	}

	if self {
		// Node retrieved is already in the frontier in its entirety
		return nodesOnFrontier[0]
	}

	n := s.NewADG(OP_NODE, v)

	// Write node to frontier
	for i := uint(0); i < v.Size; i++ {
		s.Frontier[v.Space][v.Offset+uint(i)] = n
	}

	if empty {
		return n
	}

	// Slicing logic: retrieving a subset or superset of a previously specified var
	var dest *ADG
	var frontierNode *ADG
	var start int
	var i int
	for i, frontierNode = range nodesOnFrontier {
		if dest != frontierNode {
			if dest != nil {
				// Now we have a node that is completely enumerated
				diff := int32(int(n.Node.Offset) - int(dest.Node.Offset))
				s.AddSlice(dest, n, start, diff, i-start)
			}
			dest = frontierNode
			start = i
		}
	}
	// If we exit the loop and we have a current dest, we add it
	if dest != nil && dest != n {
		diff := int32(int(n.Node.Offset) - int(dest.Node.Offset))
		s.AddSlice(dest, n, start, diff, (i+1)-start)
	}
	return n
}

// RemoveVar removes a variable from the resolution frontier, which is a map of variables that have yet to be resolved. Once its inputs are found, we no longer need to worry about it
func (s *SubContext) RemoveVar(a *ADG) error {
	// check for if same node exists at all offsets, or a new or sub or superset
	for i := uint(0); i < a.Node.Size; i++ {
		if _, ok := s.Frontier[a.Node.Space][a.Node.Offset+i]; ok {
			delete(s.Frontier[a.Node.Space], a.Node.Offset+i)
		} else {
			return fmt.Errorf("Var does not exist at universe %d offset 0x%x", a.Node.Space, a.Node.Offset+i)
		}
	}
	return nil
}

// SimplifyADG does term rewriting and simplifications on the graph.
func (s *SubContext) SimplifyADG() error {
	s.Log.Enter()
	defer s.Log.Leave()

	s.Log.Debug("SimplifyADG!")

	// Walk the graph and concretize values
	s.ConcBottomUp(s.Graph, make(map[*ADG]struct{}))
	return nil
}

type MemoryState struct {
	concreteStoresMap     map[uint]*ADG
	symbolicStores        []*ADG
	currRamCounter        int
	lastStoreCountCreated int
	storeCounter          int
}

func (s *SubContext) MemoryConcretize() error {
	ms := &MemoryState{
		concreteStoresMap: make(map[uint]*ADG),
	}
	for idx := len(s.IO) - 1; idx >= 0; idx-- {
		// Traverse backwards since latest are temporally first
		m := s.IO[idx]

		switch m.Op {
		case OP_LOAD:
			// Try to concretize the load, and if that fails, treat it as symbolic
			s.SimplifyConcreteLoad(m, ms, idx)
		case OP_STORE:
			ms.storeCounter++
			// Write concrete stores to map
			if m.Address().IsConcrete() {
				storeAddr := m.Address().Value
				if len(storeAddr) > 0 {
					for i := uint(0); i < m.Inputs[1].Node.Size; i++ {
						ms.concreteStoresMap[BtoI(storeAddr)+i] = m
					}
				}
			} else {
				// Adding to symbolic stores list, for later usage with symbolic loads
				ms.symbolicStores = append(ms.symbolicStores, m)
			}
		}
	}

	// Removed nop'd entries
	cleanIO := []*ADG{}
	for _, i := range s.IO {
		if i != nil {
			cleanIO = append(cleanIO, i)
		}
	}
	s.IO = cleanIO
	return nil
}

func (s *SubContext) ModelMemory(assertions *[]Term) error {
	ms := &MemoryState{
		concreteStoresMap: make(map[uint]*ADG),
		// -1 so that we make a new map on first load regardless of if there are stores
		lastStoreCountCreated: -1,
	}
	for idx := len(s.IO) - 1; idx >= 0; idx-- {
		// Traverse backwards since latest are temporally first
		m := s.IO[idx]

		switch m.Op {
		case OP_LOAD:
			// Try to concretize the load, and if that fails, treat it as symbolic
			// If memory still exists, it was not optimized away by concretizing
			err := s.SimplifySymbolicLoad(assertions, m, ms, idx)
			if err != nil {
				return err
			}
		case OP_STORE:
			ms.storeCounter++
			// Write concrete stores to map
			if m.Address().IsConcrete() {
				storeAddr := m.Address().Value
				//s.Debug("Writing concrete store", "addr", Hex(BtoI(storeAddr)), "node", m)
				if len(storeAddr) > 0 {
					for i := uint(0); i < m.Inputs[1].Node.Size; i++ {
						ms.concreteStoresMap[BtoI(storeAddr)+i] = m
					}
				}
			} else {
				//s.Debug("non-concrete store", "m", m, "addr", m.Inputs)
				// Adding to symbolic stores list, for later usage with symbolic loads
				ms.symbolicStores = append(ms.symbolicStores, m)
			}

			m.Extra = s.Solver.RamString(ms.currRamCounter + 1)
		}
	}

	// Removed nop'd entries
	cleanIO := []*ADG{}
	for _, i := range s.IO {
		if i != nil {
			cleanIO = append(cleanIO, i)
		}
	}
	s.IO = cleanIO
	return nil
}

func (s *SubContext) SimplifySymbolicLoad(assertions *[]Term, load *ADG, ms *MemoryState, idx int) error {
	// In the case of a symbolic load, we dump the entire current state to a new RAM
	if ms.storeCounter != ms.lastStoreCountCreated {
		// There have been stores since our last RAM was made-- let's make another!
		ms.currRamCounter++
		name := s.Solver.RamString(ms.currRamCounter)
		f, err := s.Solver.CreateMemoryFunction(name, 64, 8)
		if err != nil {
			return err
		}
		s.Solver.MemFuncs[name] = f
		//s.Debug("Making new RAM!", "curr", ms.currRamCounter, "storeCounter", ms.storeCounter, "lastram", ms.lastStoreCountCreated)
		ms.lastStoreCountCreated = ms.storeCounter
		for addr, node := range ms.concreteStoresMap {
			concAddr := s.Solver.ConcreteTerm(ItoB(uint(addr), 8))
			nodeAddress := BtoI(node.Address().Value)
			//s.Debug("conc store", "node addr", Hex(nodeAddress), "store addr", Hex(addr))
			offset := addr - nodeAddress
			// If concrete, great, just write the byte
			storeValue := node.StoreValue()
			if storeValue.IsConcrete() {
				concValue := s.Solver.ConcreteTerm(ItoB(uint(storeValue.Value[offset]), 1))
				loadOp := s.Solver.LOAD(f, 1, concAddr)
				eq := s.Solver.Equals(loadOp, concValue)
				//s.Debug("Store is happening", "load", loadOp, "concValue", concValue, "for the og node", node)
				*assertions = append(*assertions, eq)
			} else {
				// If not concrete we have to create an intermediary node :/
				// We create a symbolic BV if it doesn't yet have one
				if !storeValue.Term.IsValid() {
					storeValue.Term = s.Solver.NewBv(int(storeValue.Node.Size * pcode.BYTE_SIZE))
					s.Debug("new value?! huh?!?!", "size", storeValue.Node.Size, "for", storeValue)
				}
				// XXX little endian
				low := (offset * pcode.BYTE_SIZE)
				high := ((offset + 1) * pcode.BYTE_SIZE) - 1
				nodeByte := s.Solver.Extract(storeValue.Term, high, low)
				if !nodeByte.IsValid() {
					return fmt.Errorf("offset %d start %d end %d nodebyte %w, size of node %d", offset, low, high, yices.CheckError(nodeByte.Value), storeValue.Node.Size)
				}
				loadOp := s.Solver.LOAD(f, 1, concAddr)
				if !loadOp.IsValid() {
					return fmt.Errorf("load %w", yices.CheckError(loadOp.Value))
				}
				//s.Debug("Non-concrete value store equal", "load", loadOp, "nodeByte", nodeByte, "for the og node", node.PrettyPrint(), "in", node.Inputs, "from", f, "name", name)
				eq := s.Solver.Equals(loadOp, nodeByte)
				*assertions = append(*assertions, eq)
			}
		}
	}

	// That's my ram!
	load.Extra = s.Solver.RamString(ms.currRamCounter)

	var result Term
	size := load.Node.Size

	terms := make([]Term, 0, size)
	loadAddr := load.Address()

	// Get each byte's value for the symbolic load
	for n := int(size) - 1; n >= 0; n-- {

		//s.Debug("is that true?!", "term", loadAddr.Term)
		loadOffset := s.Solver.Add(loadAddr.Term,
			s.Solver.ConcreteTerm(ItoB(uint(n), 8)),
		)

		// We start at the concrete load that occurs as the kind of "base case"
		// then work our way up!
		f, ok := s.Solver.MemFuncs[s.Solver.RamString(ms.currRamCounter)]
		if !ok {
			return errors.New("accessing memory function that doesn't exist: " + s.Solver.RamString(ms.currRamCounter))
		}
		doesnt := s.Solver.LOAD(f, 1, loadOffset)

		// Let's fashion an ITE tree out of our current symbolic stores...
		for _, store := range ms.symbolicStores {
			// XXX little endian
			// We transcribe it byte-wise because that's how the mem map works
			storeValue := store.StoreValue()
			storeAddress := store.Address()

			for j := 0; j < int(storeValue.Node.Size); j++ {
				storeOffset := s.Solver.Add(storeAddress.Term,
					s.Solver.ConcreteTerm(ItoB(uint(j), 8)),
				)

				// Take an extract from the term...
				low := (uint(j) * pcode.BYTE_SIZE)
				high := ((uint(j) + 1) * pcode.BYTE_SIZE) - 1
				matches := s.Solver.Extract(storeValue.Term, high, low)
				if !matches.IsValid() {
					return fmt.Errorf("offset %d start %d end %d nodebyte %w, size of node %d", j, low, high, yices.CheckError(matches.Value), storeValue.Node.Size)
				}
				doesnt = s.Solver.IfThenElse(s.Solver.Equals(storeOffset, loadOffset), matches, doesnt)
			}
		}

		// Byte-wise write recording please!
		s.Solver.RecordWrite(doesnt, []Term{s.Solver.MemFuncs[load.Extra], loadOffset})
		terms = append(terms, doesnt)
	}

	if len(terms) == 1 {
		result = terms[0]
	} else {
		result = s.Solver.Concat(terms...)
	}

	// Assert load result
	*assertions = append(*assertions, s.Solver.Equals(load.Term, result))

	return nil
}

func (s *SubContext) SimplifyConcreteLoad(load *ADG, ms *MemoryState, idx int) bool {
	// If concrete load, we try to match it
	loadAddr := load.Address().Value
	if len(loadAddr) == 0 {
		// Not concrete
		return false
	}

	// Compose a slice of nodes on the conc map frontier
	// Output of load is the output
	concMapNodes := make([]*ADG, 0, load.Node.Size)
	exact := true
	for i := uint(0); i < load.Node.Size; i++ {
		if v, ok := ms.concreteStoresMap[BtoI(loadAddr)+i]; ok {
			concMapNodes = append(concMapNodes, v)
		} else {
			concMapNodes = append(concMapNodes, nil)
		}
		if concMapNodes[i] != nil {
			// If the store and load addresses are not equal
			if BtoI(concMapNodes[i].Address().Value) != BtoI(loadAddr) {
				exact = false
			}
			// If the store and load sizes are different
			if concMapNodes[i].StoreValue().Node.Size != load.Node.Size {
				exact = false
			}
		}
		if i > 0 {
			if concMapNodes[i] != concMapNodes[i-1] {
				exact = false
			}
		}
	}

	symbolicValue := slices.Contains(concMapNodes, nil)
	// We nope outta here, leave underconstrained
	if symbolicValue {
		return false
	}

	// Do we need to make slices?
	var n *ADG
	if exact {
		s.Warn("it's a clean cut!", "concmapnodes", concMapNodes[0], "in", concMapNodes[0].Inputs[1])
		n = concMapNodes[0].Inputs[1]
	} else {
		// Slices honestly maybe not worth the hassle here?
		return false
		/*
			// I know this is buggy somehow!
				s.Warn("slices concrete load logic!!!")
				n = s.NewADG(OP_NODE, load.Node)

				// Slicing logic: retrieving a subset or superset of a previously specified var
				// The slicing logic is inverted temporally from GetVar. Now, we are the dest!
				var curr *ADG
				var currConc *ADG
				var concNode *ADG
				var start int
				var i int
				for i, concNode = range concMapNodes {
					if curr != concNode.StoreValue() {
						if curr != nil {
							s.Warn("adding slice", "dest", n, "curr", curr, "from", start, "to", i-start)
							diff := int32(int(BtoI(currConc.Inputs[0].Value)) - int(BtoI(load.Inputs[0].Value)))
							s.AddSlice(n, curr, start, diff, i-start)
						}
						curr = concNode.Inputs[1]
						currConc = concNode
						start = i
					}
				}
				// If we exit the loop and we have a current dest, we add it
				if curr != nil && curr != n {
					s.Warn("adding last slice", "dest", n, "curr", curr, "from", start, "to", i-start)
					diff := int32(int(BtoI(currConc.Inputs[0].Value)) - int(BtoI(loadAddr)))
					// diff is how far beyond the load address we are
					s.AddSlice(n, curr, start-int(diff), int32(diff), (i+1)-start)
				}
		*/
	}

	// Load becomes a resolved load
	load.Op = OP_LOAD_RESOLVED
	load.AddInput(n)

	// Nop the LOAD from the IO list (it's no longer in the effect tree)
	s.IO[idx] = nil

	// Prop that conc bro. Lmao
	// XXX do somehow without doubly linked

	return true
}

func (s *SubContext) FillGraphFromModel(model *yices.ModelT, a *ADG) {
	// Top down for this one
	a.RunGraph(func(n *ADG) *ADG {
		if n.Node != nil {
			n.Value = n.GetValue(model)
			//s.Debug("Adding value for", "term", a.Term, "a.Value", LabelConstantBytes(a.Value))
		}
		return nil
	})
}

func (s *SubContext) FillGuessesFromModel(model *yices.ModelT, n *ADG) {
	n.RunGraph(func(a *ADG) *ADG {
		if a.Node != nil {
			if a.IsConcrete() {
				a.GuessValue = a.Value
			} else if a.Term.IsValid() {
				a.GuessValue = a.GetValue(model)
				if len(a.GuessValue) == 0 {
					s.Error("model doesnt have anything to say about", "node", a.Node, "term", a.Term)
				}
			} else {
				s.Error("no way to populate guessvalue?!", "term", a.Term)
			}
		}
		return nil
	})
}

func (s *SubContext) NukeTerms(a *ADG) {
	a.RunGraph(func(n *ADG) *ADG {
		n.Term.Value = -1
		return nil
	})
}

// dumb solution to getting all values for a variable
func (c *Context) ExhaustValues(a *ADG, cap int) ([][]byte, error) {
	oks := make([]([]byte), 0)
	/*
		n := 0

		constraints := []string{}
		for n < cap {
			c.Push()

			for _, nc := range constraints {
				err := c.Constrain(c.Solver, nc)

				if err != nil {
					return oks, err
				}
			}

			// we need to do a LayeredSolve for memory addresses
			err := c.Solve(FLAG_SOLVER_GROUNDED)
			if err != nil {
				c.Log.Error("Error layerdsolve: ", "err", err)
				return oks, err
			}

			_, err = c.SolverModel()
			if err != nil {
				c.Log.Error("err", err)
				return oks, err
			}

			/*
				poss, err := c.DO_NOT_USE_Eval(c.Solver, a)
				if err != nil || poss == nil {
					return oks, nil
				}
				oks = append(oks, poss)

				// add to constraints
					newCond := a.NotEquals(BtoI(poss), uint(len(poss)))
					constraints = append(constraints, newCond)

					log.Info("Found value", Hex(BtoI(poss)))
					n++
					c.Pop()
		}
	*/
	return oks, errors.New("reached cap")
}

/*
func (m *Machine) ResolveIndirects(blocks []*pcode.Block) {
	c := NewContext(m)
	// resolving indirect jumps
	for _, b := range blocks {
		for _, e := range b.Indirects {
			c.StartIR = int(e.IROffset)
			i := b.IR[e.IROffset]

			if i.Op == "RETURN" {
				log.Warn("skipping ret resolve:", i)
				continue
			} else if i.Op == "CALLIND" {
				log.Warn("skipping call resolve:", i)
				continue
			}

			log.Info("resolving jump:", i, e.IROffset, "at block", b)

			log.Info("input of 0 which should be jump", i.Inputs[0])
			log.Info("gion up", e.Source)

			// create new var for jump
			// c.NewVar(i.Inputs[0], i)
			// c.Trace(e.Source, 0)

			if len(e.Source.Entries) == 0 {
				log.Fail("unresolved jump is unconnected from cfg")
				continue
			}

			// cheese lol. should do it until theres a split, then go by split
			//	 and see if they result in the same restriction range
			c.Guide(e.Source.Entries[0])
			//fmt.Println("cheese source0:", e.Source)
			//fmt.Println("cheese source1:", e.Source.Entries[0].Source)
			//c.Trace(e.Source.Entries[0].Source, 0)
			//m, _ := c.Solver.Model()
			//for _, v := range c.Variables {
			//c.PrepareQuery(v)
			//}
			/*
				for _, v := range c.Variables {
					//fmt.Println("extra conds:", c.Conditions)
					//log.Info("all model conds:", c.Constraints)
					log.Info("=========================================")
					log.Info("exhausting values for:", v)

						// resolve loads
						vals, err := c.ExhaustValues(v)
						if err != nil {
							log.Fail(err)
							continue
						}

						for _, v := range vals {
							log.Plus("vals!", fmt.Sprintf("0x%x", v.Value))
							valInt := BytesToInt(v.Value)
							d, err := pcode.FindBlock(blocks, valInt)
							if err != nil {
								log.Fail("Indirect resolution provided non-valid block address:", v)
							} else {
								if d.Start != valInt {
									d = d.Split(valInt)
									blocks = append(blocks, d)
								}

								// add new resolved jump
								hw := &pcode.BlockHighway{
									Source:      b,
									Destination: d,
									Offset:      valInt,
									IROffset:    e.IROffset,
									Indirect:    e,
									//Entry:       offset,
									//Exit:        i.Ins.Offset - first.Ins.Offset,
									//IRExit:      e.IRExit,
								}

								log.Info("adding new jump: source:", b, hw.Source, "dest:", hw.Destination, "at", i.Ins.Offset, "irexit", hw.IROffset)
								b.Exits = append(b.Exits, hw)
								d.Entries = append(d.Entries, hw)
							}
						}
				}
		}
	}
}
*/
