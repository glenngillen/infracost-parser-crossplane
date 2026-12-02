package convert

import (
	"regexp"
	"strings"
)

// snakeOverrides handles attribute names whose camelCase form does not
// round-trip through the algorithmic inverse (verified case by case against
// the Terraform provider schemas). Keyed by camelCase, value is the exact
// Terraform attribute name.
var snakeOverrides = map[string]string{}

// lowerCamel matches the field names Upjet generates. Anything else (e.g. a
// user tag key like "Name" or "kubernetes.io/role/elb") is user data, not a
// schema field, and must not be converted.
var lowerCamel = regexp.MustCompile(`^[a-z][a-zA-Z0-9]*$`)

// SnakeCase converts an Upjet lowerCamelComputed field name back to its
// Terraform snake_case attribute name. Upjet's snake→camel conversion never
// uppercases acronyms mid-word (db_instance_class -> dbInstanceClass,
// ip_address -> ipAddress, ipv6_cidr_block -> ipv6CidrBlock), so the exact
// inverse is: insert '_' before every uppercase rune, lowercase everything.
// Keys that don't look like generated field names are returned unchanged.
func SnakeCase(camel string) string {
	if override, ok := snakeOverrides[camel]; ok {
		return override
	}
	if !lowerCamel.MatchString(camel) {
		return camel
	}
	var b strings.Builder
	b.Grow(len(camel) + 4)
	for _, r := range camel {
		if r >= 'A' && r <= 'Z' {
			b.WriteByte('_')
			b.WriteByte(byte(r - 'A' + 'a'))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// isRefOrSelector reports whether a forProvider key is an Upjet cross-resource
// reference or selector field (vpcIdRef, subnetIdRefs, vpcIdSelector). These
// are not Terraform attributes and carry no concrete value at render time, so
// they are dropped from the attribute conversion.
func isRefOrSelector(key string) bool {
	return strings.HasSuffix(key, "Ref") ||
		strings.HasSuffix(key, "Refs") ||
		strings.HasSuffix(key, "Selector")
}
