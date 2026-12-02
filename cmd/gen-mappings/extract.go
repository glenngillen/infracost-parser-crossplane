package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
)

// extractMappings walks an Upjet provider repo's apis/ tree and returns a map
// of "group/Kind" (normalized cluster-scoped group) -> Terraform resource
// type. It relies on the generated files per group/version package:
//
//   - zz_groupversion_info.go: const CRDGroup = "ec2.aws.upbound.io"
//   - zz_*terraformed*.go: func (mg *Instance) GetTerraformResourceType() string { return "aws_instance" }
//     (older layouts use one zz_generated.terraformed.go per package, newer
//     ones a zz_<resource>_terraformed.go per kind)
func extractMappings(repoRoot string) (map[string]string, error) {
	apisRoot := filepath.Join(repoRoot, "apis")
	out := map[string]string{}

	err := filepath.WalkDir(apisRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		group, err := extractCRDGroup(filepath.Join(path, "zz_groupversion_info.go"))
		if err != nil || group == "" {
			return nil // not a group/version package
		}

		tfFiles, err := filepath.Glob(filepath.Join(path, "zz_*terraformed*.go"))
		if err != nil {
			return err
		}

		group = normalizeGroup(group)
		for _, tfFile := range tfFiles {
			kinds, err := extractTerraformTypes(tfFile)
			if err != nil {
				continue // file without GetTerraformResourceType methods
			}
			for kind, tfType := range kinds {
				key := group + "/" + kind
				if existing, ok := out[key]; ok && existing != tfType {
					return fmt.Errorf("conflicting mapping for %s: %q vs %q", key, existing, tfType)
				}
				out[key] = tfType
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no mappings found under %s", apisRoot)
	}
	return out, nil
}

// normalizeGroup folds the namespaced v2 API groups onto the cluster-scoped
// ones, mirroring mappings.NormalizeGroup in the plugin.
func normalizeGroup(group string) string {
	return strings.Replace(group, ".m.upbound.io", ".upbound.io", 1)
}

func extractCRDGroup(file string) (string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
	if err != nil {
		return "", err
	}
	for _, decl := range f.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || (gen.Tok != token.CONST && gen.Tok != token.VAR) {
			continue
		}
		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if name.Name != "CRDGroup" || i >= len(vs.Values) {
					continue
				}
				if lit, ok := vs.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					return strconv.Unquote(lit.Value)
				}
			}
		}
	}
	return "", nil
}

// extractTerraformTypes returns receiver-kind -> TF type for every
// GetTerraformResourceType method in the file.
func extractTerraformTypes(file string) (map[string]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "GetTerraformResourceType" || fn.Recv == nil || len(fn.Recv.List) == 0 {
			continue
		}
		kind := receiverType(fn.Recv.List[0].Type)
		tfType := returnedString(fn.Body)
		if kind != "" && tfType != "" {
			out[kind] = tfType
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no GetTerraformResourceType methods in %s", file)
	}
	return out, nil
}

func receiverType(expr ast.Expr) string {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if ident, ok := expr.(*ast.Ident); ok {
		return ident.Name
	}
	return ""
}

func returnedString(body *ast.BlockStmt) string {
	if body == nil {
		return ""
	}
	for _, stmt := range body.List {
		ret, ok := stmt.(*ast.ReturnStmt)
		if !ok || len(ret.Results) != 1 {
			continue
		}
		if lit, ok := ret.Results[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
			s, err := strconv.Unquote(lit.Value)
			if err == nil {
				return s
			}
		}
	}
	return ""
}
