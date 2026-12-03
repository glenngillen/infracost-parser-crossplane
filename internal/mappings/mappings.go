// Package mappings resolves Crossplane managed-resource GVKs to Terraform
// resource types. The per-provider tables are generated from the Upjet
// provider Go modules by tools/gen-mappings (bump the deps in its go.mod to
// pick up new resources); this file is the hand-written registry and lookup
// logic on top of them.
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

// AttrSpec describes one provider-internal attribute of a calibrated
// Terraform resource type. The pricing plugins do not read Terraform
// attribute names: the official terraform parser translates them into a
// per-resource internal schema (keys renamed, nested blocks flattened,
// strings converted to enums). cmd/gen-typemap calibrates this schema.
type AttrSpec struct {
	// Key is the internal attribute key the provider plugin reads,
	// e.g. "disk_type".
	Key string
	// Source is the Terraform-side source path in snake_case,
	// e.g. "storage_account_type" or "settings[0].tier".
	Source string
	// Kind is the value kind the provider expects: "string", "int",
	// "double", "bool", "enum", or "list".
	Kind string
	// Enum maps the Terraform string value to the provider-internal enum
	// for Kind "enum", e.g. {"Premium_LRS": 4}. Values not in the map are
	// omitted so the provider falls back to its default.
	Enum map[string]uint32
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
	// Attrs is the calibrated internal attribute schema for the type (nil
	// when not calibrated; the converter then passes snake_case Terraform
	// attributes through unchanged).
	Attrs []AttrSpec
}

type providerFamily struct {
	// groupSuffix is the normalized (cluster-scoped) API group suffix,
	// e.g. ".aws.upbound.io".
	groupSuffix string
	// providerKey is the fallback tree provider bucket for kinds whose TF
	// type has not been calibrated into the family's typeMap.
	providerKey string
	gvkToTF     map[string]string
	typeMap     map[string]InternalType
	attrMap     map[string][]AttrSpec
}

// matches reports whether a normalized group belongs to this family: either a
// service-prefixed group ("ec2.aws.upbound.io") or the bare root group
// ("azure.upbound.io", home of e.g. ResourceGroup).
func (f providerFamily) matches(group string) bool {
	return strings.HasSuffix(group, f.groupSuffix) || group == strings.TrimPrefix(f.groupSuffix, ".")
}

// families routes an API group to its provider table.
var families = []providerFamily{
	{groupSuffix: ".aws.upbound.io", providerKey: "aws", gvkToTF: awsGVKToTF, typeMap: awsTypeMap, attrMap: awsAttrMap},
	{groupSuffix: ".azure.upbound.io", providerKey: "azure", gvkToTF: azureGVKToTF, typeMap: azureTypeMap, attrMap: azureAttrMap},
	{groupSuffix: ".gcp.upbound.io", providerKey: "google", gvkToTF: gcpGVKToTF, typeMap: gcpTypeMap, attrMap: gcpAttrMap},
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
		if !f.matches(g) {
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
		if it, ok := f.typeMap[tfType]; ok {
			info.ProviderKey = it.ProviderKey
			info.Service = it.Service
			info.InternalType = it.Type
			info.Attrs = f.attrMap[tfType]
		}
		return info, true
	}
	return Info{}, false
}

// TFTypesFor returns every Terraform resource type present in the GVK table
// of the family with the given provider key (deduplicated). Used by
// cmd/gen-typemap.
func TFTypesFor(providerKey string) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range families {
		if f.providerKey != providerKey {
			continue
		}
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
		if f.matches(g) {
			return true
		}
	}
	return false
}
