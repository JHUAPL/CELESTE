package pcode

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path"
	"strconv"

	"HOSTINGPLATFORM/cel/cel/log"
	"HOSTINGPLATFORM/cel/cel/sleigh"
)

//go:embed sla.zip
var slaZip []byte

type SlaInfo struct {
	XMLName          xml.Name     `xml:"sleigh"`
	Regs             []*SleighReg `xml:"symbol_table>varnode_sym"`
	Sp               SleighReg
	DefaultPrototype []*SleighReg
	SyscallPrototype []*SleighReg
}

type SleighReg struct {
	XMLName xml.Name `xml:"varnode_sym"`
	Name    string   `xml:"name,attr"`
	Offset  uint
	Size    uint `xml:"size,attr"`

	OffsetString string `xml:"offset,attr"`
}

type CspecXml struct {
	XMLName          xml.Name     `xml:"compiler_spec"`
	Sp               StackPointer `xml:"stackpointer"`
	DefaultPrototype []*Pentry    `xml:"default_proto>prototype>input>pentry"`
	Protoypes        []*Prototype `xml:"prototype"`
}

type Prototype struct {
	Name     string    `xml:"name,attr"`
	Pentries []*Pentry `xml:"input>pentry"`
}

type StackPointer struct {
	XMLName  xml.Name `xml:"stackpointer"`
	Register string   `xml:"register,attr"`
}

type Pentry struct {
	XMLName  xml.Name   `xml:"pentry"`
	MetaType string     `xml:"metatype,attr"`
	Register PentryReg  `xml:"register"`
	Addr     PentryAddr `xml:"addr"`
}

type PentryReg struct {
	XMLName xml.Name `xml:"register"`
	Name    string   `xml:"name,attr"`
}

type PentryAddr struct {
	XMLName xml.Name `xml:"addr"`
	Space   string   `xml:"space,attr"`
}

func (sla *SlaInfo) GetRegOffset(name string) uint {
	for _, s := range sla.Regs {
		if s.Name == name {
			return s.Offset
		}
	}
	log.Fatal("Could not find register in .sla spec: ", name)
	return 0
}

func (sla *SlaInfo) FindRegByName(name string) (*SleighReg, error) {
	var reg *SleighReg
	for _, s := range sla.Regs {
		// save stack pointer
		if s.Name == name {
			return s, nil
		}
	}
	return reg, errors.New("Could not find register in .sla spec " + name)
}

func ReadSpecs(architecture, cspec string) SlaInfo {
	var sla SlaInfo
	var spec CspecXml

	// Read cspec to get stack pointer register
	cspecData, err := GetSpecFileMem(cspec + ".cspec")
	if err != nil {
		log.Fatal(err)
	}

	err = xml.Unmarshal(cspecData, &spec)
	if err != nil {
		log.Fatal("Unable to parse file: ", cspec+".cspec", err)
	}

	slaData, err := GetSpecFileMem(architecture + ".sla.xml")
	if err != nil {
		log.Fatal(err)
	}

	err = xml.Unmarshal(slaData, &sla)
	if err != nil {
		log.Fatal("Unable to parse file: ", architecture+".sla", err)
	}

	for _, s := range sla.Regs {
		offset, err := strconv.ParseUint(s.OffsetString[2:], 16, 64)
		if err != nil {
			log.Fatal("Error parsing XML: ", cspec)
		}
		s.Offset = uint(offset)

		// save stack pointer
		if s.Name == spec.Sp.Register {
			sla.Sp = *s
		}
	}

	syscallPrototype := spec.Protoypes[0]
	// get syscall calling convention
	for _, p := range spec.Protoypes {
		if p.Name == "syscall" {
			syscallPrototype = p
		}
	}

	// get syscall calling convention
	for _, p := range syscallPrototype.Pentries {
		if p.Register.Name != "" && p.MetaType != "float" {
			reg, err := sla.FindRegByName(p.Register.Name)
			if err != nil {
				log.Fatal(err)
			}

			sla.SyscallPrototype = append(sla.SyscallPrototype, reg)
		}
		if p.Addr.Space == "stack" {
			sla.SyscallPrototype = append(sla.SyscallPrototype, &sla.Sp)
		}
	}

	// get default calling convention info
	for _, p := range spec.DefaultPrototype {
		if p.Register.Name != "" && p.MetaType != "float" {
			reg, err := sla.FindRegByName(p.Register.Name)
			if err != nil {
				log.Fatal(err)
			}

			sla.DefaultPrototype = append(sla.DefaultPrototype, reg)
		}
		if p.Addr.Space == "stack" {
			sla.DefaultPrototype = append(sla.DefaultPrototype, &sla.Sp)
		}
	}

	return sla
}

// Unzip SLA files in memory and write to temp file. We have to
// write to a file since the "API" for Ghidra is to include the
// file path in a XML tag. That's their way of maintaining a
// "stable" API across breaking changes like compressing sla files.
func GetSpecFile(fileName string) (string, error) {
	zipReader, err := zip.NewReader(bytes.NewReader(slaZip), int64(len(slaZip)))
	if err != nil {
		log.Fatal(err)
	}

	// Read all the files from zip archive
	for _, zipFile := range zipReader.File {
		baseZipName := path.Base(zipFile.Name)
		//log.Info("Retrieving from file archive:", baseZipName, "comparing to", fileName)
		if fileName == baseZipName {
			f, err := zipFile.Open()
			if err != nil {
				return "", err
			}
			defer f.Close()

			tn := os.TempDir() + "/" + "celeste-" + baseZipName
			tf, err := os.Create(tn)
			if err != nil {
				log.Fatal(err)
			}

			if _, err := io.Copy(tf, f); err != nil {
				log.Fatal(err)
			}

			return tn, err
		}
	}
	return "", errors.New("gsf: could not find file in SLA archive: " + fileName)
}

func GetSpecFileMem(fileName string) ([]byte, error) {
	zipReader, err := zip.NewReader(bytes.NewReader(slaZip), int64(len(slaZip)))
	if err != nil {
		log.Fatal(err)
	}

	// Read all the files from zip archive
	for _, zipFile := range zipReader.File {
		baseZipName := path.Base(zipFile.Name)
		if fileName == baseZipName {
			f, err := zipFile.Open()
			if err != nil {
				return []byte{}, err
			}
			defer f.Close()
			return io.ReadAll(f)
		}
	}
	return []byte{}, errors.New("gsfm: could not find file in SLA archive: " + fileName)
}

func NewSleighContextFindFiles(slaName, pSpecName string) (*sleigh.SleighContext, error) {
	slaFile, err := GetSpecFile(slaName)
	if err != nil {
		return nil, err
	}
	pSpecFile, err := GetSpecFile(pSpecName)
	if err != nil {
		return nil, err
	}
	return sleigh.NewSleighContext(slaFile, pSpecFile, "")
}
