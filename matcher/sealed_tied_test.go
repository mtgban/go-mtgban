package matcher

import (
	"errors"
	"slices"
	"testing"
)

// TestResolveSealedTied pins the one thing ResolveSealedTied adds to
// ResolveSealed: when the name reached several products and could not choose,
// which ones.
func TestResolveSealedTied(t *testing.T) {
	b := sealedResolveBackend()

	for _, tt := range []struct {
		desc, vendor string
		want         string
		tied         []string
	}{
		{
			desc:   "a name one product answers is that product, with no tie",
			vendor: "Paramount War Booster Box",
			want:   "op02-display",
		},
		{
			// Neither run is said, and both are forgiven equally.
			desc:   "a name two runs answer equally names both",
			vendor: "Vendetta Elite Box",
			tied:   []string{"ven-elite-1e", "ven-elite-unl"},
		},
		{
			// The same product name filed under two sets, said word for
			// word and with no set to choose by.
			desc:   "a name two products spell word for word names both",
			vendor: "Box Promotion Pack",
			tied:   []string{"op01-boxpromo", "op02-boxpromo"},
		},
		{
			desc:   "a name nothing answers names nothing",
			vendor: "Fabled Prerelease Pack",
		},
		{
			// The sequel's number is a word the first edition cannot
			// explain: a refusal for safety, not a choice between two.
			desc:   "a candidate refused for safety is not a tie",
			vendor: "Hidden Arsenal 5 Booster Box",
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			uuid, tied, err := b.ResolveSealedTied(tt.vendor)
			if uuid != tt.want || !slices.Equal(tied, tt.tied) {
				t.Fatalf("ResolveSealedTied(%q) = %q, %q, %v; want %q, %q", tt.vendor, uuid, tied, err, tt.want, tt.tied)
			}
			if tt.want == "" && !errors.Is(err, ErrCardDoesNotExist) {
				t.Errorf("ResolveSealedTied(%q) error = %v, want ErrCardDoesNotExist", tt.vendor, err)
			}
			if tt.want != "" && err != nil {
				t.Errorf("ResolveSealedTied(%q) error = %v, want nil", tt.vendor, err)
			}
		})
	}
}

// TestResolveSealedTiedAgrees pins that reporting a tie changes no answer:
// every name the resolver's own table asks about gets the same uuid and the
// same error from both functions, and a tie is only ever reported on a
// refusal, as two or more distinct uuids in order.
func TestResolveSealedTiedAgrees(t *testing.T) {
	b := sealedResolveBackend()

	names := []string{
		"Vendetta Elite Box",
		"Box Promotion Pack",
		"Spiritforged Build & Battle",
		"Hidden Arsenal 5 Booster Box",
		"2-Pack Blister",
	}
	for _, test := range resolveSealedCases {
		names = append(names, test.name)
	}
	for _, name := range names {
		want, wantErr := b.ResolveSealed(name)
		got, tied, gotErr := b.ResolveSealedTied(name)
		if got != want || !errors.Is(gotErr, wantErr) || !errors.Is(wantErr, gotErr) {
			t.Errorf("ResolveSealedTied(%q) = %q, %v; ResolveSealed = %q, %v", name, got, gotErr, want, wantErr)
		}
		if tied == nil {
			continue
		}
		if gotErr == nil || len(tied) < 2 || !slices.IsSorted(tied) || len(slices.Compact(slices.Clone(tied))) != len(tied) {
			t.Errorf("ResolveSealedTied(%q) tied = %q with error %v; want two or more sorted, distinct uuids on a refusal", name, tied, gotErr)
		}
	}
}

// TestResolveSealedTiedEmptyDatastore pins that an empty datastore is an
// error of its own, as it is for ResolveSealed, and never a tie.
func TestResolveSealedTiedEmptyDatastore(t *testing.T) {
	var b Backend
	uuid, tied, err := b.ResolveSealedTied("Origins Booster Box")
	if uuid != "" || tied != nil || !errors.Is(err, ErrDatastoreEmpty) {
		t.Errorf("ResolveSealedTied on an empty datastore = %q, %q, %v; want ErrDatastoreEmpty", uuid, tied, err)
	}
}
