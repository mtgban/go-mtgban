// Package auctionmatch matches the auction sales and live lots stored in the
// newspaper database to cards, and writes one verdict per row back to it.
//
// It is the run that cmd/auctionmatch makes from the command line and the
// website makes on a schedule. The caller hands Run an open *sql.DB, the
// game's slabtitle.Matcher and the date of the datastore the matcher was
// built from; the package opens no database, closes none and reads no
// environment variable. It reads auctionsalemodel and auctionlotmodel, writes
// auctionmatchmodel, and after the lot pass deletes from that table the
// verdicts of lots no longer live.
//
// A row is pending when it has no verdict, when its verdict comes from a lower
// count of the game's matcher version or another family of versions, or, from
// the same version, when the verdict was made against an older datastore than
// the run's or, on the same datastore, the row changed after it. A datastore
// dated the day after the run's counts as the same one. The datastore's date
// is its own meta.date, so when it moves every stored verdict of that game is
// matched again, found or not: a re-keyed product or a newly added sibling
// then corrects a stale match. A sale the house removed is never read.
//
// Where the newspaper's grader tables exist, a row's certificate places it
// too, and a row whose certificate learnt something since its verdict is
// pending again (cert.go; SPECIFICATIONS.md §2.8, "Certificates"). Only a
// grader's card of the run's game, whose verdict is of the game's graders'
// family and made since the card last changed, places a row. Without the
// tables, or without SELECT on one of them, the run asks for them once, logs
// one line saying why the certificates were not read, and matches by title
// alone.
//
// Each page of rows is read with the database's clock at the read
// (statement_timestamp()), and its verdicts are saved with that time as their
// matched_at, not the save's: a row the crawl rewrites between the read and
// the save is then newer than its verdict and pending on the next run.
//
// A run saves each batch of verdicts whole before it reads the next, so a run
// that is cancelled keeps what it saved and the next run reads only the rest.
// Each batch is one multi-row upsert on (kind, source, item_id), so two runs
// at once leave the table as one run would. A verdict from a higher count of
// the same family ("pokemon-10" over "pokemon-9", counts compared as numbers)
// is never overwritten, nor one of the same version made against a datastore
// dated two or more days later, and a runner does not read those rows: while
// two runners hold different versions, or datastores two or more days apart,
// the newer one's verdicts stand and the other's skipped saves (with -all) are
// counted (Result.Skipped). A verdict from another family is overwritten. One
// caveat: a save can, rarely, conflict with another run's removal of the same
// just-ended lot's verdict, in which case PostgreSQL aborts one of them with a
// deadlock error, Run returns it, and the next run recovers. A Run holds at
// most one pooled connection at a time, and none while it is matching.
//
// The database role needs SELECT on auctionsalemodel and auctionlotmodel, and
// SELECT, INSERT, UPDATE and DELETE on auctionmatchmodel; to read
// certificates, SELECT on gradercertmodel, gradercardmodel and
// gradercardmatchmodel.
package auctionmatch
