// Ren'Py Gallery Unlocker opens the gallery and the scene list of a Ren'Py
// game on this PC. It changes only the game's progress file, keeps a copy of
// it first, and never uses the internet.
package main

import (
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

func main() {
	port := flag.Int("port", 0, "port to use on this computer (0 picks a free one)")
	quiet := flag.Bool("no-window", false, "do not open a window")
	flag.Parse()

	settings, err := os.UserConfigDir()
	if err != nil {
		fail("The folder for backups could not be found: " + err.Error())
	}
	tool := &Tool{
		Places:  Places{GOOS: runtime.GOOS, Env: os.Getenv},
		Backups: filepath.Join(settings, "RenPyGalleryUnlocker", "backups"),
		Running: runningIn,
	}

	// 127.0.0.1 can only be reached from this computer.
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		fail("The app could not start: " + err.Error())
	}
	host := l.Addr().String()
	address := "http://" + host + "/"
	server := NewServer(host, tool, func() []string { return FindGames(commonPlaces(runtime.GOOS, os.Getenv)) })
	// The normal build has no black window, so these lines show only in the
	// build with messages.
	fmt.Println("Ren'Py Gallery Unlocker is running.")
	fmt.Println()
	fmt.Println("If no window opens, open this address in your browser:")
	fmt.Println("   " + address)
	fmt.Println()
	if !*quiet {
		fmt.Println("The app stops by itself after you close its window.")
		server.StopWhenUnused(5*time.Minute, 15*time.Second, func() {
			server.mu.Lock() // let a change finish first
			os.Exit(0)
		})
		go func() {
			if err := showWindow(address); err != nil {
				fmt.Println("No window could be opened: " + err.Error())
			}
		}()
	}
	fail(http.Serve(l, server).Error())
}

func fail(why string) {
	fmt.Println(why)
	fmt.Println("Press Enter to close.")
	fmt.Scanln()
	os.Exit(1)
}
