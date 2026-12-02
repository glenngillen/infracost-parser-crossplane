package convert

import (
	"fmt"
	"sort"

	"github.com/infracost/proto/gen/go/infracost/tree"
)

// opaqueMapAttrs are map-valued Terraform attributes whose keys are user data
// (not schema fields): their contents pass through without key conversion or
// ref pruning.
var opaqueMapAttrs = map[string]bool{
	"tags":    true,
	"tagsAll": true,
	"labels":  true,
}

// attributesObject converts a merged forProvider map into a tree.ValueObject:
// keys camelCase -> snake_case, ref/selector fields dropped, values mapped to
// the tree.Value oneof. fieldPath is the dotted camelCase path used for
// source_field_name (e.g. "spec.forProvider").
func attributesObject(m map[string]any, fieldPath string) *tree.ValueObject {
	obj := &tree.ValueObject{Entries: map[string]*tree.Value{}}
	for key, raw := range m {
		if isRefOrSelector(key) {
			continue
		}
		path := fieldPath + "." + key
		if opaqueMapAttrs[key] {
			if sub, ok := raw.(map[string]any); ok {
				obj.Entries[SnakeCase(key)] = opaqueValue(sub, path)
				continue
			}
		}
		obj.Entries[SnakeCase(key)] = toValue(raw, path)
	}
	return obj
}

// opaqueValue maps a user-data map (e.g. tags) without touching its keys.
func opaqueValue(m map[string]any, fieldPath string) *tree.Value {
	obj := &tree.ValueObject{Entries: map[string]*tree.Value{}}
	for key, raw := range m {
		obj.Entries[key] = toValue(raw, fieldPath+"."+key)
	}
	return &tree.Value{
		SourceFieldName: &fieldPath,
		Value:           &tree.Value_ObjectValue{ObjectValue: obj},
	}
}

// valueFlagReal mirrors the flag the official terraform parser sets on values
// that come from real (non-synthetic) configuration.
const valueFlagReal = 1

func toValue(raw any, fieldPath string) *tree.Value {
	v := &tree.Value{SourceFieldName: &fieldPath, Flags: valueFlagReal}
	switch x := raw.(type) {
	case string:
		v.Value = &tree.Value_StringValue{StringValue: x}
	case bool:
		v.Value = &tree.Value_BoolValue{BoolValue: x}
	case int:
		v.Value = &tree.Value_IntValue{IntValue: int64(x)}
	case int64:
		v.Value = &tree.Value_IntValue{IntValue: x}
	case float64:
		v.Value = &tree.Value_DoubleValue{DoubleValue: x}
	case []any:
		list := &tree.ValueList{}
		for i, item := range x {
			list.Values = append(list.Values, toValue(item, fmt.Sprintf("%s[%d]", fieldPath, i)))
		}
		v.Value = &tree.Value_ListValue{ListValue: list}
	case map[string]any:
		v.Value = &tree.Value_ObjectValue{ObjectValue: attributesObject(x, fieldPath)}
	case nil:
		// leave the oneof unset
	default:
		v.Value = &tree.Value_StringValue{StringValue: fmt.Sprintf("%v", x)}
	}
	return v
}

// deepMerge returns base with overlay merged on top (overlay wins; nested
// maps merge recursively). Used to fold spec.initProvider under
// spec.forProvider.
func deepMerge(base, overlay map[string]any) map[string]any {
	if len(base) == 0 {
		return overlay
	}
	out := make(map[string]any, len(base)+len(overlay))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range overlay {
		if bm, ok := out[k].(map[string]any); ok {
			if om, ok := v.(map[string]any); ok {
				out[k] = deepMerge(bm, om)
				continue
			}
		}
		out[k] = v
	}
	return out
}

// sortedKeys gives deterministic iteration for tag emission.
func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
