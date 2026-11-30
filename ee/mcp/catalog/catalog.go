// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package catalog derives the MCP tools from the descriptors of the Tanvo
// API: one tool per public unary RPC of the core, named after the method
// in snake_case, its input schema taken from the request message and its
// description from the doc comments.
package catalog

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"

	commonv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/common/v1"
)

// excluded are the packages and procedures the core does not serve to an
// MCP token: the Data API, served by tanvo-analytics with tokens of its
// own, and the RPCs that mint tokens, which the core refuses to service
// tokens.
var excluded = []string{
	"/tanvo.dataapi.v1.",
	"/tanvo.assistant.v1.",
	"/tanvo.access.v1.ServiceTokenService/",
	"/tanvo.analytics.v1.AnalyticsService/CreateDataApiToken",
}

// Tool is an RPC offered as an MCP tool.
type Tool struct {
	// Name is the tool's name: the method's name in snake_case.
	Name string
	// Domain is the API domain of the RPC: the second element of its
	// package ("catalog" for tanvo.catalog.v1).
	Domain string
	// Title is the method's name with spaces ("List plans").
	Title string
	// Description is the method's doc comment, followed by the RPC, its
	// HTTP route and the permission it requires.
	Description string
	// Procedure is the Connect procedure ("/tanvo.catalog.v1.PlanService/ListPlans").
	Procedure string
	// Method is the RPC's descriptor.
	Method protoreflect.MethodDescriptor
	// Permission is the permission the caller's role must hold.
	Permission string
	// ReadOnly marks an RPC without side effects (NO_SIDE_EFFECTS).
	ReadOnly bool
	// Idempotent marks an RPC whose repetition has no further effect.
	Idempotent bool
	// Destructive marks a write that deletes, terminates or voids.
	Destructive bool
	// InputSchema is the JSON Schema of the request message in its JSON
	// mapping, with the proto field names.
	InputSchema map[string]any
}

// Catalog is the set of tools, in the order of their names.
type Catalog struct {
	tools  []*Tool
	byName map[string]*Tool
}

// dataAPI is the package of the Data API.
const dataAPI = "tanvo.dataapi.v1"

// New builds the catalog of the core's services in files.
func New(files *protoregistry.Files) (*Catalog, error) {
	return build(files, func(pkg protoreflect.FullName) bool {
		return strings.HasPrefix(string(pkg), "tanvo.")
	}, excluded)
}

// NewDataAPI builds the catalog of the Data API in files: the reports
// tanvo-analytics serves, called with a Data API token. Their domain is
// "dataapi".
func NewDataAPI(files *protoregistry.Files) (*Catalog, error) {
	return build(files, func(pkg protoreflect.FullName) bool { return pkg == dataAPI }, nil)
}

// build builds the catalog of the packages keep selects, but for the
// procedures with a prefix in exclude.
func build(files *protoregistry.Files, keep func(protoreflect.FullName) bool, exclude []string) (*Catalog, error) {
	c := &Catalog{byName: map[string]*Tool{}}
	var err error
	files.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		if !keep(fd.Package()) {
			return true
		}
		svcs := fd.Services()
		for i := range svcs.Len() {
			methods := svcs.Get(i).Methods()
			for j := range methods.Len() {
				t, ok := tool(methods.Get(j), exclude)
				if !ok {
					continue
				}
				if prev, dup := c.byName[t.Name]; dup {
					err = fmt.Errorf("catalog: tool %s names both %s and %s", t.Name, prev.Procedure, t.Procedure)
					return false
				}
				c.byName[t.Name] = t
				c.tools = append(c.tools, t)
			}
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(c.tools, func(a, b *Tool) int { return strings.Compare(a.Name, b.Name) })
	return c, nil
}

// Tools returns the tools, in the order of their names.
func (c *Catalog) Tools() []*Tool { return c.tools }

// Domains returns the domains of the tools, sorted.
func (c *Catalog) Domains() []string {
	var ds []string
	for _, t := range c.tools {
		ds = append(ds, t.Domain)
	}
	slices.Sort(ds)
	return slices.Compact(ds)
}

// Select returns the catalog of the tools of domains; none selects them
// all.
func (c *Catalog) Select(domains []string) (*Catalog, error) {
	if len(domains) == 0 {
		return c, nil
	}
	known := c.Domains()
	for _, d := range domains {
		if !slices.Contains(known, d) {
			return nil, fmt.Errorf("catalog: unknown domain %q (want one of %s)", d, strings.Join(known, ", "))
		}
	}
	sel := &Catalog{byName: map[string]*Tool{}}
	for _, t := range c.tools {
		if slices.Contains(domains, t.Domain) {
			sel.tools = append(sel.tools, t)
			sel.byName[t.Name] = t
		}
	}
	return sel, nil
}

// Tool returns the tool named name.
func (c *Catalog) Tool(name string) (*Tool, bool) {
	t, ok := c.byName[name]
	return t, ok
}

// procedure returns the Connect procedure of md.
func procedure(md protoreflect.MethodDescriptor) string {
	return "/" + string(md.Parent().FullName()) + "/" + string(md.Name())
}

// tool returns the tool of md, if md is a public unary RPC a member may
// call with a permission and its procedure has no prefix in exclude.
func tool(md protoreflect.MethodDescriptor, exclude []string) (*Tool, bool) {
	if md.IsStreamingClient() || md.IsStreamingServer() {
		return nil, false
	}
	proc := procedure(md)
	for _, p := range exclude {
		if strings.HasPrefix(proc, p) {
			return nil, false
		}
	}
	opts, _ := md.Options().(*descriptorpb.MethodOptions)
	if opts == nil {
		return nil, false
	}
	rule, _ := proto.GetExtension(opts, commonv1.E_Access).(*commonv1.Access)
	if rule.GetPermission() == "" || rule.GetAnonymous() || rule.GetPortal() {
		return nil, false
	}
	route, _ := proto.GetExtension(opts, annotations.E_Http).(*annotations.HttpRule)
	if route == nil {
		return nil, false
	}
	level := opts.GetIdempotencyLevel()
	pkg := md.ParentFile().Package()
	if level != descriptorpb.MethodOptions_NO_SIDE_EFFECTS && pkg == "tanvo.access.v1" {
		// The core refuses the writes of access management to MCP tokens.
		return nil, false
	}
	t := &Tool{
		Name:        snake(string(md.Name())),
		Domain:      strings.Split(string(pkg), ".")[1],
		Procedure:   proc,
		Method:      md,
		Permission:  rule.GetPermission(),
		ReadOnly:    level == descriptorpb.MethodOptions_NO_SIDE_EFFECTS,
		Idempotent:  level != descriptorpb.MethodOptions_IDEMPOTENCY_UNKNOWN,
		InputSchema: Schema(md.Input()),
	}
	t.Title = title(t.Name)
	t.Destructive = !t.ReadOnly && destructive(t.Name)
	t.Description = describe(t, route)
	return t, true
}

// destructiveVerbs start the names of the writes that destroy something.
var destructiveVerbs = []string{"delete_", "destroy_", "terminate_", "void_", "revoke_", "remove_", "discard_", "cancel_"}

func destructive(name string) bool {
	return slices.ContainsFunc(destructiveVerbs, func(v string) bool { return strings.HasPrefix(name, v) })
}

// describe returns the description of t: the method's doc comment, then
// the RPC, its route and its permission.
func describe(t *Tool, route *annotations.HttpRule) string {
	var b strings.Builder
	if doc := comment(t.Method); doc != "" {
		b.WriteString(doc)
		b.WriteString("\n\n")
	}
	fmt.Fprintf(&b, "RPC %s", strings.TrimPrefix(strings.ReplaceAll(t.Procedure, "/", "."), "."))
	if verb, path := httpRoute(route); verb != "" {
		fmt.Fprintf(&b, " (%s %s)", verb, path)
	}
	fmt.Fprintf(&b, ". Requires the %s permission.", t.Permission)
	if !t.ReadOnly {
		b.WriteString(" Changes data.")
	}
	return b.String()
}

func httpRoute(r *annotations.HttpRule) (verb, path string) {
	switch p := r.GetPattern().(type) {
	case *annotations.HttpRule_Get:
		return "GET", p.Get
	case *annotations.HttpRule_Post:
		return "POST", p.Post
	case *annotations.HttpRule_Put:
		return "PUT", p.Put
	case *annotations.HttpRule_Patch:
		return "PATCH", p.Patch
	case *annotations.HttpRule_Delete:
		return "DELETE", p.Delete
	}
	return "", ""
}

// comment returns the leading doc comment of d as text: without its
// comment markers, the lines of each paragraph joined, list items kept on
// their own lines.
func comment(d protoreflect.Descriptor) string {
	loc := d.ParentFile().SourceLocations().ByDescriptor(d)
	var b strings.Builder
	blank := false
	for l := range strings.SplitSeq(strings.TrimSpace(loc.LeadingComments), "\n") {
		l = strings.TrimSpace(l)
		switch {
		case l == "":
			blank = true
			continue
		case b.Len() == 0:
		case blank:
			b.WriteString("\n\n")
		case listItem(l):
			b.WriteString("\n")
		default:
			b.WriteString(" ")
		}
		blank = false
		b.WriteString(l)
	}
	return b.String()
}

// listItem reports whether a comment line starts a list item.
func listItem(l string) bool {
	if strings.HasPrefix(l, "* ") || strings.HasPrefix(l, "- ") || strings.HasPrefix(l, "| ") {
		return true
	}
	n, rest, ok := strings.Cut(l, ". ")
	return ok && rest != "" && n != "" && strings.Trim(n, "0123456789") == ""
}

// snake returns the snake_case form of a CamelCase name: "ListPlans"
// becomes "list_plans", "GetMRR" "get_mrr".
func snake(name string) string {
	rs := []rune(name)
	var b strings.Builder
	for i, r := range rs {
		if unicode.IsUpper(r) {
			if i > 0 && (unicode.IsLower(rs[i-1]) || unicode.IsDigit(rs[i-1]) ||
				(i+1 < len(rs) && unicode.IsLower(rs[i+1]) && unicode.IsUpper(rs[i-1]))) {
				b.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// title returns a snake_case name as words: "list_plans" becomes
// "List plans".
func title(name string) string {
	s := strings.ReplaceAll(name, "_", " ")
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
