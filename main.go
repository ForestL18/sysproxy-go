package main

import (
	"fmt"
	"os"

	"github.com/UruhaLushia/sysproxy-go/cmd"
	"github.com/UruhaLushia/sysproxy-go/sysproxy"
)

func main() {
	sysproxy.DropPrivilegesOnStart()
	if err := cmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
