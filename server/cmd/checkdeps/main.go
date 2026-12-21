// Command checkdeps enforces the repository's inward-only package dependencies.
package main

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"server-greate/internal/agent"
)

// main checks inward dependency boundaries and the Agent middleware order.
func main() {
	forbidden := map[string][]string{
		"internal/domain":       {"internal/app", "internal/agent", "internal/adapters", "internal/store", "internal/tools", "internal/service", "internal/pipeline"},
		"internal/agent":        {"internal/app", "internal/adapters", "internal/store"},
		"internal/app":          {"internal/adapters", "internal/store"},
		"internal/mcptransport": {"internal/app", "internal/adapters", "internal/store", "internal/pipeline", "github.com/gin-gonic/gin"},
		"internal/service":      {"internal/app", "internal/adapters", "internal/store", "github.com/gin-gonic/gin"},
		"internal/pipeline":     {"internal/app", "internal/adapters", "internal/store", "github.com/gin-gonic/gin"},
	}
	violations := 0
	for dir, denied := range forbidden {
		err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, item := range file.Imports {
				importPath, err := strconv.Unquote(item.Path.Value)
				if err != nil {
					return err
				}
				for _, prefix := range denied {
					if importPath == prefix || importPath == "server-greate/"+prefix || strings.HasPrefix(importPath, "server-greate/"+prefix+"/") {
						fmt.Fprintf(os.Stderr, "%s imports forbidden package %s\n", path, importPath)
						violations++
					}
				}
			}
			return nil
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if violations > 0 {
		os.Exit(1)
	}
	if err := agent.CheckDefaultMiddlewareOrder(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("dependency boundaries OK")
}
