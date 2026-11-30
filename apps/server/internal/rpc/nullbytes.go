package rpc

import (
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// stripNullBytes removes the null bytes of every string of m, map keys
// included, recursively; bytes fields are left alone. PostgreSQL text
// cannot hold a null byte, so a request carrying one would otherwise fail
// when stored (lago NullByteGuard, which strips them as well).
func stripNullBytes(m protoreflect.Message) {
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case fd.IsMap():
			stripMap(fd, v.Map())
		case fd.IsList():
			l := v.List()
			for i := range l.Len() {
				switch fd.Kind() {
				case protoreflect.StringKind:
					if s := l.Get(i).String(); strings.ContainsRune(s, 0) {
						l.Set(i, protoreflect.ValueOfString(strip(s)))
					}
				case protoreflect.MessageKind, protoreflect.GroupKind:
					stripNullBytes(l.Get(i).Message())
				}
			}
		case fd.Kind() == protoreflect.StringKind:
			if s := v.String(); strings.ContainsRune(s, 0) {
				m.Set(fd, protoreflect.ValueOfString(strip(s)))
			}
		case fd.Kind() == protoreflect.MessageKind || fd.Kind() == protoreflect.GroupKind:
			stripNullBytes(v.Message())
		}
		return true
	})
}

// stripMap strips the keys and values of the map field fd.
func stripMap(fd protoreflect.FieldDescriptor, mp protoreflect.Map) {
	type entry struct {
		key protoreflect.MapKey
		val protoreflect.Value
	}
	var rekey []entry
	stringKeys := fd.MapKey().Kind() == protoreflect.StringKind
	mp.Range(func(k protoreflect.MapKey, v protoreflect.Value) bool {
		switch fd.MapValue().Kind() {
		case protoreflect.StringKind:
			if s := v.String(); strings.ContainsRune(s, 0) {
				v = protoreflect.ValueOfString(strip(s))
				mp.Set(k, v)
			}
		case protoreflect.MessageKind, protoreflect.GroupKind:
			stripNullBytes(v.Message())
		}
		if stringKeys && strings.ContainsRune(k.String(), 0) {
			rekey = append(rekey, entry{k, v})
		}
		return true
	})
	for _, e := range rekey {
		mp.Clear(e.key)
		mp.Set(protoreflect.ValueOfString(strip(e.key.String())).MapKey(), e.val)
	}
}

// strip removes the null bytes of s.
func strip(s string) string { return strings.ReplaceAll(s, "\x00", "") }
