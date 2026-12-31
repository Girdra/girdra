package message

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestTextRendersAnEnglishNotificationMessage(t *testing.T) {
	if got := Text(
		"notification.assigned_by.body",
		map[string]string{"member": "Alex", "item": "Review the change"},
	); got != "Alex assigned “Review the change” to you." {
		t.Fatalf("notification text = %q", got)
	}
}

func TestEveryNotificationTextHasAnEnglishInterfaceMessage(t *testing.T) {
	content, err := os.ReadFile("../../frontend/src/locales/en.json")
	if err != nil {
		t.Fatal(err)
	}

	var texts map[string]string
	if err := json.Unmarshal(content, &texts); err != nil {
		t.Fatal(err)
	}

	for key, value := range locales["en"] {
		if len(key) >= len("notification.") && key[:len("notification.")] == "notification." && texts[key] != value {
			t.Errorf("%s is missing or differs from the server text", key)
		}
	}
}

func TestEveryErrorCodeHasAnEnglishInterfaceMessage(t *testing.T) {
	content, err := os.ReadFile("../../frontend/src/locales/en.json")
	if err != nil {
		t.Fatal(err)
	}

	var texts map[string]string
	if err := json.Unmarshal(content, &texts); err != nil {
		t.Fatal(err)
	}

	documentation, err := os.ReadFile("../../docs/errors.md")
	if err != nil {
		t.Fatal(err)
	}

	for _, code := range Codes() {
		key := "errors.api." + code.ID()
		if texts[key] != code.Text() {
			t.Errorf("%s is missing or differs from the server text", key)
		}

		if !strings.Contains(string(documentation), "| `"+code.ID()+"` | "+code.Text()+" |") {
			t.Errorf("%s is missing from docs/errors.md", code.ID())
		}
	}
}
