// Package options holds this plugin's own options — the typed shape it expects
// in ParseRequest.raw_options. raw_options is always JSON; the CLI persists it
// in the project's infracost.yml and passes it back verbatim on every Parse.
package options

// Options is the raw_options schema for the crossplane parser plugin.
type Options struct {
	// DefaultRegion is applied to any managed resource whose manifest does
	// not carry a region. Resources priced this way are marked with
	// region_is_synthetic in the tree.
	DefaultRegion string `json:"default_region,omitempty"`
}
