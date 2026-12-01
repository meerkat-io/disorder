package schema

// Type is the kind of a schema type.
type Type byte

const (
	TypeUndefined Type = 0

	TypeBool   Type = 1
	TypeInt    Type = 2
	TypeLong   Type = 3
	TypeFloat  Type = 4
	TypeDouble Type = 5
	TypeBytes  Type = 6

	TypeString    Type = 11
	TypeTimestamp Type = 12
	TypeEnum      Type = 13

	TypeArray  Type = 21
	TypeMap    Type = 22
	TypeObject Type = 23
	// TypeUnion is schema-only: on the wire a union value is an object that
	// carries a discriminator key.
	TypeUnion Type = 24
)

// IsPrimary reports whether t is a scalar type declared by name in a schema.
func (t Type) IsPrimary() bool {
	return t >= TypeBool && t <= TypeTimestamp
}

// PrimaryTypes maps the type names usable in a schema to their Type.
var PrimaryTypes = map[string]Type{
	"bool":      TypeBool,
	"int":       TypeInt,
	"long":      TypeLong,
	"float":     TypeFloat,
	"double":    TypeDouble,
	"bytes":     TypeBytes,
	"string":    TypeString,
	"timestamp": TypeTimestamp,
}

// TypeInfo describes a field type. TypeRef is the name as written for message
// and enum references; Qualified is the resolved "package.name".
type TypeInfo struct {
	Type        Type
	TypeRef     string
	Qualified   string
	ElementType *TypeInfo
}

type Field struct {
	Name string
	Type *TypeInfo
}

type Message struct {
	Name   string
	Fields []*Field
}

type Enum struct {
	Name   string
	Values []string
}

// DefaultUnionTag is the discriminator key used when a union does not set one.
const DefaultUnionTag = "type"

// Variant is one case of a union: Name is the discriminator value, TypeRef the
// message as written and Qualified the resolved "package.name".
type Variant struct {
	Name      string
	TypeRef   string
	Qualified string
}

// Union is a tagged union of messages. A value is encoded as the variant
// message's object plus a discriminator entry (key Tag, value the variant name).
type Union struct {
	Name     string
	Tag      string
	Variants []*Variant
}

type File struct {
	FilePath string
	Package  string
	Imports  []string
	Options  map[string]string

	Enums    []*Enum
	Messages []*Message
	Unions   []*Union

	AbsImports map[string]bool
}
