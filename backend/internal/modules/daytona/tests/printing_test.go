package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"
)

// fmtAll formats value with every verb that could print it.
func fmtAll(value any) string {
	return fmt.Sprintf("%v|%+v|%#v|%s|%q|%d", value, value, value, value, value, value)
}

// jsonOf encodes value as JSON.
func jsonOf(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// logOf logs value through a structured logger and returns the output.
func logOf(value any) string {
	var out bytes.Buffer
	slog.New(slog.NewJSONHandler(&out, nil)).Info("connection", "value", value)
	slog.New(slog.NewTextHandler(&out, nil)).Info("connection", "value", value)
	return out.String()
}
