// Package server implements the gRPC services this plugin exposes:
// PluginService (identity) and ParserService (parsing). Each RPC lives in its
// own file, the same layout the official Infracost parser plugins use.
package server

import (
	pluginpb "github.com/infracost/proto/gen/go/infracost/plugin"
)

// Server implements both PluginService and ParserService. Embedding the
// Unimplemented servers keeps it forward-compatible if new RPCs are added; it
// is also what makes the not-implemented-here IdentifyEnvironments RPC
// correctly return codes.Unimplemented, a valid "no environment support"
// response.
type Server struct {
	pluginpb.UnimplementedPluginServiceServer
	pluginpb.UnimplementedParserServiceServer
}

func New() *Server {
	return &Server{}
}
