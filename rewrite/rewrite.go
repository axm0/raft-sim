// Package rewrite turns ordinary Go source into source that runs on detrt.
//
// It replaces goroutine starts, channels, selects, map iteration, and the
// packages that read the clock, lock, or draw random numbers. Everything else
// is left as it was. Because the channel type itself changes, a channel
// operation the rewriter missed does not compile.
package rewrite

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strconv"

	"golang.org/x/tools/go/ast/astutil"
	"golang.org/x/tools/go/packages"
)

const runtimePath = "raftsim/detrt"

// imports maps standard packages to their deterministic replacements.
var imports = map[string]string{
	"sync":         runtimePath + "/sync",
	"sync/atomic":  runtimePath + "/atomic",
	"time":         runtimePath + "/time",
	"context":      runtimePath + "/context",
	"math/rand":    runtimePath + "/rand",
	"math/rand/v2": "",
	"crypto/rand":  runtimePath + "/crand",
	"os/signal":    "",
	"runtime":      "runtime",
}

// Options select what Dir does.
type Options struct {
	// Harness makes locks atomic sections; see package detrt/hsync.
	Harness bool
	// GoOnly rewrites only goroutine starts, to nrt.Go, which recovers panics,
	// and locks, to nrt/sync. The baseline uses it; scheduling and time are left
	// to the Go runtime.
	GoOnly string
	// Tags are the build tags used to select files.
	Tags string
}

// Dir rewrites the package in dir in place.
func Dir(dir string, opt Options) error {
	fset := token.NewFileSet()
	pkgs, err := packages.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps,
		Dir:        dir,
		Fset:       fset,
		BuildFlags: []string{"-tags=" + opt.Tags},
		ParseFile: func(fset *token.FileSet, name string, src []byte) (*ast.File, error) {
			return parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
		},
	}, ".")
	if err != nil {
		return err
	}
	pkg := pkgs[0]
	if len(pkg.Errors) > 0 {
		return fmt.Errorf("load %s: %v", dir, pkg.Errors[0])
	}
	kept := map[string]bool{}
	for i, f := range pkg.Syntax {
		name := pkg.CompiledGoFiles[i]
		kept[name] = true
		r := &rewriter{info: pkg.TypesInfo, fset: fset, opt: opt, comm: map[ast.Node]bool{}}
		if err := r.file(f); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		var out bytes.Buffer
		fmt.Fprintf(&out, "// Rewritten by raftsim from a source file under its own licence. Do not distribute.\n\n")
		if err := format.Node(&out, fset, f); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := os.WriteFile(name, out.Bytes(), 0o644); err != nil {
			return err
		}
	}
	// Files the build tags left out must not come back.
	all, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	for _, name := range all {
		if !kept[name] {
			if err := os.Remove(name); err != nil {
				return err
			}
		}
	}
	return nil
}

type rewriter struct {
	info *types.Info
	fset *token.FileSet
	opt  Options
	comm map[ast.Node]bool // operations that belong to a select arm
	n    int
	err  error
	used bool
}

func (r *rewriter) fail(n ast.Node, msg string) {
	if r.err == nil {
		r.err = fmt.Errorf("line %d: %s", r.fset.Position(n.Pos()).Line, msg)
	}
}

func (r *rewriter) tmp(prefix string) *ast.Ident {
	r.n++
	return ast.NewIdent(fmt.Sprintf("%s_%d", prefix, r.n))
}

func (r *rewriter) rt(name string) ast.Expr {
	r.used = true
	return &ast.SelectorExpr{X: ast.NewIdent("detrt"), Sel: ast.NewIdent(name)}
}

func (r *rewriter) file(f *ast.File) error {
	if r.opt.GoOnly != "" {
		astutil.Apply(f, nil, func(c *astutil.Cursor) bool {
			if g, ok := c.Node().(*ast.GoStmt); ok {
				c.Replace(r.goStmt(g))
			}
			return true
		})
		for _, im := range f.Imports {
			if im.Path.Value == `"sync"` {
				im.Path.Value = strconv.Quote(r.opt.GoOnly + "/sync")
			}
		}
		if r.used {
			astutil.AddNamedImport(r.fset, f, "detrt", r.opt.GoOnly)
		}
		return r.err
	}
	for _, im := range f.Imports {
		path, _ := strconv.Unquote(im.Path.Value)
		to, ok := imports[path]
		if !ok {
			continue
		}
		if to == "" {
			r.fail(im, "unsupported import "+path)
			continue
		}
		if path == "sync" && r.opt.Harness {
			to = runtimePath + "/hsync"
		}
		im.Path.Value = strconv.Quote(to)
	}
	astutil.Apply(f, r.pre, r.post)
	if r.used {
		astutil.AddImport(r.fset, f, runtimePath)
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.GoStmt, *ast.SelectStmt, *ast.SendStmt, *ast.ChanType:
			r.fail(n, fmt.Sprintf("%T left after rewriting", n))
		case *ast.UnaryExpr:
			if n.Op == token.ARROW {
				r.fail(n, "receive left after rewriting")
			}
		}
		return true
	})
	return r.err
}

// recvOf returns the receive expression of a select arm or two-value receive.
func recvOf(e ast.Expr) *ast.UnaryExpr {
	if u, ok := ast.Unparen(e).(*ast.UnaryExpr); ok && u.Op == token.ARROW {
		return u
	}
	return nil
}

func (r *rewriter) pre(c *astutil.Cursor) bool {
	if cc, ok := c.Node().(*ast.CommClause); ok && cc.Comm != nil {
		r.comm[cc.Comm] = true
		switch st := cc.Comm.(type) {
		case *ast.ExprStmt:
			r.comm[recvOf(st.X)] = true
		case *ast.AssignStmt:
			r.comm[recvOf(st.Rhs[0])] = true
		}
	}
	return true
}

func (r *rewriter) under(e ast.Expr) types.Type {
	if t := r.info.TypeOf(e); t != nil {
		return t.Underlying()
	}
	return nil
}

func (r *rewriter) isChan(e ast.Expr) bool { _, ok := r.under(e).(*types.Chan); return ok }

func (r *rewriter) builtin(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	if !ok || id.Name != name {
		return false
	}
	_, ok = r.info.Uses[id].(*types.Builtin)
	return ok
}

func method(x ast.Expr, name string, args ...ast.Expr) *ast.CallExpr {
	return &ast.CallExpr{Fun: &ast.SelectorExpr{X: x, Sel: ast.NewIdent(name)}, Args: args}
}

func define(l []ast.Expr, v ...ast.Expr) *ast.AssignStmt {
	return &ast.AssignStmt{Lhs: l, Tok: token.DEFINE, Rhs: v}
}

func (r *rewriter) post(c *astutil.Cursor) bool {
	switch n := c.Node().(type) {
	case *ast.ChanType:
		c.Replace(&ast.StarExpr{X: &ast.IndexExpr{X: r.rt("Chan"), Index: n.Value}})
	case *ast.CallExpr:
		r.call(c, n)
	case *ast.SendStmt:
		if !r.comm[n] {
			c.Replace(&ast.ExprStmt{X: method(n.Chan, "Send", n.Value)})
		}
	case *ast.UnaryExpr:
		if n.Op == token.ARROW && !r.comm[n] {
			name := "Recv"
			switch p := c.Parent().(type) {
			case *ast.AssignStmt:
				if len(p.Lhs) == 2 && len(p.Rhs) == 1 {
					name = "Recv2"
				}
			case *ast.ValueSpec:
				if len(p.Names) == 2 && len(p.Values) == 1 {
					name = "Recv2"
				}
			}
			c.Replace(method(n.X, name))
		}
	case *ast.GoStmt:
		c.Replace(r.goStmt(n))
	case *ast.SelectStmt:
		c.Replace(r.selectStmt(n))
	case *ast.RangeStmt:
		r.rangeStmt(c, n)
	case *ast.FuncDecl:
		r.formatter(n)
	}
	return true
}

// formatter makes String() string and Error() string methods atomic. A logging
// package calls them while it holds a lock the scheduler cannot see.
func (r *rewriter) formatter(n *ast.FuncDecl) {
	if n.Recv == nil || n.Name.Name != "String" && n.Name.Name != "Error" || len(n.Type.Params.List) > 0 ||
		n.Type.Results == nil || len(n.Type.Results.List) != 1 {
		return
	}
	if id, ok := n.Type.Results.List[0].Type.(*ast.Ident); !ok || id.Name != "string" {
		return
	}
	n.Body.List = append([]ast.Stmt{
		&ast.ExprStmt{X: &ast.CallExpr{Fun: r.rt("Enter")}},
		&ast.DeferStmt{Call: &ast.CallExpr{Fun: r.rt("Exit")}},
	}, n.Body.List...)
}

// call handles the builtins make, close, len and cap on channels.
func (r *rewriter) call(c *astutil.Cursor, n *ast.CallExpr) {
	if len(n.Args) == 0 {
		return
	}
	switch {
	case r.builtin(n.Fun, "make"):
		// The argument may already be rewritten, so ask for the call's type.
		if _, ok := r.under(n).(*types.Chan); !ok {
			return
		}
		star, ok := n.Args[0].(*ast.StarExpr)
		if !ok {
			r.fail(n, "make of a named channel type")
			return
		}
		size := ast.Expr(&ast.BasicLit{Kind: token.INT, Value: "0"})
		if len(n.Args) == 2 {
			size = &ast.CallExpr{Fun: ast.NewIdent("int"), Args: n.Args[1:]}
		}
		c.Replace(&ast.CallExpr{
			Fun:  &ast.IndexExpr{X: r.rt("MakeChan"), Index: star.X.(*ast.IndexExpr).Index},
			Args: []ast.Expr{size},
		})
	case r.builtin(n.Fun, "close"):
		c.Replace(method(n.Args[0], "Close"))
	case r.builtin(n.Fun, "len") && r.isChan(n.Args[0]):
		c.Replace(method(n.Args[0], "Len"))
	case r.builtin(n.Fun, "cap") && r.isChan(n.Args[0]):
		c.Replace(method(n.Args[0], "Cap"))
	}
}

// goStmt evaluates the function and its arguments first, as Go does.
func (r *rewriter) goStmt(n *ast.GoStmt) ast.Stmt {
	call := n.Call
	start := func(body ast.Stmt) ast.Stmt {
		f := &ast.FuncLit{Type: &ast.FuncType{Params: &ast.FieldList{}}, Body: &ast.BlockStmt{List: []ast.Stmt{body}}}
		return &ast.ExprStmt{X: &ast.CallExpr{Fun: r.rt("Go"), Args: []ast.Expr{f}}}
	}
	if lit, ok := call.Fun.(*ast.FuncLit); ok && len(call.Args) == 0 {
		return &ast.ExprStmt{X: &ast.CallExpr{Fun: r.rt("Go"), Args: []ast.Expr{lit}}}
	}
	fn := r.tmp("fn")
	lhs, rhs := []ast.Expr{fn}, []ast.Expr{call.Fun}
	inner := &ast.CallExpr{Fun: fn, Ellipsis: call.Ellipsis}
	for _, a := range call.Args {
		if tv := r.info.Types[a]; tv.Value != nil || tv.IsNil() {
			inner.Args = append(inner.Args, a)
			continue
		}
		v := r.tmp("arg")
		lhs, rhs = append(lhs, v), append(rhs, a)
		inner.Args = append(inner.Args, v)
	}
	return &ast.BlockStmt{List: []ast.Stmt{define(lhs, rhs...), start(&ast.ExprStmt{X: inner})}}
}

// selectStmt becomes: switch a, b := arm, arm; detrt.Select(def, a, b) {...}
func (r *rewriter) selectStmt(n *ast.SelectStmt) ast.Stmt {
	if len(n.Body.List) == 0 {
		return &ast.ExprStmt{X: &ast.CallExpr{Fun: r.rt("Block")}}
	}
	var names, arms []ast.Expr
	var clauses []ast.Stmt
	hasDefault := false
	for _, st := range n.Body.List {
		cc := st.(*ast.CommClause)
		if cc.Comm == nil {
			hasDefault = true
			clauses = append(clauses, &ast.CaseClause{Body: cc.Body})
			continue
		}
		name := r.tmp("arm")
		body := cc.Body
		switch cm := cc.Comm.(type) {
		case *ast.SendStmt:
			arms = append(arms, method(cm.Chan, "CaseSend", cm.Value))
		case *ast.ExprStmt:
			arms = append(arms, method(recvOf(cm.X).X, "CaseRecv"))
		case *ast.AssignStmt:
			arms = append(arms, method(recvOf(cm.Rhs[0]).X, "CaseRecv"))
			vals := []ast.Expr{&ast.SelectorExpr{X: name, Sel: ast.NewIdent("V")}}
			if len(cm.Lhs) == 2 {
				vals = append(vals, &ast.SelectorExpr{X: name, Sel: ast.NewIdent("OK")})
			}
			body = append([]ast.Stmt{&ast.AssignStmt{Lhs: cm.Lhs, Tok: cm.Tok, Rhs: vals}}, body...)
		}
		clauses = append(clauses, &ast.CaseClause{
			List: []ast.Expr{&ast.BasicLit{Kind: token.INT, Value: strconv.Itoa(len(names))}},
			Body: body,
		})
		names = append(names, name)
	}
	if !hasDefault {
		// Keeps a function that ends in a select a terminating one.
		stop := &ast.CallExpr{Fun: ast.NewIdent("panic"), Args: []ast.Expr{&ast.BasicLit{Kind: token.STRING, Value: `"unreachable"`}}}
		clauses = append(clauses, &ast.CaseClause{Body: []ast.Stmt{&ast.ExprStmt{X: stop}}})
	}
	sw := &ast.SwitchStmt{
		Tag:  &ast.CallExpr{Fun: r.rt("Select"), Args: append([]ast.Expr{ast.NewIdent(strconv.FormatBool(hasDefault))}, names...)},
		Body: &ast.BlockStmt{List: clauses},
	}
	if len(names) > 0 {
		sw.Init = define(names, arms...)
	}
	return sw
}

func blank(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return e == nil || ok && id.Name == "_"
}

func (r *rewriter) rangeStmt(c *astutil.Cursor, n *ast.RangeStmt) {
	switch r.under(n.X).(type) {
	case *types.Chan:
		v, ok := ast.Expr(ast.NewIdent("_")), r.tmp("ok")
		if n.Key != nil {
			v = n.Key
			if n.Tok != token.DEFINE {
				r.fail(n, "range over a channel into an existing variable")
			}
		}
		n.Body.List = append([]ast.Stmt{
			define([]ast.Expr{v, ok}, method(n.X, "Recv2")),
			&ast.IfStmt{Cond: &ast.UnaryExpr{Op: token.NOT, X: ok}, Body: &ast.BlockStmt{List: []ast.Stmt{&ast.BranchStmt{Tok: token.BREAK}}}},
		}, n.Body.List...)
		c.Replace(&ast.ForStmt{Body: n.Body})
	case *types.Map:
		// Visit a snapshot of the keys, skipping entries deleted meanwhile.
		if n.Key == nil {
			return
		}
		if n.Tok != token.DEFINE {
			r.fail(n, "range over a map into an existing variable")
			return
		}
		switch n.X.(type) {
		case *ast.Ident, *ast.SelectorExpr:
		default:
			r.fail(n, "range over a map expression with side effects")
			return
		}
		k := n.Key
		if blank(k) {
			k = r.tmp("k")
		}
		v, ok := ast.Expr(ast.NewIdent("_")), r.tmp("ok")
		if !blank(n.Value) {
			v = n.Value
		}
		body := append([]ast.Stmt{
			define([]ast.Expr{v, ok}, &ast.IndexExpr{X: n.X, Index: k}),
			&ast.IfStmt{Cond: &ast.UnaryExpr{Op: token.NOT, X: ok}, Body: &ast.BlockStmt{List: []ast.Stmt{&ast.BranchStmt{Tok: token.CONTINUE}}}},
		}, n.Body.List...)
		c.Replace(&ast.RangeStmt{
			Key: ast.NewIdent("_"), Value: k, Tok: token.DEFINE,
			X:    &ast.CallExpr{Fun: r.rt("Keys"), Args: []ast.Expr{n.X}},
			Body: &ast.BlockStmt{List: body},
		})
	}
}
