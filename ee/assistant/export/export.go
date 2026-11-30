// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package export turns the full result of an RPC into CSV: it calls the
// RPC again with the arguments the assistant used, follows its pages, and
// writes one row per element of the response's list (or one row for a
// response without a list), nested fields as dotted columns.
package export

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"buf.build/go/protovalidate"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// MaxRows bounds the rows of an export.
const MaxRows = 100_000

// maxPages bounds the calls of an export.
const maxPages = 2_000

// Caller calls the RPC of an export with JSON arguments.
type Caller func(ctx context.Context, args []byte) ([]byte, error)

// Result is an export.
type Result struct {
	// CSV is the file.
	CSV []byte
	// Rows is the number of rows, without the header.
	Rows int
	// Truncated reports rows left out past [MaxRows].
	Truncated bool
}

// CSV exports the result of md called with args by call.
func CSV(ctx context.Context, md protoreflect.MethodDescriptor, args json.RawMessage, call Caller) (Result, error) {
	req := map[string]any{}
	if len(bytes.TrimSpace(args)) > 0 {
		if err := json.Unmarshal(args, &req); err != nil {
			return Result{}, fmt.Errorf("export: arguments: %w", err)
		}
	}
	in, out := md.Input().Fields(), md.Output().Fields()
	paged := in.ByName("page_token") != nil && out.ByName("next_page_token") != nil
	if size := in.ByName("page_size"); paged && size != nil {
		if rules, err := protovalidate.ResolveFieldRules(size); err == nil && rules.GetInt32().GetLte() > 0 {
			lte := rules.GetInt32().GetLte()
			req["page_size"] = lte
		}
	}
	var rows []*object
	truncated := false
	for page := 0; ; page++ {
		body, err := json.Marshal(req)
		if err != nil {
			return Result{}, fmt.Errorf("export: %w", err)
		}
		res, err := call(ctx, body)
		if err != nil {
			return Result{}, err
		}
		v, err := parse(res)
		if err != nil {
			return Result{}, fmt.Errorf("export: response: %w", err)
		}
		top, ok := v.(*object)
		if !ok {
			return Result{}, errors.New("export: the response is not an object")
		}
		next, _ := top.vals["next_page_token"].(string)
		for _, r := range records(top) {
			if len(rows) == MaxRows {
				truncated = true
				break
			}
			rows = append(rows, r)
		}
		if !paged || next == "" || truncated {
			break
		}
		if page+1 == maxPages {
			truncated = true
			break
		}
		req["page_token"] = next
	}
	return write(rows, truncated)
}

// records returns the rows of a response: the elements of its first list
// of objects, or the response itself.
func records(top *object) []*object {
	for _, k := range top.keys {
		list, ok := top.vals[k].([]any)
		if !ok || len(list) == 0 {
			continue
		}
		if _, ok := list[0].(*object); !ok {
			continue
		}
		var out []*object
		for _, e := range list {
			if o, ok := e.(*object); ok {
				out = append(out, o)
			}
		}
		return out
	}
	for _, k := range top.keys {
		if _, ok := top.vals[k].([]any); ok {
			// An empty list: the response has no rows.
			return nil
		}
	}
	row := &object{vals: map[string]any{}}
	for _, k := range top.keys {
		if k != "next_page_token" {
			row.keys = append(row.keys, k)
			row.vals[k] = top.vals[k]
		}
	}
	return []*object{row}
}

func write(rows []*object, truncated bool) (Result, error) {
	var columns []string
	seen := map[string]bool{}
	flat := make([]map[string]string, len(rows))
	for i, r := range rows {
		cells := map[string]string{}
		var order []string
		flatten(r, "", cells, &order)
		for _, c := range order {
			if !seen[c] {
				seen[c] = true
				columns = append(columns, c)
			}
		}
		flat[i] = cells
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if len(columns) > 0 {
		_ = w.Write(columns)
	}
	line := make([]string, len(columns))
	for _, cells := range flat {
		for j, c := range columns {
			line[j] = safe(cells[c])
		}
		_ = w.Write(line)
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return Result{}, fmt.Errorf("export: %w", err)
	}
	return Result{CSV: buf.Bytes(), Rows: len(rows), Truncated: truncated}, nil
}

// flatten writes the cells of o under prefix, recording the order of the
// columns.
func flatten(o *object, prefix string, cells map[string]string, order *[]string) {
	for _, k := range o.keys {
		col := prefix + k
		switch v := o.vals[k].(type) {
		case *object:
			flatten(v, col+".", cells, order)
		default:
			cells[col] = cell(v)
			*order = append(*order, col)
		}
	}
}

// cell returns the text of a value: lists of scalars joined with "; ",
// other lists as JSON.
func cell(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	case json.Number:
		return v.String()
	case bool:
		if v {
			return "true"
		}
		return "false"
	case []any:
		parts := make([]string, 0, len(v))
		for _, e := range v {
			switch e.(type) {
			case *object, []any:
				b, _ := json.Marshal(plain(v))
				return string(b)
			}
			parts = append(parts, cell(e))
		}
		return strings.Join(parts, "; ")
	}
	return fmt.Sprint(v)
}

// safe keeps a spreadsheet from reading a cell as a formula: a cell that
// starts with =, +, @ or a control character, or with - not followed by a
// digit, is prefixed with an apostrophe. Negative amounts stay numbers.
func safe(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '@', '\t', '\r':
		return "'" + s
	case '-':
		if len(s) == 1 || s[1] < '0' || s[1] > '9' {
			return "'" + s
		}
	}
	return s
}

// object is a JSON object that keeps the order of its members.
type object struct {
	keys []string
	vals map[string]any
}

// plain returns v with its objects as maps, for encoding.
func plain(v any) any {
	switch v := v.(type) {
	case *object:
		m := make(map[string]any, len(v.keys))
		for k, e := range maps.All(v.vals) {
			m[k] = plain(e)
		}
		return m
	case []any:
		out := slices.Clone(v)
		for i, e := range out {
			out[i] = plain(e)
		}
		return out
	}
	return v
}

// parse decodes JSON, objects as *object and numbers as json.Number.
func parse(b []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	v, err := value(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("trailing data")
	}
	return v, nil
}

func value(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			o := &object{vals: map[string]any{}}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				k, _ := kt.(string)
				v, err := value(dec)
				if err != nil {
					return nil, err
				}
				if _, dup := o.vals[k]; !dup {
					o.keys = append(o.keys, k)
				}
				o.vals[k] = v
			}
			_, err := dec.Token()
			return o, err
		case '[':
			list := []any{}
			for dec.More() {
				v, err := value(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, v)
			}
			_, err := dec.Token()
			return list, err
		}
		return nil, fmt.Errorf("unexpected %v", t)
	default:
		return t, nil
	}
}
