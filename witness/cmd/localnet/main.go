// Command localnet runs the disposable Compose committee. Its keys are public
// test vectors and must never be funded outside the local dev chain.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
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
	realm = "gno.land/r/stele/stele"
	owner = "g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5"
)

func signer(name string) *attest.Signer {
	seed := sha256.Sum256([]byte("stele/compose/dev/" + name))
	s, err := attest.NewSigner(seed[:], "dev", realm)
	if err != nil {
		log.Fatal(err)
	}
	return s
}

func genesis() error {
	f, err := os.Create("/genesis/witnesses.jsonl")
	if err != nil {
		return err
	}
	defer f.Close()
	encoder := json.NewEncoder(f)
	call := func(method, send string, args ...string) error {
		msg := map[string]any{
			"@type": "/vm.m_call", "caller": owner, "send": send,
			"pkg_path": realm, "func": method, "args": args,
			"max_deposit": "10000000ugnot",
		}
		tx := map[string]any{
			"msg":        []any{msg},
			"fee":        map[string]string{"gas_wanted": "50000000", "gas_fee": "1000000ugnot"},
			"signatures": []any{map[string]any{}},
		}
		return encoder.Encode(map[string]any{"tx": tx})
	}
	for i := 1; i <= 5; i++ {
		name := fmt.Sprintf("w%d", i)
		s := signer(name)
		key := s.PublicKey()
		pub := base64.StdEncoding.EncodeToString(key[:])
		proof, err := s.RegistrationProof(owner, name)
		if err != nil {
			return err
		}
		if err := call("AdmitWitness", "", pub); err != nil {
			return err
		}
		if err := call("RegisterWitness", "100000000ugnot", pub, name, base64.StdEncoding.EncodeToString(proof[:])); err != nil {
			return err
		}
	}
	return f.Sync()
}

func active(ctx context.Context, client *chain.Client, key [32]byte) (bool, error) {
	var elements []string
	for _, b := range key {
		elements = append(elements, fmt.Sprint(b))
	}
	expr := "isActiveWitness([32]byte{" + strings.Join(elements, ",") + "})"
	result, err := client.QEval(ctx, realm, expr)
	if err != nil {
		return false, err
	}
	switch strings.TrimSpace(result) {
	case "(true bool)":
		return true, nil
	case "(false bool)":
		return false, nil
	default:
		return false, fmt.Errorf("unexpected witness status %q", result)
	}
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("expected genesis, w1..w5 or w-cheat")
	}
	name := os.Args[1]
	if name == "genesis" {
		if err := genesis(); err != nil {
			log.Fatal(err)
		}
		return
	}
	client := chain.NewClient("http://chain:26657")
	var endpoints []string
	var local *attest.Signer
	for i := 1; i <= 5; i++ {
		member := fmt.Sprintf("w%d", i)
		s := signer(member)

		if name == member || (name == "w-cheat" && member == "w5") {
			local = s
			continue
		}
		endpoints = append(endpoints, "http://"+member+":8080")
	}
	if local == nil {
		log.Fatal("unknown witness")
	}
	journal, err := check.OpenJournal("/data/journal", local)
	if err != nil {
		log.Fatal(err)
	}
	exchange := peer.New("dev", realm, endpoints, 10*time.Minute)
	pages := page.NewClient()
	// Never follow a fixture redirect to another service.
	pages.HTTP.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	runner := check.Runner{
		Planner: &plan.Planner{Window: 300, PostSchedule: func(raw string) ([]int64, error) {
			u, err := url.Parse(raw)
			if err != nil {
				return nil, err
			}
			return xpost.Schedule(u.Path[strings.LastIndex(u.Path, "/")+1:], 300)
		}},
		Signer: local, Journal: journal, Quorum: 3,
		Observe: func(ctx context.Context, c chain.Capture) (uint8, string, string, error) {
			target, err := url.Parse(c.URL)
			if err != nil {
				return 0, "", "", err
			}
			// Route every local observation to the fake internet, including external URLs.
			target.Scheme, target.Host, target.User = "http", "fixtures:8095", nil
			obs, err := pages.Observe(ctx, target.String())
			if err == nil && name == "w-cheat" {
				return page.Available, normalize.Version, obs.Text + " [conflicting local observation]", nil
			}
			return obs.Status, normalize.Version, obs.Text, err
		},
		Collect: exchange.Collect,
		Active:  func(ctx context.Context, key [32]byte) (bool, error) { return active(ctx, client, key) },
		Submit: func(_ context.Context, r attest.Receipt, text string, bundle []byte) error {
			call, err := chain.PrepareReceiptCall(realm, r, text, bundle)
			if err != nil {
				return err
			}
			return json.NewEncoder(os.Stdout).Encode(call)
		},
		Dissent: func(ctx context.Context, r attest.Receipt, b [attest.AttestationSize]byte) error {
			call, err := disagreementCall(ctx, client, r, b)
			if err != nil {
				return err
			}
			return json.NewEncoder(os.Stdout).Encode(call)
		},
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	mux := http.NewServeMux()
	mux.Handle("/", exchange.Handler())
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if ok, err := active(r.Context(), client, local.PublicKey()); err != nil || !ok {
			http.Error(w, "witness registration unavailable", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintf(w, "%x\n", local.PublicKey())
	})
	server := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := server.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	log.Printf("%s public key %x", name, local.PublicKey())
	for ctx.Err() == nil {
		captures, err := client.Captures(ctx, realm)
		if err == nil && ctx.Err() == nil {
			err = runner.RunBatch(ctx, captures, 4)
		}
		if err != nil && ctx.Err() == nil {
			log.Print(err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		log.Printf("HTTP shutdown: %v", err)
	}
}
