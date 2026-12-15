// Command stele-witness runs a Stele witness node.
package main

import (
	"encoding/hex"
	"flag"
	"fmt"
	"os"

	"github.com/stele-land/stele/witness/attest"
)

const usage = `usage:
  stele-witness keygen -key FILE
  stele-witness proof -key FILE -chain ID -realm PATH -owner ADDRESS -operator NAME
  stele-witness run --dry-run -key FILE -chain ID -realm PATH -rpc URL -committee KEYS -peers URLS
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "keygen":
		err = keygen(os.Args[2:])
	case "proof":
		err = proof(os.Args[2:])
	case "run":
		err = run(os.Args[2:])
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "stele-witness:", err)
		os.Exit(1)
	}
}

// keygen creates a witness key file and prints its public key.
func keygen(args []string) error {
	fs := flag.NewFlagSet("keygen", flag.ExitOnError)
	path := fs.String("key", "", "key file to create")
	fs.Parse(args)
	if *path == "" {
		return fmt.Errorf("-key is required")
	}
	pubkey, err := attest.WriteKeyFile(*path)
	if err != nil {
		return err
	}
	fmt.Println(hex.EncodeToString(pubkey[:]))
	return nil
}

// proof prints the public key and the proof of possession that
// RegisterWitness expects from the wallet owner.
func proof(args []string) error {
	fs := flag.NewFlagSet("proof", flag.ExitOnError)
	path := fs.String("key", "", "witness key file")
	chainID := fs.String("chain", "", "chain ID, such as onyx-1")
	realm := fs.String("realm", "", "deployed realm path")
	owner := fs.String("owner", "", "address of the wallet that deposits the bond")
	operator := fs.String("operator", "", "operator name stored with the witness")
	fs.Parse(args)
	if *path == "" || *owner == "" || *operator == "" {
		return fmt.Errorf("-key, -owner and -operator are required")
	}
	s, err := attest.LoadSigner(*path, *chainID, *realm)
	if err != nil {
		return err
	}
	pubkey := s.PublicKey()
	p, err := s.RegistrationProof(*owner, *operator)
	if err != nil {
		return err
	}
	fmt.Printf("pubkey %s\nproof  %s\n", hex.EncodeToString(pubkey[:]), hex.EncodeToString(p[:]))
	return nil
}
