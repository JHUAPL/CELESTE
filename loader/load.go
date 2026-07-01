package loader

import (
	"io"
	"os"
	"strings"

	"github.com/pkg/errors"

	"HOSTINGPLATFORM/cel/cel/log"
)

var UnknownMagic = errors.New("Could not identify file magic.")

const (
	UNSPECIFIED = ""
)

const (
	FORMAT_ELF  = "elf"
	FORMAT_BLOB = "blob"
)

const (
	DEFAULT_BASE = 0x10000
)

func Load(data io.ReaderAt, name string, format string, arch string) (Loader, error) {
	var err error
	format = strings.ToLower(format)

	if format == FORMAT_ELF || (format == UNSPECIFIED && MatchElf(data)) {
		return NewElfLoader(name, data)
	} else if format == FORMAT_BLOB {
		return NewBlobLoader(data, name, "linux", arch, 0, 0)
	}

	log.Fatal("could not load, please specify your desired file type and architecture manually")
	return nil, err
}

func LoadFile(path string, format string, arch string) (Loader, error) {
	f, err := os.Open(path)
	if err != nil {
		return &BlobLoader{}, err
	}
	return Load(f, path, format, arch)
}
