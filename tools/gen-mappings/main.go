// gen-mappings regenerates the GVK -> Terraform resource type tables in
// internal/mappings from the Upjet provider Go modules required by this
// module's go.mod. Bump a provider dependency (e.g. via Renovate) and re-run
// `make generate-mappings` to pick up new resources.
//
// Usage (from tools/gen-mappings):
//
//	go run . -provider aws
//	go run . -provider azure
//	go run . -provider gcp
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"

	"k8s.io/apimachinery/pkg/runtime"

	awsapis "github.com/upbound/provider-aws/v2/apis/cluster"
	azureapis "github.com/upbound/provider-azure/v2/apis/cluster"
	gcpapis "github.com/upbound/provider-gcp/v3/apis/cluster"
)

// terraformed is the subset of upjet's resource.Terraformed interface the
// extractor needs; asserting it structurally avoids depending on a specific
// upjet major version.
type terraformed interface {
	GetTerraformResourceType() string
}

type providerSpec struct {
	// varName is the Go map variable emitted, e.g. "awsGVKToTF".
	varName string
	// modulePath is the provider's Go module path, used to resolve the
	// version stamp and the on-disk module dir for cross-checking.
	modulePath string
	// groupSuffix is the cluster-scoped API group suffix, e.g.
	// ".aws.upbound.io". Kinds match with the suffix or the bare root group
	// ("azure.upbound.io" holds e.g. ResourceGroup); non-managed kinds in the
	// root group (ProviderConfig etc.) are filtered by the terraformed
	// interface check.
	groupSuffix string
	addToScheme func(*runtime.Scheme) error
	outFile     string
}

var providers = map[string]providerSpec{
	"aws": {
		varName:     "awsGVKToTF",
		modulePath:  "github.com/upbound/provider-aws/v2",
		groupSuffix: ".aws.upbound.io",
		addToScheme: awsapis.AddToScheme,
		outFile:     "../../internal/mappings/zz_aws_generated.go",
	},
	"azure": {
		varName:     "azureGVKToTF",
		modulePath:  "github.com/upbound/provider-azure/v2",
		groupSuffix: ".azure.upbound.io",
		addToScheme: azureapis.AddToScheme,
		outFile:     "../../internal/mappings/zz_azure_generated.go",
	},
	"gcp": {
		varName:     "gcpGVKToTF",
		modulePath:  "github.com/upbound/provider-gcp/v3",
		groupSuffix: ".gcp.upbound.io",
		addToScheme: gcpapis.AddToScheme,
		outFile:     "../../internal/mappings/zz_gcp_generated.go",
	},
}

func main() {
	providerName := flag.String("provider", "", "provider to generate (aws, azure, gcp)")
	out := flag.String("out", "", "output file (defaults to the provider's file in internal/mappings)")
	flag.Parse()

	spec, ok := providers[*providerName]
	if !ok {
		log.Fatalf("unknown provider %q (want aws, azure, or gcp)", *providerName)
	}
	if *out != "" {
		spec.outFile = *out
	}

	mappings, err := extractMappings(spec)
	if err != nil {
		log.Fatalf("extract: %v", err)
	}
	version := moduleVersion(spec.modulePath)
	log.Printf("extracted %d GVK mappings from %s %s", len(mappings), spec.modulePath, version)

	crossCheck(spec, mappings)

	code, err := render(spec, version, mappings)
	if err != nil {
		log.Fatalf("render: %v", err)
	}
	if err := os.WriteFile(spec.outFile, code, 0o644); err != nil {
		log.Fatalf("write %s: %v", spec.outFile, err)
	}
	log.Printf("wrote %s", spec.outFile)
}

// extractMappings registers the provider's cluster-scoped API types into a
// scheme and reads the Terraform resource type off every kind implementing
// GetTerraformResourceType. List types and non-managed kinds (ProviderConfig
// etc.) don't implement it and fall out naturally.
func extractMappings(spec providerSpec) (map[string]string, error) {
	s := runtime.NewScheme()
	if err := spec.addToScheme(s); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for gvk := range s.AllKnownTypes() {
		if !strings.HasSuffix(gvk.Group, spec.groupSuffix) && gvk.Group != strings.TrimPrefix(spec.groupSuffix, ".") {
			continue
		}
		obj, err := s.New(gvk)
		if err != nil {
			continue
		}
		tf, ok := obj.(terraformed)
		if !ok {
			continue
		}
		tfType := tf.GetTerraformResourceType()
		if tfType == "" {
			continue
		}
		key := gvk.Group + "/" + gvk.Kind
		if existing, ok := out[key]; ok && existing != tfType {
			return nil, fmt.Errorf("conflicting mapping for %s: %q vs %q", key, existing, tfType)
		}
		out[key] = tfType
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no managed resource kinds found for %s", spec.modulePath)
	}
	return out, nil
}

// moduleVersion returns the provider module's version from this binary's
// build info, so the generated header records the exact base.
func moduleVersion(modulePath string) string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, dep := range bi.Deps {
		if dep.Path == modulePath {
			return dep.Version
		}
	}
	return "unknown"
}

// crossCheck compares the extracted TF types against the provider module's
// config/generated.lst (the list of generated Terraform resources) and logs
// any TF resources we did not find a GVK for.
func crossCheck(spec providerSpec, mappings map[string]string) {
	dirOut, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", spec.modulePath).Output()
	if err != nil {
		log.Printf("cross-check skipped: locate module: %v", err)
		return
	}
	data, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(dirOut)), "config", "generated.lst"))
	if err != nil {
		log.Printf("cross-check skipped: %v", err)
		return
	}
	var listed []string
	if err := json.Unmarshal(data, &listed); err != nil {
		log.Printf("cross-check skipped: parse generated.lst: %v", err)
		return
	}
	extracted := map[string]bool{}
	for _, tfType := range mappings {
		extracted[tfType] = true
	}
	var missing []string
	for _, tfType := range listed {
		if !extracted[tfType] {
			missing = append(missing, tfType)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		log.Printf("cross-check: %d/%d TF resources from generated.lst have no extracted GVK: %v", len(missing), len(listed), missing)
	} else {
		log.Printf("cross-check: all %d TF resources from generated.lst covered", len(listed))
	}
}

func render(spec providerSpec, version string, mappings map[string]string) ([]byte, error) {
	keys := make([]string, 0, len(mappings))
	for k := range mappings {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by gen-mappings from %s %s; DO NOT EDIT.\n", spec.modulePath, version)
	b.WriteString("package mappings\n\n")
	fmt.Fprintf(&b, "// %s maps \"group/Kind\" (normalized, cluster-scoped group) to the\n", spec.varName)
	b.WriteString("// Terraform resource type. Regenerate with `make generate-mappings`.\n")
	fmt.Fprintf(&b, "var %s = map[string]string{\n", spec.varName)
	for _, k := range keys {
		fmt.Fprintf(&b, "\t%q: %q,\n", k, mappings[k])
	}
	b.WriteString("}\n")
	return format.Source(b.Bytes())
}
