package format

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/Castux/thunky/v2/internal/source"
)

var posType = reflect.TypeOf(source.SourcePos{})

// dump renders a syntax tree without its positions, for comparing two parses.
// The one back-pointer of the tree, Ctor.Type, is skipped.
func dump(node any) string {
	var sb strings.Builder
	dumpValue(&sb, reflect.ValueOf(node), 0)
	return sb.String()
}

func dumpValue(sb *strings.Builder, v reflect.Value, depth int) {
	if depth > 200 {
		sb.WriteString("…")
		return
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			sb.WriteString("nil")
			return
		}
		dumpValue(sb, v.Elem(), depth+1)
	case reflect.Struct:
		if v.Type() == posType {
			return
		}
		sb.WriteString(v.Type().Name() + "{")
		for i := 0; i < v.NumField(); i++ {
			f := v.Type().Field(i)
			if f.Type == posType || (v.Type().Name() == "Ctor" && f.Name == "Type") {
				continue
			}
			sb.WriteString(f.Name + ":")
			dumpValue(sb, v.Field(i), depth+1)
			sb.WriteString(" ")
		}
		sb.WriteString("}")
	case reflect.Slice:
		sb.WriteString("[")
		for i := 0; i < v.Len(); i++ {
			dumpValue(sb, v.Index(i), depth+1)
			sb.WriteString(" ")
		}
		sb.WriteString("]")
	default:
		fmt.Fprintf(sb, "%v", v.Interface())
	}
}
