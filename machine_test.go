package cel

import (
	"fmt"
	"testing"

	"github.com/hexops/autogold/v2"
)

func TestELFMachine(t *testing.T) {
	binPath := Sample(M04)
	elf, err := LoadBinary(binPath)
	if err != nil {
		t.Error(err)
		return
	}
	m, err := NewMachine(elf)
	if err != nil {
		t.Error(err)
		return
	}
	autogold.Expect(`[Page from 0x100000 to 0x100fff (len 0x1000) (./tests/M04_pickmem) Page from 0x101000 to 0x101fff (len 0x1000) (./tests/M04_pickmem) Page from 0x102000 to 0x102fff (len 0x1000) (./tests/M04_pickmem) Page from 0x103000 to 0x103fff (len 0x1000) (./tests/M04_pickmem) Page from 0x555555500000 to 0x55555551ffff (len 0x20000) (stack)]
`).Equal(t, fmt.Sprintln(m.Pages))
}

func TestEmulationRunDynamicLoader(t *testing.T) {

}
