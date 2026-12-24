package detrt

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
)

// Keys returns the keys of m in an order that depends only on the seed. Go
// randomises map order itself, which would break replay.
func Keys[M ~map[K]V, K comparable, V any](m M) []K {
	type ranked struct {
		k K
		r sortKey
	}
	ks := make([]ranked, 0, len(m))
	for k := range m {
		ks = append(ks, ranked{k, rank(reflect.ValueOf(&k).Elem())})
	}
	slices.SortFunc(ks, func(a, b ranked) int {
		return cmp.Or(cmp.Compare(a.r.n, b.r.n), cmp.Compare(a.r.s, b.r.s))
	})
	s.rng.Shuffle(len(ks), func(i, j int) { ks[i], ks[j] = ks[j], ks[i] })
	out := make([]K, len(ks))
	for i := range ks {
		out[i] = ks[i].k
	}
	return out
}

type sortKey struct {
	n uint64
	s string
}

// rank gives a map key a stable position. A pointer has none of its own, since
// addresses change between runs, so a pointer to a struct is ranked by the
// creation number of the first channel it holds.
func rank(v reflect.Value) sortKey {
	switch v.Kind() {
	case reflect.String:
		return sortKey{s: v.String()}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return sortKey{n: uint64(v.Int()) ^ 1<<63}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return sortKey{n: v.Uint()}
	case reflect.Interface:
		if !v.IsNil() {
			return rank(v.Elem())
		}
	case reflect.Pointer:
		if id := chanID(v); id != 0 {
			return sortKey{n: id}
		}
	}
	panic(fmt.Sprintf("detrt: cannot order map keys of type %v", v.Type()))
}

func chanID(v reflect.Value) uint64 {
	if v.Kind() == reflect.Pointer && !v.IsNil() && v.Elem().Kind() == reflect.Struct {
		e := v.Elem()
		if e.Type().PkgPath() == "raftsim/detrt" && e.NumField() > 0 && e.Type().Field(0).Name == "id" {
			return e.Field(0).Uint()
		}
		for i := range e.NumField() {
			f := e.Field(i)
			if f.Kind() == reflect.Struct {
				f = f.Addr()
			}
			if id := chanID(f); id != 0 {
				return id
			}
		}
	}
	return 0
}
