package catalog

// Schema returns a JSON Schema (draft 2020-12) for workflow.v1 recipes. It is
// generated from the step catalog, so the list of operations and their
// parameters cannot drift from Steps. The schema describes structure only;
// Validate adds the cross-field rules a schema cannot express.
func Schema() map[string]any {
	ops := []any{}
	variants := []any{}
	for _, s := range Steps() {
		ops = append(ops, string(s.Op))
		variants = append(variants, stepVariant(s))
	}
	column := map[string]any{"type": "string", "minLength": 1}
	return map[string]any{
		"$schema":              "https://json-schema.org/draft/2020-12/schema",
		"title":                "Refinery workflow.v1 recipe",
		"type":                 "object",
		"required":             []any{"version", "name"},
		"additionalProperties": false,
		"properties": map[string]any{
			"version": map[string]any{"const": "workflow.v1"},
			"name":    map[string]any{"type": "string", "minLength": 1},
			"inputs":  map[string]any{"type": "array", "items": map[string]any{"$ref": "#/$defs/input"}},
			"steps":   map[string]any{"type": "array", "items": map[string]any{"$ref": "#/$defs/step"}},
			"outputs": map[string]any{"type": "array", "items": map[string]any{
				"type": "object", "required": []any{"id"}, "additionalProperties": false,
				"properties": map[string]any{"id": map[string]any{"type": "string"}, "format": map[string]any{"type": "string"}},
			}},
		},
		"$defs": map[string]any{
			"input": map[string]any{
				"type": "object", "required": []any{"id"}, "additionalProperties": false,
				"properties": map[string]any{
					"id": map[string]any{"type": "string", "minLength": 1}, "name": map[string]any{"type": "string"},
					"required": map[string]any{"type": "boolean"},
					"columns": map[string]any{"type": "array", "items": map[string]any{
						"type": "object", "required": []any{"name"}, "additionalProperties": false,
						"properties": map[string]any{
							"name":        column,
							"type":        map[string]any{"enum": []any{"string", "integer", "float", "boolean", "date"}},
							"required":    map[string]any{"type": "boolean"},
							"aliases":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
							"drift":       map[string]any{"type": "string"},
							"max_emptied": map[string]any{"type": "integer", "minimum": 0},
						},
					}},
				},
			},
			"step": map[string]any{
				"type": "object", "required": []any{"type", "op"},
				"properties": map[string]any{"op": map[string]any{"enum": ops}},
				"oneOf":      variants,
			},
		},
	}
}

func stepVariant(s Step) map[string]any {
	props := map[string]any{
		"id":      map[string]any{"type": "string"},
		"type":    map[string]any{"const": "transform"},
		"name":    map[string]any{"type": "string"},
		"enabled": map[string]any{"type": "boolean"},
		"op":      map[string]any{"const": string(s.Op)},
	}
	required := []any{"type", "op"}
	columnRef := map[string]any{"type": "string", "minLength": 1}
	switch s.Target {
	case TargetColumn:
		props["column"] = columnRef
		props["columns"] = map[string]any{"type": "array", "minItems": 1, "items": columnRef}
	case TargetDerived:
		required = append(required, "outputColumn")
	}
	if s.OutputColumn || s.Target == TargetDerived {
		props["outputColumn"] = columnRef
	}
	if len(s.Params) > 0 {
		paramProps := map[string]any{}
		paramRequired := []any{}
		for _, p := range s.Params {
			paramProps[p.Name] = paramSchema(p)
			if p.Required {
				paramRequired = append(paramRequired, p.Name)
			}
		}
		params := map[string]any{"type": "object", "properties": paramProps}
		if len(paramRequired) > 0 {
			params["required"] = paramRequired
			required = append(required, "params")
		}
		props["params"] = params
	}
	return map[string]any{
		"title": string(s.Op), "description": s.Summary,
		"type": "object", "required": required, "additionalProperties": false, "properties": props,
	}
}

func paramSchema(p Param) map[string]any {
	schema := map[string]any{"description": p.Description}
	switch p.Type {
	case "string":
		schema["type"] = "string"
		if len(p.Enum) > 0 {
			enum := make([]any, len(p.Enum))
			for i, v := range p.Enum {
				enum[i] = v
			}
			schema["enum"] = enum
		}
	case "integer":
		schema["type"] = "integer"
	case "number":
		schema["type"] = "number"
	case "string[]":
		schema["type"] = "array"
		schema["items"] = map[string]any{"type": "string"}
	case "map":
		schema["type"] = "object"
	case "object[]":
		schema["type"] = "array"
		schema["items"] = map[string]any{"type": "object"}
	}
	return schema
}
