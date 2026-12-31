package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

type cliErrorEntry struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type cliEnvelope[T any] struct {
	Success  bool            `json:"success"`
	Command  string          `json:"command"`
	Data     T               `json:"data"`
	Errors   []cliErrorEntry `json:"errors"`
	Warnings []string        `json:"warnings"`
}

type projectsPageData struct {
	Items []*Project `json:"items"`
}

type editorsPageData struct {
	Items []*Editor `json:"items"`
}

func unmarshalEnvelope[T any](stdout []byte) (*cliEnvelope[T], bool, error) {
	var env *cliEnvelope[T]
	if err := json.Unmarshal(stdout, &env); err != nil {
		return nil, false, err
	}
	if env == nil {
		return nil, true, nil
	}
	return env, false, nil
}

func firstEnvelopeError[T any](env *cliEnvelope[T], defaultMessage string) *CLIError {
	code := "CLI_ERROR"
	message := defaultMessage
	if len(env.Errors) > 0 {
		e := env.Errors[0]
		if strings.TrimSpace(e.Code) != "" {
			code = e.Code
		}
		if strings.TrimSpace(e.Message) != "" {
			message = e.Message
		}
	}
	return NewCLIError(code, message)
}

func normalizeEditor(e Editor) Editor {
	if e.ModuleNames == nil {
		e.ModuleNames = make([]string, 0)
	}
	return e
}

// ParseProjects decodes the projects --all JSON envelope.
func ParseProjects(stdout []byte) ([]Project, error) {
	if len(bytes.TrimSpace(stdout)) == 0 {
		return nil, NewCLIError("EMPTY_OUTPUT", "Unity CLI returned empty output.")
	}
	env, isNull, err := unmarshalEnvelope[*projectsPageData](stdout)
	if err != nil {
		return nil, NewCLIError("INVALID_JSON", fmt.Sprintf("Failed to parse Unity CLI JSON: %v", err))
	}
	if isNull {
		return nil, NewCLIError("INVALID_JSON", "Unity CLI returned null JSON.")
	}
	if !env.Success {
		return nil, firstEnvelopeError(env, "Unity CLI command failed.")
	}
	projects := make([]Project, 0)
	if env.Data != nil && env.Data.Items != nil {
		projects = make([]Project, 0, len(env.Data.Items))
		for _, item := range env.Data.Items {
			if item == nil {
				continue
			}
			projects = append(projects, normalizeProject(*item))
		}
	}
	return projects, nil
}

// ParseEditors decodes the editors -i JSON envelope.
func ParseEditors(stdout []byte) ([]Editor, error) {
	if len(bytes.TrimSpace(stdout)) == 0 {
		return nil, NewCLIError("EMPTY_OUTPUT", "Unity CLI returned empty output.")
	}
	env, isNull, err := unmarshalEnvelope[*editorsPageData](stdout)
	if err != nil {
		return nil, NewCLIError("INVALID_JSON", fmt.Sprintf("Failed to parse editors JSON: %v", err))
	}
	if isNull {
		return nil, NewCLIError("INVALID_JSON", "Unity CLI returned null JSON.")
	}
	if !env.Success {
		return nil, firstEnvelopeError(env, "Unity CLI editors command failed.")
	}
	editors := make([]Editor, 0)
	if env.Data != nil && env.Data.Items != nil {
		editors = make([]Editor, 0, len(env.Data.Items))
		for _, item := range env.Data.Items {
			if item == nil {
				continue
			}
			editors = append(editors, normalizeEditor(*item))
		}
	}
	return editors, nil
}

func isJSONArray(raw json.RawMessage) bool {
	b := bytes.TrimSpace(raw)
	return len(b) > 0 && b[0] == '['
}

func rawJSONString(obj map[string]json.RawMessage, key string) (string, bool) {
	raw, ok := obj[key]
	if !ok {
		return "", false
	}
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || b[0] != '"' {
		return "", false
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return "", false
	}
	return s, true
}

func rawJSONInt32(raw json.RawMessage) *int {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 {
		return nil
	}
	c := b[0]
	if c != '-' && (c < '0' || c > '9') {
		return nil
	}
	n, err := strconv.ParseInt(string(b), 10, 64)
	if err != nil || n < -2147483648 || n > 2147483647 {
		return nil
	}
	v := int(n)
	return &v
}

// ParseRunningEditors decodes the editors running JSON envelope.
func ParseRunningEditors(stdout []byte) ([]RunningEditor, error) {
	if len(bytes.TrimSpace(stdout)) == 0 {
		return nil, NewCLIError("EMPTY_OUTPUT", "Unity CLI returned empty output.")
	}
	env, isNull, err := unmarshalEnvelope[json.RawMessage](stdout)
	if err != nil {
		return nil, NewCLIError("INVALID_JSON", fmt.Sprintf("Failed to parse running editors JSON: %v", err))
	}
	if isNull {
		return nil, NewCLIError("INVALID_JSON", "Unity CLI returned null JSON.")
	}
	if !env.Success {
		return nil, firstEnvelopeError(env, "Unity CLI running editors command failed.")
	}
	result := make([]RunningEditor, 0)
	data := bytes.TrimSpace(env.Data)
	if len(data) == 0 || data[0] != '{' {
		return result, nil
	}
	var dataMap map[string]json.RawMessage
	if err := json.Unmarshal(data, &dataMap); err != nil || dataMap == nil {
		return result, nil
	}
	var arrayRaw json.RawMessage
	if raw, ok := dataMap["items"]; ok && isJSONArray(raw) {
		arrayRaw = raw
	} else if raw, ok := dataMap["instances"]; ok && isJSONArray(raw) {
		arrayRaw = raw
	} else {
		return result, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(arrayRaw, &items); err != nil {
		return result, nil
	}
	for _, raw := range items {
		item := bytes.TrimSpace(raw)
		if len(item) == 0 || item[0] != '{' {
			continue
		}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(item, &obj); err != nil || obj == nil {
			continue
		}
		re := RunningEditor{}
		if v, ok := rawJSONString(obj, "projectPath"); ok {
			re.ProjectPath = v
		} else if v, ok := rawJSONString(obj, "project"); ok {
			re.ProjectPath = v
		} else if v, ok := rawJSONString(obj, "path"); ok {
			re.ProjectPath = v
		}
		if v, ok := rawJSONString(obj, "version"); ok {
			re.Version = v
		}
		if v, ok := rawJSONString(obj, "state"); ok {
			re.State = v
		}
		if rawPID, ok := obj["pid"]; ok {
			re.PID = rawJSONInt32(rawPID)
		}
		result = append(result, re)
	}
	return result, nil
}

func rawIsFalse(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("false"))
}

func itemMessage(obj map[string]json.RawMessage, fallback string) string {
	for _, key := range []string{"error", "message"} {
		raw, ok := obj[key]
		if !ok {
			continue
		}
		b := bytes.TrimSpace(raw)
		if len(b) == 0 || b[0] != '"' {
			continue
		}
		var s string
		if err := json.Unmarshal(b, &s); err == nil && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return fallback
}

// ParseCommandResult validates the envelope and item flags for mutation commands.
func ParseCommandResult(stdout, stderr []byte, exitCode int, requireRemoved bool) error {
	if len(bytes.TrimSpace(stdout)) > 0 {
		var env *cliEnvelope[json.RawMessage]
		if err := json.Unmarshal(stdout, &env); err == nil && env != nil {
			if !env.Success {
				return firstEnvelopeError(env, "Unity CLI command failed.")
			}
			data := bytes.TrimSpace(env.Data)
			if len(data) > 0 && data[0] == '[' {
				var items []json.RawMessage
				if err := json.Unmarshal(data, &items); err == nil {
					if requireRemoved && len(items) == 0 {
						return NewCLIError("NOT_REMOVED", "Unity CLI did not remove the project.")
					}
					for _, raw := range items {
						item := bytes.TrimSpace(raw)
						if len(item) == 0 || item[0] != '{' {
							continue
						}
						var obj map[string]json.RawMessage
						if err := json.Unmarshal(item, &obj); err != nil || obj == nil {
							continue
						}
						if rawOK, ok := obj["ok"]; ok && rawIsFalse(rawOK) {
							return NewCLIError("ITEM_FAILED", itemMessage(obj, "Unity CLI operation failed."))
						}
						if requireRemoved {
							if rawRemoved, ok := obj["removed"]; ok && rawIsFalse(rawRemoved) {
								return NewCLIError("NOT_REMOVED", itemMessage(obj, "Project was not removed from Unity Hub."))
							}
						}
					}
				}
			}
			return nil
		}
	}
	if exitCode == 0 {
		return nil
	}
	message := strings.TrimSpace(string(stderr))
	if message == "" {
		message = fmt.Sprintf("Unity CLI exited with code %d.", exitCode)
	}
	return NewCLIError(fmt.Sprintf("EXIT_%d", exitCode), message)
}
