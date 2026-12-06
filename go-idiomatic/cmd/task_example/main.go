package main

import (
	"context"
	"sort"

	"trp-idiomatic/pkg/trpsdk"
)

func main() {
	trpsdk.Run(
		"example",
		"Idiomatisches Go-Beispielplugin (Parameter: name, optional verbose=1, Mehrfachwerte z. B. tag=a&tag=b).",
		func(_ context.Context, req trpsdk.Request) (string, error) {
			name := req.ArgOr("name", "Welt")

			if req.BoolArg("verbose") {
				req.Logf("[example] RawURL: %s", req.RawURL)
				req.Logf("[example] HostDirectory: %s", req.HostDirectory)

				keys := make([]string, 0, len(req.Values))
				for k := range req.Values {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				for _, k := range keys {
					req.Logf("[example] Values['%s'] = %v", k, req.Values[k])
				}
			}

			return "Hallo, " + name + "!", nil
		},
	)
}
