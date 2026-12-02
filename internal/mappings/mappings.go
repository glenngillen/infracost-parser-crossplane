// Package mappings resolves Crossplane managed-resource GVKs to Terraform
// resource types. The per-provider tables are generated from the Upjet
// provider repositories by cmd/gen-mappings; this file is the hand-written
// registry and lookup logic on top of them.
package mappings

import "strings"

// InternalType is the provider-internal tree bucket for a Terraform resource
// type, calibrated from the official terraform parser by cmd/gen-typemap. The
// Infracost provider plugins route pricing on the internal Type string (e.g.
// "instances" for aws_instance in service "ec2"), not on the Terraform type.
type InternalType struct {
	ProviderKey string
	Service     string
	Type        string
}

// Info describes how a managed-resource GVK maps into the cost tree.
type Info struct {
	// TFType is the Terraform resource type, e.g. "aws_instance". It goes
	// into Definition.ResourceType.
	TFType string
	// ProviderKey is the tree provider bucket, e.g. "aws".
	ProviderKey string
	// Service is the tree service bucket, e.g. "ec2".
	Service string
	// InternalType is the provider-internal resource type the pricing
	// plugins route on. Empty when the type has not been calibrated — such
	// resources cannot be priced and are marked unsupported.
	InternalType string
}

type providerFamily struct {
	// groupSuffix is the normalized (cluster-scoped) API group suffix,
	// e.g. ".aws.upbound.io".
	groupSuffix string
	providerKey string
	gvkToTF     map[string]string
}

// families routes an API group to its provider table. GCP and Azure are added
// here once their tables are generated.
var families = []providerFamily{
	{groupSuffix: ".aws.upbound.io", providerKey: "aws", gvkToTF: awsGVKToTF},
}

// NormalizeGroup maps the namespaced v2 API groups (*.m.upbound.io) onto the
// legacy cluster-scoped ones so both resolve against the same table:
// "ec2.aws.m.upbound.io" -> "ec2.aws.upbound.io".
func NormalizeGroup(group string) string {
	return strings.Replace(group, ".m.upbound.io", ".upbound.io", 1)
}

// Lookup resolves an API group + kind to its Terraform mapping.
func Lookup(group, kind string) (Info, bool) {
	g := NormalizeGroup(group)
	for _, f := range families {
		if !strings.HasSuffix(g, f.groupSuffix) {
			continue
		}
		tfType, ok := f.gvkToTF[g+"/"+kind]
		if !ok {
			return Info{}, false
		}
		info := Info{
			TFType:      tfType,
			ProviderKey: f.providerKey,
			Service:     strings.SplitN(g, ".", 2)[0],
		}
		if it, ok := awsTypeMap[tfType]; ok {
			info.ProviderKey = it.ProviderKey
			info.Service = it.Service
			info.InternalType = it.Type
		}
		return info, true
	}
	return Info{}, false
}

// AllTFTypes returns every Terraform resource type present in the GVK tables
// (deduplicated). Used by cmd/gen-typemap.
func AllTFTypes() []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range families {
		for _, tfType := range f.gvkToTF {
			if !seen[tfType] {
				seen[tfType] = true
				out = append(out, tfType)
			}
		}
	}
	return out
}

// IsManagedResourceGroup reports whether the API group belongs to a provider
// family this plugin understands (regardless of whether the specific kind is
// mapped).
func IsManagedResourceGroup(group string) bool {
	g := NormalizeGroup(group)
	for _, f := range families {
		if strings.HasSuffix(g, f.groupSuffix) {
			return true
		}
	}
	return false
}

// GroupSuffixes returns every API group suffix (cluster-scoped and namespaced
// v2 variants) that identifies a managed resource. IdentifyProjects uses these
// to content-sniff rendered manifest files.
func GroupSuffixes() []string {
	var out []string
	for _, f := range families {
		out = append(out,
			f.groupSuffix,
			strings.Replace(f.groupSuffix, ".upbound.io", ".m.upbound.io", 1),
		)
	}
	return out
}
