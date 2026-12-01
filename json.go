package disorder

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
)

// encoding/json cannot decode into an interface and has no hook for adding the
// discriminator of a union, so values whose type can hold a union are walked
// here: slices, maps, pointers and structs are handled by reflection, and
// everything else (including all types without unions) goes to encoding/json.
// A type implementing json.Marshaler or json.Unmarshaler is left to its own
// methods, which is how generated code hooks plain encoding/json into this walk.

var (
	marshalerType   = reflect.TypeOf((*json.Marshaler)(nil)).Elem()
	unmarshalerType = reflect.TypeOf((*json.Unmarshaler)(nil)).Elem()
)

func marshalJSON(value reflect.Value) ([]byte, error) {
	if isNull(value) {
		return []byte("null"), nil
	}
	if !containsUnion(value.Type()) {
		return json.Marshal(value.Interface())
	}
	if value.Kind() == reflect.Interface {
		if union := lookupUnion(value.Type()); union != nil {
			return marshalUnionJSON(value, union)
		}
	}
	if value.Type().Implements(marshalerType) || (value.CanAddr() && reflect.PtrTo(value.Type()).Implements(marshalerType)) {
		return json.Marshal(value.Interface())
	}

	switch value.Kind() {
	case reflect.Ptr, reflect.Interface:
		return marshalJSON(value.Elem())

	case reflect.Slice, reflect.Array:
		buffer := bytes.NewBufferString("[")
		for i := 0; i < value.Len(); i++ {
			if i > 0 {
				buffer.WriteByte(',')
			}
			element, err := marshalJSON(value.Index(i))
			if err != nil {
				return nil, err
			}
			buffer.Write(element)
		}
		buffer.WriteByte(']')
		return buffer.Bytes(), nil

	case reflect.Map:
		if value.Type().Key().Kind() != reflect.String {
			return nil, fmt.Errorf("map key type must be string")
		}
		keys := value.MapKeys()
		sort.Slice(keys, func(i, j int) bool { return keys[i].String() < keys[j].String() })
		buffer := bytes.NewBufferString("{")
		for i, key := range keys {
			if i > 0 {
				buffer.WriteByte(',')
			}
			if err := writeJSONEntry(buffer, key.String(), value.MapIndex(key)); err != nil {
				return nil, err
			}
		}
		buffer.WriteByte('}')
		return buffer.Bytes(), nil

	case reflect.Struct:
		buffer := &bytes.Buffer{}
		if err := marshalStructJSON(buffer, value, "", ""); err != nil {
			return nil, err
		}
		return buffer.Bytes(), nil
	}
	return nil, fmt.Errorf("unsupported type: %s", value.Type())
}

// marshalUnionJSON writes the variant of a union interface value as an object
// with the discriminator entry first.
func marshalUnionJSON(value reflect.Value, union *unionInfo) ([]byte, error) {
	concrete := value.Elem()
	if isNull(concrete) {
		return []byte("null"), nil
	}
	variant, err := union.variantName(concrete.Type())
	if err != nil {
		return nil, err
	}
	buffer := &bytes.Buffer{}
	if err := marshalStructJSON(buffer, concrete.Elem(), union.tag, variant); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// marshalStructJSON writes a struct as a JSON object using the disorder keys,
// preceded by the entry tagKey: tagValue when tagKey is set.
func marshalStructJSON(buffer *bytes.Buffer, value reflect.Value, tagKey, tagValue string) error {
	info, err := getStructInfo(value.Type())
	if err != nil {
		return err
	}
	buffer.WriteByte('{')
	first := true
	if tagKey != "" {
		if _, clash := info.fieldsMap[tagKey]; clash {
			return fmt.Errorf("struct %s has a field named like the union tag \"%s\"", value.Type(), tagKey)
		}
		if err := writeJSONEntry(buffer, tagKey, reflect.ValueOf(tagValue)); err != nil {
			return err
		}
		first = false
	}
	for _, field := range info.fieldsList {
		if field.omitEmpty && isEmptyValue(value.Field(field.index)) {
			continue
		}
		if !first {
			buffer.WriteByte(',')
		}
		first = false
		if err := writeJSONEntry(buffer, field.key, value.Field(field.index)); err != nil {
			return fmt.Errorf("encode field \"%s\" of struct \"%s\" failed: %s", field.key, value.Type(), err)
		}
	}
	buffer.WriteByte('}')
	return nil
}

func writeJSONEntry(buffer *bytes.Buffer, key string, value reflect.Value) error {
	name, err := json.Marshal(key)
	if err != nil {
		return err
	}
	data, err := marshalJSON(value)
	if err != nil {
		return err
	}
	buffer.Write(name)
	buffer.WriteByte(':')
	buffer.Write(data)
	return nil
}

// unmarshalJSON decodes data into value, which must be settable.
func unmarshalJSON(data []byte, value reflect.Value) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		value.Set(reflect.Zero(value.Type()))
		return nil
	}
	if !containsUnion(value.Type()) {
		return json.Unmarshal(data, value.Addr().Interface())
	}
	if value.Kind() == reflect.Interface {
		if union := lookupUnion(value.Type()); union != nil {
			return unmarshalUnionJSON(data, value, union)
		}
	}
	if reflect.PtrTo(value.Type()).Implements(unmarshalerType) {
		return json.Unmarshal(data, value.Addr().Interface())
	}

	switch value.Kind() {
	case reflect.Ptr:
		element := reflect.New(value.Type().Elem())
		if err := unmarshalJSON(data, element.Elem()); err != nil {
			return err
		}
		value.Set(element)
		return nil

	case reflect.Slice:
		var items []json.RawMessage
		if err := json.Unmarshal(data, &items); err != nil {
			return err
		}
		slice := reflect.MakeSlice(value.Type(), len(items), len(items))
		for i, item := range items {
			if err := unmarshalJSON(item, slice.Index(i)); err != nil {
				return fmt.Errorf("element %d: %s", i, err)
			}
		}
		value.Set(slice)
		return nil

	case reflect.Map:
		if value.Type().Key().Kind() != reflect.String {
			return fmt.Errorf("map key type must be string")
		}
		var items map[string]json.RawMessage
		if err := json.Unmarshal(data, &items); err != nil {
			return err
		}
		result := reflect.MakeMapWithSize(value.Type(), len(items))
		for key, item := range items {
			element := reflect.New(value.Type().Elem()).Elem()
			if err := unmarshalJSON(item, element); err != nil {
				return fmt.Errorf("map element \"%s\": %s", key, err)
			}
			result.SetMapIndex(reflect.ValueOf(key).Convert(value.Type().Key()), element)
		}
		value.Set(result)
		return nil

	case reflect.Struct:
		var items map[string]json.RawMessage
		if err := json.Unmarshal(data, &items); err != nil {
			return err
		}
		return unmarshalStructJSON(items, value)
	}
	return fmt.Errorf("unsupported type: %s", value.Type())
}

func unmarshalStructJSON(items map[string]json.RawMessage, value reflect.Value) error {
	info, err := getStructInfo(value.Type())
	if err != nil {
		return err
	}
	for _, field := range info.fieldsList {
		item, exists := items[field.key]
		if !exists {
			continue
		}
		if err := unmarshalJSON(item, value.Field(field.index)); err != nil {
			return fmt.Errorf("decode field \"%s\" of struct \"%s\" failed: %s", field.key, value.Type(), err)
		}
	}
	return nil
}

func unmarshalUnionJSON(data []byte, value reflect.Value, union *unionInfo) error {
	var items map[string]json.RawMessage
	if err := json.Unmarshal(data, &items); err != nil {
		return err
	}
	raw, exists := items[union.tag]
	if !exists {
		return fmt.Errorf("union %s: missing tag \"%s\"", union.name, union.tag)
	}
	var variant string
	if err := json.Unmarshal(raw, &variant); err != nil {
		return fmt.Errorf("union %s: tag \"%s\" must be a string", union.name, union.tag)
	}
	typ, err := union.variantType(variant)
	if err != nil {
		return err
	}
	element := reflect.New(typ)
	if err := unmarshalStructJSON(items, element.Elem()); err != nil {
		return err
	}
	value.Set(element)
	return nil
}

// isEmptyValue follows the encoding/json definition of "empty" for omitempty.
func isEmptyValue(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return value.Len() == 0
	case reflect.Bool:
		return !value.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return value.Int() == 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return value.Uint() == 0
	case reflect.Float32, reflect.Float64:
		return value.Float() == 0
	case reflect.Interface, reflect.Ptr:
		return value.IsNil()
	}
	return false
}
