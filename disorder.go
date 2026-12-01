package disorder

import (
	"bytes"
	"fmt"
	"reflect"
)

// Marshal returns the binary encoding of value.
func Marshal(value interface{}) ([]byte, error) {
	buffer := &bytes.Buffer{}
	encoder := NewEncoder(buffer)
	err := encoder.Encode(value)
	if err == nil {
		return buffer.Bytes(), nil
	}
	return nil, err
}

// Unmarshal decodes binary data into a newly allocated T and returns a pointer
// to it. T must be a non-pointer type, e.g. Unmarshal[User](data).
func Unmarshal[T any](data []byte) (*T, error) {
	value := new(T)
	if err := NewDecoder(bytes.NewBuffer(data)).Decode(value); err != nil {
		return nil, err
	}
	return value, nil
}

// MarshalJSON returns the JSON encoding of value. It is encoding/json, except
// that values holding unions get their discriminator entry (see RegisterUnion).
func MarshalJSON(value interface{}) ([]byte, error) {
	return marshalJSON(reflect.ValueOf(value))
}

// UnmarshalJSON decodes JSON data into a newly allocated T and returns a
// pointer to it. It is encoding/json, except that unions are decoded into the
// variant named by the discriminator entry (see RegisterUnion).
func UnmarshalJSON[T any](data []byte) (*T, error) {
	value := new(T)
	if err := unmarshalJSON(data, reflect.ValueOf(value).Elem()); err != nil {
		return nil, err
	}
	return value, nil
}

// UnmarshalJSONInto is UnmarshalJSON for an existing non-nil pointer. Generated
// json.Unmarshaler methods use it on a method-less alias of their own type.
func UnmarshalJSONInto(data []byte, target interface{}) error {
	value := reflect.ValueOf(target)
	if value.Kind() != reflect.Ptr || value.IsNil() {
		return fmt.Errorf("decode target must be a non-nil pointer")
	}
	return unmarshalJSON(data, value.Elem())
}
