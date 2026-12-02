package convert

import "testing"

func TestSnakeCase(t *testing.T) {
	tests := map[string]string{
		"region":               "region",
		"instanceType":         "instance_type",
		"dbInstanceClass":      "db_instance_class",
		"ipAddress":            "ip_address",
		"enableHttpEndpoint":   "enable_http_endpoint",
		"ipv6CidrBlock":        "ipv6_cidr_block",
		"iamInstanceProfile":   "iam_instance_profile",
		"cidrBlock":            "cidr_block",
		"enableDnsHostnames":   "enable_dns_hostnames",
		"mapPublicIpOnLaunch":  "map_public_ip_on_launch",
		"destinationCidrBlock": "destination_cidr_block",
		"availabilityZone":     "availability_zone",
		"fromPort":             "from_port",
		"multiAz":              "multi_az",
		"allocatedStorage":     "allocated_storage",
		"rootBlockDevice":      "root_block_device",
		"volumeSize":           "volume_size",
		"skipFinalSnapshot":    "skip_final_snapshot",
		"tags":                 "tags",
	}
	for camel, want := range tests {
		if got := SnakeCase(camel); got != want {
			t.Errorf("SnakeCase(%q) = %q, want %q", camel, got, want)
		}
	}
}

func TestIsRefOrSelector(t *testing.T) {
	refs := []string{"vpcIdRef", "subnetIdRefs", "vpcIdSelector", "securityGroupIdSelector"}
	for _, k := range refs {
		if !isRefOrSelector(k) {
			t.Errorf("isRefOrSelector(%q) = false, want true", k)
		}
	}
	attrs := []string{"region", "cidrBlock", "preferences", "refreshMode"}
	for _, k := range attrs {
		if isRefOrSelector(k) {
			t.Errorf("isRefOrSelector(%q) = true, want false", k)
		}
	}
}
