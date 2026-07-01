package loader

import (
	"fmt"
	"io"
)

type BlobLoader struct {
	BaseLoader
	Data []byte
}

func (b *BlobLoader) String() string {
	return fmt.Sprintln(b.BaseLoader, b.Data)
}

func NewBlobLoader(data io.ReaderAt, name, os, arch string, base, entry uint) (*BlobLoader, error) {
	blob := &BlobLoader{
		BaseLoader: BaseLoader{
			Arch:  arch,
			OS:    os,
			Entry: uint64(entry),
			Name:  name,
			Base:  uint64(base),
			Type:  EXEC,
		},
	}

	b := make([]byte, 0, 512)
	for {
		n, err := data.ReadAt(b[len(b):cap(b)], 0)
		b = b[:len(b)+n]
		if err != nil {
			if err == io.EOF {
				err = nil
			}
			blob.Data = b
			blob.Segments = blob.GetSegments()
			return blob, err
		}

		if len(b) == cap(b) {
			// Add more capacity (let append pick how much).
			b = append(b, 0)[:len(b)]
		}
	}
}

func (l *BlobLoader) GetSegments() []Segment {
	ret := []Segment{{
		Data: l.Data,
		Addr: l.Base,
		Size: uint64(len(l.Data)),
		Prot: 7, // rwx
	}}
	return ret
}
