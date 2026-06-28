package govrs

/*
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import "encoding/json"

// errorMessage returns a human-readable message for a vrs error code.
func errorMessage(code int) string {
	return goStringFree(C.govrs_error_message(C.int(code)))
}

// goStringFree converts a bridge-owned C string to a Go string and frees it.
func goStringFree(c *C.char) string {
	if c == nil {
		return ""
	}
	s := C.GoString(c)
	C.govrs_free_string(c)
	return s
}

// jsonStringMap parses a JSON object of string->string.
func jsonStringMap(raw string) map[string]string {
	m := map[string]string{}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &m)
	}
	return m
}

// parseDataLayout flattens a DataLayout asJson document into a field name->value
// map. The asJson document has the shape {"data_layout": [ {name, type, value},
// ... ]}; if that shape isn't present the raw object is returned as-is.
func parseDataLayout(raw string) map[string]any {
	if raw == "" {
		return nil
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &top); err != nil {
		return nil
	}
	dl, ok := top["data_layout"]
	if !ok {
		var m map[string]any
		_ = json.Unmarshal([]byte(raw), &m)
		return m
	}
	var fields []map[string]any
	if err := json.Unmarshal(dl, &fields); err != nil {
		return nil
	}
	out := make(map[string]any, len(fields))
	for _, f := range fields {
		name, _ := f["name"].(string)
		if name == "" {
			continue
		}
		if v, ok := f["value"]; ok {
			out[name] = v
		} else {
			out[name] = nil
		}
	}
	return out
}
