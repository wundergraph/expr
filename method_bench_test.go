//go:build go1.24

package expr_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/internal/testify/require"
)

func BenchmarkMethodCalls(b *testing.B) {
	date := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	env := struct {
		Date   time.Time
		Err    error
		Values map[string]any
	}{date, errors.New("missing"), map[string]any{"date": date}}
	opts := []expr.Option{expr.Env(env)}
	opts = append(opts, expr.WithMethodTable(expr.MethodTable{
		reflect.TypeOf(date): {{
			Name: "Year", FuncType: reflect.TypeOf(time.Time.Year),
			Bind: func(v any) any { return v.(time.Time).Year },
		}},
		reflect.TypeOf((*error)(nil)).Elem(): {{
			Name: "Error", FuncType: reflect.TypeOf(env.Err.Error),
			Bind: func(v any) any { return v.(error).Error },
		}},
	}))
	for _, tc := range []struct {
		name, code string
		want       any
	}{
		{"Struct", "Date.Year()", 2024},
		{"Interface", "Err.Error()", "missing"},
		{"Map", "Values['date'].Year()", 2024},
	} {
		b.Run(tc.name, func(b *testing.B) {
			p, err := expr.Compile(tc.code, opts...)
			require.NoError(b, err)
			out, err := expr.Run(p, env)
			require.NoError(b, err)
			require.Equal(b, tc.want, out)
			benchmarkMethod(b, "Compile", func() error {
				_, err := expr.Compile(tc.code, opts...)
				return err
			})
			benchmarkMethod(b, "Run", func() error {
				_, err := expr.Run(p, env)
				return err
			})
		})
	}
}

func benchmarkMethod(b *testing.B, name string, op func() error) {
	b.Run(name+"/Serial", func(b *testing.B) {
		require.NoError(b, op())
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			if err := op(); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run(name+"/Parallel", func(b *testing.B) {
		require.NoError(b, op())
		b.ReportAllocs()
		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				if err := op(); err != nil {
					b.Error(err)
					return
				}
			}
		})
	})
}
