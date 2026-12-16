package runtime

import (
	"reflect"
	"sort"
)

// MethodDesc describes an exported method. FuncType is the method expression
// type for a concrete receiver (including the receiver as its first argument)
// or the method signature for an interface (without a receiver).
type MethodDesc struct {
	Name     string
	FuncType reflect.Type
	// Bind must return the actual Go method value. A value method on a nil
	// *T can panic here with "invalid memory address or nil pointer dereference".
	// Reflection reports "value method T.M called using nil *T pointer" at call time.
	Bind func(any) any
}

// MethodTable lists the available methods of each receiver type, in index order.
type MethodTable map[reflect.Type][]MethodDesc

// MethodResolver indexes a read-only table. A nil resolver selects the build's default lookup.
type MethodResolver struct {
	table      MethodTable
	index      map[reflect.Type]map[string]int
	interfaces map[string][]reflect.Type
}

// NewMethodResolver validates and indexes table for use by multiple programs.
func NewMethodResolver(table MethodTable) *MethodResolver {
	if table == nil {
		return nil
	}
	r := &MethodResolver{
		table:      table,
		index:      make(map[reflect.Type]map[string]int, len(table)),
		interfaces: make(map[string][]reflect.Type),
	}
	for t, methods := range table {
		if t == nil {
			panic("expr: nil method receiver type")
		}
		index := make(map[string]int, len(methods))
		r.index[t] = index
		for i, m := range methods {
			switch {
			case m.Name == "":
				panic("expr: empty method name")
			case m.Bind == nil:
				panic("expr: nil Bind for " + m.Name)
			case m.FuncType == nil || m.FuncType.Kind() != reflect.Func:
				panic("expr: expected function type for " + m.Name)
			case t.Kind() == reflect.Interface:
				r.interfaces[m.Name] = append(r.interfaces[m.Name], t)
			case m.FuncType.NumIn() == 0 || m.FuncType.In(0) != t:
				panic("expr: invalid receiver for " + m.Name)
			}
			index[m.Name] = i
		}
	}
	key := func(t reflect.Type) string { return t.PkgPath() + "\x00" + t.Name() + "\x00" + t.String() }
	for _, types := range r.interfaces {
		sort.Slice(types, func(i, j int) bool { return key(types[i]) < key(types[j]) })
	}
	return r
}

// Methods returns the declared methods of a single receiver type.
func (r *MethodResolver) Methods(t reflect.Type) []MethodDesc {
	if r == nil {
		return nil
	}
	return r.table[t]
}

// Lookup finds a method declared for exactly t.
func (r *MethodResolver) Lookup(t reflect.Type, name string) (MethodDesc, int, bool) {
	if r != nil {
		if i, ok := r.index[t][name]; ok {
			return r.table[t][i], i, true
		}
	}
	return MethodDesc{}, 0, false
}

// Bind looks up a method before ordinary field or map access. An interface
// receiver arrives at run time as its concrete value.
func (r *MethodResolver) Bind(from, key any) (any, bool) {
	name, ok := key.(string)
	if !ok || from == nil {
		return nil, false
	}
	t := reflect.TypeOf(from)
	if r == nil {
		if ReflectMethods && t.NumMethod() > 0 {
			if m := reflect.ValueOf(from).MethodByName(name); m.IsValid() {
				return m.Interface(), true
			}
		}
		return nil, false
	}
	if m, _, ok := r.Lookup(t, name); ok {
		return m.Bind(from), true
	}
	for _, iface := range r.interfaces[name] {
		if t.Implements(iface) {
			m, _, _ := r.Lookup(iface, name)
			return m.Bind(from), true
		}
	}
	return nil, false
}
