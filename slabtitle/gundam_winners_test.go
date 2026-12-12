package slabtitle

import "testing"

// A Newtype Challenge winner's title names its copy by the challenge and a
// winner word where the catalog holds one Newtype Challenge copy of the
// number (WinnerLabels): the mission it leaves out, or writes "02" for, but
// a mission it states must be the copy's, whether the label writes
// "Mission 1" or "Mission1". A Store Tournament winner pack's
// title, and one naming no winner, are not read as the challenge's.
func TestGundamReadsANewtypeChallengeWinnerByTheChallenge(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2025 Gundam Tournament Promos Newtype Challenge 02 Winner Zeta Gundam #GD02-069 BGS 10",
			Matched, 661893, "Holofoil", "", "GD02-069"},
		{"2025 Gundam Promo Newtype Challenge Winner Card Gundam Aerial Rebuild #GD01-067 BGS 10",
			Matched, 646539, "Holofoil", "", "GD01-067"},
		{"2025 Gundam Promo Newtype Challenge Mission 1 Winner Gundam Aerial Rebuild #GD01-067 BGS 10",
			Matched, 646539, "Holofoil", "", "GD01-067"},
		{"2025 Gundam Promo Newtype Challenge Mission 2 Winner Gundam Aerial Rebuild #GD01-067 BGS 10",
			Ambiguous, 0, "", ReasonUnexplained, "GD01-067"},
		{"2025 Gundam Promo Newtype Challenge Winner Zeta Gundam #GD02-069 BGS 10",
			Matched, 661893, "Holofoil", "", "GD02-069"},
		{"2025 Gundam Promo Newtype Challenge Mission 3 Winner Zeta Gundam #GD02-069 BGS 10",
			Ambiguous, 0, "", ReasonUnexplained, "GD02-069"},
		{"2025 Gundam Promo Newtype Challenge 01 Winner Zeta Gundam #GD02-069 BGS 10",
			Ambiguous, 0, "", ReasonUnexplained, "GD02-069"},
		{"2025 Gundam Promo Newtype Challenge Zeta Gundam #GD02-069 BGS 10",
			Ambiguous, 0, "", ReasonVariant, "GD02-069"},
		{"2025 Gundam Promo Store Tournament Winner Pack Zeta Gundam #GD02-069 BGS 10",
			Ambiguous, 0, "", ReasonVariant, "GD02-069"},
		{"2025 Gundam Promo Newtype Challenge Top Prize Suletta Mercury #ST01-011 BGS 10",
			Ambiguous, 0, "", ReasonVariant, "ST01-011"},
	})
}

// A winner label of a promo type with no winner words fails the constructor;
// one whose products' labels do not hold it is not read and is reported.
func TestGundamWinnerLabelsAreTheCatalogs(t *testing.T) {
	g := gundam(t)
	held := g.winnerLabels
	defer func() { g.winnerLabels = held }()
	g.winnerLabels = map[string][]string{}
	problems, err := g.readWinnerLabels(map[string]string{"newtypechallenge": "newtype challenge"})
	if err != nil || len(problems) != 0 {
		t.Fatalf("problems %q, error %v", problems, err)
	}
	g.winnerLabels = map[string][]string{}
	problems, err = g.readWinnerLabels(map[string]string{"newtypechallenge": "newtype championship"})
	if err != nil || len(problems) != 1 || len(g.winnerLabels) != 0 {
		t.Errorf("a label no Newtype Challenge product carries: problems %q, error %v", problems, err)
	}
	_, err = g.readWinnerLabels(map[string]string{"launchevent": "launch event"})
	if err == nil {
		t.Error("readWinnerLabels took a promo type with no winner words")
	}
}

// The pinned datastore bears out every winner label: one that no longer
// does fails here, before a run reads its titles without the label.
func TestThePinnedCatalogBearsOutEveryGundamWinnerLabel(t *testing.T) {
	problems := gundam(t).CatalogProblems()
	if len(problems) != 0 {
		t.Errorf("catalog problems: %q", problems)
	}
}
