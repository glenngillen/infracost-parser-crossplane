package mappings

import "testing"

func TestLookup(t *testing.T) {
	cases := []struct {
		name  string
		group string
		kind  string
		want  Info
	}{
		{
			name:  "aws calibrated",
			group: "ec2.aws.upbound.io",
			kind:  "Instance",
			want:  Info{TFType: "aws_instance", ProviderKey: "aws", Service: "ec2", InternalType: "instances"},
		},
		{
			name:  "aws namespaced v2 group",
			group: "ec2.aws.m.upbound.io",
			kind:  "Instance",
			want:  Info{TFType: "aws_instance", ProviderKey: "aws", Service: "ec2", InternalType: "instances"},
		},
		{
			name:  "azure calibrated",
			group: "compute.azure.upbound.io",
			kind:  "LinuxVirtualMachine",
			want:  Info{TFType: "azurerm_linux_virtual_machine", ProviderKey: "azure", Service: "compute", InternalType: "linux_virtual_machines"},
		},
		{
			name:  "azure bare root group",
			group: "azure.upbound.io",
			kind:  "ResourceGroup",
			want:  Info{TFType: "azurerm_resource_group", ProviderKey: "azure", Service: "azure"},
		},
		{
			name:  "gcp calibrated",
			group: "compute.gcp.upbound.io",
			kind:  "Instance",
			want:  Info{TFType: "google_compute_instance", ProviderKey: "google", Service: "compute", InternalType: "instances"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Lookup(tc.group, tc.kind)
			if !ok {
				t.Fatalf("Lookup(%q, %q) not found", tc.group, tc.kind)
			}
			if got.InternalType != "" && len(got.Attrs) == 0 {
				t.Errorf("Lookup(%q, %q): calibrated type has no attribute schema", tc.group, tc.kind)
			}
			if got.TFType != tc.want.TFType || got.ProviderKey != tc.want.ProviderKey ||
				got.Service != tc.want.Service || got.InternalType != tc.want.InternalType {
				t.Fatalf("Lookup(%q, %q) = %+v, want %+v", tc.group, tc.kind, got, tc.want)
			}
		})
	}

	if _, ok := Lookup("ec2.aws.upbound.io", "NoSuchKind"); ok {
		t.Fatal("Lookup of unknown kind should miss")
	}
	if IsManagedResourceGroup("apps") || !IsManagedResourceGroup("azure.upbound.io") || !IsManagedResourceGroup("storage.gcp.m.upbound.io") {
		t.Fatal("IsManagedResourceGroup misclassified a group")
	}
}
