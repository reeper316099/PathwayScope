// Command p1check is a tiny command-line check of the Phase 1 logic: it reads a pasted gene list on standard input and prints
// the cleaned list, the warnings and the detected identifier types as JSON. It exists to show what the logic costs as a
// self-contained program (size, start-up time); the real app will use these packages through the Wails shell in Phase 4.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/reeper316099/PathwayScope/go/internal/genelist"
	"github.com/reeper316099/PathwayScope/go/internal/stats"
)

// main parses standard input as a gene list and prints the result.
func main() {
	data, err := io.ReadAll(io.LimitReader(os.Stdin, genelist.MaxInputChars*4))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	r := genelist.Parse(string(data), genelist.MaxIdentifiers)
	types := map[string]int{}
	for _, t := range r.DetectedTypes {
		types[t.Type] = t.Count
	}
	out := map[string]any{"identifiers": r.Identifiers, "duplicatesRemoved": r.DuplicatesRemoved, "warnings": r.Warnings, "types": types, "fdrLabel": stats.FDRLabel}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
}
