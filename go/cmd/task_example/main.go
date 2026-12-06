package main

import (
	"fmt"
	"sort"
	"strings"

	"trp/pkg/trpsdk"
)

func main() {
	trpsdk.Run(
		"example",
		"Beispiel-Plugin als eigenständige Go-Executable (Parameter: name, optional verbose=1).",
		func(ctx trpsdk.Context) trpsdk.Result {
			rawName, ok := ctx.Arg("name")
			name := "Welt"
			if ok && strings.TrimSpace(rawName) != "" {
				name = rawName
			}

			if ctx.BoolArg("verbose") {
				ctx.Logf("[example] RawUrl: %s", ctx.RawURL)
				ctx.Logf("[example] HostDirectory: %s", ctx.HostDirectory)

				keys := make([]string, 0, len(ctx.Arguments))
				for k := range ctx.Arguments {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				for _, k := range keys {
					ctx.Log(fmt.Sprintf("[example] Arg '%s' = '%s'", k, ctx.Arguments[k]))
				}
			}

			return trpsdk.Ok("Hallo, " + name + "!")
		},
	)
}
