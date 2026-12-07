package matcher

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// OpenDated is Open that also answers the datastore's own date, meta.date,
// read off the head of the {"meta":...,"data":...} envelope in the same
// single read: the first key must be "meta", spelled in lower case, holding a
// "date", spelled in lower case, of the form YYYY-MM-DD. A document that
// starts with a byte order mark, opens with another key, or has no such date
// is refused before the game's loader sees it.
func OpenDated(name Game, reader io.Reader) (*Backend, time.Time, error) {
	date, document, err := metaDate(reader)
	if err != nil {
		return nil, time.Time{}, err
	}
	b, err := Open(name, document)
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
