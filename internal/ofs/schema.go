package ofs

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

//go:embed schema.json triggers.json
var schemas embed.FS

var compile = sync.OnceValues(func() (map[string]*jsonschema.Schema, error) {
	c := jsonschema.NewCompiler()
	for _, file := range []string{"schema.json", "triggers.json"} {
		b, err := schemas.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var doc any
		if err := json.Unmarshal(b, &doc); err != nil {
			return nil, err
		}
		if err := c.AddResource("https://gh-factory.local/"+file, doc); err != nil {
			return nil, err
		}
	}
	out := make(map[string]*jsonschema.Schema)
	for _, name := range []string{"factory", "worker", "automation", "triggers"} {
		path := "schema.json#/$defs/" + name
		if name == "triggers" {
			path = "triggers.json"
		}
		s, err := c.Compile("https://gh-factory.local/" + path)
		if err != nil {
			return nil, err
		}
		out[name] = s
	}
	return out, nil
})

func validate(name string, v any) error {
	s, err := compile()
	if err != nil {
		return err
	}
	return s[name].Validate(v)
}

func decode(data []byte, schema string, dst any) error {
	d := yaml.NewDecoder(bytes.NewReader(data))
	var value any
	if err := d.Decode(&value); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("expected a single YAML document")
	}
	// Convert YAML scalars and maps into the JSON data model before schema validation.
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &value); err != nil {
		return err
	}
	if err := validate(schema, value); err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}
