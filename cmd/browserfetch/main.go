// Command browserfetch sends one HTTP request the way a desktop browser
// would, and prints the reply.
//
// It is the client the Card Kingdom scrapers use (cloudscraper_go): a real
// browser's user agent, headers and TLS handshake. A site that refuses a
// plain HTTP client from a server's address may answer this one. It solves no
// challenge page: a site that serves one is answered with that page.
//
// It exists for programs that are not written in Go. The newspaper's auctions
// job, which is Python, asks Fanatics for its search key through it.
//
// Usage:
//
//	echo '{"url":"https://example.com/api","method":"POST","body":"{}"}' | browserfetch
//	echo '{"url":"https://example.com/page"}' | browserfetch -timeout 60
//
// The request is one JSON object on standard input, never an argument, so a
// header or a body that holds a credential stays out of the process list:
//
//	url      the address, http or https
//	method   GET (the default) or POST
//	headers  an object of header names to values, added to the browser's
//	         own; where both name one, in any case, the browser's is sent
//	body     the request body, a string
//
// The reply is one JSON object on standard output: status, headers (an
// object, one string a name) and body (a string). Any status is a reply: a 403
// is printed like a 200, and the caller decides what it means.
//
// Exit codes: 0 a reply was printed, whatever its status; 1 no reply came
// (the address did not resolve, the connection failed, the timeout passed),
// with the reason on standard error and nothing on standard output; 2 the
// request or a flag could not be read. It asks once and never retries.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/RomainMichau/CycleTLS/cycletls"
	"github.com/RomainMichau/cloudscraper_go/cloudscraper"
)

const (
	exitNoReply  = 1
	exitBadUsage = 2

	defaultTimeout = 30
	maxTimeout     = 300

	// syscallError opens the body of the reply CycleTLS makes up for some of
	// the requests it could not send; the others it answers with status 0.
	// In both, the error itself follows madeUpSeparator.
	syscallError    = "Request returned a Syscall Error"
	madeUpSeparator = "->"
)

// request is what standard input holds.
type request struct {
	URL     string            `json:"url"`
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

// reply is what standard output is given.
type reply struct {
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

// deps is what run reaches outside itself for, so tests can stand in for it.
type deps struct {
	in   io.Reader
	out  io.Writer
	errs io.Writer
	// send asks once and answers the reply, or an error when none came.
	send func(req request, timeoutSeconds int) (reply, error)
}

func main() {
	os.Exit(run(os.Args[1:], &deps{in: os.Stdin, out: os.Stdout, errs: os.Stderr, send: send}))
}

// run is the command with its arguments.
func run(args []string, d *deps) int {
	flags := flag.NewFlagSet("browserfetch", flag.ContinueOnError)
	flags.SetOutput(d.errs)
	timeout := flags.Int("timeout", defaultTimeout,
		fmt.Sprintf("seconds to wait for the reply, 1 to %d", maxTimeout))
	err := flags.Parse(args)
	if err != nil {
		return exitBadUsage
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(d.errs, "browserfetch takes its request on standard input, not as arguments")
		return exitBadUsage
	}
	if *timeout < 1 || *timeout > maxTimeout {
		fmt.Fprintf(d.errs, "-timeout must be between 1 and %d\n", maxTimeout)
		return exitBadUsage
	}

	req, err := readRequest(d.in)
	if err != nil {
		fmt.Fprintln(d.errs, err)
		return exitBadUsage
	}

	answer, err := d.send(req, *timeout)
	if err != nil {
		fmt.Fprintln(d.errs, err)
		return exitNoReply
	}
	err = json.NewEncoder(d.out).Encode(answer)
	if err != nil {
		fmt.Fprintln(d.errs, "could not print the reply:", err)
		return exitNoReply
	}
	return 0
}

// readRequest reads the one request standard input holds. Its errors never
// repeat the input, which may hold a credential.
func readRequest(in io.Reader) (request, error) {
	var req request
	decoder := json.NewDecoder(in)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&req)
	if err != nil {
		return request{}, errors.New("standard input is not a request: one JSON object of url, method, headers and body")
	}
	if decoder.More() {
		return request{}, errors.New("standard input holds more than one request")
	}

	link, err := url.Parse(req.URL)
	if err != nil || link.Hostname() == "" || (link.Scheme != "http" && link.Scheme != "https") {
		return request{}, errors.New("url must be an http or https address")
	}
	if link.User != nil {
		return request{}, errors.New("url must not hold a login")
	}
	req.Method = strings.ToUpper(req.Method)
	switch req.Method {
	case "":
		req.Method = http.MethodGet
	case http.MethodGet, http.MethodPost:
	default:
		return request{}, errors.New("method must be GET or POST")
	}
	// Named as net/http names them, which is how the browser's own are
	// spelled: a header given in another case then meets the browser's under
	// one name, and not as a second entry that could be sent in its place.
	headers := make(map[string]string, len(req.Headers))
	for name, value := range req.Headers {
		canonical := http.CanonicalHeaderKey(name)
		_, twice := headers[canonical]
		if twice {
			return request{}, errors.New("headers name one header twice, in two cases")
		}
		headers[canonical] = value
	}
	req.Headers = headers
	return req, nil
}

// send asks once through the browser client.
func send(req request, timeoutSeconds int) (reply, error) {
	client, err := cloudscraper.Init(false, false)
	if err != nil {
		return reply{}, fmt.Errorf("the browser client did not start: %w", err)
	}
	response, err := client.Do(req.URL, cycletls.Options{
		Body:    req.Body,
		Headers: req.Headers,
		Timeout: timeoutSeconds,
	}, req.Method)
	if err != nil {
		return reply{}, fmt.Errorf("no reply: %s", withoutAddress(err.Error(), req.URL))
	}
	reason, madeUp := madeUpReply(response.Status, response.Body, req.URL)
	if madeUp {
		return reply{}, fmt.Errorf("no reply: %s", reason)
	}
	return reply{Status: response.Status, Headers: response.Headers, Body: response.Body}, nil
}

// madeUpReply tells a reply CycleTLS made up, for a request it could not
// send or got no answer to, from one a server sent, and answers the reason.
// It makes one up two ways: under a status of its own choosing with a body
// opening with syscallError, and, for an error it does not classify (a
// failed TLS handshake, a connection the server dropped), under status 0,
// which no server sends. The reason leaves out the address, which the
// error names in both and which may hold a credential.
func madeUpReply(status int, body, address string) (string, bool) {
	if status != 0 && !strings.HasPrefix(body, syscallError) {
		return "", false
	}
	reason, cause, _ := strings.Cut(body, madeUpSeparator)
	if strings.TrimSpace(reason) == "" {
		reason = cause
	}
	reason = strings.TrimSpace(withoutAddress(reason, address))
	if reason == "" {
		reason = "the request failed"
	}
	return reason, true
}

// namedAddress is how a url.Error opens: Post "https://...": the cause.
var namedAddress = regexp.MustCompile(`[A-Za-z]+ "[^"]*": `)

// withoutAddress takes the address out of an error's words, as a url.Error
// names it and anywhere else it stands.
func withoutAddress(words, address string) string {
	words = namedAddress.ReplaceAllString(words, "")
	if address != "" {
		words = strings.ReplaceAll(words, address, "the address")
	}
	return words
}
