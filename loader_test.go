package cel

import (
	"bytes"
	"fmt"
	"os"
	"testing"

	"HOSTINGPLATFORM/cel/cel/loader"

	"github.com/hexops/autogold/v2"
)

func TestRaw(t *testing.T) {
	someRets := []byte("\xca\xfe")
	got, err := loader.Load(bytes.NewReader(someRets), "test", loader.FORMAT_BLOB, "x86-64")
	if err != nil {
		t.Error(err)
	}

	autogold.Expect(&loader.BlobLoader{
		BaseLoader: loader.BaseLoader{
			Arch: "x86-64",
			OS:   "linux",
			Type: 1,
			Name: "test",
			Segments: []loader.Segment{{
				Size: 2,
				Prot: 7,
				Data: []uint8{
					202,
					254,
				},
			}},
		},
		Data: []uint8{
			202,
			254,
		},
	}).Equal(t, got)

}

func TestElf(t *testing.T) {
	f, err := os.Open(Sample(M04))
	if err != nil {
		t.Fatal(err)
	}
	got, err := loader.Load(f, "test", loader.FORMAT_ELF, "x86-64")
	autogold.Expect(`[Segment at offset 0x0, addr 0x0, of size 0x680 Segment at offset 0x1000, addr 0x1000, of size 0x2e6 Segment at offset 0x2000, addr 0x2000, of size 0xac Segment at offset 0x2dd8, addr 0x3dd8, of size 0x298]
`).Equal(t, fmt.Sprintln(got.Info().Segments))
}
