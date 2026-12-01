package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/Dahep/skill-log/internal/marker"
)

func TestPlan(t *testing.T) {
	rows := []resolutionRow{
		{ID: 1, Machine: "alpha", Fix: "", Logged: 100},
		{ID: 2, Machine: "", Fix: "", Logged: 100},            // legacy row without machine belongs to localHost
		{ID: 3, Machine: "alpha", Fix: "aaa111", Logged: 100}, // already stamped with aaa111
		{ID: 4, Machine: "alpha", Fix: "", Logged: 200},       // logged after commit at epoch 150
		{ID: 5, Machine: "alpha", Fix: "old000", Logged: 100}, // older fix superseded by newer commit
	}

	located := []Located{
		// local invocation -> stamped
		{Machine: "alpha", Kind: marker.Invocation, ID: 1, Commit: "c1", Epoch: 150},
		// legacy local row (empty stored machine) -> stamped
		{Machine: "alpha", Kind: marker.Invocation, ID: 2, Commit: "c2", Epoch: 150},
		// foreign machine -> skipped (foreign)
		{Machine: "beta", Kind: marker.Invocation, ID: 1, Commit: "c3", Epoch: 150},
		// non-invocation kinds (even though ID 1 exists) -> skipped (unknown_id)
		{Machine: "alpha", Kind: marker.Error, ID: 1, Commit: "c4", Epoch: 150},
		{Machine: "alpha", Kind: marker.Signature, ID: 1, Commit: "c5", Epoch: 150},
		// unknown id -> skipped (unknown_id)
		{Machine: "alpha", Kind: marker.Invocation, ID: 99, Commit: "c6", Epoch: 150},
		// unchanged (Fix matches Commit) -> unchanged
		{Machine: "alpha", Kind: marker.Invocation, ID: 3, Commit: "aaa111", Epoch: 150},
		// logged after commit (Logged 200 > Epoch 150) -> skipped (logged_after_commit)
		{Machine: "alpha", Kind: marker.Invocation, ID: 4, Commit: "c7", Epoch: 150},
		// newest wins: row 5 had old000, newer commit new999 replaces it -> stamped
		{Machine: "alpha", Kind: marker.Invocation, ID: 5, Commit: "new999", Epoch: 150},
	}

	got := plan(located, rows, "alpha")

	wantStamped := []Stamped{
		{Marker: marker.Format("alpha", marker.Invocation, 1), Commit: "c1", Machine: "alpha", ID: 1},
		{Marker: marker.Format("alpha", marker.Invocation, 2), Commit: "c2", Machine: "alpha", ID: 2},
		{Marker: marker.Format("alpha", marker.Invocation, 5), Commit: "new999", Machine: "alpha", ID: 5},
	}
	if !reflect.DeepEqual(got.Stamped, wantStamped) {
		t.Fatalf("Stamped = %#v, want %#v", got.Stamped, wantStamped)
	}

	wantUnchanged := []string{marker.Format("alpha", marker.Invocation, 3)}
	if !reflect.DeepEqual(got.Unchanged, wantUnchanged) {
		t.Fatalf("Unchanged = %#v, want %#v", got.Unchanged, wantUnchanged)
	}

	wantSkipped := []MergedSkip{
		{Row: marker.Format("beta", marker.Invocation, 1), Reason: SkipForeign},
		{Row: marker.Format("alpha", marker.Error, 1), Reason: SkipUnknownID},
		{Row: marker.Format("alpha", marker.Signature, 1), Reason: SkipUnknownID},
		{Row: marker.Format("alpha", marker.Invocation, 99), Reason: SkipUnknownID},
		{Row: marker.Format("alpha", marker.Invocation, 4), Reason: SkipLoggedAfter},
	}
	if !reflect.DeepEqual(got.Skipped, wantSkipped) {
		t.Fatalf("Skipped = %#v, want %#v", got.Skipped, wantSkipped)
	}
}

func TestRowsSingleConnAndBatchedProblems(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "log.db")

	w1, err := WriteInvocation(path, &Invocation{Skill: "alpha", Machine: "m1"}, []string{"first\nline", "second\ritem"}, "2026-01-01T00:00:01Z")
	if err != nil || w1.Refusal != nil {
		t.Fatalf("write 1: res=%+v err=%v", w1, err)
	}
	w2, err := WriteInvocation(path, &Invocation{Skill: "beta", Machine: "m1"}, nil, "2026-01-01T00:00:02Z")
	if err != nil || w2.Refusal != nil {
		t.Fatalf("write 2: res=%+v err=%v", w2, err)
	}
	w3, err := WriteInvocation(path, &Invocation{Skill: "alpha", Machine: "m1"}, []string{"p1", "p2", "p3"}, "2026-01-01T00:00:03Z")
	if err != nil || w3.Refusal != nil {
		t.Fatalf("write 3: res=%+v err=%v", w3, err)
	}

	// Verify read handle enforces single connection + per-connection PRAGMAs and
	// Rows() loads problems in a batch without deadlocking on SetMaxOpenConns(1).
	ro, refusal, err := Open(path, false)
	if err != nil || refusal != nil || ro == nil {
		t.Fatalf("Open(read): store=%v refusal=%+v err=%v", ro, refusal, err)
	}
	defer ro.Close()

	assertPragmaInt(t, ro.db, "PRAGMA foreign_keys", 1)
	assertPragmaInt(t, ro.db, "PRAGMA query_only", 1)
	assertPragmaInt(t, ro.db, "PRAGMA busy_timeout", readBusyTimeout)

	rows, err := ro.Rows(Filters{})
	if err != nil {
		t.Fatalf("Rows(): %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("len(rows) = %d, want 3", len(rows))
	}
	// Newest first: w3, w2, w1.
	if rows[0].ID != w3.ID || !reflect.DeepEqual(rows[0].Problems, []string{"p1", "p2", "p3"}) {
		t.Fatalf("row[0] = id=%d problems=%#v, want id=%d [p1 p2 p3]", rows[0].ID, rows[0].Problems, w3.ID)
	}
	if rows[1].ID != w2.ID || len(rows[1].Problems) != 0 {
		t.Fatalf("row[1] = id=%d problems=%#v, want id=%d empty", rows[1].ID, rows[1].Problems, w2.ID)
	}
	if rows[2].ID != w1.ID || !reflect.DeepEqual(rows[2].Problems, []string{"first line", "second item"}) {
		t.Fatalf("row[2] = id=%d problems=%#v, want id=%d [first line, second item]", rows[2].ID, rows[2].Problems, w1.ID)
	}

	// Empty filter result skips the problems query cleanly.
	empty, err := ro.Rows(Filters{Skill: "nonexistent"})
	if err != nil {
		t.Fatalf("Rows(nonexistent): %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("len(empty) = %d, want 0", len(empty))
	}

	// Verify write handle and harness handle PRAGMAs hold on their single connection.
	rw, refusal, err := Open(path, true)
	if err != nil || refusal != nil || rw == nil {
		t.Fatalf("Open(write): store=%v refusal=%+v err=%v", rw, refusal, err)
	}
	defer rw.Close()
	assertPragmaInt(t, rw.db, "PRAGMA foreign_keys", 1)
	assertPragmaInt(t, rw.db, "PRAGMA busy_timeout", writeBusyTimeout)

	hs, reason := OpenHarnessStore(path)
	if reason != HarnessOK || hs == nil {
		t.Fatalf("OpenHarnessStore: reason=%q", reason)
	}
	defer hs.Close()
	assertPragmaInt(t, hs.db, "PRAGMA query_only", 1)
}

func TestWriteOrAppendToRefAndUniqueIndex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "log.db")

	// Sequential claim + append.
	r1, refusal, err := WriteOrAppendToRef(
		path,
		&Invocation{Skill: "alpha", EvidenceRef: "call-1", Machine: "m1"},
		[]string{"p1"},
		"2026-01-01T00:00:01Z",
		false,
	)
	if err != nil || refusal != nil || r1.Row == nil {
		t.Fatalf("claim call-1: res=%+v refusal=%+v err=%v", r1, refusal, err)
	}
	r2, refusal, err := WriteOrAppendToRef(
		path,
		&Invocation{Skill: "alpha", EvidenceRef: "call-1", Machine: "m1"},
		[]string{"p2", "p3"},
		"2026-01-01T00:00:02Z",
		false,
	)
	if err != nil || refusal != nil || r2.Row == nil {
		t.Fatalf("append call-1: res=%+v refusal=%+v err=%v", r2, refusal, err)
	}
	if r2.Row.ID != r1.Row.ID {
		t.Fatalf("append created new row %d, want %d", r2.Row.ID, r1.Row.ID)
	}
	if !reflect.DeepEqual(r2.Row.Problems, []string{"p1", "p2", "p3"}) {
		t.Fatalf("problems = %#v, want [p1 p2 p3]", r2.Row.Problems)
	}

	// Concurrent claims on the same --ref must serialize via BEGIN IMMEDIATE and
	// land on a single invocation row with every problem preserved.
	const writers = 8
	var wg sync.WaitGroup
	errs := make([]error, writers)
	ids := make([]int64, writers)
	for i := range writers {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			res, ref, err := WriteOrAppendToRef(
				path,
				&Invocation{Skill: "alpha", EvidenceRef: "call-race", Machine: "m1"},
				[]string{fmt.Sprintf("race-%02d", n)},
				"2026-01-01T00:00:10Z",
				false,
			)
			if err != nil {
				errs[n] = err
				return
			}
			if ref != nil {
				errs[n] = fmt.Errorf("unexpected refusal: %+v", ref)
				return
			}
			ids[n] = res.Row.ID
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("writer %d failed: %v", i, err)
		}
	}
	for i := 1; i < writers; i++ {
		if ids[i] != ids[0] {
			t.Fatalf("writer %d got id %d, want %d", i, ids[i], ids[0])
		}
	}

	ro, refusal, err := Open(path, false)
	if err != nil || refusal != nil {
		t.Fatalf("Open(read): refusal=%+v err=%v", refusal, err)
	}
	defer ro.Close()

	inv, err := ro.InvocationByRef("call-race")
	if err != nil || inv == nil {
		t.Fatalf("InvocationByRef: inv=%v err=%v", inv, err)
	}
	gotProblems := append([]string(nil), inv.Problems...)
	sort.Strings(gotProblems)
	var wantProblems []string
	for i := range writers {
		wantProblems = append(wantProblems, fmt.Sprintf("race-%02d", i))
	}
	if !reflect.DeepEqual(gotProblems, wantProblems) {
		t.Fatalf("concurrent problems = %#v, want %#v", gotProblems, wantProblems)
	}

	// Verify the partial unique index exists and enforces uniqueness for non-empty
	// evidence_ref while permitting multiple empty evidence_ref rows.
	rw, refusal, err := Open(path, true)
	if err != nil || refusal != nil {
		t.Fatalf("Open(write): refusal=%+v err=%v", refusal, err)
	}
	defer rw.Close()

	var idxName string
	if err := rw.db.QueryRow(
		"SELECT name FROM sqlite_master WHERE type = 'index' AND name = 'idx_invocations_evidence_ref'",
	).Scan(&idxName); err != nil {
		t.Fatalf("expected idx_invocations_evidence_ref in sqlite_master: %v", err)
	}

	if _, err := rw.db.Exec(
		"INSERT INTO invocations (ts, skill, evidence_ref) VALUES ('2026-01-01T00:00:20Z', 'alpha', 'call-1')",
	); err == nil {
		t.Fatal("duplicate non-empty evidence_ref insert succeeded, want UNIQUE constraint error")
	} else if !strings.Contains(strings.ToLower(err.Error()), "unique") {
		t.Fatalf("duplicate non-empty evidence_ref error = %v, want UNIQUE constraint error", err)
	}

	for i := range 2 {
		if _, err := rw.db.Exec(
			"INSERT INTO invocations (ts, skill, evidence_ref) VALUES ('2026-01-01T00:00:21Z', 'alpha', '')",
		); err != nil {
			t.Fatalf("empty evidence_ref insert %d failed: %v", i, err)
		}
	}

	// Verify write handles start transactions with BEGIN IMMEDIATE: while rw holds
	// a write tx, a second write handle's Begin() must fail with SQLITE_BUSY rather
	// than deferring lock acquisition until a write statement.
	rw2, refusal, err := Open(path, true)
	if err != nil || refusal != nil {
		t.Fatalf("Open(write 2): refusal=%+v err=%v", refusal, err)
	}
	defer rw2.Close()
	if _, err := rw2.db.Exec("PRAGMA busy_timeout=0"); err != nil {
		t.Fatalf("set busy_timeout=0: %v", err)
	}

	tx, err := rw.db.Begin()
	if err != nil {
		t.Fatalf("rw.db.Begin(): %v", err)
	}
	defer tx.Rollback()

	tx2, err := rw2.db.Begin()
	if err == nil {
		tx2.Rollback()
		t.Fatal("second write handle Begin() succeeded while first held write lock; expected BEGIN IMMEDIATE to return BUSY")
	}
	if !isBusy(err, err.Error()) {
		t.Fatalf("second write handle Begin() err = %v, want BUSY", err)
	}
}

func TestSchemaRefusalPathWordsNotMisclassified(t *testing.T) {
	base := t.TempDir()
	trickyDir := filepath.Join(base, "malformed", "not a database")
	if err := os.MkdirAll(trickyDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	// 1. Valid store under a path containing "malformed" and "not a database" opens cleanly.
	validPath := filepath.Join(trickyDir, "valid.db")
	w, err := WriteInvocation(validPath, &Invocation{Skill: "alpha"}, nil, "2026-01-01T00:00:01Z")
	if err != nil || w.Refusal != nil {
		t.Fatalf("WriteInvocation(%s): res=%+v err=%v", validPath, w, err)
	}
	ro, refusal, err := Open(validPath, false)
	if err != nil || refusal != nil || ro == nil {
		t.Fatalf("Open(valid in tricky path): store=%v refusal=%+v err=%v", ro, refusal, err)
	}
	ro.Close()

	// 2. Foreign database under the tricky path is classified as Foreign, not Damaged.
	foreignPath := filepath.Join(trickyDir, "foreign.db")
	fdb, err := openURI(foreignPath, "")
	if err != nil {
		t.Fatalf("open foreign: %v", err)
	}
	if _, err := fdb.Exec("CREATE TABLE unrelated (x INTEGER)"); err != nil {
		fdb.Close()
		t.Fatalf("create unrelated: %v", err)
	}
	fdb.Close()

	_, refusal, err = Open(foreignPath, false)
	if err != nil {
		t.Fatalf("Open(foreign): unexpected err %v", err)
	}
	if refusal == nil || refusal.Kind != Foreign {
		t.Fatalf("Open(foreign): refusal = %+v, want Foreign", refusal)
	}

	// 3. Direct schemaRefusal when a non-corruption error occurs on a path containing
	// "malformed" / "not a database": must not misclassify as Damaged.
	if got := ClassifyError(fmt.Errorf("open %s: permission denied", validPath), validPath); got != nil {
		t.Fatalf("ClassifyError with tricky path = %+v, want nil", got)
	}
	// Hold an exclusive lock on a non-WAL DB and query via schemaRefusal with busy_timeout=0.
	lockedPath := filepath.Join(trickyDir, "locked.db")
	holder, err := openURI(lockedPath, "")
	if err != nil {
		t.Fatalf("open holder: %v", err)
	}
	holder.SetMaxOpenConns(1)
	if _, err := holder.Exec("CREATE TABLE other (x INTEGER)"); err != nil {
		holder.Close()
		t.Fatalf("create other: %v", err)
	}
	if _, err := holder.Exec("BEGIN EXCLUSIVE"); err != nil {
		holder.Close()
		t.Fatalf("BEGIN EXCLUSIVE: %v", err)
	}
	defer func() {
		holder.Exec("ROLLBACK")
		holder.Close()
	}()

	probeDB, err := openURI(lockedPath, "?mode=ro")
	if err != nil {
		t.Fatalf("open probe: %v", err)
	}
	probeDB.SetMaxOpenConns(1)
	defer probeDB.Close()
	if _, err := probeDB.Exec("PRAGMA busy_timeout=0"); err != nil {
		t.Fatalf("probe busy_timeout=0: %v", err)
	}
	probeStore := &Store{db: probeDB}
	refusal, err = probeStore.schemaRefusal(lockedPath, true, true)
	if refusal != nil {
		t.Fatalf("schemaRefusal on locked tricky path returned refusal %+v, want nil refusal + busy err", refusal)
	}
	if err == nil || !isBusy(err, errorText(err, lockedPath)) {
		t.Fatalf("schemaRefusal on locked tricky path err = %v, want busy error", err)
	}

	// 4. Genuine corruption under the tricky path still returns Damaged.
	damagedPath := filepath.Join(trickyDir, "damaged.db")
	if err := os.WriteFile(damagedPath, []byte("this is definitely not sqlite"), 0o600); err != nil {
		t.Fatalf("write damaged: %v", err)
	}
	_, refusal, err = Open(damagedPath, false)
	if err != nil {
		t.Fatalf("Open(damaged): unexpected err %v", err)
	}
	if refusal == nil || refusal.Kind != Damaged {
		t.Fatalf("Open(damaged): refusal = %+v, want Damaged", refusal)
	}
}

func assertPragmaInt(t *testing.T, db *sql.DB, pragma string, want int) {
	t.Helper()
	var got int
	if err := db.QueryRow(pragma).Scan(&got); err != nil {
		t.Fatalf("%s: %v", pragma, err)
	}
	if got != want {
		t.Fatalf("%s = %d, want %d", pragma, got, want)
	}
}
