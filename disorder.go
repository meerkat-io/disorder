package disorder

import (
	"bytes"
	"encoding/json"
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

// MarshalJSON returns the JSON encoding of value, using encoding/json.
func MarshalJSON(value interface{}) ([]byte, error) {
	return json.Marshal(value)
}

// UnmarshalJSON decodes JSON data into a newly allocated T and returns a
// pointer to it, using encoding/json.
func UnmarshalJSON[T any](data []byte) (*T, error) {
	value := new(T)
	if err := json.Unmarshal(data, value); err != nil {
		return nil, err
	}
	return value, nil
}
