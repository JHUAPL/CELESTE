package cel

import (
	"testing"

	"HOSTINGPLATFORM/cel/cel/pcode"

	"github.com/hexops/autogold/v2"
)

func TestPathContains(t *testing.T) {
	binPath := Sample(M04)
	c := OpenWithGoal(t, binPath, 0x101195, 0x1012c3)
	path, err := pcode.GetPath(c.GoalBlock, c.EntryBlock)
	if err != nil {
		t.Fatal(err)
	}

	hb := &HistoryBlock{}
	hb.Add(path[:3])
	autogold.Expect(true).Equal(t, hb.ContainsPortion(path[:4]))
	autogold.Expect(false).Equal(t, hb.ContainsPortion(path[:2]))
	autogold.Expect(true).Equal(t, hb.ContainsPortion(path[:5]))
	autogold.Expect(true).Equal(t, hb.ContainsPortion(path[:3]))

	hb.AddTruncate(path[:2])
	autogold.Expect(true).Equal(t, hb.ContainsPortion(path[:2]))
	autogold.Expect(true).Equal(t, hb.ContainsPortion(path[:3]))
}

func TestPathNoConstraints(t *testing.T) {
	binPath := Sample(M04)
	c := OpenWithGoal(t, binPath, 0x101195, 0x1012c3)
	var path []*pcode.Edge
	s := NewSubContext(c)
	for {
		path, err := s.NextWalk(path)
		if err != nil {
			t.Fatal(err)
		}
		if path[len(path)-1].Source == c.EntryBlock {
			break
		}
	}
}

/*
func TestLoopCounter(t *testing.T) {
	binPath := Sample(M04)
	c := OpenWithGoal(t, binPath, 0x101195, 0x1012c3)

	s, err := c.Explore()
	if err != nil {
		t.Fatal(err)
	}

	out := CountLoops(s.Path)

	autogold.Expect(map[string]int{}).Equal(t, out)

	binPath = Sample(C04)
	c = OpenWithGoal(t, binPath, 0x101195, 0x101318)

	s, err = c.Explore()
	if err != nil {
		t.Fatal(err)
	}

	out = CountLoops(s.Path)
	autogold.Expect(map[string]int{
		"0x101252 up to 0x1012090x101209 up to 0x1012610x101261 up to 0x101252":                                               63,
		"0x1012e3 up to 0x1012df0x1012df up to 0x1012a30x1012a3 up to 0x1012820x101282 up to 0x1012f20x1012f2 up to 0x1012e3": 63,
	}).Equal(t, out)
}

func TestPathDominance(t *testing.T) {
	binPath := Sample(C05)
	c := OpenWithGoal(t, binPath, 0x101185, 0x1011b7)
	doesDominate, _, _ := pcode.FindBlock(c.Blocks, 0x1011a1)
	doesNotDominate, _, _ := pcode.FindBlock(c.Blocks, 0x10119d)
	autogold.Expect(true).Equal(t, c.StructuralDominance(doesDominate, c.GoalBlock))
	autogold.Expect(false).Equal(t, c.StructuralDominance(doesNotDominate, c.GoalBlock))
}

func TestCFGLift(t *testing.T) {
	binPath := Sample(M04)
	c := OpenWithGoal(t, binPath, 0x101169, 0x101253)
	out := GetTestCommandOutput(t, c, "binary blocks")
	autogold.Expect(`Block 0x101169-0x1011af (IR len 76)
Entries:
 0x101169 up to nil 191c21e6
Exits:
 0x1011c7 up to 0x101169 d5a541f7
 0x1011b1 up to 0x101169 d76e063f

Block 0x1011b1-0x1011c2 (IR len 6)
Entries:
 0x1011b1 up to 0x101169 d76e063f
Exits:
 0x10125d up to 0x1011b1 74ea586c

Block 0x1011c7-0x1011dc (IR len 28)
Entries:
 0x1011c7 up to 0x101169 d5a541f7
Exits:
 0x101258 up to 0x1011c7 9cb2270c
 0x1011de up to 0x1011c7 1e3d2cca

Block 0x1011de-0x1011eb (IR len 28)
Entries:
 0x1011de up to 0x1011c7 1e3d2cca
Exits:
 0x101258 up to 0x1011de 24d02284
 0x1011ed up to 0x1011de eada67e5

Block 0x1011ed-0x1011fa (IR len 28)
Entries:
 0x1011ed up to 0x1011de eada67e5
Exits:
 0x101258 up to 0x1011ed 894759b1
 0x1011fc up to 0x1011ed 00d26571

Block 0x1011fc-0x10124a (IR len 99)
Entries:
 0x1011fc up to 0x1011ed 00d26571
Exits:
 0x101258 up to 0x1011fc 29dd7bd6
 0x10124c up to 0x1011fc 3e7be9e2

Block 0x10124c-0x101253 (IR len 4)
Entries:
 0x10124c up to 0x1011fc 3e7be9e2
Exits:
 0x101258 up to 0x10124c c96d7277

Block 0x101258-0x101258 (IR len 1)
Entries:
 0x101258 up to 0x1011c7 9cb2270c
 0x101258 up to 0x1011de 24d02284
 0x101258 up to 0x1011ed 894759b1
 0x101258 up to 0x1011fc 29dd7bd6
 0x101258 up to 0x10124c c96d7277
Exits:
 0x10125d up to 0x101258 650db3c1

Block 0x10125d-0x10126a (IR len 15)
Entries:
 0x10125d up to 0x101258 650db3c1
 0x10125d up to 0x1011b1 74ea586c
Exits:
 0x101271 up to 0x10125d a4999fdf
 0x10126c up to 0x10125d 8dd1b6b3

Block 0x10126c-0x10126c (IR len 3)
Entries:
 0x10126c up to 0x10125d 8dd1b6b3
Exits:
 0x101271 up to 0x10126c a15440c2

Block 0x101271-0x101272 (IR len 6)
Entries:
 0x101271 up to 0x10125d a4999fdf
 0x101271 up to 0x10126c a15440c2
Exits:

`).Equal(t, out)
	err := pcode.CheckBlockSanity(c.Blocks)
	if err != nil {
		t.Fatal(err)
	}
}
*/
