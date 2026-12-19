package workflow

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

const BundleVersion = "chichi.workflow.bundle/v1"

type ExportBundle struct {
	BundleVersion string       `json:"bundle_version"`
	ExportedAt    time.Time    `json:"exported_at"`
	Workflows     []Definition `json:"workflows"`
}

// Export creates a deterministic, versioned JSON bundle. Validation rejects
// literal secrets; version history and internal metadata are not exported.
func Export(defs []Definition) ([]byte, error) {
	if len(defs) == 0 || len(defs) > 64 {
		return nil, errors.New("export requires 1-64 workflows")
	}
	cleaned := make([]Definition, 0, len(defs))
	seen := map[string]bool{}
	for _, def := range defs {
		if seen[def.ID] {
			return nil, errors.New("duplicate workflow ID in export")
		}
		seen[def.ID] = true
		if err := ValidateDefinition(def, BuiltinRegistry()); err != nil {
			return nil, fmt.Errorf("workflow %s: %w", def.ID, err)
		}
		copyDef := def.Clone()
		if copyDef.Metadata != nil {
			for key := range copyDef.Metadata {
				lower := strings.ToLower(key)
				if strings.Contains(lower, "secret") || strings.Contains(lower, "credential") || strings.Contains(lower, "internal") {
					delete(copyDef.Metadata, key)
				}
			}
			if len(copyDef.Metadata) == 0 {
				copyDef.Metadata = nil
			}
		}
		cleaned = append(cleaned, copyDef)
	}
	sort.Slice(cleaned, func(i, j int) bool { return cleaned[i].ID < cleaned[j].ID })
	bundle := ExportBundle{BundleVersion: BundleVersion, ExportedAt: time.Now().UTC(), Workflows: cleaned}
	raw, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(raw) > 8*1024*1024 {
		return nil, errors.New("export bundle too large")
	}
	return raw, nil
}

// Import validates a versioned bundle strictly. Definitions with a future/
// unsupported schema version are rejected rather than silently downgraded.
func Import(raw []byte, registry *NodeRegistry) ([]Definition, error) {
	if registry == nil {
		registry = BuiltinRegistry()
	}
	if len(raw) == 0 || len(raw) > 16*1024*1024 {
		return nil, errors.New("import bundle empty or too large")
	}
	var bundle ExportBundle
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&bundle); err != nil {
		return nil, errors.New("invalid workflow bundle JSON")
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, errors.New("trailing workflow bundle content")
	}
	if bundle.BundleVersion != BundleVersion {
		return nil, fmt.Errorf("unsupported workflow bundle version %q", bundle.BundleVersion)
	}
	if len(bundle.Workflows) == 0 || len(bundle.Workflows) > 64 {
		return nil, errors.New("import bundle requires 1-64 workflows")
	}
	seen := map[string]bool{}
	out := make([]Definition, 0, len(bundle.Workflows))
	for _, def := range bundle.Workflows {
		if seen[def.ID] {
			return nil, errors.New("duplicate workflow ID in bundle")
		}
		seen[def.ID] = true
		if err := ValidateDefinition(def, registry); err != nil {
			return nil, fmt.Errorf("workflow %s: %w", def.ID, err)
		}
		// Imported definitions are drafts; a new immutable version is assigned
		// only when the administrator publishes them.
		def.Version = 0
		out = append(out, def)
	}
	return out, nil
}

type ImportPreviewItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Action  string `json:"action"` // create, update, unchanged
	Current int    `json:"current_version,omitempty"`
}

// PreviewImport compares an import bundle with current workflow summaries.
func PreviewImport(raw []byte, registry *NodeRegistry, existing []WorkflowSummary) ([]ImportPreviewItem, []Definition, error) {
	defs, err := Import(raw, registry)
	if err != nil {
		return nil, nil, err
	}
	byID := map[string]WorkflowSummary{}
	for _, summary := range existing {
		byID[summary.ID] = summary
	}
	preview := make([]ImportPreviewItem, 0, len(defs))
	for _, def := range defs {
		item := ImportPreviewItem{ID: def.ID, Name: def.Name, Action: "create"}
		if summary, ok := byID[def.ID]; ok {
			item.Current = summary.LatestVersion
			item.Action = "update"
		}
		preview = append(preview, item)
	}
	return preview, defs, nil
}
