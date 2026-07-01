package loader

import (
	"fmt"
)

type Symbol struct {
	Name       string
	Start, End uint64
	Dynamic    bool
}

func (s Symbol) String() string {
	return fmt.Sprintf("%s (0x%x-0x%x) (dynamic: %t)", s.Name, s.Start, s.End, s.Dynamic)

}

func (s Symbol) Contains(addr uint64) bool {
	return s.Start <= addr && s.End >= addr
}
