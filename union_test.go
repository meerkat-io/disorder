package disorder_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/meerkat-io/disorder"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type Animal interface{ isAnimal() }

type Dog struct {
	Name  string `disorder:"name" json:"name"`
	Breed string `disorder:"breed" json:"breed"`
}

type Cat struct {
	Name  string `disorder:"name" json:"name"`
	Lives int32  `disorder:"lives" json:"lives"`
}

// Owner is a variant that itself holds a union.
type Owner struct {
	Pet Animal `disorder:"pet" json:"pet"`
}

func (*Dog) isAnimal()   {}
func (*Cat) isAnimal()   {}
func (*Owner) isAnimal() {}

type Zoo struct {
	Animals []Animal            `disorder:"animals" json:"animals"`
	Star    Animal              `disorder:"star" json:"star"`
	ByName  map[string]Animal   `disorder:"by_name" json:"by_name"`
	Nested  []map[string]Animal `disorder:"nested" json:"nested"`
	Count   int32               `disorder:"count" json:"count"`
}

func init() {
	disorder.RegisterUnion("type", map[string]Animal{
		"dog":   (*Dog)(nil),
		"cat":   (*Cat)(nil),
		"owner": (*Owner)(nil),
	})
}

func newZoo() *Zoo {
	return &Zoo{
		Animals: []Animal{&Dog{Name: "rex", Breed: "lab"}, &Cat{Name: "tom", Lives: 9}, &Owner{Pet: &Cat{Name: "kit", Lives: 7}}},
		Star:    &Cat{Name: "star", Lives: 1},
		ByName:  map[string]Animal{"a": &Dog{Name: "a"}, "b": &Cat{Name: "b"}},
		Nested:  []map[string]Animal{{"x": &Dog{Name: "x"}}},
		Count:   3,
	}
}

func TestUnionBinaryRoundTrip(t *testing.T) {
	data, err := disorder.Marshal(newZoo())
	require.NoError(t, err)
	out, err := disorder.Unmarshal[Zoo](data)
	require.NoError(t, err)
	assert.Equal(t, newZoo(), out)
}

func TestUnionJSONRoundTrip(t *testing.T) {
	data, err := disorder.MarshalJSON(newZoo())
	require.NoError(t, err)
	assert.Contains(t, string(data), `{"type":"dog","name":"rex","breed":"lab"}`)
	assert.Contains(t, string(data), `"star":{"type":"cat","name":"star","lives":1}`)

	out, err := disorder.UnmarshalJSON[Zoo](data)
	require.NoError(t, err)
	assert.Equal(t, newZoo(), out)
}

func TestUnionJSONAnyKeyOrder(t *testing.T) {
	out, err := disorder.UnmarshalJSON[Zoo]([]byte(`{"star":{"lives":2,"name":"n","type":"cat"},"unknown":1}`))
	require.NoError(t, err)
	assert.Equal(t, &Cat{Name: "n", Lives: 2}, out.Star)
}

func TestUnionNilValues(t *testing.T) {
	zoo := &Zoo{Animals: []Animal{nil, (*Dog)(nil)}, Count: 1}
	data, err := disorder.Marshal(zoo)
	require.NoError(t, err)
	out, err := disorder.Unmarshal[Zoo](data)
	require.NoError(t, err)
	assert.Nil(t, out.Star)
	assert.Empty(t, out.Animals) // nil elements are skipped, like nil pointers

	js, err := disorder.MarshalJSON(zoo)
	require.NoError(t, err)
	assert.JSONEq(t, `{"animals":[null,null],"star":null,"by_name":null,"nested":null,"count":1}`, string(js))
	back, err := disorder.UnmarshalJSON[Zoo](js)
	require.NoError(t, err)
	assert.Equal(t, []Animal{nil, nil}, back.Animals)
}

func TestUnionRootThroughInterfacePointer(t *testing.T) {
	var animal Animal = &Dog{Name: "root", Breed: "pug"}

	data, err := disorder.Marshal(&animal)
	require.NoError(t, err)
	out, err := disorder.Unmarshal[Animal](data)
	require.NoError(t, err)
	assert.Equal(t, animal, *out)

	js, err := disorder.MarshalJSON(&animal)
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"dog","name":"root","breed":"pug"}`, string(js))
	back, err := disorder.UnmarshalJSON[Animal](js)
	require.NoError(t, err)
	assert.Equal(t, animal, *back)
}

func TestUnionBinaryIsPlainObject(t *testing.T) {
	var animal Animal = &Dog{Name: "d"}
	data, err := disorder.Marshal(&animal)
	require.NoError(t, err)

	generic := interface{}(nil)
	require.NoError(t, disorder.NewDecoder(bytes.NewReader(data)).Decode(&generic))
	assert.Equal(t, map[string]interface{}{"type": "dog", "name": "d", "breed": ""}, generic)
}

type unregistered struct{}

func (*unregistered) isAnimal() {}

func TestUnionErrors(t *testing.T) {
	_, err := disorder.Marshal(&Zoo{Star: &unregistered{}})
	assert.ErrorContains(t, err, "not a variant")
	_, err = disorder.MarshalJSON(&Zoo{Star: &unregistered{}})
	assert.ErrorContains(t, err, "not a variant")

	for name, js := range map[string]string{
		"unknown variant": `{"star":{"type":"fish"}}`,
		"missing tag":     `{"star":{"name":"x"}}`,
		"tag not string":  `{"star":{"type":1}}`,
		"not an object":   `{"star":"dog"}`,
		"bad field":       `{"star":{"type":"cat","lives":"many"}}`,
		"bad array item":  `{"animals":[{"type":"dog"},{"type":"fish"}]}`,
	} {
		_, err := disorder.UnmarshalJSON[Zoo]([]byte(js))
		assert.Error(t, err, name)
	}
}

func TestUnionBinaryDecodeErrors(t *testing.T) {
	var generic = func(v interface{}) []byte {
		data, err := disorder.Marshal(v)
		require.NoError(t, err)
		return data
	}
	valid := generic(&Zoo{Star: &Dog{Name: "d"}})
	assert.True(t, bytes.Contains(valid, []byte("dog")))

	unknown := bytes.Replace(valid, []byte("\x03dog"), []byte("\x03pig"), 1)
	_, err := disorder.Unmarshal[Zoo](unknown)
	assert.ErrorContains(t, err, "unknown variant")

	// a plain map has sorted keys, so "name" comes before "type": tag not first
	type plain struct {
		Star map[string]interface{} `disorder:"star"`
	}
	data := generic(&plain{Star: map[string]interface{}{"type": "dog", "name": "x"}})
	_, err = disorder.Unmarshal[Zoo](data)
	assert.ErrorContains(t, err, "first entry must be tag")

	empty := generic(&plain{Star: map[string]interface{}{}})
	_, err = disorder.Unmarshal[Zoo](empty)
	assert.ErrorContains(t, err, "missing tag")

	notObject := generic(&struct {
		Star string `disorder:"star"`
	}{Star: "dog"})
	_, err = disorder.Unmarshal[Zoo](notObject)
	assert.Error(t, err)
}

func TestUnionRegistrationPanics(t *testing.T) {
	type Other interface{ isOther() }
	assert.Panics(t, func() { disorder.RegisterUnion("type", map[string]Animal{"dog": (*Dog)(nil)}) }, "twice")
	assert.Panics(t, func() { disorder.RegisterUnion("type", map[string]Other{}) }, "no variants")
	assert.Panics(t, func() { disorder.RegisterUnion("name", map[string]Animal{"dog": (*Dog)(nil)}) }, "tag collides with field")
	assert.Panics(t, func() { disorder.RegisterUnion("", map[string]Other{"x": nil}) }, "empty tag")
	assert.Panics(t, func() { disorder.RegisterUnion("type", map[string]interface{}{"x": (*Dog)(nil)}) }, "unnamed interface")
}

// jsonZoo hooks encoding/json into the union walk, as generated code does.
type jsonZoo struct {
	Star Animal `disorder:"star" json:"star"`
}

type jsonZooPlain jsonZoo

func (z *jsonZoo) MarshalJSON() ([]byte, error) { return disorder.MarshalJSON((*jsonZooPlain)(z)) }
func (z *jsonZoo) UnmarshalJSON(b []byte) error {
	return disorder.UnmarshalJSONInto(b, (*jsonZooPlain)(z))
}

func TestUnionThroughEncodingJSON(t *testing.T) {
	data, err := json.Marshal(&jsonZoo{Star: &Dog{Name: "d"}})
	require.NoError(t, err)
	assert.JSONEq(t, `{"star":{"type":"dog","name":"d","breed":""}}`, string(data))

	var out jsonZoo
	require.NoError(t, json.Unmarshal(data, &out))
	assert.Equal(t, &Dog{Name: "d"}, out.Star)

	// nested inside another walked type
	wrapped, err := disorder.MarshalJSON([]*jsonZoo{{Star: &Cat{Name: "c"}}})
	require.NoError(t, err)
	back, err := disorder.UnmarshalJSON[[]*jsonZoo](wrapped)
	require.NoError(t, err)
	assert.Equal(t, &Cat{Name: "c"}, (*back)[0].Star)
}
