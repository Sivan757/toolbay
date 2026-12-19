package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/Sivan757/toolbay/internal/api"
)

func main() {
	doc := api.BuildPlatformOpenAPIv2("http://127.0.0.1:6080", "2.0.0")
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "marshal openapi.v2.json: %v\n", err)
		os.Exit(1)
	}
	_, _ = os.Stdout.Write(append(raw, '\n'))
}
