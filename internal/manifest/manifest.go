// Package manifest loads pre-rendered Crossplane output: a multi-document
// YAML stream (documents separated by ---) as produced by `crossplane composition render`
// or `up composition render`.
package manifest

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Doc is one YAML document of a rendered manifest stream.
type Doc struct {
	APIVersion string
	Group      string
	Version    string
	Kind       string
	StartLine  int
	EndLine    int
	Body       map[string]any
}

// Metadata returns the document's metadata map, or nil.
func (d Doc) Metadata() map[string]any {
	m, _ := d.Body["metadata"].(map[string]any)
	return m
}

// Annotation returns metadata.annotations[key], or "".
func (d Doc) Annotation(key string) string {
	return nestedString(d.Metadata(), "annotations", key)
}

// Label returns metadata.labels[key], or "".
func (d Doc) Label(key string) string {
	return nestedString(d.Metadata(), "labels", key)
}

// Name returns metadata.name, or "".
func (d Doc) Name() string {
	s, _ := d.Metadata()["name"].(string)
	return s
}

// GenerateName returns metadata.generateName, or "".
func (d Doc) GenerateName() string {
	s, _ := d.Metadata()["generateName"].(string)
	return s
}

// ForProvider returns spec.forProvider, or nil.
func (d Doc) ForProvider() map[string]any {
	return specSection(d.Body, "forProvider")
}

// InitProvider returns spec.initProvider, or nil.
func (d Doc) InitProvider() map[string]any {
	return specSection(d.Body, "initProvider")
}

func specSection(body map[string]any, key string) map[string]any {
	spec, _ := body["spec"].(map[string]any)
	section, _ := spec[key].(map[string]any)
	return section
}

func nestedString(m map[string]any, section, key string) string {
	sub, _ := m[section].(map[string]any)
	s, _ := sub[key].(string)
	return s
}

// Load reads the file at path and decodes every YAML document in it. Documents
// that fail to decode are reported in errs; decodable documents are still
// returned (partial results per the parser plugin contract).
func Load(path string) (docs []Doc, errs []error, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()

	dec := yaml.NewDecoder(f)
	for i := 0; ; i++ {
		var node yaml.Node
		decodeErr := dec.Decode(&node)
		if errors.Is(decodeErr, io.EOF) {
			break
		}
		if decodeErr != nil {
			errs = append(errs, fmt.Errorf("document %d: %w", i, decodeErr))
			// yaml.Decoder cannot reliably continue after a syntax error.
			break
		}

		var body map[string]any
		if err := node.Decode(&body); err != nil {
			errs = append(errs, fmt.Errorf("document %d: %w", i, err))
			continue
		}
		if len(body) == 0 {
			continue
		}

		doc := Doc{
			Body:      body,
			StartLine: node.Line,
			EndLine:   lastLine(&node),
		}
		doc.APIVersion, _ = body["apiVersion"].(string)
		doc.Kind, _ = body["kind"].(string)
		if gv := strings.SplitN(doc.APIVersion, "/", 2); len(gv) == 2 {
			doc.Group, doc.Version = gv[0], gv[1]
		} else {
			// core-group resources (e.g. v1 ConfigMap) have no group.
			doc.Version = doc.APIVersion
		}
		docs = append(docs, doc)
	}
	return docs, errs, nil
}

func lastLine(n *yaml.Node) int {
	line := n.Line
	for _, c := range n.Content {
		if l := lastLine(c); l > line {
			line = l
		}
	}
	return line
}
