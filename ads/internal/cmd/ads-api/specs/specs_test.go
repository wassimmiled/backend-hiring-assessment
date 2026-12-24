package specs

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestOpenAPIIsValidAndComplete(t *testing.T) {
	var doc struct {
		OpenAPI    string                    `yaml:"openapi"`
		Servers    []struct{ URL string }    `yaml:"servers"`
		Paths      map[string]map[string]any `yaml:"paths"`
		Components struct {
			Schemas map[string]any `yaml:"schemas"`
		} `yaml:"components"`
	}
	require.NoError(t, yaml.Unmarshal(OpenAPI, &doc), "the spec must be valid YAML")
	assert.True(t, strings.HasPrefix(doc.OpenAPI, "3."))

	// An absolute server URL turns every "Try it out" of Swagger UI into a cross-origin request as soon as the page is opened from another address, and the browser blocks it.
	require.NotEmpty(t, doc.Servers)

	for _, server := range doc.Servers {
		assert.True(t, strings.HasPrefix(server.URL, "/"), "server %q must be relative to the page", server.URL)
	}

	// Every route the API serves must be documented.
	for path, methods := range map[string][]string{
		"/health":     {"get"},
		"/ready":      {"get"},
		"/ads":        {"get", "post"},
		"/ads/import": {"post"},
		"/ads/{adID}": {"get", "patch", "delete"},
	} {
		for _, method := range methods {
			assert.Contains(t, doc.Paths[path], method, "%s %s is not documented", strings.ToUpper(method), path)
		}
	}

	// Every $ref must point to an existing schema.
	for _, match := range regexp.MustCompile(`#/components/schemas/(\w+)`).FindAllStringSubmatch(string(OpenAPI), -1) {
		assert.Contains(t, doc.Components.Schemas, match[1], "dangling $ref %s", match[0])
	}
}
