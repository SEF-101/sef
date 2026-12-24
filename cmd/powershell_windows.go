package cmd

import (
	"context"
	"encoding/json"
)

// powershell runs a script and reads the JSON it prints into result.
// Scripts must use single quotes only, so they survive being passed as an argument.
func powershell(ctx context.Context, script string, result any) error {
	text, err := output(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command",
		"$ErrorActionPreference = 'Stop'; [Console]::OutputEncoding = [Text.Encoding]::UTF8; "+script)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(text), result)
}
