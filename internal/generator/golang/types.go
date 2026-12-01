package golang

import (
	"fmt"
	"strings"

	"github.com/meerkat-io/bloom/strcase"
	"github.com/meerkat-io/disorder/internal/schema"
)

var goTypes = map[schema.Type]string{
	schema.TypeBool:      "bool",
	schema.TypeInt:       "int32",
	schema.TypeLong:      "int64",
	schema.TypeFloat:     "float32",
	schema.TypeDouble:    "float64",
	schema.TypeString:    "string",
	schema.TypeBytes:     "[]byte",
	schema.TypeTimestamp: "*time.Time",
}

func goType(typ *schema.TypeInfo) string {
	switch typ.Type {
	case schema.TypeArray:
		return fmt.Sprintf("[]%s", goType(typ.ElementType))
	case schema.TypeMap:
		return fmt.Sprintf("map[string]%s", goType(typ.ElementType))
	default:
		if typ.Type.IsPrimary() {
			return goTypes[typ.Type]
		}
	}
	// messages and enums are pointers, a union is an interface
	pointer := "*"
	if typ.Type == schema.TypeUnion {
		pointer = ""
	}
	if strings.Contains(typ.TypeRef, ".") {
		names := strings.Split(typ.TypeRef, ".")
		pkg := strcase.SnakeCase(names[len(names)-2])
		obj := strcase.PascalCase(names[len(names)-1])
		return fmt.Sprintf("%s%s.%s", pointer, pkg, obj)
	}
	return fmt.Sprintf("%s%s", pointer, strcase.PascalCase(typ.TypeRef))
}

// holdsUnion reports whether a field type is a union or a container of one.
func holdsUnion(typ *schema.TypeInfo) bool {
	if typ.Type == schema.TypeUnion {
		return true
	}
	return typ.ElementType != nil && holdsUnion(typ.ElementType)
}

// unionMessages returns the messages with a union-typed field. Plain
// encoding/json cannot decode those, so they get json.Marshaler and
// json.Unmarshaler methods that hand over to disorder.
func unionMessages(file *schema.File) []*schema.Message {
	var messages []*schema.Message
	for _, message := range file.Messages {
		for _, field := range message.Fields {
			if holdsUnion(field.Type) {
				messages = append(messages, message)
				break
			}
		}
	}
	return messages
}

// variantType returns the Go type name of a union variant, a message of the
// same package.
func variantType(variant *schema.Variant) string {
	names := strings.Split(variant.Qualified, ".")
	return strcase.PascalCase(names[len(names)-1])
}
