package jsondiff

import (
	"encoding/json"
	"math"
	"reflect"
)

// Hashes only select a bucket. Equality with its representative defines an ID.
type fingerprint struct {
	hash   uint64
	weight int64
}

func (s *diffState) hashString(v string) uint64 {
	h := uint64(14695981039346656037)
	for len(v) > 0 {
		n := min(len(v), chunk)
		s.pollBytes(n)
		for i := 0; i < n; i++ {
			h = (h ^ uint64(v[i])) * 1099511628211
		}
		v = v[n:]
	}
	return h
}

func (s *diffState) fingerprint(v any) fingerprint {
	if !s.spend(1) {
		return fingerprint{}
	}
	f := fingerprint{weight: 1}
	switch x := v.(type) {
	case string:
		if s.spend(int64(len(x))) {
			f.hash = s.hashString(x)
			f.weight += int64(len(x))
		}
	case json.Number:
		if s.spend(int64(len(x))) {
			f.hash = s.hashString(string(x)) ^ 0x8000000000000000
			f.weight += int64(len(x))
		}
	case int:
		f.hash = uint64(x)
	case int8, int16, int32, int64:
		f.hash = uint64(reflect.ValueOf(x).Int())
	case uint, uint8, uint16, uint32, uint64:
		f.hash = reflect.ValueOf(x).Uint()
	case float32:
		if x != 0 {
			f.hash = uint64(math.Float32bits(x))
		}
	case float64:
		if x != 0 {
			f.hash = math.Float64bits(x)
		}
	case bool:
		if x {
			f.hash = 1
		}
	case []any:
		f.hash = 17
		for _, child := range x {
			if s.budget == 0 {
				break
			}
			c := s.fingerprint(child)
			f.hash = f.hash*1099511628211 + c.hash
			f.weight += c.weight
		}
	case map[string]any:
		f.hash = 31
		for key, child := range x {
			if s.budget == 0 || !s.spend(int64(len(key))) {
				break
			}
			c := s.fingerprint(child)
			// Mix each key with its own value before the commutative sum.
			h := s.hashString(key) ^ c.hash
			f.hash += h * (h + 3)
			f.weight += int64(len(key)) + c.weight
		}
	}
	return f
}

type element struct {
	id   int
	cost int64
}

func canonical(s *diffState, a, b []any) ([]element, []element) {
	type representative struct {
		value any
		id    int
	}
	buckets := make(map[fingerprint][]representative)
	next := 0
	ids := func(values []any) []element {
		if int64(len(values)) > s.budget {
			s.budget = 0
			return nil
		}
		s.large(len(values))
		result := make([]element, len(values))
		for i, v := range values {
			f := s.fingerprint(v)
			if s.budget == 0 {
				return nil
			}
			id := 0
			for _, r := range buckets[f] {
				if !s.spend(f.weight) {
					return nil
				}
				if jsonEqual(s, v, r.value) {
					id = r.id
					break
				}
			}
			if id == 0 {
				next++
				id = next
				buckets[f] = append(buckets[f], representative{v, id})
			}
			result[i] = element{id, f.weight + 8}
		}
		return result
	}
	return ids(a), ids(b)
}

// Match duplicate IDs in input order. Reserve half the remaining work for
// alignment and later fields, even when all IDs are distinct.
func maybeMoved(s *diffState, out Diff, l, r []candidate) (Diff, []candidate, []candidate) {
	floor := s.budget - s.budget/2
	queues := make(map[int][]int)
	for j, y := range r {
		if s.budget <= floor {
			return out, l, r
		}
		s.spend(1)
		queues[y.id] = append(queues[y.id], j)
	}
	free := l[:0]
	for _, x := range l {
		s.tick()
		if s.budget > floor {
			s.spend(1)
			if q := queues[x.id]; len(q) > 0 {
				y := &r[q[0]]
				queues[x.id] = q[1:]
				if x.index != y.index {
					out = append(out, NewMoved(Index(x.index), Index(y.index), x.value))
					y.id = 0
					continue
				}
			}
		}
		free = append(free, x)
	}
	remaining := r[:0]
	for _, y := range r {
		s.tick()
		if y.id != 0 {
			remaining = append(remaining, y)
		}
	}
	return out, free, remaining
}
