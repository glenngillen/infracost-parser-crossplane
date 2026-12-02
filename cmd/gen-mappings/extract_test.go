package main

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestExtractMappings(t *testing.T) {
	got, err := extractMappings("testdata/fakeprovider")
	if err != nil {
		t.Fatalf("extractMappings: %v", err)
	}

	want := map[string]string{
		"ec2.aws.upbound.io/VPC":      "aws_vpc",
		"ec2.aws.upbound.io/Instance": "aws_instance",
		// namespaced group normalized onto the cluster-scoped one
		"rds.aws.upbound.io/Instance": "aws_db_instance",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("mappings mismatch (-want +got):\n%s", diff)
	}
}
