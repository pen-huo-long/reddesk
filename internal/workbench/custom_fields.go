package workbench

import (
	"fmt"
	"slices"
	"strings"

	r "reddesk/internal/redmine"
)

type CustomFieldInput struct {
	ID             int
	Name           string
	Format         string
	PossibleValues []string
	Options        []r.CustomFieldOption
	Required       bool
	Multiple       bool
	Value          string
	OrigValue      string
}

func formatFieldValue(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case []any:
		parts := make([]string, 0, len(x))
		for _, el := range x {
			if s := strings.TrimSpace(fmt.Sprint(el)); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ", ")
	case []string:
		return strings.Join(x, ", ")
	default:
		return fmt.Sprint(x)
	}
}

func parseFieldInputValue(f CustomFieldInput) any {
	raw := strings.TrimSpace(f.Value)
	if !f.Multiple {
		return raw
	}
	if raw == "" {
		return []string{}
	}
	normalized := strings.NewReplacer("、", ",", "\n", ",", "，", ",").Replace(raw)
	var out []string
	for _, part := range strings.Split(normalized, ",") {
		if s := strings.TrimSpace(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func buildCustomFieldInputs(refs []r.Ref, defs map[int]r.CustomFieldDef, schema *r.IssuePageMeta) []CustomFieldInput {
	out := make([]CustomFieldInput, 0, len(refs))
	for _, f := range refs {
		if f.ID <= 0 && strings.TrimSpace(f.Name) == "" {
			continue
		}
		val := formatFieldValue(f.Value)
		item := CustomFieldInput{
			ID:        f.ID,
			Name:      f.Name,
			Multiple:  f.Multiple,
			Value:     val,
			OrigValue: val,
		}
		if def, ok := defs[f.ID]; ok {
			if item.Name == "" {
				item.Name = def.Name
			}
			item.Format = def.Format
			item.PossibleValues = slices.Clone(def.PossibleValues)
			item.Options = slices.Clone(def.Options)
			if def.Multiple {
				item.Multiple = true
			}
		}
		// 仅使用当前表单对应的 schema 必填标记，防止跨 tracker 污染
		if schema != nil && len(schema.CustomFields) > 0 {
			if sd, ok := schema.CustomFields[f.ID]; ok {
				if item.Name == "" && sd.Name != "" {
					item.Name = sd.Name
				}
				if item.Format == "" && sd.Format != "" {
					item.Format = sd.Format
				}
				if len(item.Options) == 0 && len(sd.Options) > 0 {
					item.Options = slices.Clone(sd.Options)
				}
				if len(item.PossibleValues) == 0 && len(sd.PossibleValues) > 0 {
					item.PossibleValues = slices.Clone(sd.PossibleValues)
				}
				if sd.Multiple {
					item.Multiple = true
				}
				item.Required = sd.Required
			}
		}
		out = append(out, item)
	}
	return out
}
