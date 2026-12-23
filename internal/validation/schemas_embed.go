package validation

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rcook/software-factory/schemas"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

var (
	compiledFactory *jsonschema.Schema
	compiledWorker  *jsonschema.Schema
	compiledRunner  *jsonschema.Schema
	// automation/webhook validators are compiled alongside the others —
	// their document kinds are validated by ValidateTree.
	compiledAutomation *jsonschema.Schema
	compiledWebhook    *jsonschema.Schema

	// schemaCompileProblems records embedded schemas that failed to parse or
	// compile. ValidateTree surfaces them as validation errors so a broken
	// schema can never silently disable schema validation.
	schemaCompileProblems []string
)

func init() {
	compiler := jsonschema.NewCompiler()
	// Optional schemas may be absent from a minimal checkout; required ones
	// must exist — a missing required schema is recorded as a problem so
	// ValidateTree reports it instead of silently skipping schema validation.
	required := map[string]bool{
		"common.schema.json": true, "factory.schema.json": true, "worker.schema.json": true,
		"runner.schema.json": true, "automation.schema.json": true, "webhook.schema.json": true,
		"import.schema.json": true,
	}
	// Register all schemas by their filename as resource name — matches $ref: "common.schema.json#/$defs/..."
	for _, name := range []string{"common.schema.json", "factory.schema.json", "worker.schema.json", "runner.schema.json", "automation.schema.json", "webhook.schema.json", "import.schema.json", "scorer.schema.json", "benchmark.schema.json"} {
		data, err := schemas.FS.ReadFile(name)
		if err != nil {
			if required[name] {
				schemaCompileProblems = append(schemaCompileProblems, fmt.Sprintf("%s: missing from embedded schemas (run make fetch-schemas): %v", name, err))
			}
			continue
		}
		var doc any
		if err := json.Unmarshal(data, &doc); err != nil {
			schemaCompileProblems = append(schemaCompileProblems, fmt.Sprintf("%s: parse: %v", name, err))
			continue
		}
		// Add resource with URL matching $ref target (plain filename — all
		// cross-schema refs in the spec use bare filenames like
		// "common.schema.json#/$defs/...").
		if err := compiler.AddResource(name, doc); err != nil {
			schemaCompileProblems = append(schemaCompileProblems, fmt.Sprintf("%s: register: %v", name, err))
			continue
		}
	}
	// Compile best-effort: a schema that fails to compile disables schema
	// validation for that document kind (invariants still run), and the failure
	// is surfaced by ValidateTree via schemaCompileProblems.
	for name, target := range map[string]**jsonschema.Schema{
		"factory.schema.json":    &compiledFactory,
		"worker.schema.json":     &compiledWorker,
		"runner.schema.json":     &compiledRunner,
		"automation.schema.json": &compiledAutomation,
		"webhook.schema.json":    &compiledWebhook,
	} {
		s, err := compiler.Compile(name)
		if err != nil {
			schemaCompileProblems = append(schemaCompileProblems, fmt.Sprintf("%s: compile: %v", name, err))
			continue
		}
		*target = s
	}
}

func validateWithSchema(schema *jsonschema.Schema, data any) []ValidationError {
	if schema == nil {
		return nil
	}
	// YAML-decoded values carry Go-native types (int, time.Time, …).
	// Normalize via a JSON round-trip so the validator sees exactly the
	// JSON-compatible types the browser-side Ajv validator sees — parity.
	// If the document can't be encoded to JSON at all (e.g. mapping keys
	// YAML decoded to non-strings), report it instead of validating raw
	// Go values that don't match JSON Schema semantics.
	normalized := data
	if b, err := json.Marshal(data); err == nil {
		var v any
		if err := json.Unmarshal(b, &v); err == nil {
			normalized = v
		} else {
			return []ValidationError{{Path: "", Message: fmt.Sprintf("document contains values not representable as JSON: %v", err), SchemaRef: "schema"}}
		}
	} else {
		return []ValidationError{{Path: "", Message: fmt.Sprintf("document contains values not representable as JSON: %v", err), SchemaRef: "schema"}}
	}
	if err := schema.Validate(normalized); err == nil {
		return nil
	} else {
		// jsonschema returns *jsonschema.ValidationError with a cause tree
		var errs []ValidationError
		if ve, ok := err.(*jsonschema.ValidationError); ok {
			collectSchemaErrors(ve, "", &errs)
		} else {
			errs = append(errs, ValidationError{Path: "", Message: err.Error(), SchemaRef: "schema"})
		}
		return errs
	}
}

func collectSchemaErrors(ve *jsonschema.ValidationError, basePath string, out *[]ValidationError) {
	// v6 API: InstanceLocation is a []string of path segments, e.g. ["repositories", "0", "owner"]
	path := strings.Join(ve.InstanceLocation, ".")
	fullPath := basePath
	if path != "" {
		if basePath != "" {
			fullPath = basePath + "." + path
		} else {
			fullPath = path
		}
	}
	// If no nested causes, report this error
	if len(ve.Causes) == 0 {
		schemaRef := ""
		if ve.ErrorKind != nil {
			schemaRef = strings.Join(ve.ErrorKind.KeywordPath(), "/")
		}
		*out = append(*out, ValidationError{Path: fullPath, Message: ve.Error(), SchemaRef: schemaRef})
		return
	}
	// Cause InstanceLocations are absolute (rooted at the document), not
	// relative to the parent — recursing with the accumulated prefix would
	// duplicate path segments.
	for _, c := range ve.Causes {
		collectSchemaErrors(c, "", out)
	}
}
