package cel

import (
	"errors"
	"fmt"
	"math/rand"
	"os"
	"sort"

	"HOSTINGPLATFORM/cel/cel/loader"
	"HOSTINGPLATFORM/cel/cel/pcode"
)

const (
	PAGE_SIZE = 0x1000
	// Follow Ghidra's example
	DEFAULT_LOAD_ADDR = 0x100000
)

// XXX: exploration strategy, need to be able to pop these load/stores off the tree
/*
type BV struct {
	// written lets us know if a value has been set
	Written bool
	Term    yices.TermT
}
*/
func RoundToPage(addr uint) uint {
	return addr + (PAGE_ALIGN - (addr % PAGE_ALIGN))
}

func (t *Machine) MapBinary(l loader.Loader) error {
	t.Log.Enter()
	defer t.Log.Leave()

	var err error
	var dynamic bool
	switch l.Info().Type {
	case loader.EXEC:
		dynamic = false
	case loader.DYN:
		dynamic = true
	default:
		return errors.New("Unsupported file load type.")
	}

	// find segment bounds
	segments := l.Info().Segments
	low := ^uint64(0)
	high := uint64(0)
	for _, seg := range segments {
		if seg.Size == 0 {
			continue
		}
		if seg.Addr < low {
			low = seg.Addr
		}
		h := seg.Addr + seg.Size
		if h > high {
			high = h
		}
	}
	if low > high {
		low = high
	}

	// load interpreter if present, INSTEAD of binary
	//log.Debug("interpreter:", interp)
	interp := l.Info().Interp
	if interp != "" {
		//if interp != "" && !isInterp && !u.config.SkipInterp {
		f, err := os.Open(interp)
		if err != nil {
			t.Log.Warn("could not find interpreter; falling back to non-emulation mode")
		} else {
			// XXX another fun file leak?
			//defer f.Close()
			in, err := loader.Load(f, f.Name(), "", "")
			if err != nil {
				return err
			}
			t.Interpreter = in
			t.Brk = uint64(high)
			err = t.MapBinary(in)
			if err != nil {
				return err
			}
			if t.Interpreter.Info().Arch != l.Info().Arch {
				err = errors.New("Interpreter arch mismatch: " + l.Info().Arch + " != " + t.Interpreter.Info().Arch)
				return err
			}
			//return interpBias, interpEntry, loadBias, entry, err
			return nil
		}
	}

	// map contiguous binary
	var loadBias uint64
	//loadBias = u.config.ForceBase
	//log.Debug("dynamic:", dynamic)
	//log.Debug(fmt.Sprintf("low: 0x%x", low))
	//log.Debug(fmt.Sprintf("loadBias: 0x%x", loadBias))
	t.Log.Debug("Segments load", "low", Hex(uint(low)), "high", Hex(uint(high)))
	if dynamic {
		mapLow := low
		if loadBias > 0 {
			mapLow = loadBias
		} else if mapLow == 0 {
			mapLow = DEFAULT_LOAD_ADDR
		}

		// offset = mapLow - addr
		addr, size := Align(mapLow, high-low)
		space, err := t.FindSpace(uint(addr), uint(size))
		if err != nil {
			t.Log.Error(err.Error())
		}
		t.Log.Debug("Found bytes", "size", Hex(uint(size)), "at", Hex(uint(space)))
		loadBias = uint64(space) - low

		// set segment base
		t.Log.Debug("Base selected", "name", l.Info().Name, "base", Hex(uint(space)))
		aligned, _ := Align(addr, size)
		l.Info().Base = aligned
		t.Brk = aligned

		//log.Printf("new searched loadbias is 0x%x", loadBias)
	}

	desc := l.Info().Name
	// initial forced segment mappings
	for _, seg := range segments {
		prot := seg.Prot
		if prot == 0 {
			//prot = cpu.PROT_ALL
		}
		data := seg.Data
		//log.Debug("segment offset:", seg.Off, "data len", seg.Size, "w/ offset", len(data))
		//fileDesc := &mem.FileDesc{Name: f.Name(), Off: seg.Off, Len: seg.Size}
		// lel
		addr := seg.Addr
		size := seg.Size
		if dynamic {
			addr = t.Brk
			_, size = Align(addr, seg.Size)
			t.Brk, _ = Align(t.Brk+seg.Size, 0)
		}
		t.Log.Debug(fmt.Sprintf("[load-segment] addr 0x%x size 0x%x prot %d", addr, size, prot))
		_, err = t.Map(addr, size, prot, true, desc, "ye", data)
		if err != nil {
			t.Log.Error(err.Error())
			return err
		}
	}

	return nil
}

// Get a random valid address (XXX presumably in data section? maybe?)
func (m *Machine) GetRandomAddr() uint {
	p := m.Pages[rand.Intn(len(m.Pages))]
	return p.Begin + uint(rand.Intn(int(p.Size())))
}

const (
	PAGE_ALIGN = 0x1000
)

// round up to page boundary
func Align(addr, size uint64) (uint64, uint64) {
	to := uint64(PAGE_ALIGN)
	diff := addr % to
	if size > 0 {
		size, _ = Align(addr+size, 0)
		size -= addr
	}
	if diff == 0 {
		return addr, size
	}
	roundUp := to - diff
	return addr + roundUp, size
}

func (t *Machine) Map(addr, size uint64, prot uint, fixed bool, desc string, file string, data []byte) (uint, error) {
	t.Log.Debug(fmt.Sprintf("[mmap] addr 0x%x size 0x%x prot %d fixed %t", addr, size, prot, fixed))

	// note that mmap can also clobber with fixed!
	aligned, size := Align(addr, size)
	if file != "" {
		diff := addr - aligned
		//fmt.Printf("diff: 0x%x\n", diff)
		// pad data out to compensate for alignment
		// fmt.Println(data)

		data = append(make([]byte, diff), data...)
	}
	addr = aligned

	/*
		if fixed {
			log.Printf("is fixed, am clobbering w new protections @ 0x%x size 0x%x", addr, size)
			if ps := t.FindRange(addr, size); len(ps) != 0 {
				t.MemUnmap(addr, size)
			}
		} else {
			var err error
			addr, err = t.FindSpace(addr, size)
			if err != nil {
				return addr, err
			}
		}
	*/

	page := &Page{
		Begin: uint(addr),
		End:   uint(addr + size - 1),
		//Prot:  prot,
		Description: desc,
		//File:  file,
		Data: data,
	}

	// yikes
	// XXX actually use the file for retrieving data. well copying might be ok actually
	if len(data) < int(page.Size()) {
		//log.Debug("page data is less than size, copying... (less than ideal for fd-backed pages)")
		newData := make([]byte, page.Size())
		copy(newData, data)
		page.Data = newData
		// gone with ye, old data
		data = newData
	}

	//log.Info("Prot:", prot)
	page.Protections = prot
	//this is when we hook? o makes sense i guess lol

	// fmt.Println(page.Data)

	t.InsertPage(page)
	return page.Begin, nil
}

func (t *Machine) InsertPage(page *Page) {
	t.Pages = append(t.Pages, page)
	sort.Slice(t.Pages, func(i, j int) bool { return t.Pages[i].End < t.Pages[j].End })
}

func (t *Machine) Unmap(addr, size uint) (uint, error) {
	// iter over all pages.
	// unmap if page.Begin >= addr && page.End <= (addr + size)

	var unmapIndexes []int

	for i, p := range t.Pages {
		if p.Begin >= addr && p.End <= addr+size {
			unmapIndexes = append(unmapIndexes, i)
		}
	}

	for _, index := range unmapIndexes {
		fmt.Println("Deleting page: ", t.Pages[index])
		t.Pages = append(t.Pages[:index], t.Pages[index+1:]...)
	}

	return addr, nil
}

// XXX cross platform, well, everything but also prots
const (
	PAGE_READ  = 1
	PAGE_WRITE = 2
	PAGE_EXEC  = 4
)

type Page struct {
	Begin       uint
	End         uint
	Protections uint

	Data []byte

	Description string

	// Page does not hold IR or blocks
	IR []*pcode.Pcode
	//Blocks []*pcode.Block

	Lifted bool
}

// XXX stack-specific?
func (p *Page) Push(at uint, value []byte) uint {
	p.Write(p.Size()-1-at, value)
	return at
}

func (p *Page) Size() uint {
	return (p.End - p.Begin) + 1
}

func (p *Page) String() string {
	rwx := ""
	if p.Protections&PAGE_READ == 1 {
		rwx += "r"
	} else {
		rwx += "-"
	}
	if p.Protections&PAGE_WRITE == 1 {
		rwx += "w"
	} else {
		rwx += "-"
	}
	if p.Protections&PAGE_EXEC == 1 {
		rwx += "x"
	} else {
		rwx += "-"
	}
	return fmt.Sprintf("Page from 0x%x to 0x%x (len 0x%x) (%s)", p.Begin, p.End, len(p.Data), p.Description)
}

func (m *Machine) DumpPages() {
	fmt.Println("Pages:")
	for _, p := range m.Pages {
		fmt.Println(p)
	}
}

func (m *Machine) Write(addr uint, data []byte) (uint, error) {
	p, err := m.FindPage(addr)
	if err != nil {
		return ^uint(0), err
	}
	return p.Write(addr-p.Begin, data)
}

func (p *Page) Write(addr uint, data []byte) (uint, error) {
	var i int
	var b byte
	for i, b = range data {
		//log.Printf("writing 0x%x to 0x%x", b, addr+i)
		p.Data[addr+uint(i)] = b
	}
	//log.Printf("found page at 0x%x, size 0x%x, data len: 0x%x, data: %x\n", addr, size, len(data), data)
	return uint(i), nil
}

func (m *Machine) Fetch(addr, size uint) ([]byte, error) {
	p, err := m.FindPage(addr)
	if err != nil {
		return nil, err
	}

	// Dont go out of bounds
	start := int(addr - p.Begin)
	end := start + int(size)
	if start > end {
		m.Log.Info("overflow memory start", "addr", Hex(addr), "page begin", Hex(p.Begin), "data len", Hex(uint(len(p.Data))))
		return []byte{}, errors.New("mem read overflow")
	}
	if end > len(p.Data) {
		end = len(p.Data)
	}
	// No underflow
	if p.Begin > addr {
		m.Log.Info("underflow memory", "addr", addr, "page begin", p.Begin)
		return []byte{}, errors.New("mem read underflow")
	}
	data := p.Data[addr-p.Begin : end]
	//log.Printf("fetching data 0x%x, size 0x%x, data len: 0x%x, data: %v\n", addr, size, len(data), data)
	//log.Printf("Fetching data 0x%x, size 0x%x, data %s\n", addr, size, HexBytes(data))
	return data, nil
}

func (m *Machine) GetString(addr uint) (string, error) {
	p, err := m.FindPage(addr)
	if err != nil {
		return "", err
	}

	data := p.Data[addr-p.Begin:]

	var bytes []byte

	for _, b := range data {
		if b == 0 {
			break
		}
		bytes = append(bytes, b)
	}
	return string(bytes[:]), err
}

// simple wrapper using m.Blocks
func (c *Context) FindBlock(addr uint) (*pcode.Block, error) {
	b, _, err := pcode.FindBlock(c.Blocks, addr)
	if err != nil {
		return nil, err
	}
	return b, nil
}

func (m *Machine) FindPage(addr uint) (*Page, error) {
	// binsearch for pages
	l := 0
	r := len(m.Pages) - 1
	for l <= r {
		i := l + (r-l)/2

		p := m.Pages[i]
		if p.Begin <= addr && addr <= p.End {
			return p, nil
		}

		if p.Begin < addr {
			// if before page
			l = i + 1
		} else if p.Begin > addr {
			// if this page
			r = i - 1
		}
	}
	//log.Fail("pages are:", m.Pages)
	return nil, fmt.Errorf("Page not found for addr: 0x%x", addr)
}

// XXX switch over to uint
func (m *Machine) FindSpace(addr, size uint) (uint, error) {
	lastPage := ^uint64(0)>>uint8(64-m.Bits) - PAGE_SIZE + 2
	//log.Printf("lastpage is 0x%x", lastPage)
	for i := uint64(addr); i < lastPage; i += PAGE_SIZE {
		//log.Printf("searching from addr 0x%x", i)
		if len(m.FindRange(uint(i), size)) == 0 {
			return uint(i), nil
		}
	}
	return 0, errors.New("no memory space left")
}

func (p *Page) Overlaps(addr, size uint) bool {
	_, _, ok := p.Intersect(addr, size)
	return ok
}

func (m *Machine) FindRange(start, size uint) []*Page {
	pos, _ := m.BinSearch(start)
	st := pos
	for pos < uint(len(m.Pages)) && m.Pages[pos].Overlaps(start, size) {
		pos++
	}
	return m.Pages[st:pos]
}

// binary search to find index of first region containing addr, if any, else -1
func (m *Machine) BinSearch(addr uint) (uint, uint) {
	l := 0
	r := len(m.Pages) - 1
	for l <= r {
		mid := (l + r) / 2
		e := m.Pages[mid]
		if addr >= e.Begin {
			if addr < e.End {
				return uint(mid), uint(mid)
			}
			l = mid + 1
		} else if addr < e.Begin {
			r = mid - 1
		}
	}
	return uint(l), 0
}

// start = max(s1, s2), end = min(e1, e2), ok = end > start
func (p *Page) Intersect(addr, size uint) (uint, uint, bool) {
	start := p.Begin
	end := p.End + 1
	e2 := addr + size
	if end > e2 {
		end = e2
	}
	if start < addr {
		start = addr
	}
	return start, end - start, end > start
}

func (p *Page) Contains(addr uint) bool {
	return p.Begin < addr
}
