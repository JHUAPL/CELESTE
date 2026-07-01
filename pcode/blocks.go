package pcode

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"

	"HOSTINGPLATFORM/cel/cel/log"
)

var (
// this is actually an array so we can do a binary search rather than
// an exact map match (because bsb can have non-zero entry offset)
// Blocks = []*Block{}

// list of functions sorted by start block address
//
//	not sure this is used for anything
//
// BlockGroups = []*BlockGroup{}
)

// type aliases for generic looking code
type (
	Var  Varnode
	Code Pcode
)

/*
func (f *BlockGroup) ToDictOfDicts() string {
	output := "{"
	// for each nodes
	for i, b := range f.Content {
		output += fmt.Sprintf("'0x%x': {", b.Start)
		// fmt.Println("for block", b, "has exits", b.Exits)
		for j, e := range b.Exits {
			output += fmt.Sprintf("'0x%x': {}", e.Destination.Start)
			if j != len(b.Exits)-1 {
				output += ", "
			}
		}
		output += "}"
		if i != len(f.Content)-1 {
			output += ", "
		}
	}
	output += "}"
	return output
}
*/

func (b *Block) HasExitTo(t *Block) bool {
	for _, e := range b.Exits {
		if e.Destination == t {
			return true
		}
	}
	return false
}

func (b *Block) Connect(d *Block) {
	bh := &Edge{
		Source:      b,
		Destination: d,
		//Offset:      b.End,
		//IROffset:    uint(len(b.IR)) - 1,
	}

	b.Exits = append(b.Exits, bh)
	d.Entries = append(d.Entries, bh)
}

// Basic blocks are split when a new inbound jump removes the guarantee of the
// dominance frontier
func (b *Block) Split(offset uint) *Block {
	// c.Log.Printf("ehhhh calling offset 0x%x start 0x%x", offset, b.Start)

	//slog.Info("splitting block:", b.Details())

	var IROffset uint
	var found bool
	for i := uint(0); i < uint(len(b.IR)); i++ {
		if b.IR[i].Ins.Offset == offset {
			IROffset = i
			found = true
			break
		} else if b.IR[i].Ins.Offset > offset {
			log.Fatal("incorrect lifting, adding nop @", fmt.Sprintf("0x%x", offset))
			// log.Fatal("block is noncontiguous or jump goes nowhere", fmt.Sprintf("0x%x vs real 0x%x", offset, b.IR[i].Ins.Offset))
		}
	}
	// log.Info("splitting block2:", b.Details())

	if !found {
		log.Fatal("Could not split basic block; IR offset not found")
		return nil
	}

	//slog.Debug("IR", "IR offset:", IROffset, "which is addr", fmt.Sprintf("0x%x", b.IR[IROffset].Ins.Offset))

	newBlock := &Block{
		Start: offset,
		End:   b.End,
		IR:    b.IR[IROffset:],
	}

	// Old block's only exit is to this new one
	newBlock.Exits = b.Exits
	b.Exits = []*Edge{}

	// Update exits to have new source
	for _, e := range newBlock.Exits {
		e.Source = newBlock
	}

	b.Connect(newBlock)

	b.IR = b.IR[:IROffset]
	if len(b.IR) > 0 {
		b.End = b.IR[len(b.IR)-1].Ins.Offset
	} else {
		slog.Warn("Was unable to find end address: block has no IR. Assuming single instruction")
		b.End = b.Start
	}

	slog.Debug("split", "block", b, "nb", newBlock)

	return newBlock
}

func FindIR(pcode []*Pcode, addr uint) (uint, error) {
	// We retrieve the last IR for a given address.
	// (We want to process the entire instruction.)
	on := -1
	for i, p := range pcode {
		if on >= 0 {
			if p.Ins.Offset != addr {
				return uint(on), nil
			}
		} else if p.Ins.Offset == addr {
			on = i
		}
	}
	// If last instruction
	if on >= 0 {
		return uint(on), nil

	}
	return 0, errors.New("IR not found for address " + fmt.Sprintf("0x%x", addr))
}

// digraph vertex
type Block struct {
	Start uint
	End   uint

	IR []*Pcode

	// Indirects []*BlockHighway
	// completely validated exits? like there is no other option.
	//VerifiedExits bool

	IndirectExit bool

	// connected basicblocks
	Entries []*Edge
	Exits   []*Edge
	// CelBlocks are Basic Blocks with function breaks
	CelBlocks []*Block
}

func (b *Block) String() string {
	return fmt.Sprintf("Block 0x%x-0x%x (IR len %d)", b.Start, b.End, len(b.IR))
}

func (b *Block) Summary() string {
	output := b.String() + "\n"
	output += "Entries:\n"
	for _, i := range b.Entries {
		output += fmt.Sprintln("\t", i.String()+" "+i.Hash())
	}
	output += "Exits:\n"
	for _, i := range b.Exits {
		if b.IndirectExit {
			output += fmt.Sprintln("\t(indirect)", i.String(), i.Hash())
		} else {
			output += fmt.Sprintln("\t", i.String()+" "+i.Hash())
		}
	}
	return output
}

func (b *Block) Details() string {
	output := b.Summary()
	output += "IR:\n"
	var oldAddr uint
	for _, i := range b.IR {
		if oldAddr != i.Ins.Offset {
			output += i.Ins.String() + "\n"
			oldAddr = i.Ins.Offset
		}
		output += fmt.Sprintln("\t", i.String())
	}
	return output
}

func (b *Block) LastIR() *Pcode {
	return b.IR[len(b.IR)-1]
}

func (b *Block) GoesTo(d *Block) bool {
	for _, e := range b.Exits {
		if e.Destination == d {
			return true
		}
	}
	return false
}

// binary search to find block.
// maybe should be map AND list? easily backportable
func FindBlock(blocks []*Block, offset uint) (*Block, int, error) {
	// XXX make this bin search or smth lol
	var i int
	var b *Block
	for i, b = range blocks {
		// log.Printf("Searching: 0x%x --> 0x%x\n", b.Start, b.End)
		if offset >= b.Start && b.End >= offset {
			return b, i, nil
		}
		if offset < b.Start {
			// i-- because we want i++ to be next block
			i--
			break
		}
	}
	return nil, i, fmt.Errorf("Block at 0x%x not found", offset)
}

func CheckBlockSanity(blocks []*Block) error {
	for i, b := range blocks {
		if b == nil {
			return errors.New(fmt.Sprintln("Block", i, "is nil"))
		}
		if len(b.IR) == 0 {
			return errors.New(fmt.Sprintln("Empty IR block!:", b))
		}
		if b.IR[len(b.IR)-1].Ins.Offset != b.End {
			slog.Info(b.Details())
			return errors.New(fmt.Sprintln("Block", b, "has IR not ending at end", b.End, fmt.Sprintf("0x%x v 0x%x", b.End, b.IR[len(b.IR)-1].Ins.Offset)))
		}
		for _, e := range b.Exits {
			if e.Source != b {
				return errors.New(fmt.Sprintln("Block", b, "should not have exit", e, "it's supposed to be", e.Source))
			}
			/*
				if e.IROffset < 0 || e.Offset < 0 {
					fmt.Sprintln(b, "Negative IROffset", e.IROffset, "or offset", e.Offset)
				}
				if e.IROffset >= uint(len(b.IR)) {
					fmt.Sprintln(b, fmt.Sprintf("IR Offset 0x%x greater than or equal to IR len of 0x%x", e.IROffset, len(b.IR)))
				}
				if e.Offset > b.End {
					fmt.Sprintln(b, fmt.Sprintf("Exit offset 0x%x greater than end of 0x%x IR end of 0x%x", e.Offset, b.End, b.IR[len(b.IR)-1].Ins.Offset))
				}
			*/
			found := false
			d := e.Destination
			if d == nil {
				continue
			}
			for _, s := range d.Entries {
				if e == s {
					found = true
					break
				}
			}
			if !found {
				return errors.New(fmt.Sprintln("Block entrance", e, "is not found in exits of source", d))
			}
		}
		for _, e := range b.Entries {
			s := e.Source
			found := false
			if s == nil {
				continue
			}
			for _, d := range s.Exits {
				if e == d {
					found = true
					break
				}
			}
			if !found {
				return errors.New(fmt.Sprintln("Block entrance", e, "is not found in exits of source", s))
			}

		}
		/*
			for _, i := range b.Indirects {
				if !b.IR[i.IROffset].IsIndirectJump() {
					fmt.Sprintln(b, "Non-indirect as indirect:", b.IR[i.IROffset], i, "bug in CFG generation")
				}
			}
		*/
	}
	return nil
}

// it's a graph!
type Edge struct {
	Source *Block

	Destination *Block
}

// Hash ID
func (h *Edge) Hash() string {
	hash := sha256.New()
	data := fmt.Sprintln(h.Source, h.Destination)
	if _, err := io.Copy(hash, bytes.NewBufferString(data)); err != nil {
		log.Fatal(err)
	}
	shaHash := hex.EncodeToString(hash.Sum(nil))
	// First 8 should be no collisions
	return shaHash[:8]
}

func (h *Edge) String() string {
	source := "nil"
	if h.Source != nil {
		source = fmt.Sprintf("0x%x", h.Source.Start)
	}

	dest := "nil"
	if h.Destination != nil {
		dest = fmt.Sprintf("0x%x", h.Destination.Start)
	}
	return fmt.Sprintf("%s up to %s", dest, source)
}

// create 'block highway' to other block
// eg to data flow analysis
//
//		this is n^n whatever really bad within the 'hypergraph'
//	 but only for exits/cfgs
//
// HIGHWAY is the number of vars from one block used in another
/*
func (b *Block) GenerateHighways() {
	for _, h := range b.Exits {
		h.SharedNodes = b.GenerateHighwayTo(h.Destination, h.Entry)
	}
}
*/

func PathToBlocks(path []*Edge) []*Block {
	var blocks []*Block
	if len(path) < 1 {
		return blocks
	}
	for _, p := range path {
		blocks = append(blocks, p.Destination)
	}
	blocks = append(blocks, path[len(path)-1].Source)
	return blocks
}

func (b *Block) In(path []*Edge) bool {
	bs := PathToBlocks(path)
	return slices.Contains(bs, b)
}

// extremely dumb DFS algorithm
// getting all node traversals is O(n!)!!!
func DFS(s *Block, d *Block, pathChan chan []*Edge, done chan struct{}) error {
	path := []*Edge{}
	visited := make(map[*Edge]int)
	return DFSRecursive(s, d, visited, path, pathChan, done)
}

func DFSRecursive(s *Block, d *Block, visited map[*Edge]int, path []*Edge, pathChan chan []*Edge, done chan struct{}) error {
	// make sure we're operating on CelBlocks
	if len(s.CelBlocks) != 0 {
		s = s.CelBlocks[0]
	}

	if len(d.CelBlocks) != 0 {
		d = d.CelBlocks[0]
	}

	//log.Info("DFS on s", s)
	if s == d {
		// destination achieved
		// XXX only checks for done condition when goal found. fine for now
		select {
		case <-done:
			return errors.New("DFS done channel used")
		default:
		}
		//log.Info("path found, sending on blocking channel", s, d, path)
		// make copy of path so it's not modified after being sent
		sendPath := make([]*Edge, len(path))
		copy(sendPath, path)
		pathChan <- sendPath
		//log.Info("sent")
	} else {
		// fmt.Println("entries for:", s, ":", s.Entries)
		if s == nil {
			return nil
		}
		//log.Info("entering entries for", s, len(s.Entries))
		for _, e := range s.Entries {
			//log.Info("iterating over entries:", e.Source, "-->", e.Destination, "For s", s)
			// fmt.Println("visited dest:", visited[e.Source])
			// log.Printf("=== From 0x%x, entry is %s dest is %s source this entry is x%x", e.Destination.Start, e.Destination, e.Source, e.Source.Start)
			if n, ok := visited[e]; !ok || (ok && n < 1) {
				path = append(path, e)
				visited[e] = n + 1
				err := DFSRecursive(e.Source, d, visited, path, pathChan, done)
				if err != nil {
					return err
				}
				path = path[:len(path)-1]
				visited[e] = n
			}
		}
		//log.Info("done with entries for", s)
	}
	// wiped visited for this e
	return nil
}

func FindPaths(from, to *Block) (chan []*Edge, chan struct{}) {
	done := make(chan struct{})
	pathChan := make(chan []*Edge)

	if from == nil || to == nil {
		log.Fatal("From or to are nil:", from, to)
	}

	go func() {
		err := DFS(from, to, pathChan, done)
		if err != nil {
			slog.Error("CFG path find error:", "err", err)
		}
		slog.Debug("Path returned! Closing!")
		close(pathChan)
	}()
	return pathChan, done
}

// just get any path. first DFS
func GetPath(from, to *Block) ([]*Edge, error) {
	paths, done := FindPaths(from, to)
	/*
		for {
			path := <-paths
			if path == nil {
				return path, errors.New("Path not found!")
			}
			found := false
			for _, bh := range path {
				if bh.Source.Start == 0x1011b9 {
					found = true
					break
				}
			}
			if !found {
				continue
			}
			return path, nil
		}
		return nil, errors.New("No path that I wanted!")
	*/
	path := <-paths
	if path == nil {
		return path, errors.New("Path not found!")
	}
	go func() {
		done <- struct{}{}
	}()
	return path, nil
}

func DumpBlocks(blocks []*Block) {
	for _, b := range blocks {
		fmt.Println(b.Details())
	}
}

func DumpBlocksSummary(blocks []*Block) {
	for _, b := range blocks {
		fmt.Println(b.Summary())
	}
}
