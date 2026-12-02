# infracost-parser-crossplane

An [Infracost](https://www.infracost.io) parser plugin that turns **pre-rendered
Crossplane manifests** into cost estimates.

Upjet-based Crossplane providers ([provider-upjet-aws](https://github.com/crossplane-contrib/provider-upjet-aws),
-gcp, -azure) are thin wrappers around the Terraform providers: a managed
resource's `spec.forProvider` fields are camelCase re-encodings of the Terraform
schema's snake_case attributes, and every GVK corresponds to exactly one
Terraform resource type. This plugin reverses that mapping — it parses rendered
managed resources into Infracost's cost tree with Terraform types
(`aws_instance`, `aws_db_instance`, ...) and snake_case attributes, and the
official Infracost provider plugins price them. No custom pricing logic.

## Workflow

Render your composition first, then point infracost at the output:

```sh
# with the up CLI
up composition render --xrd apis/networks/definition.yaml \
    apis/networks/composition.yaml \
    examples/networks/configuration-aws-network.yaml > rendered.yaml

# or with the crossplane CLI
crossplane render xr.yaml composition.yaml functions.yaml > rendered.yaml

infracost breakdown --path .
```

The plugin protocol is path-based, so the render output must land in a file —
a direct pipe (`up composition render ... | infracost ...`) is not supported.

A directory is claimed as one project when at least one YAML file directly
inside it contains a managed-resource apiVersion (e.g.
`ec2.aws.upbound.io/v1beta1` or the namespaced-v2 `ec2.aws.m.upbound.io/v1beta1`).
All rendered manifest files in the directory are parsed into one project.
Directory-claiming (rather than per-file claiming) is required to win rendered
files from the official kubernetes parser, which claims whole YAML directories;
the CLI resolves competing directory claims by identification priority (ours
is 5, kubernetes is 0), but a file claim always loses to a directory claim.

## What gets parsed

| Document | Behaviour |
|---|---|
| Managed resource with mapped GVK | converted to a Terraform-typed resource and priced |
| Managed resource with unknown GVK | reported in `unsupported_resources` + a warning diagnostic |
| Composites/claims, Compositions, XRDs, ProviderConfigs, packages, provider-kubernetes `Object`, provider-helm `Release` | skipped (counted in an info diagnostic) |
| Plain Kubernetes documents | skipped |

Conversion details:

- `spec.forProvider` is deep-merged over `spec.initProvider` (forProvider wins)
  and converted to snake_case Terraform attributes.
- `*Ref` / `*Refs` / `*Selector` fields (e.g. `vpcIdSelector`) are dropped —
  they carry no concrete value at render time, so the referenced Terraform
  attribute is simply absent. This is usually cost-neutral (IDs don't drive
  prices).
- Map-valued user data (`tags`, `tagsAll`, `labels`) keeps its keys untouched;
  tags are also emitted as tree tags.
- Identity comes from the `crossplane.io/composition-resource-name` annotation
  plus the `crossplane.io/composite` label (rendered resources usually only
  have `metadata.generateName`), falling back to `metadata.name`.
- Region comes from `spec.forProvider.region` (AWS), with
  `default_region` (see below) as fallback.

## Options (`raw_options`)

The plugin's project options in `infracost.yml`:

```json
{"default_region": "us-east-1"}
```

- `default_region` (optional): applied to resources whose manifest carries no
  region; such resources are marked `region_is_synthetic` in the tree.

## Supported providers

- **AWS** — generated from provider-upjet-aws (see the pinned tag in
  `cmd/gen-mappings/main.go`); both cluster-scoped (`*.aws.upbound.io`) and
  namespaced v2 (`*.aws.m.upbound.io`) API groups.
- GCP and Azure: planned; the generator is provider-generic.

Two generated tables drive the plugin:

1. **GVK → Terraform type** (`make generate-mappings`): AST-extracted from the
   Upjet provider repo (1029 AWS resources at the pinned tag).
2. **Terraform type → provider-internal type** (`make generate-typemap`): the
   Infracost pricing plugins route on an internal type registry (e.g.
   `aws_instance` → service `ec2`, type `instances`), not on Terraform type
   names. This table is calibrated empirically by running the official
   `infracost-parser-terraform` plugin (which must be installed — run
   `infracost scan` once) over synthetic configs. Types without a calibrated
   internal type are exactly the ones Infracost cannot price (free or
   unsupported) — they are marked unsupported in the tree.

Regenerate both after bumping the pinned provider tag or after Infracost adds
newly priced resource types. New GVKs that ship in provider versions newer than
the pinned tag show up as `unsupported_resources` with a warning until you
regenerate.

## Development

```sh
make build            # build the plugin binary
make test             # unit tests (golden fixtures under server/testdata)
make install          # copy the binary into the infracost plugin directory
infracost plugin list # verify discovery: "haarchri/crossplane"
```

For local development point the CLI at a scratch plugin dir:

```sh
export INFRACOST_CLI_PLUGIN_DIR=$PWD
infracost breakdown --path examples/ --log-level debug
```

## Limitations

- A directory mixing rendered managed resources and plain Kubernetes workloads
  is claimed whole by this plugin, so the Kubernetes workloads in it are not
  priced by the official kubernetes parser. Render Crossplane output into its
  own directory.
- Attribute names inside nested blocks are passed through as snake_case
  Terraform names; the pricing plugins' internal attribute registry mostly
  matches top-level names but can differ for nested blocks (e.g.
  `root_block_device` volume size/type are not yet picked up — the instance
  still prices, the volume falls back to defaults). Attribute-level calibration
  is planned; a per-attribute override table exists for exactly this.
