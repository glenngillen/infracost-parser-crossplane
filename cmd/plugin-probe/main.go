// plugin-probe is a development tool that handshakes with an Infracost plugin
// binary and dumps its GetPluginInfo / GetParserConfig / IdentifyProjects
// responses. Useful for calibrating identification priority against the
// official parser plugins.
//
// Usage: go run ./cmd/plugin-probe <plugin-binary> [dir-to-identify]
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"

	goplugin "github.com/hashicorp/go-plugin"
	optionspb "github.com/infracost/proto/gen/go/infracost/parser/options"
	pluginpb "github.com/infracost/proto/gen/go/infracost/plugin"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/encoding/protojson"
)

var handshake = goplugin.HandshakeConfig{
	ProtocolVersion:  1,
	MagicCookieKey:   "INFRACOST_PLUGIN",
	MagicCookieValue: "de8c7e96-497c-4168-80c4-fc875c8ce764",
}

type probePlugin struct {
	goplugin.NetRPCUnsupportedPlugin
}

type clients struct {
	plugin pluginpb.PluginServiceClient
	parser pluginpb.ParserServiceClient
}

func (p *probePlugin) GRPCServer(_ *goplugin.GRPCBroker, _ *grpc.Server) error {
	return fmt.Errorf("not implemented")
}

func (p *probePlugin) GRPCClient(_ context.Context, _ *goplugin.GRPCBroker, c *grpc.ClientConn) (any, error) {
	return &clients{
		plugin: pluginpb.NewPluginServiceClient(c),
		parser: pluginpb.NewParserServiceClient(c),
	}, nil
}

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: plugin-probe <plugin-binary> [dir-to-identify]")
	}

	client := goplugin.NewClient(&goplugin.ClientConfig{
		HandshakeConfig:  handshake,
		Plugins:          map[string]goplugin.Plugin{"plugin": &probePlugin{}},
		Cmd:              exec.Command(os.Args[1]),
		AllowedProtocols: []goplugin.Protocol{goplugin.ProtocolGRPC},
	})
	defer client.Kill()

	rpcClient, err := client.Client()
	if err != nil {
		log.Fatalf("client: %v", err)
	}
	raw, err := rpcClient.Dispense("plugin")
	if err != nil {
		log.Fatalf("dispense: %v", err)
	}
	c := raw.(*clients)
	ctx := context.Background()

	info, err := c.plugin.GetPluginInfo(ctx, &pluginpb.GetPluginInfoRequest{})
	if err != nil {
		log.Fatalf("GetPluginInfo: %v", err)
	}
	fmt.Printf("name=%s type=%s version=%s\n", info.GetName(), info.GetType(), info.GetVersion())

	cfg, err := c.parser.GetParserConfig(ctx, &pluginpb.GetParserConfigRequest{})
	if err != nil {
		fmt.Printf("GetParserConfig error: %v\n", err)
	} else {
		fmt.Printf("identification_priority=%d config_file_project_type=%q\n",
			cfg.GetIdentificationPriority(), cfg.GetConfigFileProjectType())
	}

	if len(os.Args) > 2 {
		resp, err := c.parser.IdentifyProjects(ctx, &pluginpb.IdentifyProjectsRequest{Directory: os.Args[2]})
		if err != nil {
			fmt.Printf("IdentifyProjects error: %v\n", err)
		} else {
			fmt.Printf("identify: directory=%v files=%v raw_options=%s\n",
				resp.GetDirectory(), resp.GetFiles(), string(resp.GetRawOptions()))
		}
	}

	if len(os.Args) > 3 {
		tmpDir, err := os.MkdirTemp("", "plugin-probe-*")
		if err != nil {
			log.Fatal(err)
		}
		defer os.RemoveAll(tmpDir)
		resp, err := c.parser.Parse(ctx, &pluginpb.ParseRequest{
			Path: os.Args[3],
			GenericOptions: &optionspb.GenericOptions{
				ProjectName:        "plugin-probe",
				RepoDirectory:      os.Args[2],
				WorkingDirectory:   os.Args[2],
				TemporaryDirectory: tmpDir,
				CacheDirectory:     tmpDir,
			},
		})
		if err != nil {
			fmt.Printf("Parse error: %v\n", err)
			return
		}
		out, _ := protojson.MarshalOptions{Multiline: true}.Marshal(resp)
		fmt.Printf("=== parse output ===\n%s\n", out)
	}
}
