//go:build !expr_no_reflect

package expr_test

import (
	"reflect"
	"testing"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/checker/nature"
	"github.com/expr-lang/expr/internal/testify/require"
	"github.com/expr-lang/expr/vm/runtime"
)

func TestMethodTableReflection(t *testing.T) {
	box := mtBox{"value:"}
	env := mtEnv{Box: box, Dyn: box}
	for _, opts := range [][]expr.Option{
		{expr.Env(env)},
		{expr.Env(env), expr.WithMethodTable(expr.MethodTable{}), expr.WithMethodTable(nil)},
	} {
		for _, code := range []string{"Box.Hidden()", "Dyn.Hidden()", "let f = get(Dyn, 'Hidden'); f()"} {
			p, err := expr.Compile(code, opts...)
			require.NoError(t, err)
			out, err := expr.Run(p, env)
			require.NoError(t, err)
			require.Equal(t, "hidden", out)
		}
	}

	c := new(nature.Cache)
	n := c.NatureOf(box)
	m, ok := reflect.TypeOf(box).MethodByName("Format")
	require.True(t, ok)
	require.Equal(t, reflect.TypeOf(box).NumMethod(), n.NumMethods(c))
	fn := n.All(c)["Format"]
	require.True(t, fn.Method)
	require.Equal(t, m.Index, fn.MethodIndex)
	require.Equal(t, m.Type, fn.Type)
	f := runtime.FetchMethod(box, &runtime.Method{Index: m.Index, Name: m.Name})
	require.Equal(t, "value:ok", f.(func(string) string)("ok"))
}

func TestMethodTableDefaultCache(t *testing.T) {
	n := nature.FromType(reflect.TypeOf((*error)(nil)).Elem())
	require.True(t, n.IsAny(nil))
	c := new(nature.Cache)
	require.False(t, n.IsAny(c))
	c.Resolver = runtime.NewMethodResolver(expr.MethodTable{})
	require.False(t, n.IsAny(c))
	require.Equal(t, 0, n.NumMethods(c))
	_, ok := n.MethodByName(c, "Error")
	require.False(t, ok)
	c.Resolver = nil
	_, ok = n.MethodByName(c, "Error")
	require.True(t, ok)
}
