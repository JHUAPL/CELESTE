/*
This file adapted from usercorn
https://github.com/lunixbochs/usercorn
MIT Licensed
*/

package loader

import (
	"bytes"
	"debug/dwarf"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"io"
	"strings"

	"github.com/pkg/errors"
)

// These need to match SLEIGH's names
var machineMap = map[elf.Machine]string{
	elf.EM_386:     "x86",
	elf.EM_AARCH64: "arm64",
	elf.EM_ARM:     "arm",
	elf.EM_MIPS:    "mips",
	elf.EM_PPC64:   "ppc64",
	elf.EM_PPC:     "ppc",
	elf.EM_SPARC:   "sparc",
	elf.EM_X86_64:  "x86-64",
}

type ElfLoader struct {
	BaseLoader
	file *elf.File

	phoff, shoff     uint64
	phentsize, phnum int
	shentsize, shnum int
	shstrndx         int
	phdr             []byte
}

func (e *ElfLoader) String() string {
	var out strings.Builder
	out.WriteString(fmt.Sprintf("%v", e.Segments))
	return out.String()
}

var elfMagic = []byte{0x7f, 0x45, 0x4c, 0x46}

func MatchElf(r io.ReaderAt) bool {
	return bytes.Equal(getMagic(r), elfMagic)
}

func NewElfLoader(name string, r io.ReaderAt) (*ElfLoader, error) {
	file, err := elf.NewFile(r)
	if err != nil {
		return &ElfLoader{}, err
	}
	machineName, ok := machineMap[file.Machine]
	if !ok {
		return nil, errors.Errorf("Unsupported machine: %s", file.Machine)
	}
	l := &ElfLoader{
		BaseLoader: BaseLoader{
			Arch:      machineName,
			OS:        "linux",
			Entry:     file.Entry,
			ByteOrder: file.ByteOrder,
			Name:      name,
		},
		file: file,
	}
	sr := io.NewSectionReader(r, 0, 1<<63-1)
	switch file.Class {
	case elf.ELFCLASS32:
		l.Bits = 32
		var hdr elf.Header32
		if err := binary.Read(sr, file.ByteOrder, &hdr); err != nil {
			return nil, errors.Wrap(err, "failed to read file header")
		}
		l.phoff, l.phentsize, l.phnum = uint64(hdr.Phoff), int(hdr.Phentsize), int(hdr.Phnum)
		l.shoff, l.shentsize, l.shnum = uint64(hdr.Shoff), int(hdr.Shentsize), int(hdr.Shnum)
		l.shstrndx = int(hdr.Shstrndx)
	case elf.ELFCLASS64:
		l.Bits = 64
		var hdr elf.Header64
		if err := binary.Read(sr, file.ByteOrder, &hdr); err != nil {
			return nil, errors.Wrap(err, "failed to read file header")
		}
		l.phoff, l.phentsize, l.phnum = uint64(hdr.Phoff), int(hdr.Phentsize), int(hdr.Phnum)
		l.shoff, l.shentsize, l.shnum = uint64(hdr.Shoff), int(hdr.Shentsize), int(hdr.Shnum)
	default:
		return nil, errors.New("Unknown ELF class.")
	}
	l.phdr = make([]byte, l.phentsize*l.phnum)
	r.ReadAt(l.phdr, int64(l.phoff))

	l.Segments, err = l.CreateSegments()
	l.Type = l.GetType()

	return l, err
}

func (e *ElfLoader) Interp() string {
	for _, prog := range e.file.Progs {
		if prog.Type == elf.PT_INTERP {
			data, _ := io.ReadAll(prog.Open())
			return strings.TrimRight(string(data), "\x00")
		}
	}
	return ""
}

func (e *ElfLoader) Header() (uint64, []byte, int) {
	return e.phoff, e.phdr, e.phnum
}

func (e *ElfLoader) GetType() int {
	switch e.file.Type {
	case elf.ET_EXEC:
		return EXEC
	case elf.ET_DYN:
		return DYN
	default:
		return UNKNOWN
	}
}

func (e *ElfLoader) DataSegment() (start, end uint64) {
	sec := e.file.Section(".data")
	if sec != nil {
		return sec.Addr, sec.Addr + sec.Size
	}
	return 0, 0
}

func (e *ElfLoader) GetSectionData(section string, segs []Segment) ([]byte, uint64) {
	sec := e.file.Section(section)
	if sec != nil {
		for _, seg := range segs {
			if sec.Addr >= seg.Addr && sec.Addr <= seg.End() {
				return seg.Data, seg.Addr
			}
		}
	}
	return []byte{0}, sec.Addr
}

func (e *ElfLoader) GetSymbol(symbol string, sectionBytes []byte, sectionStart uint64) (uint64, error) {
	for _, sym := range e.BaseLoader.Symbols {
		if symbol == sym.Name {
			return sym.Start, nil
		}
	}
	return 0, errors.New("Could not find symbol")
}

func (e *ElfLoader) ResolveImport(at uint64) (string, error) {
	//log.Info(e.file.Sections)
	/*
		for _, s := range e.file.Sections {
			log.Info(s.Name)
		}
	*/
	pltSec := e.file.Section(".plt.sec")
	if pltSec == nil {
		return "", errors.New("no plt")
	}
	/*
		dynSym, err := e.file.DynamicSymbols()
		if err != nil {
			return "", err
		}
	*/
	offset := at - pltSec.Addr
	//log.Info("pltsec addr", pltSec.Addr, "at", at)
	if pltSec.Addr < at {
		if offset%8 != 0 {
			return "", errors.New("offset is not modulo 8")
		}
		offset = offset / 8
	} else if pltSec.Addr < at {
		return "", errors.New("negative offset")
	}
	if offset > pltSec.Size {
		//log.Fail("offset:", offset, pltSec.Size)
		return "", errors.New("symbol offset is outside of plt")
	}
	//sym := dynSym[offset]
	//log.Info("sym hehe:", sym)
	return "", nil
}

func (e *ElfLoader) CreateSegments() ([]Segment, error) {
	ret := make([]Segment, 0, len(e.file.Progs))
	for _, prog := range e.file.Progs {
		if prog.Type != elf.PT_LOAD {
			continue
		}
		filesz := prog.Filesz
		stream := prog.Open()
		prot := 0
		if prog.Flags&elf.PF_R != 0 {
			prot |= 1
		}
		if prog.Flags&elf.PF_W != 0 {
			prot |= 2
		}
		if prog.Flags&elf.PF_X != 0 {
			prot |= 4
		}
		s := Segment{
			Offset: prog.Off,
			Addr:   prog.Vaddr,
			Size:   prog.Memsz,
			Prot:   uint(prot),
		}
		data := make([]byte, filesz)
		_, err := stream.Read(data)
		// swallow EOF so we can still load broken binaries
		if err == io.EOF {
			err = nil
		}
		s.Data = data
		ret = append(ret, s)
	}
	return ret, nil
}

func (e *ElfLoader) getSymbols() ([]Symbol, error) {
	syms, err := e.file.Symbols()
	if err != nil {
		return []Symbol{}, err
	}
	symbols := make([]Symbol, 0, len(syms))
	for _, s := range syms {
		symbols = append(symbols, Symbol{
			Name:    s.Name,
			Start:   s.Value,
			End:     s.Value + s.Size,
			Dynamic: false,
		})
	}
	// don't care about missing dyn symtab
	dyn, _ := e.file.DynamicSymbols()
	for _, s := range dyn {
		symbols = append(symbols, Symbol{
			Name:    s.Name,
			Start:   s.Value,
			End:     s.Value + s.Size,
			Dynamic: true,
		})
	}
	return symbols, nil
}

func (e *ElfLoader) DWARF() (*dwarf.Data, error) {
	return e.file.DWARF()
}
