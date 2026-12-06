package types

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
)

// DumpTypes renders the type of every binding defined in the given files, as
// signature lines ready to copy into the source: `name : Type`, prefixed with
// the binding's location. Local bindings are indented under their enclosing
// one. A binding with a signature prints as declared.
func (c *Checker) DumpTypes(files map[string]bool) string {
	var entries []BindingType
	for _, bt := range c.Bindings {
		if files[bt.Binding.Name.Pos.File.Path] {
			entries = append(entries, bt)
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i].Binding.Name.Pos, entries[j].Binding.Name.Pos
		if a.File.Path != b.File.Path {
			return a.File.Path < b.File.Path
		}
		return a.Start < b.Start
	})

	// Nesting: a binding is inside another when its span lies within it.
	var sb strings.Builder
	var open []source.SourcePos
	for _, e := range entries {
		span := syntax.NodePos(e.Binding)
		for len(open) > 0 {
			top := open[len(open)-1]
			if top.File == span.File && span.Start >= top.Start && span.Start+span.Length <= top.Start+top.Length {
				break
			}
			open = open[:len(open)-1]
		}
		indent := strings.Repeat("  ", len(open))
		fmt.Fprintf(&sb, "%s %s%s : %s\n", location(e.Binding.Name.Pos), indent, e.Binding.Name.Value, SchemeString(e.Scheme))
		open = append(open, span)
	}
	return sb.String()
}

func location(pos source.SourcePos) string {
	text := pos.File.Text[:pos.Start]
	line := 1 + strings.Count(text, "\n")
	col := pos.Start - strings.LastIndex(text, "\n")
	return fmt.Sprintf("%s:%d:%d:", pos.File.Path, line, col)
}
