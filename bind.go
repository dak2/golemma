package golemma

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/dak2/golemma/internal/leanaux"
	"github.com/dak2/golemma/lean"
)

// Bind0 checks that the Lean declaration name, in the context of src, has a
// type matching R, and returns a Go function that evaluates it. See Bind2.
func Bind0[R any](ctx context.Context, s *Server, name, src string) (func(context.Context) (R, error), error) {
	if err := bind(ctx, s, name, src, reflect.TypeFor[R]()); err != nil {
		return nil, err
	}
	return func(ctx context.Context) (R, error) {
		return call[R](ctx, s, name, src)
	}, nil
}

// Bind1 is Bind2 for a function of one argument.
func Bind1[A, R any](ctx context.Context, s *Server, name, src string) (func(context.Context, A) (R, error), error) {
	if err := bind(ctx, s, name, src, reflect.TypeFor[R](), reflect.TypeFor[A]()); err != nil {
		return nil, err
	}
	return func(ctx context.Context, a A) (R, error) {
		return call[R](ctx, s, name, src, a)
	}, nil
}

// Bind2 checks that the Lean function name, in the context of src, takes
// arguments matching A and B and returns R, and returns a Go function that
// calls it. A mismatch returns *SchemaMismatchError.
//
// Arguments and the result cross as JSON, so their Lean types need
// Lean.FromJson and Lean.ToJson. Go types match Lean types as follows:
// bool Bool, string String, unsigned integers Nat, signed integers Int,
// floats Float, slices List and Array, pointers Option, struct{} Unit, and
// a type implementing lean.Value the Lean type it names. A lean.Shaped type
// must also match its LeanShape. json.RawMessage and any match every type.
// A nil slice is sent as [], since Lean's List and Array reject null.
// NaN and infinities do not cross as Go floats, since JSON has no numbers
// for them; use json.RawMessage, which carries them as "NaN", "Infinity"
// and "-Infinity". -0.0 arrives as 0.
//
// Each call elaborates src with the call appended in a scratch document.
// Lean reuses the unchanged part, so a call costs about one command.
func Bind2[A, B, R any](ctx context.Context, s *Server, name, src string) (func(context.Context, A, B) (R, error), error) {
	if err := bind(ctx, s, name, src, reflect.TypeFor[R](), reflect.TypeFor[A](), reflect.TypeFor[B]()); err != nil {
		return nil, err
	}
	return func(ctx context.Context, a A, b B) (R, error) {
		return call[R](ctx, s, name, src, a, b)
	}, nil
}

// Bind3 is Bind2 for a function of three arguments.
func Bind3[A, B, C, R any](ctx context.Context, s *Server, name, src string) (func(context.Context, A, B, C) (R, error), error) {
	if err := bind(ctx, s, name, src, reflect.TypeFor[R](), reflect.TypeFor[A](), reflect.TypeFor[B](), reflect.TypeFor[C]()); err != nil {
		return nil, err
	}
	return func(ctx context.Context, a A, b B, c C) (R, error) {
		return call[R](ctx, s, name, src, a, b, c)
	}, nil
}

// Bind4 is Bind2 for a function of four arguments.
func Bind4[A, B, C, D, R any](ctx context.Context, s *Server, name, src string) (func(context.Context, A, B, C, D) (R, error), error) {
	if err := bind(ctx, s, name, src, reflect.TypeFor[R](), reflect.TypeFor[A](), reflect.TypeFor[B](), reflect.TypeFor[C](), reflect.TypeFor[D]()); err != nil {
		return nil, err
	}
	return func(ctx context.Context, a A, b B, c C, d D) (R, error) {
		return call[R](ctx, s, name, src, a, b, c, d)
	}, nil
}

// BindBatch1 is Bind1 for many arguments at once. The returned function
// evaluates every element of a in one Lean command and returns the results
// in order. A call costs about as much as one call of Bind1, so a batch of
// hundreds is nearly free per element, which suits differential tests.
func BindBatch1[A, R any](ctx context.Context, s *Server, name, src string) (func(context.Context, []A) ([]R, error), error) {
	if err := bind(ctx, s, name, src, reflect.TypeFor[R](), reflect.TypeFor[A]()); err != nil {
		return nil, err
	}
	return func(ctx context.Context, a []A) ([]R, error) {
		return callBatch[R](ctx, s, name, src, a)
	}, nil
}

// BindBatch2 is BindBatch1 for a function of two arguments: call i passes
// a[i] and b[i]. The slices must have the same length.
func BindBatch2[A, B, R any](ctx context.Context, s *Server, name, src string) (func(context.Context, []A, []B) ([]R, error), error) {
	if err := bind(ctx, s, name, src, reflect.TypeFor[R](), reflect.TypeFor[A](), reflect.TypeFor[B]()); err != nil {
		return nil, err
	}
	return func(ctx context.Context, a []A, b []B) ([]R, error) {
		return callBatch[R](ctx, s, name, src, a, b)
	}, nil
}

// BindBatch3 is BindBatch2 for a function of three arguments.
func BindBatch3[A, B, C, R any](ctx context.Context, s *Server, name, src string) (func(context.Context, []A, []B, []C) ([]R, error), error) {
	if err := bind(ctx, s, name, src, reflect.TypeFor[R](), reflect.TypeFor[A](), reflect.TypeFor[B](), reflect.TypeFor[C]()); err != nil {
		return nil, err
	}
	return func(ctx context.Context, a []A, b []B, c []C) ([]R, error) {
		return callBatch[R](ctx, s, name, src, a, b, c)
	}, nil
}

// BindBatch4 is BindBatch2 for a function of four arguments.
func BindBatch4[A, B, C, D, R any](ctx context.Context, s *Server, name, src string) (func(context.Context, []A, []B, []C, []D) ([]R, error), error) {
	if err := bind(ctx, s, name, src, reflect.TypeFor[R](), reflect.TypeFor[A](), reflect.TypeFor[B](), reflect.TypeFor[C](), reflect.TypeFor[D]()); err != nil {
		return nil, err
	}
	return func(ctx context.Context, a []A, b []B, c []C, d []D) ([]R, error) {
		return callBatch[R](ctx, s, name, src, a, b, c, d)
	}, nil
}

// SchemaMismatchError reports that a Go type does not match the Lean type
// at the same place in a bound function's signature.
type SchemaMismatchError struct {
	Name   string // Lean function
	Path   string // where in the signature, such as "arg 2 > element"
	Lean   string // Lean type at Path
	Go     string // Go type at Path
	Reason string // set when the types are not simply different
}

func (e *SchemaMismatchError) Error() string {
	msg := fmt.Sprintf("golemma: bind %s: %s: Lean type %s does not match Go type %s", e.Name, e.Path, e.Lean, e.Go)
	if e.Reason != "" {
		msg += ": " + e.Reason
	}
	return msg
}

// leanType is a Lean type as bind.lean reports it, abbreviations unfolded.
type leanType struct {
	Name string     `json:"name"`
	Args []leanType `json:"args"`
}

func (t leanType) String() string {
	if len(t.Args) == 0 {
		return t.Name
	}
	var b strings.Builder
	b.WriteString(t.Name)
	for _, a := range t.Args {
		if len(a.Args) == 0 {
			b.WriteString(" " + a.String())
		} else {
			b.WriteString(" (" + a.String() + ")")
		}
	}
	return b.String()
}

func bind(ctx context.Context, s *Server, name, src string, result reflect.Type, params ...reflect.Type) error {
	var sig struct {
		Params []leanType `json:"params"`
		Result leanType   `json:"result"`
		Shapes []*string  `json:"shapes"`
	}
	var shaped []shapedAt
	for i, p := range params {
		shaped = shapes(p, fmt.Sprintf("arg %d", i+1), shaped)
	}
	shaped = shapes(result, "result", shaped)
	names := make([]string, len(shaped))
	for i, sh := range shaped {
		names[i] = sh.v.LeanType()
	}
	op := "bind " + name
	w, err := leanaux.Signature(src, name, names)
	if err != nil {
		return fmt.Errorf("golemma: %s: %w", op, err)
	}
	err = s.withScratch(ctx, op, func(ctx context.Context, d *Document) error {
		return d.query(ctx, op, w, src, &sig)
	})
	if err != nil {
		return err
	}
	if len(sig.Params) != len(params) {
		return &SchemaMismatchError{
			Name: name, Path: "arguments", Lean: signature(sig.Params, sig.Result), Go: fmt.Sprintf("%d arguments", len(params)),
			Reason: fmt.Sprintf("Lean takes %d", len(sig.Params)),
		}
	}
	for i, p := range params {
		if err := matchType(p, sig.Params[i], fmt.Sprintf("arg %d", i+1)); err != nil {
			err.Name = name
			return err
		}
	}
	if err := matchType(result, sig.Result, "result"); err != nil {
		err.Name = name
		return err
	}
	if len(sig.Shapes) != len(shaped) {
		return fmt.Errorf("golemma: %s: got %d shapes for %d types", op, len(sig.Shapes), len(shaped))
	}
	for i, sh := range shaped {
		if got := sig.Shapes[i]; got == nil || *got != sh.v.LeanShape() {
			return &SchemaMismatchError{
				Name: name, Path: sh.path, Lean: names[i], Go: sh.t.String(),
				Reason: "it or a type it reaches changed since golemma gen ran; regenerate the Go types",
			}
		}
	}
	return nil
}

// shapedAt is a type from golemma gen in a signature.
type shapedAt struct {
	t    reflect.Type
	v    lean.Shaped
	path string
}

// shapes appends to out the lean.Shaped types in t, outside other
// lean.Value types. A Shaped type's shape covers the types it reaches.
func shapes(t reflect.Type, path string, out []shapedAt) []shapedAt {
	switch {
	case reflect.PointerTo(t).Implements(shapedType):
		// Not reflect.Zero: the methods may have pointer receivers.
		return append(out, shapedAt{t, reflect.New(t).Interface().(lean.Shaped), path})
	case reflect.PointerTo(t).Implements(valueType):
		return out
	case isPair(t):
		out = shapes(t.Field(0).Type, path+" > fst", out)
		return shapes(t.Field(1).Type, path+" > snd", out)
	case t.Kind() == reflect.Pointer:
		return shapes(t.Elem(), path+" > value", out)
	case t.Kind() == reflect.Slice:
		return shapes(t.Elem(), path+" > element", out)
	}
	return out
}

func signature(params []leanType, result leanType) string {
	var parts []string
	for _, p := range slices.Concat(params, []leanType{result}) {
		if len(p.Args) > 0 {
			parts = append(parts, "("+p.String()+")")
		} else {
			parts = append(parts, p.String())
		}
	}
	return strings.Join(parts, " → ")
}

var (
	valueType  = reflect.TypeFor[lean.Value]()
	shapedType = reflect.TypeFor[lean.Shaped]()
	rawType    = reflect.TypeFor[json.RawMessage]()
)

// noToJson lists Lean types without a standard Lean.ToJson instance.
var noToJson = map[string]bool{
	"Char": true, "UInt8": true, "UInt16": true, "UInt32": true,
	"Int8": true, "Int16": true, "Int32": true, "Int64": true,
}

func matchType(t reflect.Type, l leanType, path string) *SchemaMismatchError {
	mismatch := func(reason string) *SchemaMismatchError {
		return &SchemaMismatchError{Path: path, Lean: l.String(), Go: t.String(), Reason: reason}
	}
	elem := func(seg string) *SchemaMismatchError {
		if len(l.Args) != 1 {
			return mismatch("")
		}
		return matchType(t.Elem(), l.Args[0], path+" > "+seg)
	}
	k := t.Kind()
	switch {
	case t == rawType || k == reflect.Interface && t.NumMethod() == 0:
		return nil
	case k == reflect.Pointer:
		if l.Name != "Option" {
			return mismatch("")
		}
		return elem("value")
	case k == reflect.Interface:
		// Not matched by LeanType: a nil interface has no method to call, and
		// encoding/json cannot decode into one.
		return mismatch("interface types are not supported")
	case isPair(t):
		if l.Name != "Prod" || len(l.Args) != 2 {
			return mismatch("")
		}
		if err := matchType(t.Field(0).Type, l.Args[0], path+" > fst"); err != nil {
			return err
		}
		return matchType(t.Field(1).Type, l.Args[1], path+" > snd")
	case reflect.PointerTo(t).Implements(valueType):
		// Not reflect.Zero: LeanType may have a pointer receiver.
		if got := reflect.New(t).Interface().(lean.Value).LeanType(); got != l.Name || len(l.Args) > 0 {
			return mismatch(fmt.Sprintf("%s names %s", t, got))
		}
		return nil
	}
	var ok bool
	switch l.Name {
	case "Bool":
		ok = k == reflect.Bool
	case "String":
		ok = k == reflect.String
	case "Nat":
		ok = k >= reflect.Uint && k <= reflect.Uint64
	case "Int":
		ok = k >= reflect.Int && k <= reflect.Int64
	case "Float":
		ok = k == reflect.Float64 || k == reflect.Float32
	case "Unit", "PUnit":
		ok = k == reflect.Struct && t.NumField() == 0
	case "Option":
		return mismatch("use a pointer type")
	case "List", "Array":
		// Not []byte: encoding/json writes it as a base64 string.
		if k == reflect.Slice && t.Elem().Kind() != reflect.Uint8 {
			return elem("element")
		}
	case "Prod":
		return mismatch("use lean.Pair")
	case "UInt64", "USize":
		return mismatch("use lean." + l.Name)
	default:
		if noToJson[l.Name] {
			return mismatch("Lean has no ToJson instance for it")
		}
		return mismatch(fmt.Sprintf("%s does not implement lean.Value", t))
	}
	if !ok {
		return mismatch("")
	}
	return nil
}

func call[R any](ctx context.Context, s *Server, name, src string, args ...any) (R, error) {
	return eval[R](ctx, s, "call "+name, src, args, func(js []string) (leanaux.Wrapped, error) {
		return leanaux.Call(src, name, js)
	})
}

// callBatch calls name once for each index of the slices args.
func callBatch[R any](ctx context.Context, s *Server, name, src string, args ...any) ([]R, error) {
	n := reflect.ValueOf(args[0]).Len()
	for i, a := range args[1:] {
		if m := reflect.ValueOf(a).Len(); m != n {
			return nil, &EvalError{Op: "call " + name, Err: fmt.Errorf("arg %d has %d elements, arg 1 has %d", i+2, m, n)}
		}
	}
	if n == 0 {
		return []R{}, nil
	}
	rs, err := eval[[]R](ctx, s, "call "+name, src, args, func(js []string) (leanaux.Wrapped, error) {
		return leanaux.CallBatch(src, name, js)
	})
	if err != nil {
		return nil, err
	}
	if len(rs) != n {
		return nil, &EvalError{Op: "call " + name, Err: fmt.Errorf("got %d results for %d calls", len(rs), n)}
	}
	return rs, nil
}

// eval sends args as JSON to the command that wrap builds around src, and
// decodes its result.
func eval[R any](ctx context.Context, s *Server, op, src string, args []any, wrap func([]string) (leanaux.Wrapped, error)) (R, error) {
	var r R
	js := make([]string, len(args))
	for i, a := range args {
		if v := reflect.ValueOf(a); v.IsValid() {
			a = emptySlices(v).Interface()
		}
		b, err := json.Marshal(a)
		if err != nil {
			return r, &EvalError{Op: op, Err: fmt.Errorf("arg %d: %w", i+1, err)}
		}
		js[i] = string(b)
	}
	w, err := wrap(js)
	if err != nil {
		return r, fmt.Errorf("golemma: call: %w", err)
	}
	err = s.withScratch(ctx, "call", func(ctx context.Context, d *Document) error {
		return d.query(ctx, op, w, src, &r)
	})
	if err != nil {
		var zero R
		return zero, err
	}
	return r, nil
}

var (
	marshalerType = reflect.TypeFor[json.Marshaler]()
	pairType      = reflect.TypeFor[lean.Pair[int, int]]()
)

// arranges reports whether t's MarshalJSON only arranges its fields, as
// lean.Pair and types from golemma gen do.
func arranges(t reflect.Type) bool {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	// Not stopped at these: their MarshalJSON would write nil slices inside
	// them as null.
	return isPair(t) || reflect.PointerTo(t).Implements(valueType)
}

// isPair reports whether t is an instance of lean.Pair.
func isPair(t reflect.Type) bool {
	return t.Kind() == reflect.Struct && t.PkgPath() == pairType.PkgPath() && strings.HasPrefix(t.Name(), "Pair[")
}

// ref identifies a pointer, map or slice that copyEmptySlices is inside.
type ref struct {
	t   reflect.Type
	ptr uintptr
	len int
}

// emptySlices returns a copy of v with nil slices replaced by empty ones.
func emptySlices(v reflect.Value) reflect.Value {
	return copyEmptySlices(v, map[ref]bool{})
}

// copyEmptySlices is emptySlices; seen holds the references on the path to v.
func copyEmptySlices(v reflect.Value, seen map[ref]bool) reflect.Value {
	if !v.IsValid() || v.Type().Implements(marshalerType) && !arranges(v.Type()) {
		return v
	}
	t := v.Type()
	switch v.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice:
		if v.IsNil() {
			break
		}
		r := ref{t, v.Pointer(), 0}
		if v.Kind() == reflect.Slice {
			r.len = v.Len()
		}
		if seen[r] {
			// Not copied: a cycle would recurse forever; json.Marshal reports it.
			return v
		}
		seen[r] = true
		defer delete(seen, r)
	}
	switch v.Kind() {
	case reflect.Slice:
		// Not converted: encoding/json writes []byte as a base64 string.
		if t.Elem().Kind() == reflect.Uint8 {
			return v
		}
		out := reflect.MakeSlice(t, v.Len(), v.Len())
		for i := range v.Len() {
			out.Index(i).Set(copyEmptySlices(v.Index(i), seen))
		}
		return out
	case reflect.Array:
		out := reflect.New(t).Elem()
		for i := range v.Len() {
			out.Index(i).Set(copyEmptySlices(v.Index(i), seen))
		}
		return out
	case reflect.Pointer:
		if v.IsNil() {
			return v
		}
		out := reflect.New(t.Elem())
		out.Elem().Set(copyEmptySlices(v.Elem(), seen))
		return out
	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		out := reflect.New(t).Elem()
		out.Set(copyEmptySlices(v.Elem(), seen))
		return out
	case reflect.Map:
		if v.IsNil() {
			return v
		}
		out := reflect.MakeMapWithSize(t, v.Len())
		for it := v.MapRange(); it.Next(); {
			out.SetMapIndex(it.Key(), copyEmptySlices(it.Value(), seen))
		}
		return out
	case reflect.Struct:
		out := reflect.New(t).Elem()
		out.Set(v)
		for i := range t.NumField() {
			if t.Field(i).IsExported() {
				out.Field(i).Set(copyEmptySlices(v.Field(i), seen))
			}
		}
		return out
	}
	return v
}
