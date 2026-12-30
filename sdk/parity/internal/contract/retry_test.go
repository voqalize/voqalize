package contract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// RetryText is Python's, as surface.py read it from the pinned SDK.
func TestRetryText(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "surface", "python.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Items []struct {
			ID    string `json:"id"`
			Value string `json:"value"`
		} `json:"items"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	for _, it := range s.Items {
		if it.ID != "voqalize.sdk.voice._RETRY_TEXT" {
			continue
		}
		var want string
		if err := json.Unmarshal([]byte(it.Value), &want); err != nil {
			t.Fatal(err)
		}
		if RetryText != want {
			t.Fatalf("RetryText is\n%s\nPython's is\n%s", RetryText, want)
		}
		return
	}
	t.Fatal("surface/python.json has no voqalize.sdk.voice._RETRY_TEXT")
}
