package cel

import (
	"fmt"
)

type LinearType struct {
	Symbol string

	Parent      *LinearType
	Next        []*LinearType
	Repeateable bool
}

func duplicateLt(srcLt *LinearType) *LinearType {
	dstLt := &LinearType{Symbol: "start"}

	walker := dstLt
	for srcLt.Next != nil {
		walker.Next = append(walker.Next, &LinearType{Symbol: srcLt.Next[0].Symbol})
		srcLt = srcLt.Next[0]
		walker = walker.Next[0]
	}
	return dstLt
}

func GenAbberant(validLt *LinearType, abberantLt *LinearType, symbols map[string]bool, done chan bool, LtChan chan *LinearType) {
	//fmt.Printf("CURRENT LT: ")
	PPrintLT(abberantLt)
	//fmt.Println("CURRENT STATE: ", validLt.Symbol)

	savedLt := &LinearType{}
	savedLt = duplicateLt(abberantLt)

	// walk to end of abberantLt
	currentNode := abberantLt
	for currentNode.Next != nil {
		currentNode = currentNode.Next[0]
	}

	currentNode.Next = append(currentNode.Next, &LinearType{Symbol: ""})

	select {
	case <-done:
	default:
	}

	// get all invalid next states
	for s := range symbols {
		isSymbolValid := false
		for _, l := range validLt.Next {
			if (validLt.Symbol == s && validLt.Repeateable == true) || l.Symbol == s {
				isSymbolValid = true
				break
			}
		}
		if !isSymbolValid {
			currentNode.Next[0].Symbol = s
			//fmt.Println("*** Sending abberant to channel *** ")
			tmp := duplicateLt(abberantLt)
			LtChan <- tmp
		}
	}

	for _, l := range validLt.Next {
		// if branching path need to revert old state
		if len(validLt.Next) > 1 {
			//fmt.Println("Reversion time!!!!")
			abberantLt = duplicateLt(savedLt)
			currentNode = abberantLt
			for currentNode.Next != nil {
				currentNode = currentNode.Next[0]
			}
			currentNode.Next = append(currentNode.Next, &LinearType{Symbol: l.Symbol})
			GenAbberant(l, abberantLt, symbols, done, LtChan)
		} else {
			currentNode.Next[0].Symbol = l.Symbol
			GenAbberant(l, abberantLt, symbols, done, LtChan)
		}
	}
}

func ProduceAbberantLT(validLT *LinearType, done chan bool, LtChan chan *LinearType) {
	symbols := make(map[string]bool)
	symbols = GetLTSymbols(validLT, symbols)

	fmt.Println("All symbols: ", symbols)

	abberantLt := &LinearType{Symbol: "start"}

	go GenAbberant(validLT, abberantLt, symbols, done, LtChan)

	a := <-LtChan
	for a != nil {
		PPrintLT(a)
		a = <-LtChan
	}
}

func GetLTSymbols(lt *LinearType, symbols map[string]bool) map[string]bool {
	if lt.Symbol != "start" {
		symbols[lt.Symbol] = true
	}
	for _, l := range lt.Next {
		return GetLTSymbols(l, symbols)
	}
	return symbols
}

func PPrintLT(lt *LinearType) {
	if lt.Next != nil {
		fmt.Printf("%s -> ", lt.Symbol)
	} else {
		fmt.Printf("%s", lt.Symbol)
		fmt.Println()
	}
	for _, l := range lt.Next {
		PPrintLT(l)
	}
}

// see where result of one symbol taints others
//
//	used for finding malloc r/w
func TaintPropogation() {

}
