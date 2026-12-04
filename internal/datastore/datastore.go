// Package datastore opens a game's datastore wherever its path points.
//
// The paths the suites read out of the environment name three different
// things. CI downloads each datastore and hands over a file; a developer
// may point at the bucket the production datastores are published to
// ("b2://mtgban-datastore/lorcana/lorcana.json.xz"), which is what the
// scraping tools are configured with; and a host serving one over http
// answers as well. simplecloud reads all of those and decompresses an .xz
// on the way, so a caller only has to hand the path over as written.
package datastore

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mtgban/simplecloud"

	"github.com/mtgban/go-mtgban/matcher"
)

// concurrentDownloads matches what the scraping tools ask B2 for: the
// datastores are tens of megabytes and arrive in ranged parts.
const concurrentDownloads = 20

// Payload reads a datastore and hands back the document a decoder should
// see: the value of "data" in the {"meta":...,"data":...} envelope the
// builders publish. A file that is not one is an error.
//
// Loaders unwrap this for themselves. It is here for the suites that read a
// published datastore without going through one.
func Payload(r io.Reader) ([]byte, error) {
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(r).Decode(&envelope); err != nil {
		return nil, err
	}
	if envelope.Data == nil {
		return nil, errors.New("not a meta/data envelope")
	}
	return envelope.Data, nil
}

// Open returns a reader over the datastore the path names. The caller
// closes it. Credentials come from the environment, which simplecloud
// deliberately does not read on its own.
func Open(path string) (io.ReadCloser, error) {
	id, key := b2Credentials()
	return simplecloud.Open(context.Background(), path,
		simplecloud.WithB2Credentials(id, key),
		simplecloud.WithConcurrentDownloads(concurrentDownloads))
}

// b2Credentials reads the key pair under either name it is published as.
// The workflows export the plain pair, having read the datastore secrets
// into it; a local .env carries the same two values under the names that
// say which bucket they open, since one file holds the keys to several.
func b2Credentials() (id, key string) {
	id, key = os.Getenv("B2_APPLICATION_KEY_ID"), os.Getenv("B2_APPLICATION_KEY")
	if id == "" && key == "" {
		id, key = os.Getenv("B2_APPLICATION_KEY_ID_DATASTORE"), os.Getenv("B2_APPLICATION_KEY_DATASTORE")
	}
	return id, key
}

// Read opens the datastore the path names and reads it as the game's
// datastore, handing back the backend. The game has to be
// registered by the binary, the way its own package's blank import does.
func Read(game matcher.Game, path string) (*matcher.Backend, error) {
	reader, err := Open(path)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return matcher.Open(game, reader)
}

// ReadDated is Read that also answers the datastore's own date, from the
// same single read of the path. It accepts a JSON object whose first key is
// "meta", spelled in lower case, holding an object with a "date" key, spelled
// in lower case, whose value is a string of the form YYYY-MM-DD; the rest of
// the document is the game loader's to read. It refuses, with an error naming
// the path, a path it cannot open, a document that starts with a byte order
// mark, a first key other than "meta" (a "Meta" included), a meta with no
// "date" (a "Date" included), and a date in any other form.
func ReadDated(game matcher.Game, path string) (*matcher.Backend, time.Time, error) {
	reader, err := Open(path)
	if err != nil {
		return nil, time.Time{}, namingPath(path, err)
	}
	defer reader.Close()
	b, date, err := readDated(game, reader)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("%s: %w", path, err)
	}
	return b, date, nil
}

// namingPath answers an error with the path before it, unless its text
// already names the path, as a local file's open error does.
func namingPath(path string, err error) error {
	if strings.Contains(err.Error(), path) {
		return err
	}
	return fmt.Errorf("%s: %w", path, err)
}

// readDated reads meta.date off the head of the envelope and hands the
// whole document, head included, to the game's loader.
func readDated(game matcher.Game, r io.Reader) (*matcher.Backend, time.Time, error) {
	date, document, err := metaDate(r)
	if err != nil {
		return nil, time.Time{}, err
	}
	b, err := matcher.Open(game, document)
	if err != nil {
		return nil, time.Time{}, err
	}
	return b, date, nil
}

// byteOrderMark is UTF-8's, which a JSON document must not start with.
const byteOrderMark = "\ufeff"

// metaDate decodes the envelope up to the end of its meta value, which must
// be its first key, and answers meta.date and a reader that yields the
// document again: the opening rebuilt from the decoded meta, then what the
// decoder buffered past it, then the rest of r. Nothing past meta is held,
// so a datastore of gigabytes is read once and never copied.
func metaDate(r io.Reader) (time.Time, io.Reader, error) {
	buffered := bufio.NewReader(r)
	start, err := buffered.Peek(len(byteOrderMark))
	if err == nil && string(start) == byteOrderMark {
		return time.Time{}, nil, errors.New("the document starts with a byte order mark: it must start with {")
	}
	decoder := json.NewDecoder(buffered)
	open, err := decoder.Token()
	if err != nil {
		return time.Time{}, nil, err
	}
	if open != json.Delim('{') {
		return time.Time{}, nil, errors.New("not a meta/data envelope")
	}
	key, err := decoder.Token()
	if err != nil {
		return time.Time{}, nil, err
	}
	name, isName := key.(string)
	if isName && name != "meta" && strings.EqualFold(name, "meta") {
		return time.Time{}, nil, fmt.Errorf("the envelope opens with %q: the key must be meta, in lower case", name)
	}
	if !isName || name != "meta" {
		return time.Time{}, nil,
			fmt.Errorf("the envelope opens with %v, not meta: its date must come before its data", key)
	}
	var raw json.RawMessage
	err = decoder.Decode(&raw)
	if err != nil {
		return time.Time{}, nil, fmt.Errorf("meta: %w", err)
	}
	date, err := dateOf(raw)
	if err != nil {
		return time.Time{}, nil, err
	}
	head := strings.NewReader(`{"meta":` + string(raw))
	return date, io.MultiReader(head, decoder.Buffered(), buffered), nil
}

// dateOf reads the date out of a meta object: the string under the key
// "date", spelled in lower case, of the form YYYY-MM-DD.
func dateOf(raw json.RawMessage) (time.Time, error) {
	var meta map[string]json.RawMessage
	err := json.Unmarshal(raw, &meta)
	if err != nil {
		return time.Time{}, fmt.Errorf("meta: %w", err)
	}
	value, ok := meta["date"]
	if !ok {
		for key := range meta {
			if strings.EqualFold(key, "date") {
				return time.Time{},
					fmt.Errorf("no meta.date: meta has %q, and the key must be date, in lower case", key)
			}
		}
		return time.Time{}, errors.New("no meta.date")
	}
	var text string
	err = json.Unmarshal(value, &text)
	if err != nil {
		return time.Time{}, fmt.Errorf("meta.date %s is not a string", value)
	}
	if text == "" {
		return time.Time{}, errors.New("no meta.date")
	}
	date, err := time.Parse(time.DateOnly, text)
	if err != nil {
		return time.Time{}, fmt.Errorf("meta.date %q is not a date of the form YYYY-MM-DD", text)
	}
	return date, nil
}
