// Command methods reports live heap bytes with one compiled program retained.
package main

import (
	"fmt"
	"reflect"
	"runtime"
	"time"

	"github.com/expr-lang/expr"
)

func main() {
	env := struct{ Date time.Time }{time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)}
	opts := []expr.Option{expr.Env(env)}
	opts = append(opts, expr.WithMethodTable(expr.MethodTable{
		reflect.TypeOf(env.Date): {{
			Name: "Year", FuncType: reflect.TypeOf(time.Time.Year),
			Bind: func(v any) any { return v.(time.Time).Year },
		}},
	}))
	p, err := expr.Compile("Date.Year()", opts...)
	if err != nil {
		panic(err)
	}
	for i := 0; i < 100; i++ {
		out, err := expr.Run(p, env)
		if err != nil {
			panic(err)
		}
		if out != 2024 {
			panic(out)
		}
	}
	runtime.GC()
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	runtime.KeepAlive(p)
	fmt.Println(stats.HeapAlloc)
}
