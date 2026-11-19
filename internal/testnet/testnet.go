// Package testnet helps tests that need the network to fail.
package testnet

import "net/http/httptest"

// ClosedURL returns the address of a local server that has just shut down, so a connection to it
// is refused at once. A fixed port like 127.0.0.1:1 isn't safe: some networks, such as WSL's
// mirrored mode, drop the connection instead, and the dial waits out its timeout.
func ClosedURL() string {
	srv := httptest.NewServer(nil)
	srv.Close()
	return srv.URL
}
