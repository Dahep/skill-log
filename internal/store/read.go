package store

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/Dahep/skill-log/internal/format"
)

// Invocation is one invocation row and its problems. The column order is the
// schema's, and it is also the order JSON exposes.
type Invocation struct {
	ID          int64
	TS          string
	Skill       string
	Evidence    string
	EvidenceRef string
	Harness     string
	Session     string
	Parent      string
	Model       string
	Repo        string
	Worktree    string
	Project     string
	T3Thread    string
	Machine     string
	Fix         string
	ResolvedAt  string
	Problems    []string
}

// Filters is what one read of the store selects. An empty string means the filter
// is not given; Run matches the session, the T3 thread or the parent.
type Filters struct {
	Skill      string
	Machine    string
	Harness    string
	Repo       string
	Run        string
	Unresolved bool
	Limit      int
}

func filterClause(filters Filters) (string, []any) {
	var clauses []string
	var marks []any
	if filters.Skill != "" {
		clauses = append(clauses, "skill = ?")
		marks = append(marks, filters.Skill)
	}
	if filters.Machine != "" {
		clauses = append(clauses, "machine = ?")
		marks = append(marks, filters.Machine)
	}
	if filters.Harness != "" {
		clauses = append(clauses, "harness = ?")
		marks = append(marks, filters.Harness)
	}
	if filters.Repo != "" {
		clauses = append(clauses, "repo = ?")
		marks = append(marks, filters.Repo)
	}
	if filters.Run != "" {
		clauses = append(clauses, "(session = ? OR t3_thread = ? OR parent = ?)")
		marks = append(marks, filters.Run, filters.Run, filters.Run)
	}
	if filters.Unresolved {
		clauses = append(clauses, "fix = ''")
	}
	if len(clauses) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(clauses, " AND "), marks
}

// InvocationByRef reads the row a harness call id already names, or nil when no
// row carries it. A store with no tables yet carries no refs.
func (s *Store) InvocationByRef(ref string) (*Invocation, error) {
	if ref == "" {
		return nil, nil
	}
	if empty, err := s.isEmptyLog(); err != nil || empty {
		return nil, err
	}
	row := s.db.QueryRow(invocationSelect+refLookup, ref)
	invocation, err := scanInvocation(row)
	if err != nil || invocation == nil {
		return nil, err
	}
	problems, err := problemsFor(s.db, invocation.ID)
	if err != nil {
		return nil, err
	}
	invocation.Problems = problems
	return invocation, nil
}

// ReadInvocation reads one invocation row and its problems. A store with no tables
// yet is an empty log: the id cannot exist, so the answer is no row.
func (s *Store) ReadInvocation(id int64) (*Invocation, error) {
	if empty, err := s.isEmptyLog(); err != nil || empty {
		return nil, err
	}
	row := s.db.QueryRow(invocationSelect+" WHERE id = ?", id)
	invocation, err := scanInvocation(row)
	if err != nil {
		return nil, err
	}
	if invocation == nil {
		return nil, nil
	}
	problems, err := problemsFor(s.db, id)
	if err != nil {
		return nil, err
	}
	invocation.Problems = problems
	return invocation, nil
}

// isEmptyLog reports whether the store carries no tables at all. A zero-byte
// file is an empty log: it holds nothing to read and nothing to inherit.
func (s *Store) isEmptyLog() (bool, error) {
	has, err := s.hasTables()
	if err != nil {
		return false, err
	}
	return !has, nil
}

// Rows reads the invocation rows the filters select, newest first. The ordering
// is `datetime(ts) DESC, id DESC`. A limit of zero means every row.
func (s *Store) Rows(filters Filters) ([]Invocation, error) {
	if empty, err := s.isEmptyLog(); err != nil || empty {
		return nil, err
	}
	clause, marks := filterClause(filters)
	query := invocationSelect + clause + " ORDER BY datetime(ts) DESC, id DESC"
	if filters.Limit > 0 {
		query += " LIMIT ?"
		marks = append(marks, filters.Limit)
	}
	rows, err := s.db.Query(query, marks...)
	if err != nil {
		return nil, err
	}
	var out []Invocation
	for rows.Next() {
		invocation, err := scanInvocation(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		if invocation == nil {
			continue
		}
		out = append(out, *invocation)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	problemsByID, err := problemsForAll(s.db, out)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Problems = problemsByID[out[i].ID]
	}
	return out, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanInvocation(row scanner) (*Invocation, error) {
	var invocation Invocation
	err := row.Scan(
		&invocation.ID, &invocation.TS, &invocation.Skill, &invocation.Evidence,
		&invocation.EvidenceRef, &invocation.Harness,
		&invocation.Session, &invocation.Parent, &invocation.Model,
		&invocation.Repo, &invocation.Worktree, &invocation.Project,
		&invocation.T3Thread, &invocation.Machine, &invocation.Fix,
		&invocation.ResolvedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &invocation, nil
}

// querier is the read half both a store handle and a transaction carry, so one
// query helper serves a plain read and a read inside a write transaction.
type querier interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

func problemsFor(q querier, id int64) ([]string, error) {
	rows, err := q.Query(
		"SELECT problem FROM problems WHERE invocation_id = ? ORDER BY ordinal", id,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var problems []string
	for rows.Next() {
		var problem string
		if err := rows.Scan(&problem); err != nil {
			return nil, err
		}
		problems = append(problems, format.Sanitize(problem))
	}
	return problems, rows.Err()
}

const problemBatchSize = 900

func problemsForAll(q querier, invocations []Invocation) (map[int64][]string, error) {
	byID := make(map[int64][]string, len(invocations))
	for start := 0; start < len(invocations); start += problemBatchSize {
		end := start + problemBatchSize
		if end > len(invocations) {
			end = len(invocations)
		}
		batch := invocations[start:end]
		placeholders := make([]string, len(batch))
		args := make([]any, len(batch))
		for i, inv := range batch {
			placeholders[i] = "?"
			args[i] = inv.ID
		}
		query := "SELECT invocation_id, problem FROM problems" +
			" WHERE invocation_id IN (" + strings.Join(placeholders, ", ") + ")" +
			" ORDER BY invocation_id, ordinal"
		rows, err := q.Query(query, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			var problem string
			if err := rows.Scan(&id, &problem); err != nil {
				rows.Close()
				return nil, err
			}
			byID[id] = append(byID[id], format.Sanitize(problem))
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	return byID, nil
}

// GroupCount is one line of the stats table: a group's key and its four counts.
// WithProblems counts invocations, Problems counts problem rows.
type GroupCount struct {
	Key          string
	Invocations  int64
	WithProblems int64
	Problems     int64
	Resolved     int64
}

func GroupColumns() []string {
	return []string{"skill", "harness", "model", "repo", "worktree", "machine", "project"}
}

// IsGroupColumn reports whether name is one of the columns stats may group by: the
// one allow-list, so no caller can put a column name into SQL text unchecked.
func IsGroupColumn(name string) bool {
	for _, column := range GroupColumns() {
		if column == name {
			return true
		}
	}
	return false
}

// GroupCounts counts the invocations and problems per value of column.
// COUNT(DISTINCT i.id) is the only honest count: the LEFT JOIN repeats rows.
func (s *Store) GroupCounts(column, skill string) ([]GroupCount, error) {
	if !IsGroupColumn(column) {
		return nil, errNotGroupable(column)
	}
	if empty, err := s.isEmptyLog(); err != nil || empty {
		return nil, err
	}
	query := "SELECT i." + column + " AS group_key," +
		" COUNT(DISTINCT i.id)," +
		" COUNT(DISTINCT p.invocation_id)," +
		" COUNT(p.ordinal)," +
		" COUNT(DISTINCT CASE WHEN i.fix <> '' THEN i.id END)" +
		" FROM invocations i" +
		" LEFT JOIN problems p ON p.invocation_id = i.id"
	var marks []any
	if skill != "" {
		query += " WHERE i.skill = ?"
		marks = append(marks, skill)
	}
	query += " GROUP BY i." + column + " ORDER BY i." + column
	rows, err := s.db.Query(query, marks...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var groups []GroupCount
	for rows.Next() {
		var group GroupCount
		if err := rows.Scan(
			&group.Key, &group.Invocations, &group.WithProblems,
			&group.Problems, &group.Resolved,
		); err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	return groups, rows.Err()
}

type notGroupable string

func (e notGroupable) Error() string      { return "not a groupable column: " + string(e) }
func errNotGroupable(column string) error { return notGroupable(column) }
