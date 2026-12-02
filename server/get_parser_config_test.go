package server

import (
	"context"
	"testing"

	pluginpb "github.com/infracost/proto/gen/go/infracost/plugin"
)

func TestGetParserConfig(t *testing.T) {
	resp, err := newTestClient(t).GetParserConfig(context.Background(), &pluginpb.GetParserConfigRequest{})
	if err != nil {
		t.Fatalf("GetParserConfig: %v", err)
	}
	if got, want := resp.GetIdentificationPriority(), uint32(5); got != want {
		t.Errorf("identification_priority = %d, want %d", got, want)
	}
	if got, want := resp.GetConfigFileProjectType(), "crossplane"; got != want {
		t.Errorf("config_file_project_type = %q, want %q", got, want)
	}
}
