package page

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestPublicTransportRejectsNonPublicAddresses(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "[::1]", "[::ffff:10.0.0.1]", "169.254.1.1", "100.64.0.1", "[fd00::1]", "private.test"} {
		t.Run(host, func(t *testing.T) {
			transport := publicTransport(
				func(context.Context, string, string) ([]netip.Addr, error) {
					return []netip.Addr{netip.MustParseAddr("10.0.0.1")}, nil
				},
				func(context.Context, string, string) (net.Conn, error) {
					t.Error("attempted to dial a non-public address")
					return nil, fmt.Errorf("unexpected dial")
				},
			)
			_, err := transport.DialContext(t.Context(), "tcp", host+":80")
			if err == nil || !strings.Contains(err.Error(), "no public address") {
				t.Fatalf("got %v, want non-public address rejection", err)
			}
		})
	}
}

func TestPublicTransportRejectsRedirectToNonPublicAddress(t *testing.T) {
	transport := publicTransport(
		func(_ context.Context, _, host string) ([]netip.Addr, error) {
			switch host {
			case "public.test":
				return []netip.Addr{netip.MustParseAddr("10.0.0.1"), netip.MustParseAddr("8.8.8.8")}, nil
			case "redirect.test":
				return []netip.Addr{netip.MustParseAddr("192.168.1.1")}, nil
			default:
				return nil, fmt.Errorf("unexpected lookup %s", host)
			}
		},
		func(_ context.Context, _, address string) (net.Conn, error) {
			if address != "8.8.8.8:80" {
				t.Errorf("dialed %q, want the checked public IP", address)
				return nil, fmt.Errorf("unexpected dial")
			}
			client, server := net.Pipe()
			go func() {
				defer server.Close()
				request, err := http.ReadRequest(bufio.NewReader(server))
				if err != nil {
					return
				}
				defer request.Body.Close()
				if request.Host != "public.test" {
					t.Errorf("host = %q, want public.test", request.Host)
				}
				fmt.Fprint(server, "HTTP/1.1 302 Found\r\nLocation: http://redirect.test/\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
			}()
			return client, nil
		},
	)
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	response, err := client.Get("http://public.test/")
	if response != nil {
		response.Body.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "no public address for \"redirect.test\"") {
		t.Fatalf("got %v, want redirect destination rejection", err)
	}
}
