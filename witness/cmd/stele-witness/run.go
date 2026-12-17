package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/stele-land/stele/witness/attest"
	"github.com/stele-land/stele/witness/chain"
	"github.com/stele-land/stele/witness/check"
	"github.com/stele-land/stele/witness/normalize"
	"github.com/stele-land/stele/witness/page"
	"github.com/stele-land/stele/witness/peer"
	"github.com/stele-land/stele/witness/plan"
	"github.com/stele-land/stele/witness/xpost"
)

const (
	captureWindow  = 300
	captureWorkers = 4
	receiptQuorum  = 3
)

func run(args []string) error {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	dryRun := flags.Bool("dry-run", false, "print receipt and dissent calls as JSON without broadcasting")
	key := flags.String("key", "", "witness key file")
	state := flags.String("state-dir", "", "receipt journal directory (default: KEY.receipts)")
	chainID := flags.String("chain", "", "chain ID")
	realm := flags.String("realm", "", "deployed realm path")
	rpc := flags.String("rpc", "", "realm RPC URL")
	listen := flags.String("listen", "127.0.0.1:8080", "HTTP address for peer attestations")
	peers := flags.String("peers", "", "comma-separated peer base URLs")
	members := flags.String("committee", "", "comma-separated witness public keys in hex for dry-run")
	poll := flags.Duration("poll", 5*time.Second, "capture polling interval")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if !*dryRun {
		return errors.New("SubmitReceipt is unavailable; pass --dry-run to print the call")
	}
	if *key == "" || *chainID == "" || *realm == "" || *rpc == "" || *poll <= 0 || flags.NArg() != 0 {
		return errors.New("run requires -key, -chain, -realm, -rpc and a positive -poll")
	}

	committee := make(map[[32]byte]bool)
	for _, encoded := range strings.Split(*members, ",") {
		raw, err := hex.DecodeString(strings.TrimSpace(encoded))
		if err != nil || len(raw) != 32 {
			return fmt.Errorf("invalid committee public key %q", encoded)
		}
		committee[[32]byte(raw)] = true
	}
	if len(committee) > 5 {
		return errors.New("dry-run committee must contain at most five distinct public keys")
	}
	var endpoints []string
	if *peers != "" {
		for _, raw := range strings.Split(*peers, ",") {
			endpoint := strings.TrimSpace(raw)
			parsed, err := url.Parse(endpoint)
			if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") ||
				parsed.RawQuery != "" || parsed.Fragment != "" {
				return fmt.Errorf("invalid peer base URL %q", endpoint)
			}
			endpoints = append(endpoints, endpoint)
		}
	}
	signer, err := attest.LoadSigner(*key, *chainID, *realm)
	if err != nil {
		return err
	}
	if !committee[signer.PublicKey()] {
		return errors.New("the local public key must belong to the dry-run committee")
	}
	if len(committee) < receiptQuorum {
		fmt.Fprintf(os.Stderr, "committee of %d: attestations only, no receipt can reach the quorum of %d\n", len(committee), receiptQuorum)
	}

	if *state == "" {
		*state = *key + ".receipts"
	}
	journal, err := check.OpenJournal(*state, signer)
	if err != nil {
		return fmt.Errorf("open receipt journal: %w", err)
	}

	exchange := peer.New(*chainID, *realm, endpoints, 2*captureWindow*time.Second)
	pages, posts := page.NewPublicClient(), xpost.NewClient()
	output := json.NewEncoder(os.Stdout)
	var outputMu sync.Mutex
	runner := check.Runner{
		Planner: &plan.Planner{
			Window: captureWindow,
			PostSchedule: func(raw string) ([]int64, error) {
				_, id, err := postTarget(raw)
				if err != nil {
					return nil, err
				}
				return xpost.Schedule(id, captureWindow)
			},
		},
		Signer:  signer,
		Journal: journal,
		Quorum:  receiptQuorum,
		Observe: func(ctx context.Context, capture chain.Capture) (uint8, string, string, error) {
			if capture.Kind == "post" {
				handle, id, err := postTarget(capture.URL)
				if err != nil {
					return 0, "", "", err
				}
				observation, err := posts.Observe(ctx, handle, id, "")
				return observation.Status, normalize.Version, observation.Text, err
			}
			observation, err := pages.Observe(ctx, capture.URL)
			return observation.Status, normalize.Version, observation.Text, err
		},
		Collect: exchange.Collect,
		Active: func(_ context.Context, key [32]byte) (bool, error) {
			return committee[key], nil
		},
		Submit: func(_ context.Context, receipt attest.Receipt, text string, bundle []byte) error {
			call, err := chain.PrepareReceiptCall(*realm, receipt, text, bundle)
			if err != nil {
				return err
			}
			outputMu.Lock()
			defer outputMu.Unlock()
			return output.Encode(call)
		},
		Dissent: func(_ context.Context, receipt attest.Receipt, block [attest.AttestationSize]byte) error {
			call, err := chain.PrepareAttestationCall(*realm, receipt, block)
			if err != nil {
				return err
			}
			outputMu.Lock()
			defer outputMu.Unlock()
			return output.Encode(call)
		},
	}

	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server := &http.Server{Handler: exchange.Handler(), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second}
	defer server.Close()
	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- server.Serve(listener)
		stop()
	}()
	fmt.Fprintf(os.Stderr, "Serving dry-run witness attestations on %s\n", listener.Addr())

	client := chain.NewClient(*rpc)
	ticker := time.NewTicker(*poll)
	defer ticker.Stop()
	firstRead := true
	for ctx.Err() == nil {
		captures, err := client.Captures(ctx, *realm)
		if err != nil && ctx.Err() == nil {
			fmt.Fprintf(os.Stderr, "Read captures: %v\n", err)
		}
		if err == nil && firstRead {
			fmt.Fprintf(os.Stderr, "Read %d captures from %s\n", len(captures), *realm)
			firstRead = false
		}
		if err := runner.RunBatch(ctx, captures, captureWorkers); err != nil && ctx.Err() == nil {
			fmt.Fprintf(os.Stderr, "Process captures: %v\n", err)
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	select {
	case err := <-serverErrors:
		return err
	default:
		return nil
	}
}

func postTarget(raw string) (handle, id string, err error) {
	target, err := url.Parse(raw)
	if err == nil && target.Scheme == "https" && target.Host == "x.com" {
		parts := strings.Split(strings.TrimPrefix(target.Path, "/"), "/")
		if len(parts) == 3 && parts[0] != "" && parts[1] == "status" && parts[2] != "" {
			return parts[0], parts[2], nil
		}
	}
	return "", "", fmt.Errorf("invalid X post URL %q", raw)
}
