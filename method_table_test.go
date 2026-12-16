package expr_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/checker/nature"
	"github.com/expr-lang/expr/internal/testify/assert"
	"github.com/expr-lang/expr/internal/testify/require"
	"github.com/expr-lang/expr/vm"
	"github.com/expr-lang/expr/vm/runtime"
)

type mtBox struct {
	prefix string
}

func (b mtBox) Format(s string) string {
	return b.prefix + s
}

var errBox = errors.New("boom")

func (b mtBox) Fallible(fail bool) (string, error) {
	if fail {
		return "", fmt.Errorf("box: %w", errBox)
	}
	return b.prefix + "ok", nil
}

func (b mtBox) Triple() (int, int, int) {
	return 1, 2, 3
}

func (b mtBox) NoReturn() {}

func (b mtBox) Hidden() string { return "hidden" }

func (b *mtBox) Prefix() string { return b.prefix }

type mtEnv struct {
	Box  mtBox
	Err  error
	Dyn  any
	Ptr  *mtBox
	Flag bool
	Text *string
}

func (e mtEnv) IsFlag() bool {
	return e.Flag
}

func testMethodTable() expr.MethodTable {
	return expr.MethodTable{
		reflect.TypeOf(mtEnv{}): {
			{
				Name:     "IsFlag",
				FuncType: reflect.TypeOf(mtEnv.IsFlag),
				Bind:     func(recv any) any { return recv.(mtEnv).IsFlag },
			},
		},
		reflect.TypeOf(mtBox{}): {
			{
				Name:     "Format",
				FuncType: reflect.TypeOf(mtBox.Format),
				Bind:     func(recv any) any { return recv.(mtBox).Format },
			},
			{
				Name:     "Fallible",
				FuncType: reflect.TypeOf(mtBox.Fallible),
				Bind:     func(recv any) any { return recv.(mtBox).Fallible },
			},
			{
				Name:     "Triple",
				FuncType: reflect.TypeOf(mtBox.Triple),
				Bind:     func(recv any) any { return recv.(mtBox).Triple },
			},
			{
				Name:     "NoReturn",
				FuncType: reflect.TypeOf(mtBox.NoReturn),
				Bind:     func(recv any) any { return recv.(mtBox).NoReturn },
			},
		},
		reflect.TypeOf((*mtBox)(nil)): {
			{
				Name:     "Prefix",
				FuncType: reflect.TypeOf((*mtBox).Prefix),
				Bind:     func(recv any) any { return recv.(*mtBox).Prefix },
			},
			{
				Name:     "Format",
				FuncType: reflect.TypeOf((*mtBox).Format),
				Bind:     func(recv any) any { return recv.(*mtBox).Format },
			},
		},
		reflect.TypeOf((*error)(nil)).Elem(): {
			{
				Name:     "Error",
				FuncType: reflect.TypeOf(new(func() string)).Elem(),
				Bind:     func(recv any) any { return recv.(error).Error },
			},
		},
	}
}

func TestWithMethodTable(t *testing.T) {
	text := "ptr"
	env := mtEnv{
		Box:  mtBox{prefix: "p:"},
		Err:  fmt.Errorf("wrapped: %w", errBox),
		Dyn:  mtBox{prefix: "d:"},
		Ptr:  &mtBox{prefix: "pointer"},
		Flag: true,
		Text: &text,
	}
	methods := expr.WithMethodTable(testMethodTable())
	for _, tc := range []struct {
		code string
		env  mtEnv
		want any
	}{
		{`Box.Format("x")`, env, "p:x"},
		{`Box.Format(Text)`, env, "p:ptr"},
		{`Ptr.Prefix()`, env, "pointer"},
		{`IsFlag()`, env, true},
		{`Err.Error()`, env, "wrapped: boom"},
		{`Err?.Error()`, env, "wrapped: boom"},
		{`Err?.Error()`, mtEnv{}, nil},
		{`Err?.Error() ?? "none"`, mtEnv{}, "none"},
		{`Box.Fallible(false)`, env, "p:ok"},
		{`let f = Box.Format; f("z")`, env, "p:z"},
		{`let g = get(Dyn, "Format"); g("g")`, env, "d:g"},
		{`Dyn.Format("dyn")`, env, "d:dyn"},
		{`Dyn.Error()`, mtEnv{Dyn: errors.New("dynerr")}, "dynerr"},
		{`let f = Dyn["Format"]; f("map")`, mtEnv{Dyn: map[string]any{"Format": env.Box.Format}}, "p:map"},
		{`get(Dyn, "Hidden")`, env, nil},
		{`get(Dyn, "value")`, mtEnv{Dyn: map[string]int{"value": 42}}, 42},
		{`get(Dyn, 0)`, mtEnv{Dyn: []int{5}}, 5},
	} {
		t.Run(tc.code, func(t *testing.T) {
			p, err := expr.Compile(tc.code, expr.Env(mtEnv{}), methods)
			require.NoError(t, err)
			out, err := expr.Run(p, tc.env)
			require.NoError(t, err)
			assert.Equal(t, tc.want, out)
		})
	}
}

func TestMethodTableBoundValue(t *testing.T) {
	p, err := expr.Compile("Box.Format", expr.WithMethodTable(testMethodTable()), expr.Env(mtEnv{}))
	require.NoError(t, err)
	require.Equal(t, []vm.Opcode{vm.OpLoadField, vm.OpMethod}, p.Bytecode)
	require.Equal(t, &runtime.Method{Index: 0, Name: "Format"}, p.Constants[1])
	var machine vm.VM
	first, err := machine.Run(p, mtEnv{Box: mtBox{"one:"}})
	require.NoError(t, err)
	second, err := machine.Run(p, mtEnv{Box: mtBox{"two:"}})
	require.NoError(t, err)
	require.Equal(t, "one:a", first.(func(string) string)("a"))
	require.Equal(t, "two:b", second.(func(string) string)("b"))
}

func TestMethodTableConstExpr(t *testing.T) {
	table := testMethodTable()
	require.PanicsWithValue(t, "cannot fetch Hidden from expr_test.mtBox", func() {
		_, _ = expr.Compile("Hidden()", expr.Env(mtBox{}), expr.WithMethodTable(table), expr.ConstExpr("Hidden"))
	})
	bindings := 0
	table[reflect.TypeOf(mtEnv{})][0].Bind = func(recv any) any {
		bindings++
		return recv.(mtEnv).IsFlag
	}
	p, err := expr.Compile("IsFlag()", expr.Env(mtEnv{Flag: true}), expr.WithMethodTable(table), expr.ConstExpr("IsFlag"))
	require.NoError(t, err)
	require.Equal(t, 1, bindings)
	out, err := expr.Run(p, mtEnv{})
	require.NoError(t, err)
	require.Equal(t, true, out)
}

func TestMethodTableErrors(t *testing.T) {
	methods := expr.WithMethodTable(testMethodTable())
	for _, tc := range []struct{ code, message string }{
		{"Box.Hidden()", "type expr_test.mtBox has no method Hidden"},
		{"Box.Triple()", "func Triple returns more then two values"},
		{"Box.NoReturn()", "func NoReturn doesn't return value"},
		{"Box.Format()", "not enough arguments to call Format"},
	} {
		_, err := expr.Compile(tc.code, expr.Env(mtEnv{}), methods)
		require.EqualError(t, err, tc.message+" (1:5)\n | "+tc.code+"\n | ....^")
	}

	for _, code := range []string{"Box.Fallible(true)", "Dyn.Fallible(true)"} {
		p, err := expr.Compile(code, expr.Env(mtEnv{}), methods)
		require.NoError(t, err)
		_, err = expr.Run(p, mtEnv{Dyn: mtBox{}})
		require.EqualError(t, err, "box: boom (1:5)\n | "+code+"\n | ....^")
		require.True(t, errors.Is(err, errBox))
	}

	p, err := expr.Compile("Err.Error()", expr.Env(mtEnv{}), methods)
	require.NoError(t, err)
	_, err = expr.Run(p, mtEnv{})
	require.EqualError(t, err, "cannot fetch Error from <nil> (1:5)\n | Err.Error()\n | ....^")
}

func TestMethodTableDynamicArity(t *testing.T) {
	for _, code := range []string{"Dyn.Format()", "Dyn.Format(42)", "Dyn.Format('a', 'b')"} {
		p, err := expr.Compile(code, expr.Env(mtEnv{}), expr.WithMethodTable(testMethodTable()))
		require.NoError(t, err)
		box := mtBox{}
		_, want := expr.Run(p, mtEnv{Dyn: map[string]any{"Format": box.Format}})
		require.Error(t, want)
		_, err = expr.Run(p, mtEnv{Dyn: box})
		require.EqualError(t, err, want.Error())
	}
}

func TestMethodTableIsolation(t *testing.T) {
	empty := expr.WithMethodTable(expr.MethodTable{})
	_, err := expr.Compile("Err.Error()", expr.Env(mtEnv{}), empty)
	require.EqualError(t, err, "type error has no method Error (1:5)\n | Err.Error()\n | ....^")

	p, err := expr.Compile("IsFlag()", expr.WithMethodTable(testMethodTable()))
	require.NoError(t, err)
	require.Equal(t, []vm.Opcode{vm.OpLoadConst, vm.OpCall}, p.Bytecode)
	blocked, err := expr.Compile("IsFlag()", empty)
	require.NoError(t, err)
	_, err = expr.Run(blocked, mtEnv{})
	require.EqualError(t, err, "cannot fetch IsFlag from expr_test.mtEnv (1:1)\n | IsFlag()\n | ^")
	got, err := expr.Run(p, mtEnv{Flag: true})
	require.NoError(t, err)
	require.Equal(t, true, got)
}

func TestMethodTableMetadata(t *testing.T) {
	c := &nature.Cache{Resolver: runtime.NewMethodResolver(testMethodTable())}
	box := c.NatureOf(mtBox{})
	require.Equal(t, 4, box.NumMethods(c))
	all := box.All(c)
	require.Len(t, all, 4)
	m := all["Fallible"]
	require.True(t, m.Method)
	require.Equal(t, 1, m.MethodIndex)
	require.Equal(t, reflect.TypeOf(mtBox.Fallible), m.Type)
	iface := c.FromType(reflect.TypeOf((*error)(nil)).Elem())
	f := iface.All(c)["Error"]
	require.False(t, f.Method)
	require.Equal(t, reflect.TypeOf(new(func() string)).Elem(), f.Type)
	c.Resolver = runtime.NewMethodResolver(expr.MethodTable{})
	_, ok := box.MethodByName(c, "Fallible")
	require.False(t, ok)
	require.Equal(t, 0, box.NumMethods(c))
}

func TestMethodTableIndex(t *testing.T) {
	methods := testMethodTable()
	for _, tc := range []struct {
		code string
		env  any
		op   vm.Opcode
	}{
		{"Box.Fallible", mtEnv{}, vm.OpMethod},
		{"Fallible", mtBox{}, vm.OpLoadMethod},
	} {
		p, err := expr.Compile(tc.code, expr.Env(tc.env), expr.WithMethodTable(methods))
		require.NoError(t, err)
		last := len(p.Bytecode) - 1
		require.Equal(t, tc.op, p.Bytecode[last])
		require.Equal(t, &runtime.Method{Index: 1, Name: "Fallible"}, p.Constants[p.Arguments[last]])
	}

	table := runtime.NewMethodResolver(methods)
	box := mtBox{"first:"}
	for _, i := range []int{1, -1, 23} {
		f := table.FetchMethod(box, &runtime.Method{Index: i, Name: "Format"})
		require.Equal(t, "first:test", f.(func(string) string)("test"))
	}
	assert.PanicsWithValue(t, "cannot fetch Hidden from expr_test.mtBox", func() {
		table.FetchMethod(box, &runtime.Method{Name: "Hidden"})
	})
	assert.PanicsWithValue(t, "cannot fetch Format from <nil>", func() {
		table.FetchMethod(nil, &runtime.Method{Name: "Format"})
	})
}

func TestMethodTableInterfaceFallback(t *testing.T) {
	type formatter interface{ Format(string) string }
	table := testMethodTable()
	delete(table, reflect.TypeOf((*mtBox)(nil)))
	table[reflect.TypeOf((*formatter)(nil)).Elem()] = []expr.MethodDesc{{
		Name: "Format", FuncType: reflect.TypeOf(mtBox{}.Format),
		Bind: func(v any) any {
			require.IsType(t, &mtBox{}, v)
			return v.(formatter).Format
		},
	}}
	r := runtime.NewMethodResolver(table)
	for _, recv := range []any{mtBox{"box:"}, &mtBox{"box:"}} {
		fn, ok := r.Bind(recv, "Format")
		require.True(t, ok)
		require.Equal(t, "box:test", fn.(func(string) string)("test"))
	}
	for _, recv := range []any{nil, 42, "not a formatter"} {
		fn, ok := r.Bind(recv, "Format")
		require.False(t, ok)
		require.Nil(t, fn)
	}
}

func (b *mtBox) Join(s string) string { return b.prefix + s }

func TestMethodTableReceiverOffset(t *testing.T) {
	table := testMethodTable()
	ptr := reflect.TypeOf((*mtBox)(nil))
	table[ptr] = append(table[ptr], expr.MethodDesc{
		Name: "Join", FuncType: reflect.TypeOf((*mtBox).Join),
		Bind: func(v any) any { return v.(*mtBox).Join },
	})
	text := "text"
	env := mtEnv{Ptr: &mtBox{"joined:"}, Text: &text}
	p, err := expr.Compile("Ptr.Join(Text)", expr.Env(env), expr.WithMethodTable(table))
	require.NoError(t, err)
	out, err := expr.Run(p, env)
	require.NoError(t, err)
	require.Equal(t, "joined:text", out)
}

func TestMethodTableBindings(t *testing.T) {
	env := mtEnv{Flag: true, Box: mtBox{"box:"}, Dyn: mtBox{"dyn:"}, Err: errBox}
	table := testMethodTable()
	var receivers []any
	for _, list := range table {
		for i := range list {
			bind := list[i].Bind
			list[i].Bind = func(recv any) any {
				receivers = append(receivers, recv)
				return bind(recv)
			}
		}
	}
	for _, tc := range []struct {
		code string
		recv any
		want any
	}{
		{"IsFlag()", env, true},
		{"Box.Format('s')", env.Box, "box:s"},
		{"Dyn.Format('d')", env.Dyn, "dyn:d"},
		{"Err.Error()", env.Err, "boom"},
		{"let f = get(Dyn, 'Format'); f('g')", env.Dyn, "dyn:g"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			receivers = nil
			p, err := expr.Compile(tc.code, expr.Env(env), expr.WithMethodTable(table))
			require.NoError(t, err)
			require.Nil(t, receivers)
			out, err := expr.Run(p, env)
			require.NoError(t, err)
			require.Equal(t, tc.want, out)
			require.Equal(t, []any{tc.recv}, receivers)
		})
	}
}

func TestMethodTableValidation(t *testing.T) {
	box := reflect.TypeOf(mtBox{})
	valid := testMethodTable()[box][0]
	for _, tc := range []struct {
		name string
		edit func(*expr.MethodDesc)
		want string
	}{
		{"empty name", func(m *expr.MethodDesc) { m.Name = "" }, "expr: empty method name"},
		{"nil binder", func(m *expr.MethodDesc) { m.Bind = nil }, "expr: nil Bind for Format"},
		{"nil signature", func(m *expr.MethodDesc) { m.FuncType = nil }, "expr: expected function type for Format"},
		{"pointer to function", func(m *expr.MethodDesc) { m.FuncType = reflect.TypeOf(new(func() string)) }, "expr: expected function type for Format"},
		{"missing receiver", func(m *expr.MethodDesc) { m.FuncType = reflect.TypeOf(mtBox{}.Hidden) }, "expr: invalid receiver for Format"},
		{"bound method", func(m *expr.MethodDesc) { m.FuncType = reflect.TypeOf(mtBox{}.Format) }, "expr: invalid receiver for Format"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := valid
			tc.edit(&m)
			require.PanicsWithValue(t, tc.want, func() {
				expr.WithMethodTable(expr.MethodTable{box: {m}})
			})
		})
	}
	require.PanicsWithValue(t, "expr: nil method receiver type", func() {
		expr.WithMethodTable(expr.MethodTable{nil: {}})
	})
	require.PanicsWithValue(t, "expr: expected function type for Error", func() {
		table := testMethodTable()
		table[reflect.TypeOf((*error)(nil)).Elem()][0].FuncType = nil
		expr.WithMethodTable(table)
	})
}

func TestMethodTableNilResolver(t *testing.T) {
	r := runtime.NewMethodResolver(nil)
	typ := reflect.TypeOf(mtBox{})
	require.Nil(t, r.Methods(typ))
	m, index, ok := r.Lookup(typ, "Format")
	require.False(t, ok)
	require.Zero(t, index)
	require.Equal(t, expr.MethodDesc{}, m)
}

func TestMethodTableInterfaceOrder(t *testing.T) {
	type first interface{ Format(string) string }
	type second interface{ Format(string) string }
	firstType := reflect.TypeOf((*first)(nil)).Elem()
	secondType := reflect.TypeOf((*second)(nil)).Elem()
	box := mtBox{"value:"}
	var selected reflect.Type
	entry := func(typ reflect.Type) []expr.MethodDesc {
		return []expr.MethodDesc{{
			Name: "Format", FuncType: reflect.TypeOf(box.Format),
			Bind: func(v any) any {
				selected = typ
				return v.(first).Format
			},
		}}
	}
	table := expr.MethodTable{secondType: entry(secondType), firstType: entry(firstType)}
	for i := 0; i < 64; i++ {
		selected = nil
		fn, ok := runtime.NewMethodResolver(table).Bind(box, "Format")
		require.True(t, ok)
		require.Equal(t, "value:x", fn.(func(string) string)("x"))
		require.Equal(t, firstType, selected)
	}
}

type mtOuter struct{ mtBox }
type mtEmbedded struct{ mtFormatter }
type mtFormatter interface{ Format(string) string }
type mtJoiner interface {
	Join(string, ...string) string
}
type mtWords string

func (w mtWords) Join(sep string, parts ...string) string {
	return string(w) + strings.Join(parts, sep)
}

func (w mtWords) Collect(args ...any) any { return append([]any{string(w)}, args...) }

func TestMethodTableParity(t *testing.T) {
	box := mtBox{"value:"}
	env := struct {
		Ptr      *mtBox
		Dyn      any
		Outer    mtOuter
		Embedded mtEmbedded
		Words    mtWords
		Joiner   mtJoiner
		Dynamic  any
	}{&box, &box, mtOuter{box}, mtEmbedded{box}, "words:", mtWords("iface:"), mtWords("dyn:")}
	table := testMethodTable()
	table[reflect.TypeOf(env.Outer)] = []expr.MethodDesc{{
		Name: "Format", FuncType: reflect.TypeOf(mtOuter.Format),
		Bind: func(v any) any { return v.(mtOuter).Format },
	}}
	table[reflect.TypeOf(env.Embedded)] = []expr.MethodDesc{{
		Name: "Format", FuncType: reflect.TypeOf(mtEmbedded.Format),
		Bind: func(v any) any { return v.(mtEmbedded).Format },
	}}
	table[reflect.TypeOf(env.Words)] = []expr.MethodDesc{
		{Name: "Join", FuncType: reflect.TypeOf(mtWords.Join), Bind: func(v any) any { return v.(mtWords).Join }},
		{Name: "Collect", FuncType: reflect.TypeOf(mtWords.Collect), Bind: func(v any) any { return v.(mtWords).Collect }},
	}
	table[reflect.TypeOf((*mtJoiner)(nil)).Elem()] = []expr.MethodDesc{{
		Name: "Join", FuncType: reflect.TypeOf(env.Joiner.Join),
		Bind: func(v any) any { return v.(mtJoiner).Join },
	}}
	for _, tc := range []struct {
		code string
		want any
	}{
		{"Ptr.Format('x')", "value:x"},
		{"Dyn.Format('x')", "value:x"},
		{"Outer.Format('x')", "value:x"},
		{"Embedded.Format('x')", "value:x"},
		{"Words.Join(',')", "words:"},
		{"Words.Join('/', 'x', 'y')", "words:x/y"},
		{"Joiner.Join('-', 'x', 'y')", "iface:x-y"},
		{"Dynamic.Join('.', 'x', 'y')", "dyn:x.y"},
		{"Words.Collect('x', 2, true)", []any{"words:", "x", 2, true}},
	} {
		t.Run(tc.code, func(t *testing.T) {
			for _, methods := range []expr.MethodTable{table, nil} {
				if methods == nil && !runtime.ReflectMethods {
					continue
				}
				p, err := expr.Compile(tc.code, expr.Env(env), expr.WithMethodTable(methods))
				require.NoError(t, err)
				if _, ok := tc.want.([]any); ok {
					require.Equal(t, vm.OpCallFast, p.Bytecode[len(p.Bytecode)-1])
				}
				out, err := expr.Run(p, env)
				require.NoError(t, err)
				require.Equal(t, tc.want, out)
			}
		})
	}
}

func TestMethodTableTypedNil(t *testing.T) {
	env := mtEnv{Dyn: (*mtBox)(nil)}
	for _, code := range []string{"Ptr.Prefix()", "Ptr.Format('x')", "Dyn.Format('x')"} {
		t.Run(code, func(t *testing.T) {
			for _, table := range []expr.MethodTable{testMethodTable(), nil} {
				if table == nil && !runtime.ReflectMethods {
					continue
				}
				p, err := expr.Compile(code, expr.Env(env), expr.WithMethodTable(table))
				require.NoError(t, err)
				_, err = expr.Run(p, env)
				want := "runtime error: invalid memory address or nil pointer dereference"
				if table == nil && code != "Ptr.Prefix()" {
					want = "value method github.com/expr-lang/expr_test.mtBox.Format called using nil *mtBox pointer"
				}
				require.EqualError(t, err, want+" (1:5)\n | "+code+"\n | ....^")
			}
		})
	}
}

func TestMethodTableExactReceiver(t *testing.T) {
	box := mtBox{"value:"}
	table := testMethodTable()
	ptr := reflect.TypeOf(&box)
	delete(table, ptr)
	p, err := expr.Compile("Format('x')", expr.Env(box), expr.WithMethodTable(table))
	require.NoError(t, err)
	_, err = expr.Run(p, &box)
	require.EqualError(t, err, "cannot fetch Format from *expr_test.mtBox (1:1)\n | Format('x')\n | ^")
	for _, methods := range []expr.MethodTable{testMethodTable(), nil} {
		if methods == nil && !runtime.ReflectMethods {
			continue
		}
		p, err = expr.Compile("Format('x')", expr.Env(box), expr.WithMethodTable(methods))
		require.NoError(t, err)
		out, err := expr.Run(p, &box)
		require.NoError(t, err)
		require.Equal(t, "value:x", out)
	}
}
