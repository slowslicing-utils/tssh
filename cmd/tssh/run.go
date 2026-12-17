package main

import cmdnet "github.com/slowslicing-utils/tssh/internal/cmd/net"

// cmdRun — delegate to internal/cmd/net (Phase 2 net-group extraction).
func cmdRun(args []string) { cmdnet.Run(appRuntime, args) }
