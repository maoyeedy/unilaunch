// Package core contains Unity CLI integration and pure project-list logic.
package core

// MissingCLIHelp is printed to stderr when the unity CLI is not on PATH.
const MissingCLIHelp = "Error: Unity CLI ('unity') was not found on PATH.\n" +
	"Install it from: https://docs.unity.com/en-us/unity-cli/use-unity-cli\n" +
	"  Windows (PowerShell): irm https://unity.com/install.ps1 | iex\n" +
	"  macOS / Linux:        curl -fsSL https://unity.com/install.sh | bash"

// CLIError carries a stable machine-readable code and a human message.
type CLIError struct {
	Code    string
	Message string
}

// NewCLIError creates a CLIError with the given code and message.
func NewCLIError(code, message string) *CLIError {
	return &CLIError{Code: code, Message: message}
}

// Error formats the error as "[CODE] message".
func (e *CLIError) Error() string {
	if e == nil {
		return ""
	}
	return "[" + e.Code + "] " + e.Message
}
