package pine

import (
	"slices"
	"strings"
)

// Maps are kept as arrays are, among the machine's arrays, so that they
// roll back, are swept and are capped as arrays are: their keys and values
// in turn, [k0, v0, k1, v1, …], in the order put, as Pine keeps them.

// mapAt is the place of key's pair in the map a, -1 for none.
func mapAt(a []float64, key float64) int {
	for i := 0; i < len(a); i += 2 {
		if eqNa(a[i], key) {
			return i
		}
	}
	return -1
}

// mapParams are what the map functions take after the map.
var mapParams = map[string][]string{
	"put": {"key", "value"}, "get": {"key"}, "contains": {"key"}, "remove": {"key"}, "put_all": {"id2"},
	"size": nil, "keys": nil, "values": nil, "clear": nil, "copy": nil,
}

// mapCall compiles map.name(…), or recv.name(…) for a map recv;
// map.new<string,float>() comes as name new<string,float>.
func (c *compiler) mapCall(name string, recv *cx, x *callX, sc *scope) (cx, error) {
	c.s.arrays = true
	fn := "map." + name
	if types, ok := strings.CutPrefix(name, "new"); ok && recv == nil && (types == "" || types[0] == '<') {
		if types == "" {
			return cx{}, errAt(x.t, "map.new 要写明键和值的类型，如 map.new<string, float>()")
		}
		r, _, err := c.typeRef("map"+types, x.t)
		if err != nil {
			return cx{}, err
		}
		if _, err := c.args(x, nil, sc); err != nil {
			return cx{}, err
		}
		refs := r.elem == objPoint || c.types[r.elem] != nil
		out := numX(func(m *Machine) float64 { return m.newArray([]float64{}, refs) })
		out.ref = r
		return out, nil
	}
	params, ok := mapParams[name]
	if !ok {
		return cx{}, errAt(x.t, "OpenBar 不认识函数 %s", fn)
	}
	all := params
	if recv == nil {
		all = append([]string{"id"}, params...)
	}
	a, err := c.args(x, all, sc)
	if err != nil {
		return cx{}, err
	}
	if recv != nil {
		a = append([]cx{*recv}, a...)
	}
	id := a[0]
	if !given(id) || (!id.arr || id.coll != collMap) && !isNaX(id) {
		return cx{}, errAt(x.t, "%s 的第一个参数要是 map", fn)
	}
	rest := a[1:]
	for i, p := range params {
		switch p {
		case "key":
			rest[i], err = elemIn(id.key, rest[i], fn)
		case "value":
			rest[i], err = elemIn(id.elem, rest[i], fn)
		case "id2":
			if given(rest[i]) && (!rest[i].arr || rest[i].coll != collMap) {
				err = errAt(rest[i].tok, "%s 的参数 %s 不对", fn, p)
			}
		}
		if err != nil {
			return cx{}, err
		}
	}
	if err := need(x, rest, params, params...); err != nil {
		return cx{}, err
	}
	var key, val cx
	if len(rest) > 0 {
		key = rest[0]
	}
	if len(rest) > 1 || name == "put_all" {
		val = rest[len(rest)-1]
	}
	h, value := id.f, ref{elem: id.elem}
	switch name {
	case "size":
		return numX(func(m *Machine) float64 { return float64(len(m.array(h(m))) / 2) }), nil
	case "contains":
		return numX(func(m *Machine) float64 { return boolF(mapAt(m.array(h(m)), key.f(m)) >= 0) }), nil
	case "get":
		return elemOut(value, func(m *Machine) float64 {
			a := m.array(h(m))
			if i := mapAt(a, key.f(m)); i >= 0 {
				return a[i+1]
			}
			return nan
		}), nil
	case "put": // the value it replaced, na for none
		return elemOut(value, func(m *Machine) float64 {
			id := h(m)
			k, v := key.f(m), val.f(m)
			return m.mapPut(id, k, v)
		}), nil
	case "remove": // the value it held, na for none
		return elemOut(value, func(m *Machine) float64 {
			id := h(m)
			a := m.array(id)
			i := mapAt(a, key.f(m))
			if i < 0 {
				return nan
			}
			old := a[i+1]
			m.arrs.changing(int(id), -1, true)
			store(m, id, slices.Delete(a, i, i+2))
			return old
		}), nil
	case "clear":
		return cx{k: kVoid, f: func(m *Machine) float64 {
			id := h(m)
			m.arrs.changing(int(id), -1, true)
			store(m, id, m.array(id)[:0])
			return nan
		}}, nil
	case "put_all":
		return cx{k: kVoid, f: func(m *Machine) float64 {
			id, from := h(m), m.array(val.f(m))
			for i := 0; i < len(from); i += 2 {
				m.mapPut(id, from[i], from[i+1])
			}
			return nan
		}}, nil
	case "copy":
		out := numX(func(m *Machine) float64 {
			id := h(m)
			return m.newArray(slices.Clone(m.array(id)), m.arrs.refs[int(id)])
		})
		out.ref = id.ref
		return out, nil
	}
	// keys and values: arrays of them, in the order put.
	at, elem := 0, id.key
	if name == "values" {
		at, elem = 1, id.elem
	}
	refs := elem == objPoint || c.types[elem] != nil
	out := numX(func(m *Machine) float64 {
		a := m.array(h(m))
		v := make([]float64, 0, len(a)/2)
		for i := at; i < len(a); i += 2 {
			v = append(v, a[i])
		}
		return m.newArray(v, refs)
	})
	out.ref = ref{arr: true, elem: elem}
	return out, nil
}

// mapPut puts v at k in the map id, and gives the value it replaced.
func (m *Machine) mapPut(id, k, v float64) float64 {
	a := m.array(id)
	if i := mapAt(a, k); i >= 0 {
		old := a[i+1]
		m.arrs.changing(int(id), i+1, false)
		a[i+1] = v
		return old
	}
	m.arrs.changing(int(id), -1, false)
	store(m, id, append(a, k, v))
	return nan
}

func (c *compiler) matrixCall(name string, recv *cx, x *callX, sc *scope) (cx, error) {
	return cx{}, errAt(x.t, "OpenBar 不支持 %s（矩阵、map）", "matrix."+name)
}
