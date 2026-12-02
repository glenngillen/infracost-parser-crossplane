package server

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	pluginpb "github.com/infracost/proto/gen/go/infracost/plugin"
)

func TestIdentifyProjects(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("rendered.yaml", "---\napiVersion: ec2.aws.m.upbound.io/v1beta1\nkind: VPC\n")
	write("legacy.yml", "apiVersion: rds.aws.upbound.io/v1beta1\nkind: Instance\n")
	write("plain-k8s.yaml", "apiVersion: apps/v1\nkind: Deployment\n")
	write("composite-only.yaml", "apiVersion: aws.platform.upbound.io/v1alpha1\nkind: Network\n")
	write("not-yaml.txt", "apiVersion: ec2.aws.upbound.io/v1beta1\n")
	if err := os.Mkdir(filepath.Join(dir, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}

	svc := newTestClient(t)
	resp, err := svc.IdentifyProjects(context.Background(), &pluginpb.IdentifyProjectsRequest{Directory: dir})
	if err != nil {
		t.Fatalf("IdentifyProjects: %v", err)
	}

	// The directory contains rendered manifests, so it is claimed whole.
	if !resp.GetDirectory() {
		t.Error("directory = false, want true")
	}
	if len(resp.GetFiles()) != 0 {
		t.Errorf("files = %v, want empty (directory claim)", resp.GetFiles())
	}
}

func TestIdentifyProjectsIgnoresPlainKubernetes(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "deploy.yaml"), []byte("apiVersion: apps/v1\nkind: Deployment\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := newTestClient(t)
	resp, err := svc.IdentifyProjects(context.Background(), &pluginpb.IdentifyProjectsRequest{Directory: dir})
	if err != nil {
		t.Fatalf("IdentifyProjects: %v", err)
	}
	if resp.GetDirectory() || len(resp.GetFiles()) != 0 {
		t.Errorf("want empty response for plain kubernetes dir, got %v", resp)
	}
}

func TestIdentifyProjectsUnreadableDirectory(t *testing.T) {
	svc := newTestClient(t)
	resp, err := svc.IdentifyProjects(context.Background(), &pluginpb.IdentifyProjectsRequest{Directory: "/nonexistent/path"})
	if err != nil {
		t.Fatalf("IdentifyProjects: %v", err)
	}
	if len(resp.GetFiles()) != 0 || resp.GetDirectory() {
		t.Errorf("want empty response, got %v", resp)
	}
}
