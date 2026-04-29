package main

import (
	"fmt"
	"unicode/utf8"
)

func main() {
	s := "Hello, 世界"
	for index, runeValue := range s {
		fmt.Printf("Rune: %c, Byte Position: %d, Rune Length: %d\n", runeValue, index, utf8.RuneLen(runeValue))
	}
}
