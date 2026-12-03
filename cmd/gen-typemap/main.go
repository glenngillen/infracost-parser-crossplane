// gen-typemap calibrates the provider-internal resource type registry by
// running the official Infracost terraform parser plugin over synthetic
// Terraform configs (one empty resource block per Terraform type from the GVK
// mapping tables) and recording, for each Terraform resource type, the tree
// bucket the parser puts it in: provider key, service key, and the internal
// `type` string. The Infracost provider plugins route pricing on that internal
// type, not on the Terraform type name.
//
// Usage:
//
//	go run ./cmd/gen-typemap -provider aws
//	go run ./cmd/gen-typemap -provider azure
//	go run ./cmd/gen-typemap -provider gcp
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"go/format"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	goplugin "github.com/hashicorp/go-plugin"
	optionspb "github.com/infracost/proto/gen/go/infracost/parser/options"
	pluginpb "github.com/infracost/proto/gen/go/infracost/plugin"
	"google.golang.org/grpc"

	"github.com/haarchri/infracost-parser-crossplane/internal/mappings"
)

const batchSize = 100

type providerSpec struct {
	// familyKey selects the GVK table via mappings.TFTypesFor.
	familyKey string
	// providerBlock heads the synthetic Terraform config.
	providerBlock string
	// varName is the Go map variable emitted, e.g. "awsTypeMap".
	varName string
	outFile string
}

var providers = map[string]providerSpec{
	"aws": {
		familyKey:     "aws",
		providerBlock: "provider \"aws\" {\n  region = \"us-east-1\"\n}\n\n",
		varName:       "awsTypeMap",
		outFile:       "internal/mappings/zz_aws_typemap_generated.go",
	},
	"azure": {
		familyKey:     "azure",
		providerBlock: "provider \"azurerm\" {\n  features {}\n}\n\n",
		varName:       "azureTypeMap",
		outFile:       "internal/mappings/zz_azure_typemap_generated.go",
	},
	"gcp": {
		familyKey:     "google",
		providerBlock: "provider \"google\" {\n  project = \"gen-typemap\"\n  region  = \"us-central1\"\n}\n\n",
		varName:       "gcpTypeMap",
		outFile:       "internal/mappings/zz_gcp_typemap_generated.go",
	},
}

var handshake = goplugin.HandshakeConfig{
	ProtocolVersion:  1,
	MagicCookieKey:   "INFRACOST_PLUGIN",
	MagicCookieValue: "de8c7e96-497c-4168-80c4-fc875c8ce764",
}

type probePlugin struct {
	goplugin.NetRPCUnsupportedPlugin
}

func (p *probePlugin) GRPCServer(_ *goplugin.GRPCBroker, _ *grpc.Server) error {
	return fmt.Errorf("not implemented")
}

func (p *probePlugin) GRPCClient(_ context.Context, _ *goplugin.GRPCBroker, c *grpc.ClientConn) (any, error) {
	return pluginpb.NewParserServiceClient(c), nil
}

func main() {
	defaultParser := filepath.Join(os.Getenv("HOME"), "Library/Caches/infracost/plugins/infracost-parser-terraform")
	providerName := flag.String("provider", "", "provider to calibrate (aws, azure, gcp)")
	parserBin := flag.String("parser", defaultParser, "path to the official infracost terraform parser plugin binary")
	out := flag.String("out", "", "output file (defaults to the provider's file in internal/mappings)")
	flag.Parse()

	spec, ok := providers[*providerName]
	if !ok {
		log.Fatalf("unknown provider %q (want aws, azure, or gcp)", *providerName)
	}
	if *out != "" {
		spec.outFile = *out
	}

	tfTypes := mappings.TFTypesFor(spec.familyKey)
	sort.Strings(tfTypes)
	log.Printf("calibrating %d terraform types against %s", len(tfTypes), *parserBin)

	typemap := map[string]mappings.InternalType{}
	for start := 0; start < len(tfTypes); start += batchSize {
		end := min(start+batchSize, len(tfTypes))
		if err := calibrateBatch(*parserBin, spec, tfTypes[start:end], typemap); err != nil {
			log.Fatalf("batch %d-%d: %v", start, end, err)
		}
		log.Printf("calibrated %d/%d (mapped %d)", end, len(tfTypes), len(typemap))
	}

	var missing []string
	for _, t := range tfTypes {
		if _, ok := typemap[t]; !ok {
			missing = append(missing, t)
		}
	}
	if len(missing) > 0 {
		log.Printf("%d terraform types not recognized by the terraform parser (will stay unsupported): %v", len(missing), missing)
	}

	code, err := render(spec, parserVersion(), typemap)
	if err != nil {
		log.Fatalf("render: %v", err)
	}
	if err := os.WriteFile(spec.outFile, code, 0o644); err != nil {
		log.Fatalf("write: %v", err)
	}
	log.Printf("wrote %s with %d entries", spec.outFile, len(typemap))
}

// parserVersion reads the terraform parser version from `infracost plugin
// list` so the generated header records the calibration base.
func parserVersion() string {
	out, err := exec.Command("infracost", "plugin", "list").Output()
	if err != nil {
		return "unknown"
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "infracost/terraform" {
			return fields[1]
		}
	}
	return "unknown"
}

func calibrateBatch(parserBin string, spec providerSpec, tfTypes []string, typemap map[string]mappings.InternalType) error {
	dir, err := os.MkdirTemp("", "gen-typemap-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	var tf bytes.Buffer
	tf.WriteString(spec.providerBlock)
	for i, t := range tfTypes {
		fmt.Fprintf(&tf, "resource %q \"r%d\" {}\n", t, i)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.tf"), tf.Bytes(), 0o644); err != nil {
		return err
	}

	client := goplugin.NewClient(&goplugin.ClientConfig{
		HandshakeConfig:  handshake,
		Plugins:          map[string]goplugin.Plugin{"plugin": &probePlugin{}},
		Cmd:              exec.Command(parserBin),
		AllowedProtocols: []goplugin.Protocol{goplugin.ProtocolGRPC},
	})
	defer client.Kill()

	rpcClient, err := client.Client()
	if err != nil {
		return err
	}
	raw, err := rpcClient.Dispense("plugin")
	if err != nil {
		return err
	}
	parser := raw.(pluginpb.ParserServiceClient)

	resp, err := parser.Parse(context.Background(), &pluginpb.ParseRequest{
		Path: dir,
		GenericOptions: &optionspb.GenericOptions{
			ProjectName:        "gen-typemap",
			RepoDirectory:      dir,
			WorkingDirectory:   dir,
			TemporaryDirectory: dir,
			CacheDirectory:     dir,
		},
	})
	if err != nil {
		return err
	}

	for providerKey, p := range resp.GetTree().GetProviders() {
		for serviceKey, svc := range p.GetServices() {
			for _, r := range svc.GetResources() {
				tfType := r.GetDefinition().GetResourceType()
				if tfType == "" || r.GetType() == "" {
					continue
				}
				typemap[tfType] = mappings.InternalType{
					ProviderKey: providerKey,
					Service:     serviceKey,
					Type:        r.GetType(),
				}
			}
		}
	}
	return nil
}

func render(spec providerSpec, parserVersion string, typemap map[string]mappings.InternalType) ([]byte, error) {
	keys := make([]string, 0, len(typemap))
	for k := range typemap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by gen-typemap from the official infracost terraform parser %s; DO NOT EDIT.\n", parserVersion)
	b.WriteString("package mappings\n\n")
	fmt.Fprintf(&b, "// %s maps a Terraform resource type to the provider-internal tree\n", spec.varName)
	b.WriteString("// bucket (provider key, service key, internal type) that the Infracost\n")
	b.WriteString("// provider plugins route pricing on. Regenerate with `make generate-typemap`.\n")
	fmt.Fprintf(&b, "var %s = map[string]InternalType{\n", spec.varName)
	for _, k := range keys {
		it := typemap[k]
		fmt.Fprintf(&b, "\t%q: {ProviderKey: %q, Service: %q, Type: %q},\n", k, it.ProviderKey, it.Service, it.Type)
	}
	b.WriteString("}\n")
	return format.Source(b.Bytes())
}
