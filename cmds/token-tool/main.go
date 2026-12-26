// token-tool generates credentials for self-hosted networks.
//
// Every token/verifier pair is a permanent network credential: put the
// VERIFIER into the spn/selfHosted/verifiers config option of every hub, and
// the TOKEN into the spn/selfHosted/tokens config option of a client. Tokens
// are not consumed by the protocol - rotating a credential is a config change.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/safing/portmaster/spn/access/token"
)

func main() {
	amount := flag.Int("n", 1, "number of token/verifier pairs to generate")
	jsonOut := flag.Bool("json", false, "output JSON instead of a config snippet")
	flag.Parse()

	if *amount < 1 {
		fmt.Fprintln(os.Stderr, "error: -n must be at least 1")
		os.Exit(1)
	}

	type pair struct {
		Token    string `json:"token"`
		Verifier string `json:"verifier"`
	}
	pairs := make([]pair, 0, *amount)
	for i := 0; i < *amount; i++ {
		tokenStr, verifierStr, err := token.GenerateScrambleToken()
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: failed to generate token #%d: %s\n", i+1, err)
			os.Exit(1)
		}
		pairs = append(pairs, pair{Token: tokenStr, Verifier: verifierStr})
	}

	switch {
	case *jsonOut:
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(pairs); err != nil {
			fmt.Fprintf(os.Stderr, "error: %s\n", err)
			os.Exit(1)
		}
	default:
		var tokens []string
		var verifiers []string
		for _, p := range pairs {
			tokens = append(tokens, p.Token)
			verifiers = append(verifiers, p.Verifier)
		}

		quote := func(values []string) string {
			quoted := make([]string, 0, len(values))
			for _, v := range values {
				quoted = append(quoted, fmt.Sprintf("%q", v))
			}
			return strings.Join(quoted, ", ")
		}

		fmt.Println("# Put the verifiers on your HUBS:")
		fmt.Printf("\"spn/selfHosted/verifiers\": [%s]\n", quote(verifiers))
		fmt.Println()
		fmt.Println("# Put the tokens on your CLIENTS:")
		fmt.Printf("\"spn/selfHosted/tokens\": [%s]\n", quote(tokens))
	}
}
