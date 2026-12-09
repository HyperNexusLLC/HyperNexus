package sessionimport

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	maxFullValidateBytes = 4 * 1024 * 1024
	largeSampleBytes     = 256 * 1024
	maxJSONValidateBytes = 16 * 1024 * 1024
)

var knownModelHints = []string{
	"gpt-4", "gpt-5", "claude", "gemini", "codex", "o1", "o3", "o4", "muse", "deepseek", "qwen", "llama",
}

func readFilePrefix(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxBytes))
}

func ValidateCandidate(candidate Candidate) ValidationResult {
	result := ValidationResult{
		SourceTool:     candidate.SourceTool,
		SourceType:     detectSourceType(candidate),
		SourcePath:     candidate.SourcePath,
		Format:         candidate.SessionFormat,
		LastModifiedAt: candidate.LastModifiedAt,
		EstimatedSize:  candidate.EstimatedSize,
		DetectedModels: []string{},
	}

	info, statErr := os.Stat(candidate.SourcePath)
	if statErr != nil {
		result.Errors = append(result.Errors, statErr.Error())
		return result
	}
	fileSize := info.Size()
	if result.EstimatedSize == 0 && fileSize > 0 {
		result.EstimatedSize = fileSize
	}

	if fileSize > maxFullValidateBytes {
		sample, err := readFilePrefix(candidate.SourcePath, largeSampleBytes)
		if err != nil {
			result.Errors = append(result.Errors, err.Error())
			return result
		}
		lowerSample := strings.ToLower(string(sample))
		for _, hint := range knownModelHints {
			if strings.Contains(lowerSample, hint) {
				result.DetectedModels = append(result.DetectedModels, hint)
			}
		}
		result.DetectedModels = dedupeStrings(result.DetectedModels)

		switch candidate.SessionFormat {
		case "jsonl":
			// Trim trailing partial line at sample boundary before validating sampled JSONL lines.
			trimmedSample := sample
			if lastNL := bytes.LastIndexByte(sample, '\n'); lastNL > 0 {
				trimmedSample = sample[:lastNL+1]
			}
			if err := validateJSONL(trimmedSample); err != nil {
				result.Errors = append(result.Errors, err.Error())
				return result
			}
		case "json":
			if fileSize <= maxJSONValidateBytes {
				fullJSON, readErr := os.ReadFile(candidate.SourcePath)
				if readErr != nil {
					result.Errors = append(result.Errors, readErr.Error())
					return result
				}
				if !json.Valid(fullJSON) {
					result.Errors = append(result.Errors, "invalid JSON document")
					return result
				}
			} else {
				trimmed := bytes.TrimSpace(sample)
				if len(trimmed) == 0 || (trimmed[0] != '{' && trimmed[0] != '[') {
					result.Errors = append(result.Errors, "invalid JSON document")
					return result
				}
			}
		default:
			if len(bytes.TrimSpace(sample)) == 0 {
				result.Errors = append(result.Errors, "empty session artifact")
				return result
			}
		}

		result.Valid = true
		return result
	}

	content, err := os.ReadFile(candidate.SourcePath)
	if err != nil {
		result.Errors = append(result.Errors, err.Error())
		return result
	}

	lowerContent := strings.ToLower(string(content))
	for _, hint := range knownModelHints {
		if strings.Contains(lowerContent, hint) {
			result.DetectedModels = append(result.DetectedModels, hint)
		}
	}
	result.DetectedModels = dedupeStrings(result.DetectedModels)

	switch candidate.SessionFormat {
	case "json":
		if !json.Valid(content) {
			result.Errors = append(result.Errors, "invalid JSON document")
			return result
		}
	case "jsonl":
		if err := validateJSONL(content); err != nil {
			result.Errors = append(result.Errors, err.Error())
			return result
		}
	default:
		if len(bytes.TrimSpace(content)) == 0 {
			result.Errors = append(result.Errors, "empty session artifact")
			return result
		}
	}

	result.Valid = true
	return result
}

func validateJSONL(content []byte) error {
	scanner := bufio.NewScanner(bytes.NewReader(content))
	scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024)
	lineNumber := 0
	validLineCount := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if !json.Valid([]byte(line)) {
			return newValidationError("invalid JSONL line", lineNumber)
		}
		validLineCount++
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if validLineCount == 0 {
		return newValidationError("empty JSONL document", 0)
	}
	return nil
}

func detectSourceType(candidate Candidate) string {
	lowerPath := strings.ToLower(candidate.SourcePath)
	switch {
	case strings.HasSuffix(lowerPath, ".db"):
		return "database-log"
	case strings.Contains(lowerPath, "checkpoint"):
		return "checkpoint"
	case strings.Contains(lowerPath, "conversation"):
		return "conversation-export"
	case strings.Contains(lowerPath, "history"):
		return "history-log"
	case strings.Contains(lowerPath, "session"):
		return "session"
	default:
		return "artifact"
	}
}

func dedupeStrings(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || slices.Contains(result, value) {
			continue
		}
		result = append(result, value)
	}
	return result
}

type validationError struct {
	message string
	line    int
}

func newValidationError(message string, line int) error {
	return validationError{message: message, line: line}
}

func (e validationError) Error() string {
	if e.line <= 0 {
		return e.message
	}
	return e.message + " at line " + strconv.Itoa(e.line)
}

func DetectFormatFromPath(path string) string {
	extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	if extension == "" {
		return "text"
	}
	return extension
}
