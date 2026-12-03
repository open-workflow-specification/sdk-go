// Copyright 2025 The Open Workflow Specification Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package impl

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/open-workflow-specification/sdk-go/v4/model"
)

func escapeJSONPointerToken(token string) string {
	return strings.ReplaceAll(strings.ReplaceAll(token, "~", "~0"), "/", "~1")
}

func findJsonPointer(data interface{}, target string, path string) (string, bool) {
	switch node := data.(type) {
	case map[string]interface{}:
		for key, value := range node {
			newPath := fmt.Sprintf("%s/%s", path, escapeJSONPointerToken(key))
			if key == target {
				return newPath, true
			}
			if result, found := findJsonPointer(value, target, newPath); found {
				return result, true
			}
		}
	case []interface{}:
		for i, item := range node {
			newPath := fmt.Sprintf("%s/%d", path, i)
			if result, found := findJsonPointer(item, target, newPath); found {
				return result, true
			}
		}
	}
	return "", false
}

// GenerateJSONPointer Function to generate JSON Pointer from a Workflow reference
func GenerateJSONPointer(workflow *model.Workflow, targetNode interface{}) (string, error) {
	// Convert struct to JSON
	jsonData, err := json.Marshal(workflow)
	if err != nil {
		return "", fmt.Errorf("error marshalling to JSON: %w", err)
	}

	// Convert JSON to a generic map for traversal
	var jsonMap map[string]interface{}
	if err := json.Unmarshal(jsonData, &jsonMap); err != nil {
		return "", fmt.Errorf("error unmarshalling JSON: %w", err)
	}

	transformedNode := ""
	switch node := targetNode.(type) {
	case string:
		if workflow != nil {
			if pointer, found := findTaskJSONPointer(workflow.Do, node, "/do"); found {
				return pointer, nil
			}
		}
		transformedNode = node
	default:
		targetType := reflect.TypeOf(targetNode)
		if targetType == nil {
			return "", fmt.Errorf("target node is nil")
		}
		if targetType.Kind() == reflect.Pointer {
			targetType = targetType.Elem()
		}
		transformedNode = strings.ToLower(targetType.Name())
		if _, ok := jsonMap[transformedNode]; ok {
			return "/" + escapeJSONPointerToken(transformedNode), nil
		}
	}

	// Search for the target node
	jsonPointer, found := findJsonPointer(jsonMap, transformedNode, "")
	if !found {
		return "", fmt.Errorf("node '%s' not found", targetNode)
	}

	return jsonPointer, nil
}

func findTaskJSONPointer(tasks *model.TaskList, target, path string) (string, bool) {
	if tasks == nil {
		return "", false
	}
	type scope struct {
		tasks *model.TaskList
		path  string
	}
	for i, item := range *tasks {
		if item == nil {
			continue
		}
		pointer := fmt.Sprintf("%s/%d/%s", path, i, escapeJSONPointerToken(item.Key))
		if item.Key == target {
			return pointer, true
		}
		var scopes []scope
		switch task := item.Task.(type) {
		case *model.DoTask:
			scopes = append(scopes, scope{task.Do, pointer + "/do"})
		case *model.ForTask:
			scopes = append(scopes, scope{task.Do, pointer + "/do"})
		case *model.ForkTask:
			scopes = append(scopes, scope{task.Fork.Branches, pointer + "/fork/branches"})
		case *model.TryTask:
			scopes = append(scopes, scope{task.Try, pointer + "/try"})
			if task.Catch != nil {
				scopes = append(scopes, scope{task.Catch.Do, pointer + "/catch/do"})
			}
		}
		for _, nested := range scopes {
			if found, ok := findTaskJSONPointer(nested.tasks, target, nested.path); ok {
				return found, true
			}
		}
	}
	return "", false
}
