// Package main 是 lexisflow 后端服务的入口。
package main

import (
	"fmt"
	"os"

	"github.com/LoveLosita/lexisflow/internal/app"
)

func main() {
	if err := app.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "lexisflow exited with error:", err)
		os.Exit(1)
	}
}
