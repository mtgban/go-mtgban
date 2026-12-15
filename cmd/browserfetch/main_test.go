package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// fake stands in for the browser client and records what it was asked.
type fake struct {
	asked    []request
	timeouts []int
	answer   reply
	err      error
}

func (f *fake) send(req request, timeoutSeconds int) (reply, error) {
	f.asked = append(f.asked, req)
	f.timeouts = append(f.timeouts, timeoutSeconds)
	return f.answer, f.err
}

// runWith runs the command over input and answers its exit code, standard
// output and standard error.
func runWith(f *fake, input string, args ...string) (int, string, string) {
	var out, errs bytes.Buffer
	code := run(args, &deps{in: strings.NewReader(input), out: &out, errs: &errs, send: f.send})
	return code, out.String(), errs.String()
}

func TestAReplyIsPrintedAsOneJSONObjectWhateverItsStatus(t *testing.T) {
	for _, status := range []int{200, 403, 500} {
		f := &fake{answer: reply{Status: status, Headers: map[string]string{"Server": "cloudflare"}, Body: "<html>"}}
		code, out, errs := runWith(f, `{"url":"https://example.com/graphql","method":"post","body":"{}"}`)
		if code != 0 || errs != "" {
			t.Fatalf("status %d: exit %d, standard error %q", status, code, errs)
		}
		var printed reply
		err := json.Unmarshal([]byte(out), &printed)
		if err != nil {
			t.Fatalf("status %d: standard output is not JSON: %v", status, err)
		}
		if printed.Status != status || printed.Headers["Server"] != "cloudflare" || printed.Body != "<html>" {
			t.Errorf("status %d: printed %+v", status, printed)
		}
		if strings.Count(out, "\n") != 1 {
			t.Errorf("status %d: the reply is not one line: %q", status, out)
		}
	}
}

func TestTheRequestReachesTheClientAsGiven(t *testing.T) {
	f := &fake{answer: reply{Status: 200}}
	code, _, errs := runWith(f,
		`{"url":"https://example.com/a?b=c","method":"POST","headers":{"Content-Type":"application/json"},"body":"{\"q\":1}"}`,
		"-timeout", "45")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if len(f.asked) != 1 {
		t.Fatalf("asked %d times, want once", len(f.asked))
	}
	got := f.asked[0]
	if got.URL != "https://example.com/a?b=c" || got.Method != "POST" || got.Body != `{"q":1}` ||
		got.Headers["Content-Type"] != "application/json" || len(got.Headers) != 1 {
		t.Errorf("asked %+v", got)
	}
	if f.timeouts[0] != 45 {
		t.Errorf("timeout %d, want 45", f.timeouts[0])
	}
}

func TestTheMethodDefaultsToGETAndTheHeadersToNone(t *testing.T) {
	f := &fake{answer: reply{Status: 200}}
	code, _, errs := runWith(f, `{"url":"http://example.com/"}`)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	got := f.asked[0]
	if got.Method != "GET" || got.Headers == nil || len(got.Headers) != 0 || got.Body != "" {
		t.Errorf("asked %+v", got)
	}
	if f.timeouts[0] != defaultTimeout {
		t.Errorf("timeout %d, want the default %d", f.timeouts[0], defaultTimeout)
	}
}

func TestHeadersAreNamedAsTheBrowsersOwnAre(t *testing.T) {
	f := &fake{answer: reply{Status: 200}}
	code, _, errs := runWith(f, `{"url":"https://example.com/","headers":{"accept":"application/json","x-api-key":"k"}}`)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	got := f.asked[0].Headers
	if len(got) != 2 || got["Accept"] != "application/json" || got["X-Api-Key"] != "k" {
		t.Errorf("headers %v", got)
	}
}

func TestAReplyCycleTLSMadeUpIsNoReply(t *testing.T) {
	for name, test := range map[string]struct {
		status int
		body   string
		reason string
	}{
		"a lookup that failed": {
			421, "Request returned a Syscall Error: lookup nowhere.invalid: no such host-> \nPost \"https://nowhere.invalid/?token=sk-secret\": dial tcp: lookup nowhere.invalid: no such host",
			"Request returned a Syscall Error: lookup nowhere.invalid: no such host",
		},
		"a timeout": {
			408, "Request returned a Syscall Error: Get \"https://example.com/?token=sk-secret\": context deadline exceeded (Client.Timeout exceeded while awaiting headers)-> \nGet \"https://example.com/?token=sk-secret\": context deadline exceeded",
			"Request returned a Syscall Error: context deadline exceeded (Client.Timeout exceeded while awaiting headers)",
		},
		"an address in words of another shape": {
			0, "-> \nproxyconnect to https://example.com/?token=sk-secret failed", "proxyconnect to the address failed",
		},
		"an error it does not classify": {
			0, "-> \nPost \"https://example.com/graphql?token=sk-secret\": EOF", "EOF",
		},
		"a failed handshake": {
			0, "-> \nPost \"https://example.com/\": remote error: tls: handshake failure",
			"remote error: tls: handshake failure",
		},
		"status 0 and no words at all": {0, "", "the request failed"},
		"status 0 and no address":      {0, "-> \nunexpected EOF", "unexpected EOF"},
	} {
		reason, madeUp := madeUpReply(test.status, test.body, "https://example.com/?token=sk-secret")
		if !madeUp {
			t.Errorf("%s: taken for a server's reply", name)
		}
		if reason != test.reason {
			t.Errorf("%s: reason %q, want %q", name, reason, test.reason)
		}
		if strings.Contains(reason, "sk-secret") {
			t.Errorf("%s: the reason repeats the address: %q", name, reason)
		}
	}
}

func TestAServersReplyIsNotTakenForAMadeUpOne(t *testing.T) {
	for name, test := range map[string]struct {
		status int
		body   string
	}{
		"a 200":                      {200, `{"data":{}}`},
		"a 403 page":                 {403, "<!DOCTYPE html>"},
		"a 408 a server sent":        {408, "Request Timeout"},
		"a body that holds an arrow": {200, "a -> b"},
		"an empty 204":               {204, ""},
	} {
		_, madeUp := madeUpReply(test.status, test.body, "https://example.com/")
		if madeUp {
			t.Errorf("%s: taken for a made-up reply", name)
		}
	}
}

func TestNoReplyExitsOneAndPrintsNothingOnStandardOutput(t *testing.T) {
	f := &fake{err: errors.New("no reply: the timeout passed")}
	code, out, errs := runWith(f, `{"url":"https://example.com/"}`)
	if code != exitNoReply {
		t.Errorf("exit %d, want %d", code, exitNoReply)
	}
	if out != "" {
		t.Errorf("standard output %q, want nothing", out)
	}
	if !strings.Contains(errs, "the timeout passed") {
		t.Errorf("standard error %q does not give the reason", errs)
	}
}

func TestARequestThatCannotBeReadExitsTwoAndIsNotSent(t *testing.T) {
	secret := "sk-do-not-print"
	for name, input := range map[string]string{
		"empty":            ``,
		"not JSON":         `url=https://example.com ` + secret,
		"an array":         `[{"url":"https://example.com/"}]`,
		"an unknown key":   `{"url":"https://example.com/","proxy":"` + secret + `"}`,
		"two requests":     `{"url":"https://example.com/"}{"url":"https://example.com/"}`,
		"no url":           `{"method":"GET","body":"` + secret + `"}`,
		"a relative url":   `{"url":"/graphql"}`,
		"another scheme":   `{"url":"file:///etc/passwd"}`,
		"a login in a url": `{"url":"https://user:` + secret + `@example.com/"}`,
		"another method":   `{"url":"https://example.com/","method":"DELETE"}`,
		"a header twice":   `{"url":"https://example.com/","headers":{"accept":"a","Accept":"` + secret + `"}}`,
	} {
		f := &fake{answer: reply{Status: 200}}
		code, out, errs := runWith(f, input)
		if code != exitBadUsage {
			t.Errorf("%s: exit %d, want %d", name, code, exitBadUsage)
		}
		if len(f.asked) != 0 {
			t.Errorf("%s: the request was sent", name)
		}
		if out != "" || errs == "" {
			t.Errorf("%s: standard output %q, standard error %q", name, out, errs)
		}
		if strings.Contains(errs, secret) {
			t.Errorf("%s: standard error repeats the input: %q", name, errs)
		}
	}
}

func TestBadFlagsAndArgumentsExitTwoAndSendNothing(t *testing.T) {
	for name, args := range map[string][]string{
		"a timeout of none":      {"-timeout", "0"},
		"a timeout too long":     {"-timeout", "301"},
		"an unknown flag":        {"-proxy", "x"},
		"the url as argument":    {"https://example.com/"},
		"a timeout not a number": {"-timeout", "soon"},
	} {
		f := &fake{answer: reply{Status: 200}}
		code, out, errs := runWith(f, `{"url":"https://example.com/"}`, args...)
		if code != exitBadUsage || len(f.asked) != 0 || out != "" || errs == "" {
			t.Errorf("%s: exit %d, sent %d, standard output %q, standard error %q", name, code, len(f.asked), out, errs)
		}
	}
}

func TestAnErrorsWordsLoseTheAddress(t *testing.T) {
	address := "https://example.com/?token=" + "sk-secret"
	for _, words := range []string{
		`Get "` + address + `": EOF`,
		"dial " + address + " refused",
		`Post "` + address + `": Get "` + address + `": stopped after 10 redirects`,
	} {
		got := withoutAddress(words, address)
		if strings.Contains(got, "sk-secret") || strings.Contains(got, "example.com") {
			t.Errorf("%q still names the address: %q", words, got)
		}
	}
	if got := withoutAddress("EOF", address); got != "EOF" {
		t.Errorf("words with no address changed: %q", got)
	}
}
