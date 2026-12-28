// Command test-signatures is a manual harness for exercising Hannibal's HTTP
// signature signing and verification against real-world requests.
package main

import (
	"bufio"
	"fmt"
	"net/http"
	"os"

	"github.com/EmissarySocial/hannibal/clients"
	"github.com/EmissarySocial/hannibal/sigs"
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/benpate/derp"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func main() {

	// Logging Configuration
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	log.Logger = log.Output(zerolog.ConsoleWriter{
		Out:        os.Stderr,
		NoColor:    false,
		TimeFormat: "",
	})

	fmt.Println("HTTP Signature Tester")
	fmt.Println("This is a bare-bones tool for testing")
	fmt.Println("HTTP signatures.  Paste in an HTTP request")
	fmt.Println("and it will attempt to verify the signature")
	fmt.Println("using the publick key found in the document.")
	fmt.Println("")
	fmt.Println("Paste HTTP Request Now:")
	fmt.Println("-----------------------")

	request, err := http.ReadRequest(bufio.NewReader(os.Stdin))

	if err != nil {
		derp.Report(err)
		return
	}

	fmt.Println("")
	fmt.Println("")
	fmt.Println("Processing HTTP Request")
	fmt.Println("-----------------------")

	verifier := sigs.NewVerifier()
	if _, err := verifier.Verify(request, keyFinder()); err != nil {
		fmt.Println(err.Error())
		return
	}

	fmt.Println("")
	fmt.Println("HTTP SIGNATURE VERIFIED SUCCESSFULLY.")
}

func keyFinder() sigs.PublicKeyFinder {

	const location = "main.keyFinder"

	return func(keyID string) (sigs.PublicKey, error) {

		hashClient := clients.NewHashLookup(streams.NewDefaultClient())

		document, err := hashClient.Load(keyID)

		if err != nil {
			return sigs.PublicKey{}, derp.Wrap(err, location, "Error retrieving Actor from ActivityPub document", keyID)
		}

		return sigs.PublicKey{PEM: document.PublicKeyPEM()}, nil
	}
}
