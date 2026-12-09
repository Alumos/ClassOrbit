//go:build !windows

package main

import (
	"log"
	"net"
)

func prepareConsole() {}

func pauseBeforeExit() {}

func announceServer(listener net.Listener, _ string) {
	log.Printf("ClassOrbit server running at http://%s", listener.Addr())
}
