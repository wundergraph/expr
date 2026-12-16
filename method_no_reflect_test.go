//go:build expr_no_reflect

package expr_test

import (
	"reflect"
	"testing"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/checker/nature"
	"github.com/expr-lang/expr/docgen"
	"github.com/expr-lang/expr/internal/testify/assert"
	"github.com/expr-lang/expr/internal/testify/require"
	"github.com/expr-lang/expr/vm/runtime"
)

func TestMethodTableWithoutReflection(t *testing.T) {
	_, err := expr.Compile("Box.Format('x')", expr.Env(mtEnv{}))
	require.EqualError(t, err, "type expr_test.mtBox has no method Format (1:5)\n | Box.Format('x')\n | ....^")
	out, err := expr.Eval("get(Dyn, 'Format')", mtEnv{Dyn: mtBox{}})
	require.NoError(t, err)
	require.Nil(t, out)
	_, err = expr.Eval("Box.Format('x')", mtEnv{})
	require.EqualError(t, err, "cannot fetch Format from expr_test.mtBox (1:5)\n | Box.Format('x')\n | ....^")
	for _, n := range []nature.Nature{nature.NatureOf(mtBox{}), nature.FromType(reflect.TypeOf(mtBox{}))} {
		_, found := n.MethodByName(nil, "Format")
		require.False(t, found)
	}
	assert.PanicsWithValue(t, "cannot fetch Format from expr_test.mtBox", func() {
		runtime.Fetch(mtBox{}, "Format")
	})
	c := new(nature.Cache)
	n := c.NatureOf(mtBox{})
	require.Equal(t, 0, n.NumMethods(c))
	require.Len(t, n.All(c), 0)
	assert.PanicsWithValue(t, "cannot fetch Format from expr_test.mtBox", func() {
		runtime.FetchMethod(mtBox{}, &runtime.Method{Name: "Format"})
	})
}

func TestMethodTableDocgenWithoutReflection(t *testing.T) {
	doc := docgen.CreateDoc(mtEnv{})
	require.NotContains(t, doc.Variables, docgen.Identifier("IsFlag"))
	require.Equal(t, docgen.TypeName("mtBox"), doc.Variables["Box"].Name)
	require.Empty(t, doc.Types["mtBox"].Fields)
}
