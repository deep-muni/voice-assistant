package platform

import (
	"strings"
	"testing"
)

func TestAMissingDotnetIsExplained(t *testing.T) {
	_, err := WindowsCommand(t.Context(), "no-such-dotnet", "helper.dll")
	if err == nil || !strings.Contains(err.Error(), "[windows]") {
		t.Errorf("got %v", err)
	}
}
