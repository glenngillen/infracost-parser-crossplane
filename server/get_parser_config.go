package server

import (
	"context"

	pluginpb "github.com/infracost/proto/gen/go/infracost/plugin"
	"google.golang.org/protobuf/proto"
)

func (s *Server) GetParserConfig(_ context.Context, _ *pluginpb.GetParserConfigRequest) (*pluginpb.GetParserConfigResponse, error) {
	trace("GetParserConfig")
	return &pluginpb.GetParserConfigResponse{
		// Rendered Crossplane manifests are YAML files that the official
		// kubernetes parser (priority 0) would otherwise claim. 5 puts this
		// plugin ahead of it while staying below terraform-plan (10). We only
		// claim files that contain Upjet managed-resource apiVersions, so
		// plain Kubernetes manifests still fall through to the kubernetes
		// parser.
		IdentificationPriority: 5,
		// Project entries in infracost.yml get `type: crossplane` instead of
		// defaulting to the full plugin name.
		ConfigFileProjectType: proto.String("crossplane"),
	}, nil
}
