package internal_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/meerkat-io/disorder"
	"github.com/meerkat-io/disorder/internal/generator/golang"
	"github.com/meerkat-io/disorder/internal/loader"
	"github.com/meerkat-io/disorder/internal/test_data/union"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnionGeneratedCodeIsUpToDate(t *testing.T) {
	files, qualifiedPath, err := loader.NewLoader().Load("./test_data/union_schema.yaml")
	require.NoError(t, err)

	dir := t.TempDir()
	require.NoError(t, golang.NewGoGenerator().Generate(dir, files, qualifiedPath))

	name := "test_data/union/union_schema.go"
	generated, err := os.ReadFile(filepath.Join(dir, name))
	require.NoError(t, err)
	committed, err := os.ReadFile(name)
	require.NoError(t, err)
	assert.Equal(t, string(committed), string(generated), "%s is stale, run the generator again", name)
}

func newZoo() *union.Zoo {
	return &union.Zoo{
		Animals: []union.Animal{
			&union.Dog{Name: "rex", Breed: "lab"},
			&union.Cat{Name: "tom", Lives: 9},
			&union.Owner{Name: "ann", Pet: &union.Cat{Name: "kit", Lives: 7}},
		},
		Star:   &union.Cat{Name: "star", Lives: 1},
		ByName: map[string]union.Animal{"a": &union.Dog{Name: "a"}},
		Nested: []map[string]union.Animal{{"x": &union.Dog{Name: "x"}}},
		Count:  3,
	}
}

func TestUnionBinaryRoundTrip(t *testing.T) {
	data, err := disorder.Marshal(newZoo())
	require.NoError(t, err)
	out, err := disorder.Unmarshal[union.Zoo](data)
	require.NoError(t, err)
	assert.Equal(t, newZoo(), out)
}

// Generated types work with plain encoding/json, not only with disorder.MarshalJSON.
func TestUnionEncodingJSON(t *testing.T) {
	data, err := json.Marshal(newZoo())
	require.NoError(t, err)
	assert.Contains(t, string(data), `{"type":"dog","name":"rex","breed":"lab"}`)
	assert.Contains(t, string(data), `"star":{"type":"cat","name":"star","lives":1}`)
	assert.Contains(t, string(data), `{"type":"owner","name":"ann","pet":{"type":"cat","name":"kit","lives":7}}`)

	out := &union.Zoo{}
	require.NoError(t, json.Unmarshal(data, out))
	assert.Equal(t, newZoo(), out)

	// the same through the disorder helpers
	viaDisorder, err := disorder.MarshalJSON(newZoo())
	require.NoError(t, err)
	assert.JSONEq(t, string(data), string(viaDisorder))
	back, err := disorder.UnmarshalJSON[union.Zoo](data)
	require.NoError(t, err)
	assert.Equal(t, newZoo(), back)
}

// A message that is a variant of two unions with different tag keys is encoded
// according to the union it is held through.
func TestUnionSameMessageInTwoUnions(t *testing.T) {
	type holder struct {
		Pet union.Pet `disorder:"pet" json:"pet"`
	}
	data, err := disorder.MarshalJSON(&holder{Pet: &union.Dog{Name: "d"}})
	require.NoError(t, err)
	assert.JSONEq(t, `{"pet":{"kind":"dog","name":"d","breed":""}}`, string(data))
}

func TestUnionJSONToBinaryToJSON(t *testing.T) {
	json0, err := json.Marshal(newZoo())
	require.NoError(t, err)
	zoo := &union.Zoo{}
	require.NoError(t, json.Unmarshal(json0, zoo))
	binary, err := disorder.Marshal(zoo)
	require.NoError(t, err)
	out, err := disorder.Unmarshal[union.Zoo](binary)
	require.NoError(t, err)
	json1, err := json.Marshal(out)
	require.NoError(t, err)
	assert.JSONEq(t, string(json0), string(json1))
}

func TestUnionEmptyValues(t *testing.T) {
	data, err := json.Marshal(&union.Zoo{Count: 1})
	require.NoError(t, err)
	assert.JSONEq(t, `{"count":1}`, string(data))
	out := &union.Zoo{}
	require.NoError(t, json.Unmarshal(data, out))
	assert.Nil(t, out.Star)
}

func TestUnionJSONErrors(t *testing.T) {
	for name, js := range map[string]string{
		"unknown variant": `{"star":{"type":"fish"}}`,
		"missing tag":     `{"star":{"name":"x"}}`,
		"wrong tag key":   `{"star":{"kind":"dog"}}`,
	} {
		assert.Error(t, json.Unmarshal([]byte(js), &union.Zoo{}), name)
	}
}

// Every strict prefix of a valid payload is invalid and must fail with an
// error, never a panic or a silently shorter value.
func TestUnionTruncatedInputFails(t *testing.T) {
	binary, err := disorder.Marshal(newZoo())
	require.NoError(t, err)
	for i := 0; i < len(binary); i++ {
		_, err := disorder.Unmarshal[union.Zoo](binary[:i])
		assert.Error(t, err, "binary prefix of %d/%d bytes", i, len(binary))
	}

	text, err := disorder.MarshalJSON(newZoo())
	require.NoError(t, err)
	for i := 0; i < len(text); i++ {
		_, err := disorder.UnmarshalJSON[union.Zoo](text[:i])
		assert.Error(t, err, "json prefix of %d/%d bytes", i, len(text))
	}
}

// Flipping any single byte may or may not be detectable, but it must never panic.
func TestUnionCorruptedInputNeverPanics(t *testing.T) {
	binary, err := disorder.Marshal(newZoo())
	require.NoError(t, err)
	for i := range binary {
		for _, mask := range []byte{0x01, 0x80, 0xff} {
			corrupted := append([]byte(nil), binary...)
			corrupted[i] ^= mask
			assert.NotPanics(t, func() { _, _ = disorder.Unmarshal[union.Zoo](corrupted) }, "byte %d mask %#x", i, mask)
		}
	}

	text, err := disorder.MarshalJSON(newZoo())
	require.NoError(t, err)
	for i := range text {
		corrupted := append([]byte(nil), text...)
		corrupted[i] = '}'
		assert.NotPanics(t, func() { _, _ = disorder.UnmarshalJSON[union.Zoo](corrupted) }, "json byte %d", i)
	}
}

// The union registry and its caches are shared, so concurrent use must be safe (run with -race).
func TestUnionConcurrentUse(t *testing.T) {
	want, err := disorder.Marshal(newZoo())
	require.NoError(t, err)

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				data, err := disorder.Marshal(newZoo())
				if assert.NoError(t, err) {
					assert.Equal(t, want, data)
				}
				out, err := disorder.Unmarshal[union.Zoo](data)
				if assert.NoError(t, err) {
					assert.Equal(t, newZoo(), out)
				}
				text, err := json.Marshal(newZoo())
				if assert.NoError(t, err) {
					var back union.Zoo
					assert.NoError(t, json.Unmarshal(text, &back))
				}
			}
		}()
	}
	wg.Wait()
}
