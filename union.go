package disorder

import (
	"fmt"
	"reflect"
	"sync"
)

// unionInfo describes a registered union: an interface type whose values are
// one of several struct pointers, told apart by a discriminator entry.
type unionInfo struct {
	name     string                  // interface type name, for error messages
	tag      string                  // discriminator key
	variants map[string]reflect.Type // discriminator value -> struct type
	names    map[reflect.Type]string // pointer type -> discriminator value
}

var (
	unions      = map[reflect.Type]*unionInfo{}
	unionsMutex sync.RWMutex
	// unionCache caches containsUnion results, reset by RegisterUnion.
	unionCache sync.Map
)

// RegisterUnion registers interface type U as a union. tag is the key of the
// discriminator entry, variants maps each discriminator value to a typed nil
// pointer of the variant struct:
//
//	disorder.RegisterUnion("type", map[string]Animal{
//		"dog": (*Dog)(nil),
//		"cat": (*Cat)(nil),
//	})
//
// A union value is encoded as the variant's object plus the discriminator
// entry, written first, as an enum in binary and as a string in JSON. Decoding
// fails on a missing or unknown discriminator. It panics on invalid
// registrations, so it is meant to be called from init.
//
// To encode a union value as the root, pass a pointer to the interface
// (Marshal(&animal)): a bare *Dog carries no union information.
func RegisterUnion[U any](tag string, variants map[string]U) {
	typ := reflect.TypeOf((*U)(nil)).Elem()
	if typ.Kind() != reflect.Interface || typ.PkgPath() == "" {
		panic(fmt.Sprintf("disorder: union type %s must be a named interface", typ))
	}
	if tag == "" || len(tag) > 255 {
		panic(fmt.Sprintf("disorder: union %s: invalid tag %q", typ, tag))
	}
	if len(variants) == 0 {
		panic(fmt.Sprintf("disorder: union %s has no variants", typ))
	}
	info := &unionInfo{
		name:     typ.String(),
		tag:      tag,
		variants: map[string]reflect.Type{},
		names:    map[reflect.Type]string{},
	}
	for name, variant := range variants {
		if name == "" || len(name) > 255 {
			panic(fmt.Sprintf("disorder: union %s: invalid variant name %q", typ, name))
		}
		ptr := reflect.TypeOf(variant)
		if ptr == nil || ptr.Kind() != reflect.Ptr || ptr.Elem().Kind() != reflect.Struct {
			panic(fmt.Sprintf("disorder: union %s: variant %q must be a pointer to a struct", typ, name))
		}
		if other, exists := info.names[ptr]; exists {
			panic(fmt.Sprintf("disorder: union %s: %s is registered as both %q and %q", typ, ptr, other, name))
		}
		fields, err := getStructInfo(ptr.Elem())
		if err != nil {
			panic(fmt.Sprintf("disorder: union %s: %s", typ, err))
		}
		if _, clash := fields.fieldsMap[tag]; clash {
			panic(fmt.Sprintf("disorder: union %s: variant %s has a field named like the tag %q", typ, ptr, tag))
		}
		info.variants[name] = ptr.Elem()
		info.names[ptr] = name
	}

	unionsMutex.Lock()
	defer unionsMutex.Unlock()
	if _, exists := unions[typ]; exists {
		panic(fmt.Sprintf("disorder: union %s is already registered", typ))
	}
	unions[typ] = info
	unionCache.Range(func(key, _ interface{}) bool {
		unionCache.Delete(key)
		return true
	})
}

func lookupUnion(typ reflect.Type) *unionInfo {
	if typ.Kind() != reflect.Interface {
		return nil
	}
	unionsMutex.RLock()
	defer unionsMutex.RUnlock()
	return unions[typ]
}

// variantName returns the discriminator value of the concrete value held by a
// union interface value.
func (u *unionInfo) variantName(concrete reflect.Type) (string, error) {
	name, ok := u.names[concrete]
	if !ok {
		return "", fmt.Errorf("type %s is not a variant of union %s", concrete, u.name)
	}
	return name, nil
}

func (u *unionInfo) variantType(name string) (reflect.Type, error) {
	typ, ok := u.variants[name]
	if !ok {
		return nil, fmt.Errorf("unknown variant %q of union %s", name, u.name)
	}
	return typ, nil
}

// containsUnion reports whether values of typ can hold a union, directly or
// through slices, arrays, maps, pointers and struct fields.
func containsUnion(typ reflect.Type) bool {
	if cached, ok := unionCache.Load(typ); ok {
		return cached.(bool)
	}
	result := containsUnionWalk(typ, map[reflect.Type]bool{})
	unionCache.Store(typ, result)
	return result
}

func containsUnionWalk(typ reflect.Type, visiting map[reflect.Type]bool) bool {
	if visiting[typ] {
		return false
	}
	visiting[typ] = true
	switch typ.Kind() {
	case reflect.Interface:
		return lookupUnion(typ) != nil
	case reflect.Ptr, reflect.Slice, reflect.Array, reflect.Map:
		return containsUnionWalk(typ.Elem(), visiting)
	case reflect.Struct:
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			if field.PkgPath != "" && !field.Anonymous {
				continue
			}
			if containsUnionWalk(field.Type, visiting) {
				return true
			}
		}
	}
	return false
}
