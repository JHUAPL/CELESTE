package cel

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strings"

	"HOSTINGPLATFORM/cel/cel/log"
	"HOSTINGPLATFORM/cel/cel/pcode"
)

func (m *Machine) LoadIR(p *Page) {
	m.LoadIRBytes(p.Data, p.Begin)
	// XXX we do not expect bytes to change... If write to exec map will have to wipe this. that's a whole thing with the smt solver/rop finder

	p.Lifted = true
}

func (m *Machine) UnloadIRBytes(p *Page) {
	// XXX todo. need to add func in sleigh to remove page
}

func (m *Machine) LoadIRBytes(data []byte, addr uint) {
	m.Sleigh.Load(data, addr)
}

// Dump the blocks of the CFG and connections
func (m *Machine) DumpCFGFrom(b *pcode.Block, widthLimit int) {
	// nice display here
	canvas := []string{}

	visited := make(map[*pcode.Block]struct{})
	queue := []*pcode.Block{b}

	strlen := 0
	for len(queue) > 0 {
		n := queue[0]
		visited[n] = struct{}{}
		queue = queue[1:]
		// log.Info("Processing", n)
		strlen = max(strlen, len(fmt.Sprintf("0x%x", n.Start))+2)

		for _, neighbor := range n.Exits {
			next := neighbor.Destination
			if _, ok := visited[next]; !ok {
				queue = append(queue, next)
			}
		}
	}
	visited = make(map[*pcode.Block]struct{})
	queue = []*pcode.Block{b}

	blockLoc := make(map[*pcode.Block]int)
	curLoc := 1
	for len(queue) > 0 {
		n := queue[0]
		visited[n] = struct{}{}
		queue = queue[1:]

		var fmtStr string = strings.Repeat("-", strlen)
		canvas = append(canvas, fmtStr)

		fmtStr = fmt.Sprintf("|0x%x", n.Start) + strings.Repeat(" ", strlen-len(fmt.Sprintf("0x%x", n.Start))-2) + "|"
		canvas = append(canvas, fmtStr)

		fmtStr = strings.Repeat("-", strlen)
		canvas = append(canvas, fmtStr)

		blockLoc[n] = curLoc
		curLoc = curLoc + 3

		for _, neighbor := range n.Exits {
			next := neighbor.Destination
			if _, ok := visited[next]; !ok {
				queue = append(queue, next)
			}
		}
	}

	// fmt.Println("BEFORE CONNECTIONS")
	// for i := 0; i < len(canvas); i++ {
	//   fmt.Println(canvas[i])
	// }

	// store connections
	visited = make(map[*pcode.Block]struct{})
	queue = []*pcode.Block{b}
	connsSet := map[struct {
		from int
		to   int
	}]struct{}{}
	for len(queue) > 0 {
		n := queue[0]
		visited[n] = struct{}{}
		queue = queue[1:]

		for _, neighbor := range n.Exits {
			next := neighbor.Destination
			if _, ok := visited[next]; !ok {
				// log.Info("Connection from", n, "to", neighbor.Destination)

				tfrom := blockLoc[n]
				tto := blockLoc[next]

				if tfrom > tto {
					tfrom, tto = tto, tfrom
				}

				// conns = append(conns, struct{ from, to int }{tfrom, tto})
				connsSet[struct{ from, to int }{tfrom, tto}] = struct{}{}

				queue = append(queue, next)
			}
		}
	}
	// turn connections into results
	conns := []struct{ from, to int }{}
	for connection := range connsSet {
		conns = append(conns, connection)
	}
	sort.Slice(conns, func(i, j int) bool {
		return conns[i].from < conns[j].from
	})
	// fmt.Println("List of connections: ")
	// for _, conn := range conns {
	// 	fmt.Printf("%d-%d\n", conn.from, conn.to)
	// }

	unused := make(map[int]bool) // the depths that are inactive, i.e. available
	active := make(map[int]bool) // the depths that are in use, to be drawn
	depth := make(map[struct{ from, to int }]int)
	increment := 3
	maxDepth := 0

	for num := 0; num < len(canvas); num++ {

		maxSpawn := 0
		// scan the spawned bridges
		for _, conn := range conns {
			if conn.from == num {
				// encountered new bridge to add
				if len(unused) == 0 {

					maxDepth = maxDepth + increment

					active[maxDepth] = true
					depth[conn] = maxDepth
					if maxDepth > maxSpawn {
						maxSpawn = maxDepth
					}
				} else {
					availableDepth := 1
					for k := range unused {
						availableDepth = k
						break
					}
					delete(unused, availableDepth)

					active[availableDepth] = true
					depth[conn] = availableDepth
					if availableDepth > maxSpawn {
						maxSpawn = availableDepth
					}
				}
			}
		}

		maxRet := 0
		// scan any ending bridges
		for _, conn := range conns {
			if conn.to == num {

				cDepth := depth[conn]
				unused[cDepth] = true
				delete(active, cDepth)

				if depth[conn] > maxRet {
					maxRet = depth[conn]
				}

			}
		}

		maxBar := max(maxRet, maxSpawn)
		maxDepth = max(maxDepth, maxBar)

		// maxlen to maxRet/maxSpawn should be filled with - or |
		// pipes should appear for all active
		stringmod := make([]byte, strlen+maxDepth+1)
		for i := 0; i <= strlen+maxDepth; i++ {
			if i < strlen {
				stringmod[i] = canvas[num][i]
			} else {
				stringmod[i] = ' '
				ix := i - strlen

				if _, exists := active[ix]; exists {
					stringmod[i] = '|'
				}

				if ix < maxBar && stringmod[i] == ' ' {
					stringmod[i] = '-'
				}
			}
		}
		canvas[num] = string(stringmod)
	}

	// fmt.Println("AFTER CONNECTIONS")
	for i := 0; i < len(canvas); i++ {
		fmt.Println(canvas[i])
	}
}

// lay all blocks linearly with bfs
func BFSLayout(b *pcode.Block, canvas []string, visited map[*pcode.Block]struct{}) {
	blk := []*pcode.Block{}
	for _, e := range b.Exits {
		eb := e.Destination
		canvas = append(canvas, eb.String())
		blk = append(blk, eb)
	}
	for _, eb := range blk {
		BFSLayout(eb, canvas, visited)
	}
}

func (m *Machine) Disassemble(addr uint) ([]*pcode.Pcode, error) {
	// Get page bytes and ensure disassembled
	p, err := m.FindPage(addr)
	if err != nil {
		m.DumpPages()
		return []*pcode.Pcode{}, err
	}
	if !p.Lifted {
		m.LoadIR(p)
	}
	return pcode.ParseIR(m.Sleigh.Disassemble(addr))
}

// Insert at the correct point in the block list in order to
// maintain ordered
// I think we just eat the cost of moving i to i+1 for i>insertion index
func (m *Context) InsertBlock(b *pcode.Block) {
	// Naive approach
	index := len(m.Blocks)
	for i := 0; i < len(m.Blocks); i++ {
		if m.Blocks[i].Start > b.Start {
			index = i
			break
		}
	}
	//log.Debug("Inserting block", b, b.Start, "at", index, "into", m.Blocks)
	m.Blocks = slices.Insert(m.Blocks, index, b)
}

// Lift to CFG at given entrypoint.
func (c *Context) Lift(entry uint) error {
	m := c.Machine
	c.Enter()
	defer c.Leave()

	if m.Sleigh.Container == nil {
		return errors.New("SLEIGH not initialized")
	}
	/*
			if len(p.Blocks) != 0 {
				if log.DebugEnabled {
					log.Warn("Analyzing page already lifted (possibly desirable but for now, a warning)")
				}
				return nil
			}
		if p.Protections&PAGE_EXEC != 0 {
	*/
	//m.Debug("Lifting", "begin", fmt.Sprintf("0x%x", entry))

	// Queue of highways. Resolving the destination block
	queue := []*pcode.Edge{{}}
	// Separate list: I dont want to store offsets directly in BH
	queueAddr := []uint{entry}
	for len(queue) > 0 {
		n := queue[0]
		a := queueAddr[0]
		// Pop from queue
		queue = queue[1:]
		queueAddr = queueAddr[1:]

		//m.Info("Processing address", "n", n, "a", Hex(a), "queue", queue)

		// PART I: find destination block

		// Search for block
		newBlock := false
		var nextBlock *pcode.Block
		b, i, err := pcode.FindBlock(c.Blocks, a)
		if i >= 0 && i < len(c.Blocks)-1 {
			nextBlock = c.Blocks[i+1]
		}
		//m.Debug("searching for block at", "addr", Hex(a), "is", b)
		// If there is a block already lifted, we don't want to re-lift the same bytes
		maxReadLimit := -1
		if nextBlock != nil {
			maxReadLimit = int(nextBlock.Start - a)
		}
		//m.Debug("next block is", "nb", nextBlock, "readlimit", maxReadLimit)

		if err != nil {
			newBlock = true
			// Block not found; need to make new block
			b = &pcode.Block{Start: a}
			//m.Debug("New block at", "addr", b)
			c.InsertBlock(b)
		} else {
			if a == b.Start {
				//m.Debug("clean start;", "n offset ==", n, "a", Hex(a))
			} else {
				//m.Debug("split; n offset", Hex(a), " start", Hex(b.Start))
				b = b.Split(a)
				//log.Info("inserting block:", b)
				c.InsertBlock(b)
				//log.Info("all blocks:", m.Blocks)
			}
		}

		// Add source BlockHighway to entries, and set BHW destination block
		b.Entries = append(b.Entries, n)
		n.Destination = b
		//m.Debug("Adding entry:", "n", n, "to", b)

		// If we already lifted this block, move on with our lives
		if !newBlock {
			continue
		}

		// PART II: continue processing at destination

		bytesRead := 0
		end := false
		//log.Info("max read limit", maxReadLimit)
		for !end && (maxReadLimit < 0 || bytesRead < maxReadLimit) {
			ir, err := m.Disassemble(a + uint(bytesRead))
			if err != nil {
				// We done disassembled too far
				// which is fine we can just call it quits at that point
				//log.Fail(err)
				break
			}
			// Add all IR; if it happens to be a sub-cfg we'll split when we get there
			b.IR = append(b.IR, ir...)
			// Every instruction must return at least one pcode (even if it's just a NOP)
			bytesRead += int(ir[0].Ins.Length)
			for _, p := range ir {
				// if is jump or last instruction
				if p.IsIndirectJump() {
					c.Indirects = append(c.Indirects, b)

				} else if pcode.IsJump(p.Op) {
					bhws, addr := m.AnalyzeExit(b, p)
					//log.Info("Is jump:", p, "which gave:", queue)
					queue = append(queue, bhws...)
					queueAddr = append(queueAddr, addr...)
					end = true
					break
				}
			}
		}
		// Set end address
		b.End = b.IR[len(b.IR)-1].Ins.Offset
		//m.Debug("end address set", "end", Hex(b.End), "for", b)

		// Sew together blocks if implicitly connected
		if !end && bytesRead == maxReadLimit {
			//m.Debug("stiching split", "b", b, "nb", nextBlock)
			b.Connect(nextBlock)
		}
		//log.Info("finalized block", b)
		//

		if len(queue) == 0 {
			// steal return types of analyze exits
			for _, b := range c.Indirects {
				bhws, addr := c.AnalyzeIndirects(b)
				m.Info("Indirects found go to ", "addr", addr)
				queue = append(queue, bhws...)
				queueAddr = append(queueAddr, addr...)
			}
			c.Indirects = []*pcode.Block{}
		}
	}

	// Part III: function and subcfg splitting

	// PART IV: Indirect Jump resolution (AnalyzeIndirects())

	return nil
}

func (m *Machine) FindRetBlocks(b *pcode.Block, retBlocks []*pcode.Block) []*pcode.Block {
	for _, code := range b.IR {
		if code.IsRet() {
			if !slices.Contains(retBlocks, b) {
				retBlocks = append(retBlocks, b)
			}
			return retBlocks
		}
	}

	for _, e := range b.Exits {
		retBlocks = m.FindRetBlocks(e.Destination, retBlocks)
	}

	return retBlocks
}

func (c *Context) SplitCelBlocks(basicblock *pcode.Block) error {
	m := c.Machine

	//log.Debug(log.BLOCKS, "splitting BasicBlock into CelBlocks: ", basicblock)
	_, _, err := pcode.FindBlock(basicblock.CelBlocks, basicblock.Start)

	if err == nil {
		//slog.Debug("Block already split into CelBlocks")
		return nil
	}

	startBlock := &pcode.Block{Start: basicblock.Start,
		End:          basicblock.End,
		IR:           basicblock.IR,
		IndirectExit: basicblock.IndirectExit,
		Entries:      basicblock.Entries,
		Exits:        basicblock.Exits}

	basicblock.CelBlocks = append(basicblock.CelBlocks, startBlock)

	funcLifted := false
	for i, code := range basicblock.IR {
		if code.IsCall() {
			//log.Debug(log.BLOCKS, "Found call: ", code.Ins)
			callLoc := code.Inputs[0]
			if callLoc.Space != pcode.VARNODE_RAM {
				//log.Fail("Call not made using RAM varnode. Unable to cope:", code)
				continue
			}

			// If already end of block, leave it be
			if i == len(basicblock.IR)-1 {
				break
			}

			IROffset := basicblock.IR[i+1].Ins.Offset
			splitBlock := &pcode.Block{
				Start: IROffset,
				End:   basicblock.End,
				IR:    basicblock.IR[i+1:],
				Exits: basicblock.Exits,
			}

			startBlock.End = code.Ins.Offset
			startBlock.IR = startBlock.IR[:i]

			//log.Debug(log.BLOCKS, "Func Split block: ", splitBlock)

			// check if we've already lifted function
			_, _, err := pcode.FindBlock(c.Blocks, callLoc.Offset)
			if err != nil {
				// lift from function entry
				c.Lift(callLoc.Offset)
				funcLifted = true
			}

			// Once lifted, find entry block of func
			calleeStartBlock, _, err := pcode.FindBlock(c.Blocks, callLoc.Offset)
			if err != nil {
				log.Fatal("Could not find callee start block")
			}
			calleeStartBlock = calleeStartBlock.CelBlocks[0]

			// Empty func entries if it was just lifted
			if funcLifted {
				calleeStartBlock.Entries = []*pcode.Edge{}
			}

			startBlock.Exits = []*pcode.Edge{}

			startBlock.Connect(calleeStartBlock)

			retBlocks := []*pcode.Block{}
			retBlocks = m.FindRetBlocks(calleeStartBlock, retBlocks)
			m.Log.Debug("Ret Blocks", "blocks", retBlocks)

			for _, r := range retBlocks {
				ret, _, err := pcode.FindBlock(r.CelBlocks, r.Start)
				if err != nil {
					log.Fatal("Could not find ret CelBlock for call")
				}
				ret.Connect(splitBlock)
			}
			basicblock.CelBlocks = append(basicblock.CelBlocks, splitBlock)
			startBlock = splitBlock
		}
	}

	for _, e := range basicblock.Exits {
		c.SplitCelBlocks(e.Destination)
	}

	return nil
}

// AnalyzeStaticExits will return a list of blockhighways from a given exit pcode.
func (m *Machine) AnalyzeExit(b *pcode.Block, exit *pcode.Pcode) ([]*pcode.Edge, []uint) {
	// Check for calls in basic block (which don't split block)
	/*
			// XXX add calls to cfg?
			// XXX catch non-conventional control flow methods eg writing to pc? that would be pretty cursed! only possible in some architectures
		for j, p := range b.IR {
			if p.IsCall() {
				i := p.Inputs[0]
				if i.Universe == VARNODE_RAM {
					d, err = FindBlock(blocks, i.Offset)
					if err != nil {
						log.Warn(fmt.Sprintf("Call: Couldn't find block for offset: 0x%x prolly b/c it's in the got\n", i.Offset))
						continue
					}
				} else {
					log.Debug("Indirect call to universe type:", i.Universe, p)
					continue
				}
			}
		}
	*/

	bhws := []*pcode.Edge{}
	addr := []uint{}

	if !pcode.IsJump(exit.Op) {
		slog.Error("Invalid pcode passed, is not an exit")
		return bhws, addr
	}

	i := exit.Inputs[0]
	//log.Info("exit varnode:", i, "pcode", exit)
	switch i.Space {
	case pcode.VARNODE_RAM:
		//log.Info("Jump", b, "-->", fmt.Sprintf("0x%x", i.Offset)
		nb := &pcode.Edge{Source: b}
		b.Exits = append(b.Exits, nb)
		bhws = append(bhws, nb)
		addr = append(addr, i.Offset)
	case pcode.VARNODE_CONST:
		log.Fatal("const relative pcode-relative jump lol. cursed!!! create IR dest and add to cfg?")
	default:
		if exit.Op == "RETURN" {
			// log.Warn("Skipping ret resolution. Probably the right choice")
			return bhws, addr
		}
		//log.Debug("Indirect jump. Universe", i.Universe, exit)
		// Keep track of blocks with indirect jumps
		return bhws, addr
	}

	// If conditional, also add just next instruction
	if exit.IsConditionalJump() {
		i := exit.Ins
		dest := i.Offset + i.Length
		//log.Info("(Conditional) Jump", b, "-->", fmt.Sprintf("0x%x", dest))
		nb := &pcode.Edge{Source: b}
		b.Exits = append(b.Exits, nb)
		bhws = append(bhws, nb)
		addr = append(addr, dest)
	}
	//log.Info("returning:", bhws)
	return bhws, addr
}

// Returns an array of the indrect offsets to be analyzed. The BlockHighways
func (c *Context) AnalyzeIndirects(indBlock *pcode.Block) ([]*pcode.Edge, []uint) {
	indirectsFound := []uint{}
	bhws := []*pcode.Edge{}

	var ir *pcode.Pcode
	for _, ir2 := range indBlock.IR {
		if ir2.IsIndirectJump() {
			ir = ir2
		}
	}

	if !ir.IsIndirectJump() {
		return bhws, indirectsFound
	}
	/*

		nodeOfInterest := ir.Inputs[0]
		a := c.GetVar(nodeOfInterest, 0)

		// Get dominators
		c.Trace(0, indBlock) // get constraints/adts from the block
		cur := indBlock

		for (cur.Entries != nil && len(cur.Entries) == 1) && (cur.Entries[0].Source != nil) {
			// Guide the ADTs through the jumps
			//guideOut := c.Guide(cur.Entries[0])
			// log.Info("guide", guideOut, "IR:", guideOut.IR)
			//....
			//c.TraceHistory = append(c.TraceHistory, guideOut)

			cur = cur.Entries[0].Source
			c.Log.Info("Found dominator: ", "cur", cur)
			err := c.Trace(0, cur)
			if err != nil {
				c.Log.Error("record trace failed", "err", err)
			}

		}

		unsatErr := c.Solve(FLAG_SOLVER_GROUNDED)
		if unsatErr != nil {
			c.Log.Info("Resolving indirects, unsat err, ", unsatErr)
			return bhws, indirectsFound
		}

		// Heuristics
		// Jump Tables: base + index * scale
		adtQueue := []*ADG{a}
		visited := make(map[*ADG]bool)
		left := 10
		curADT := a
		for len(adtQueue) > 0 {
			curADT = adtQueue[0]
			adtQueue = adtQueue[1:]

			// log.Info("adt called", curADT, "op: ", curADT.IR.Op, "pcode inputs: ", curADT.Inputs, "pcode ins: ", curADT.IR.Ins.Disassembled)
			if curADT.Op == "INT_ADD" {
				hasConst := false
				for _, before := range curADT.Inputs {
					if before.Node.Space == pcode.VARNODE_CONST {
						hasConst = true
					}
				}
				if hasConst {
					// this is most likely the jump table offset
					c.Log.Debug("Jump table possibly with ", "adt", curADT)
					break
				}
			}

			for _, next := range curADT.Inputs {
				if !visited[next] {
					visited[next] = true
					adtQueue = append(adtQueue, next)
				}
			}
			left--
			if left == 0 {
				break
			}
		}

		c.Log.Info("Getting value for adt", curADT)
		// jmptbleVals, _ := c.ExhaustValues(curADT, 3)
		// readjmptbleVals := []string{}
		// for _, val := range jmptbleVals {
		// 	readjmptbleVals = append(readjmptbleVals, Hex(BtoI(val)))
		// }
		// log.Info("Possible values for", curADT, ":", readjmptbleVals)

		c.Log.Info("Getting values for adt", a)

		vals, _ := c.ExhaustValues(a, 3)
		readVals := []string{}
		for _, val := range vals {
			readVals = append(readVals, Hex(BtoI(val)))
		}
		c.Log.Info("Possible values for", a, ":", readVals)

		var X int = 256 // arbitrary value
		if len(vals) < X {
			for _, val := range vals {
				addr := BtoI(val)

				nb := &pcode.Edge{Source: indBlock}
				indBlock.Exits = append(indBlock.Exits, nb)
				bhws = append(bhws, nb)

				indirectsFound = append(indirectsFound, addr)
			}
		}
		c.Log.Info("Resolved indirect jump at", Hex(indBlock.Start))

	*/
	return bhws, indirectsFound
}
