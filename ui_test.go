package cel

import (
	"testing"

	//"github.com/hexops/autogold/v2"
	fakeio "github.com/rhysd/go-fakeio"
)

func TestCFGDump(t *testing.T) {
	binPath := Sample(M04)
	c := OpenWithGoal(t, binPath, 0x101195, 0x1012c3)

	fake := fakeio.Stdout()
	defer fake.Restore()
	c.Machine.DumpCFGFrom(c.EntryBlock, 80)
	_, err := fake.String()
	if err != nil {
		t.Fatal(err)
	}
	/*
			autogold.Expect(`BEFORE CONNECTIONS
		----------
		|0x101169 |
		----------
		----------
		|0x1011c7 |
		----------
		----------
		|0x1011b1 |
		----------
		----------
		|0x1011b1 |
		----------
		blockLoc:
		Block 0x101169-0x1011af (IR len 76) :  1
		Block 0x1011c7-0x1011dc (IR len 28) :  4
		Block 0x1011b1-0x1011c2 (IR len 6) :  10
		AFTER CONNECTIONS
		----------
		|0x101169 |-----
		----------  |   |
		----------  |   |
		|0x1011c7 |--   |----
		----------   |    |
		----------   |    |
		|0x1011b1 |   |    |
		----------   |    |
		----------   |    |
		|0x1011b1 |-------
		----------
		`).Equal(t, str)
	*/
}
