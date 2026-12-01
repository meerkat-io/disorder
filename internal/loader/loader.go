package loader

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/meerkat-io/disorder/internal/schema"
	"gopkg.in/yaml.v3"
)

// Loader reads a schema file and the files it imports.
type Loader interface {
	// Load returns the parsed files keyed by absolute path, and the defining
	// file path of every qualified message and enum name.
	Load(file string) (map[string]*schema.File, map[string]string, error)
}

func NewLoader() Loader {
	return &loader{}
}

type proto struct {
	FilePath string            `yaml:"-"`
	Schema   string            `yaml:"schema"`
	Version  string            `yaml:"version"`
	Package  string            `yaml:"package"`
	Imports  []string          `yaml:"import"`
	Options  map[string]string `yaml:"option"`

	Enums    mapSlice  `yaml:"enums"`
	Messages mapMatrix `yaml:"messages"`
	Unions   mapUnions `yaml:"unions"`
}

type loader struct{}

func (l *loader) Load(file string) (map[string]*schema.File, map[string]string, error) {
	files := map[string]*schema.File{}
	if err := l.load(file, files); err != nil {
		return nil, nil, err
	}
	r := newResolver()
	if err := r.resolve(files); err != nil {
		return nil, nil, err
	}
	return files, r.qualified, nil
}

func (l *loader) load(file string, files map[string]*schema.File) error {
	file, err := filepath.Abs(file)
	if err != nil {
		return fmt.Errorf("schema file not found: %s", err.Error())
	}
	if _, exists := files[file]; exists {
		return nil
	}
	content, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("load schema file [%s] failed: %s", file, err.Error())
	}

	p := &proto{
		FilePath: file,
	}
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true) // reject unknown keys, e.g. the removed "services"
	err = decoder.Decode(p)
	if err != nil {
		return fmt.Errorf("unmarshal schema file [%s] failed: %s", file, err.Error())
	}
	if p.Schema != "disorder" {
		return fmt.Errorf("invalid disorder schema file")
	}

	schemaFile, err := parse(p)
	if err != nil {
		return fmt.Errorf("parse schema file [%s] failed: %s", file, err.Error())
	}
	files[file] = schemaFile

	dir := filepath.Dir(file)
	schemaFile.AbsImports = map[string]bool{}
	for _, importPath := range p.Imports {
		path := filepath.Join(dir, importPath)
		schemaFile.AbsImports[path] = true
		err = l.load(path, files)
		if err != nil {
			return err
		}
	}
	return nil
}
