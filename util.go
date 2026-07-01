package cel

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"HOSTINGPLATFORM/cel/cel/loader"
	"HOSTINGPLATFORM/cel/cel/pcode"

	"github.com/dominikbraun/graph"
	"github.com/dominikbraun/graph/draw"
	"github.com/google/uuid"
)

func Assert(b bool, err string) {
	if !b {
		panic(err)
	}
}

func PrettyPrintLE(val []byte) string {
	byteString := ""
	leading := true
	// log.Info("vals:", val)
	for i := len(val) - 1; i >= 0; i-- {
		if leading && int(val[i]) == 0 {
			continue
		} else if leading {
			leading = false
			byteString += "0x"
		}
		byteString += string(fmt.Sprintf("%x", val[i]))
	}
	if byteString == "" {
		return "0x00"
	}
	return byteString
}

func Hex(addr uint) string {
	return fmt.Sprintf("0x%x", addr)
}

func LoadBinary(binPath string) (loader.Loader, error) {
	b, err := os.Open(binPath)
	if err != nil {
		return nil, err
	}
	// XXX file leak but intentional
	// defer b.Close()
	return loader.Load(b, binPath, "", "")
}

func Open(binPath string) (*Context, error) {
	elf, err := LoadBinary(binPath)
	if err != nil {
		return nil, err
	}
	m, err := NewMachine(elf)
	if err != nil {
		return nil, err
	}
	return NewContext(m), nil
}

func GetUUID() string {
	return uuid.New().String()
}

// Big endian!
func HexBytes(data []byte) string {
	var out strings.Builder
	out.WriteString("0x")
	for _, b := range data {
		out.WriteString(fmt.Sprintf("%02x", b))
	}
	return out.String()
}

var hexTable = []uint8{'0', '1', '2', '3', '4', '5', '6', '7', '8', '9', 'a', 'b', 'c', 'd', 'e', 'f'}

func HexBytesLE(value []byte) string {
	if len(value) == 0 {
		return string(value)
	}
	// XXX Little endian
	label := make([]uint8, (len(value)*2)+2)
	label[0] = '0'
	label[1] = 'x'
	i := len(label) - 1
	for _, b := range value {
		label[i] = hexTable[b&0xf]
		i--
		label[i] = hexTable[(b>>4)&0xf]
		i--
	}
	return string(label)
}

// dot -Tsvg -O name.gv
func DrawBlockGraph(outputName string, blocks []*pcode.Block, path []*pcode.Edge) error {
	g := graph.New(graph.StringHash, graph.Directed())

	for _, b := range blocks {
		err := g.AddVertex(Hex(b.Start))
		if err != nil {
			return err
		}
	}
	for _, b := range blocks {
		for _, e := range b.Exits {
			err := g.AddEdge(Hex(b.Start), Hex(e.Destination.Start))
			if err != nil {
				return err
			}
		}
	}
	for _, p := range path {
		//count := .Attributes
		e, err := g.Edge(Hex(p.Source.Start), Hex(p.Destination.Start))
		if err != nil {
			return err
		}
		count := 1
		if c, ok := e.Properties.Attributes["label"]; ok {
			count, err = strconv.Atoi(c)
			if err != nil {
				return err
			}
			count++
		}
		err = g.UpdateEdge(Hex(p.Source.Start), Hex(p.Destination.Start), graph.EdgeAttribute("label", strconv.Itoa(count)))
		err = g.UpdateEdge(Hex(p.Source.Start), Hex(p.Destination.Start), graph.EdgeAttribute("color", "red"))
		if err != nil {
			return err
		}
	}

	file, err := os.Create(outputName + ".gv")
	if err != nil {
		return err
	}
	return draw.DOT(g, file)
}

// dot -Tsvg -O name.gv
func DrawADG(outputName string, a *ADG) error {
	g := graph.New(graph.StringHash, graph.Directed())
	a.RunGraph(func(n *ADG) *ADG {
		if n.Op == OP_GLUE {
			return nil
		}
		err := g.AddVertex(n.GraphNode())
		if err != nil && err.Error() != "vertex already exists" {
			fmt.Println("vertex drawing error:", err)
		}
		return nil
	})
	a.RunGraph(func(n *ADG) *ADG {
		if n.Op == OP_GLUE {
			return nil
		}
		for _, i := range n.Inputs {
			err := g.AddEdge(n.GraphNode(), i.GraphNode())
			if err != nil && err.Error() != "edge already exists" {
				fmt.Println("edge drawing error:", err)
			}
		}
		return nil
	})
	var b bytes.Buffer
	draw.DOT(g, &b)
	gv := b.String()

	file, err := os.Create(outputName + ".gv")
	if err != nil {
		return err
	}
	_, err = file.WriteString(gv)
	if err != nil {
		return err
	}

	cmd := exec.Command("dot", "-Tsvg", "-O", outputName+".gv")
	return cmd.Run()
}
