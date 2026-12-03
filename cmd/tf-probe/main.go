// tf-probe is a development tool that runs a parser plugin's Parse over a
// directory and dumps the raw tree as JSON. Useful for comparing this plugin's
// output against the official terraform parser's internal attribute schemas
// (key renames, block flattening, enum conversion).
//
// Usage: go run ./cmd/tf-probe <parser-binary> <dir>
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

func (p *probePlugin) GRPCServer(_ *goplugin.GRPCBroker, _ *grpc.Server) error {
	return fmt.Errorf("not implemented")
}

func (p *probePlugin) GRPCClient(_ context.Context, _ *goplugin.GRPCBroker, c *grpc.ClientConn) (any, error) {
	return pluginpb.NewParserServiceClient(c), nil
}

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: tf-probe <parser-binary> <dir>")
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
		log.Fatal(err)
	}
	raw, err := rpcClient.Dispense("plugin")
	if err != nil {
		log.Fatal(err)
	}
	parser := raw.(pluginpb.ParserServiceClient)

	dir := os.Args[2]
	resp, err := parser.Parse(context.Background(), &pluginpb.ParseRequest{
		Path: dir,
		GenericOptions: &optionspb.GenericOptions{
			ProjectName:        "tf-probe",
			RepoDirectory:      dir,
			WorkingDirectory:   dir,
			TemporaryDirectory: dir,
			CacheDirectory:     dir,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(protojson.MarshalOptions{Multiline: true}.Format(resp))
}
