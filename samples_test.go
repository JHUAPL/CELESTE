package cel

import (
	"flag"
	"os/exec"
	"strings"
	"testing"

	"github.com/hexops/autogold/v2"
	pf "github.com/pkg/profile"
)

const (
	M01 = "M01_easymem"
	M04 = "M04_pickmem"
	M06 = "M06_udw"

	C01 = "C01_stacksmash2"
	C04 = "C04_memcpy"
	C05 = "C05_impossible_loop"

	D01 = "D01_pickmem_loops"
)

func Sample(name string) string {
	return testsPath + name
}

var profile = flag.String("profile", "", "record a profile")

func TestMain(m *testing.M) {
	flag.Parse()
	if *profile != "" {
		defer pf.Start(pf.ProfilePath(".")).Stop()
	}
	m.Run()
}

/*
	prof := profile.Start()
	cleanup := func() {
		prof.Stop()
	}
*/

func TestM01(t *testing.T) {
	binPath := Sample(M01)
	c := OpenWithGoal(t, binPath, 0x101149, 0x1011a1)
	s, err := c.Explore()
	if err != nil {
		t.Fatal(err)
	}

	out := s.InitialOpaque[0].Inputs[1].Value
	autogold.Expect(uint8(97)).Equal(t, out[0])
}

func TestM04(t *testing.T) {
	binPath := Sample(M04)
	c2 := OpenWithGoal(t, binPath, 0x101195, 0x1012c3)
	s, err := c2.Explore()
	if err != nil {
		t.Fatal(err)
	}
	out := s.InitialOpaque[0].StoreValue().Value
	for i := range []int{0, 2, 10} {
		if out[i] > 8 {
			t.Fatal("oob")
		}
	}
	vals := []byte("0bWdeaZf")
	autogold.Expect(17848).Equal(t, int(vals[out[0]]+vals[out[10]])*int(vals[out[2]]))
}

func TestM06(t *testing.T) {
	binPath := Sample(M06)
	c := OpenWithGoal(t, binPath, 0x101195, 0x101297)
	s, err := c.Explore()
	if err != nil {
		t.Fatal(err)
	}

	//DrawBlockGraph("test-m06", c.Blocks, c.Path)
	//ui.ExecuteCommand(c, "examine")

	out := s.InitialOpaque[0].Inputs[1].Value

	// Correct output: " xC"
	// ... or "<C@" apparently.
	argv := HexBytes(out[:0x5])
	if argv != "0x3c43400000" && argv != "0x40433c0000" {
		t.Fatal("failed m06, wrong answer", argv)
	}
}

/*
func TestC01(t *testing.T) {
	binPath := Sample(C01)
	c := OpenWithGoal(t, binPath, 0x101169, 0x101254)

	s, err := c.Explore()
	if err != nil {
		t.Error(err)
	}

	out := s.InitialOpaque[0].Inputs[1].Value
	autogold.Expect("0x4050415353574f524450415353574f524450415353574f524450415353574f524450415353574f524450415353574f524450415353574f524450415353574f524400000000000000000000000000000000000000000000000000000000000000").Equal(t, util.HexBytes(out))
}
*/

func TestC04(t *testing.T) {
	binPath := Sample(C04)
	c := OpenWithGoal(t, binPath, 0x101195, 0x101327)

	s, err := c.Explore()
	if err != nil {
		t.Fatal(err)
	}

	s.Graph.TemporalDump()
	//DrawBlockGraph("c04", c.Blocks, s.Path)
	out := s.InitialOpaque[0].Inputs[1].Value
	autogold.Expect("0x1050415353574f524450415353574f524400").Equal(t, HexBytes(out[:18]))
}

func TestC05(t *testing.T) {
	binPath := Sample("C05_impossible_loop")
	c := OpenWithGoal(t, binPath, 0x101185, 0x1011c2)

	_, err := c.Explore()
	if err != nil {
		t.Fatal(err)
	}

}

func TestD01(t *testing.T) {
	binPath := Sample(D01)
	c := OpenWithGoal(t, binPath, 0x101195, 0x10138c)

	s, err := c.Explore()
	if err != nil {
		t.Fatal(err)
	}

	out := s.InitialOpaque[0].Inputs[1].Value
	// Silly argv cant contain null bytes
	output, err := exec.Command(binPath, strings.ReplaceAll(string(out), "\x00", "\x01")).Output()
	if err != nil {
		t.Fatal(err)
	}
	autogold.Expect("SOLVED\n").Equal(t, string(output))
}
