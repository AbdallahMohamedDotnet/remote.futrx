package daytonatest

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
)

//go:embed testdata/api-openapi-subset.json
var contractJSON []byte

// Contract checks requests and responses against the part of Daytona's
// OpenAPI contract that Remote uses. It understands the subset of JSON Schema
// that contract is written in.
type Contract struct {
	doc map[string]any
}

// LoadContract reads the embedded contract subset.
func LoadContract() (*Contract, error) {
	var doc map[string]any
	decoder := json.NewDecoder(bytes.NewReader(contractJSON))
	if err := decoder.Decode(&doc); err != nil {
		return nil, err
	}
	return &Contract{doc: doc}, nil
}

// ValidateRequest checks a request: its path and method are in the contract,
// its query parameters are declared, and its body matches the schema.
func (c *Contract) ValidateRequest(method, path, rawQuery string, body []byte) error {
	operation, err := c.operation(method, path)
	if err != nil {
		return err
	}
	declared := map[string]bool{}
	for _, parameter := range c.parameters(operation, path) {
		if parameter["in"] == "query" {
			declared[parameter["name"].(string)] = true
		}
	}
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return err
	}
	for name := range query {
		if !declared[name] {
			return fmt.Errorf("%s %s: query parameter %q is not in the contract", method, path, name)
		}
	}
	requestBody, ok := operation["requestBody"].(map[string]any)
	if !ok {
		if len(bytes.TrimSpace(body)) > 0 {
			return fmt.Errorf("%s %s: the contract has no request body", method, path)
		}
		return nil
	}
	schema := lookup(c.resolve(requestBody), "content", "application/json", "schema")
	if schema == nil {
		return nil
	}
	return c.validateBody(schema, body, "request body")
}

// ValidateResponse checks a response body against the schema the contract
// gives for the status.
func (c *Contract) ValidateResponse(method, path string, status int, body []byte) error {
	operation, err := c.operation(method, path)
	if err != nil {
		return err
	}
	responses, _ := operation["responses"].(map[string]any)
	response, ok := responses[fmt.Sprint(status)]
	if !ok {
		response, ok = responses["default"]
	}
	if !ok {
		return fmt.Errorf("%s %s: the contract has no %d response", method, path, status)
	}
	schema := lookup(c.resolve(response), "content", "application/json", "schema")
	if schema == nil {
		return nil
	}
	return c.validateBody(schema, body, fmt.Sprintf("%d response body", status))
}

// operation finds the operation for a method and a concrete path.
func (c *Contract) operation(method, path string) (map[string]any, error) {
	paths, _ := c.doc["paths"].(map[string]any)
	templates := make([]string, 0, len(paths))
	for template := range paths {
		templates = append(templates, template)
	}
	sort.Strings(templates)
	for _, template := range templates {
		if !matchTemplate(template, path) {
			continue
		}
		item, _ := paths[template].(map[string]any)
		if operation, ok := item[strings.ToLower(method)].(map[string]any); ok {
			return operation, nil
		}
		return nil, fmt.Errorf("%s %s: the contract has no %s operation", method, path, method)
	}
	return nil, fmt.Errorf("%s %s: the path is not in the contract", method, path)
}

// parameters lists an operation's parameters and its path item's.
func (c *Contract) parameters(operation map[string]any, path string) []map[string]any {
	out := []map[string]any{}
	add := func(list any) {
		items, _ := list.([]any)
		for _, item := range items {
			if parameter, ok := c.resolve(item).(map[string]any); ok {
				out = append(out, parameter)
			}
		}
	}
	add(operation["parameters"])
	paths, _ := c.doc["paths"].(map[string]any)
	for template, item := range paths {
		if matchTemplate(template, path) {
			add(item.(map[string]any)["parameters"])
		}
	}
	return out
}

// validateBody parses a JSON body and checks it against schema.
func (c *Contract) validateBody(schema any, body []byte, what string) error {
	var value any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return fmt.Errorf("%s is not JSON: %w", what, err)
	}
	if err := c.check(schema, value, "$"); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

// resolve follows a $ref.
func (c *Contract) resolve(node any) any {
	for {
		object, ok := node.(map[string]any)
		if !ok {
			return node
		}
		ref, ok := object["$ref"].(string)
		if !ok {
			return node
		}
		parts := strings.Split(strings.TrimPrefix(ref, "#/"), "/")
		var next any = c.doc
		for _, part := range parts {
			m, _ := next.(map[string]any)
			next = m[part]
		}
		node = next
	}
}

// check validates value against schema.
func (c *Contract) check(schema, value any, at string) error {
	node, ok := c.resolve(schema).(map[string]any)
	if !ok {
		return nil
	}
	if all, ok := node["allOf"].([]any); ok {
		for _, part := range all {
			if err := c.check(part, value, at); err != nil {
				return err
			}
		}
	}
	if one, ok := node["oneOf"].([]any); ok {
		var last error
		for _, part := range one {
			if last = c.check(part, value, at); last == nil {
				break
			}
		}
		if last != nil {
			return last
		}
	}
	if types := typeNames(node["type"]); len(types) > 0 && !typeMatches(types, value) {
		return fmt.Errorf("%s: expected %s, got %s", at, strings.Join(types, " or "), jsonType(value))
	}
	if values, ok := node["enum"].([]any); ok && node["x-daytona-open-enum"] != true {
		found := false
		for _, allowed := range values {
			if fmt.Sprint(allowed) == fmt.Sprint(value) {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("%s: %v is not one of %v", at, value, values)
		}
	}
	switch typed := value.(type) {
	case map[string]any:
		return c.checkObject(node, typed, at)
	case []any:
		if items, ok := node["items"]; ok {
			for i, item := range typed {
				if err := c.check(items, item, fmt.Sprintf("%s[%d]", at, i)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// checkObject validates an object's required and declared properties.
func (c *Contract) checkObject(node map[string]any, value map[string]any, at string) error {
	properties, _ := node["properties"].(map[string]any)
	if required, ok := node["required"].([]any); ok {
		for _, name := range required {
			if _, present := value[name.(string)]; !present {
				return fmt.Errorf("%s: missing required property %q", at, name)
			}
		}
	}
	for name, item := range value {
		schema, declared := properties[name]
		if !declared {
			if node["additionalProperties"] == false {
				return fmt.Errorf("%s: property %q is not allowed", at, name)
			}
			if extra, ok := node["additionalProperties"].(map[string]any); ok {
				if err := c.check(extra, item, at+"."+name); err != nil {
					return err
				}
			}
			continue
		}
		if err := c.check(schema, item, at+"."+name); err != nil {
			return err
		}
	}
	return nil
}

// lookup walks nested objects by key.
func lookup(node any, keys ...string) any {
	for _, key := range keys {
		object, ok := node.(map[string]any)
		if !ok {
			return nil
		}
		node = object[key]
	}
	return node
}

// matchTemplate reports whether path fits an OpenAPI path template.
func matchTemplate(template, path string) bool {
	want, got := strings.Split(template, "/"), strings.Split(path, "/")
	if len(want) != len(got) {
		return false
	}
	for i := range want {
		if strings.HasPrefix(want[i], "{") {
			continue
		}
		if want[i] != got[i] {
			return false
		}
	}
	return true
}

// typeNames lists the JSON types a schema allows.
func typeNames(node any) []string {
	switch typed := node.(type) {
	case string:
		return []string{typed}
	case []any:
		names := []string{}
		for _, item := range typed {
			names = append(names, item.(string))
		}
		return names
	}
	return nil
}

// typeMatches reports whether value is one of the JSON types.
func typeMatches(types []string, value any) bool {
	actual := jsonType(value)
	for _, name := range types {
		if name == actual || (name == "number" && actual == "integer") {
			return true
		}
	}
	return false
}

// jsonType names the JSON type of a decoded value.
func jsonType(value any) string {
	switch typed := value.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	case json.Number:
		if _, err := typed.Int64(); err == nil {
			return "integer"
		}
		return "number"
	}
	return "unknown"
}
