package cli

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Dahep/skill-log/internal/format"
	"github.com/Dahep/skill-log/internal/marker"
	"github.com/Dahep/skill-log/internal/process"
	"github.com/Dahep/skill-log/internal/settings"
	"github.com/Dahep/skill-log/internal/store"
)

type mergedOptions struct {
	since  string
	quiet  bool
	dryRun bool
	json   bool
	db     string
}

// resolveMergedVerb is the `resolve-merged` verb: close the rows a pull landed.
func resolveMergedVerb() Verb {
	return Verb{
		Name:    "resolve-merged",
		Summary: "stamp the rows a pull landed with the commits that fix them",
		Usage: "skill-log resolve-merged [--since <rev>] [--quiet] [--dry-run]\n" +
			"                            [--json] [--db <path>]",
		Examples: []string{
			"skill-log resolve-merged",
			"skill-log resolve-merged --since HEAD@{1} --quiet",
			"skill-log resolve-merged --since origin/main~5 --dry-run --json",
		},
		// The dispatcher reads this to tell `--since -h` from a help request.
		ValueFlags: mergedFlags(&mergedOptions{}).names(),
		Notes: "A checkout with .skill-log/reports/ resolves from the report files\n" +
			"the range added or changed; elsewhere the last trailer block of\n" +
			"each commit is the report. A later trailer block hides an\n" +
			"earlier marker, and that marker is reported, never dropped.\n" +
			"\n" +
			"--since bounds the scan to what a pull landed, which is what the\n" +
			"post-merge hook passes (the pre-merge reflog position). A range\n" +
			"git cannot resolve falls back to a quiet full scan.\n" +
			"\n" +
			"The newest marker for a row wins, a row logged after the named\n" +
			"commit is skipped with its reason, and a second scan stamps\n" +
			"nothing. A missing store is nothing to do, exit 0. --quiet\n" +
			"suppresses the notes; --dry-run writes nothing.",
		Handle: handleResolveMerged,
	}
}

func init() { register(resolveMergedVerb()) }

func mergedFlags(options *mergedOptions) *flagSet {
	flags := &flagSet{}
	flags.value("--since", "a revision", func(value string) error { options.since = value; return nil })
	flags.value("--db", "a path", func(value string) error { options.db = value; return nil })
	return flags
}

func parseMergedOptions(args []string) (mergedOptions, error) {
	var options mergedOptions
	flags := mergedFlags(&options)
	flags.switchFlag("--quiet", func() error { options.quiet = true; return nil })
	flags.switchFlag("--dry-run", func() error { options.dryRun = true; return nil })
	flags.switchFlag("--json", func() error { options.json = true; return nil })
	if err := flags.parse(args); err != nil {
		return options, err
	}
	since := strings.TrimSpace(options.since)
	if since != "" {
		// A revision reaches git's option parser, so an option-shaped value
		// is refused before git sees it.
		if strings.HasPrefix(since, "-") || format.Sanitize(since) != since {
			return options, usageError{"--since needs a revision"}
		}
	}
	options.since = since
	return options, nil
}

// The separator of one `git log` call: NUL cannot appear in a commit message or
// an object name, and git refuses to write one into a message at all, so it
// cannot be confused with data. The field and the record separator are the same
// byte: every record is four NUL-separated fields — the commit, its epoch, the
// trailer values and the body — and the body is last, so it keeps its newlines.
const mergedField = "\x00"

type mergedScan struct {
	located   []store.Located
	malformed []string
	hidden    []string
}

// addLocated keeps the first marker for a row: the scan walks commits newest
// first, so the first marker it meets is the newest commit that names the row.
func addLocated(located []store.Located, parsed marker.Marker, commit string, epoch int64) []store.Located {
	for _, item := range located {
		if item.Machine == parsed.Machine && item.Kind == parsed.Kind && item.ID == parsed.ID {
			return located
		}
	}
	return append(located, store.Located{
		Machine: parsed.Machine, Kind: parsed.Kind, ID: parsed.ID,
		Commit: commit, Epoch: epoch,
	})
}

// gitOutput runs one git command in dir and returns its exact stdout: stderr
// is discarded, and the arguments go as argv, never through a shell.
func gitOutput(dir string, args ...string) string {
	result := process.Run(dir, "git", args...)
	if result.Status != 0 {
		return ""
	}
	return result.Stdout
}

// gitCommit is the commit `revision` names, or an empty string: a missing reflog
// position is a missing bound, not an error.
func gitCommit(root, revision string) string {
	out := gitOutput(root, "rev-parse", "--verify", revision+"^{commit}")
	return strings.TrimSpace(out)
}

// splitMarkerValues is the markers in one trailer value: the trailer grammar lets
// a line hold several, comma-separated.
func splitMarkerValues(value string) []string {
	var pieces []string
	for _, piece := range strings.Split(value, ",") {
		one := strings.TrimSpace(piece)
		if one != "" {
			pieces = append(pieces, one)
		}
	}
	return pieces
}

// bodyTrailerValues is every marker the body's `Skill-log-Fix:` lines carry, in
// body order. The scan is line-based, so a prose mention of the key is no marker.
func bodyTrailerValues(body string) []string {
	var values []string
	key := strings.ToLower(trailerKey)
	for _, line := range strings.Split(body, "\n") {
		// A stray control byte before the key — the record separator the
		// scan no longer uses, for one — is not part of the line's text.
		text := strings.TrimSpace(format.Sanitize(line))
		if !strings.HasPrefix(strings.ToLower(text), key) {
			continue
		}
		trimmed := strings.TrimSpace(text[len(key):])
		if trimmed == "" || !strings.HasPrefix(trimmed, ":") {
			continue
		}
		for _, piece := range splitMarkerValues(strings.TrimSpace(trimmed[1:])) {
			values = append(values, format.Sanitize(piece))
		}
	}
	return values
}

// valueReturned reports whether the trailer parser returned `value`: a trailer
// line may hold several markers, so the comparison is on the pieces.
func valueReturned(returned, value string) bool {
	for _, line := range strings.Split(returned, "\n") {
		for _, piece := range strings.Split(line, ",") {
			if strings.TrimSpace(piece) == value {
				return true
			}
		}
	}
	return false
}

func containsText(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}

// buriedTrailerValues is the values the body carries that the trailer parser did
// not see: git returns the last trailer block only.
func buriedTrailerValues(body, returned string) []string {
	var buried []string
	for _, value := range bodyTrailerValues(body) {
		if valueReturned(returned, value) {
			continue
		}
		if containsText(buried, value) {
			continue
		}
		buried = append(buried, value)
	}
	return buried
}

// scanTrailers is every trailer marker reachable from HEAD, newest commit first.
func scanTrailers(root, since string) mergedScan {
	var scan mergedScan
	span := "HEAD"
	if since != "" {
		span = since + "..HEAD"
	}
	logFormat := "--format=%H%x00%ct%x00%(trailers:key=" +
		trailerKey + ",valueonly)%x00%B%x00"
	out := gitOutput(root, "log", logFormat, span)

	fields := strings.Split(out, mergedField)
	for at := 0; at+4 <= len(fields); at += 4 {
		commit := strings.TrimSpace(fields[at])
		if commit == "" {
			continue
		}
		epoch, err := strconv.ParseInt(strings.TrimSpace(fields[at+1]), 10, 64)
		if err != nil {
			continue
		}
		values := fields[at+2]
		body := fields[at+3]

		// A value the trailer parser did not return is buried — a later
		// trailer block hid it, so the scan names it instead of losing it.
		for _, value := range buriedTrailerValues(body, values) {
			scan.hidden = append(scan.hidden,
				firstNine(commit)+
					": "+trailerKey+": "+value+
					" is not in the commit's last trailer block"+
					" (a later block, e.g. Co-authored-by, hides it)"+
					" — resolve those rows by hand")
		}
		for _, valueLine := range strings.Split(values, "\n") {
			for _, value := range splitMarkerValues(valueLine) {
				parsed, ok := marker.Parse(value)
				if !ok {
					scan.malformed = append(scan.malformed, format.Sanitize(value))
					continue
				}
				scan.located = addLocated(scan.located, parsed, commit, epoch)
			}
		}
	}
	return scan
}

type reportFile struct {
	path   string
	commit string
	epoch  int64
	order  int
}

// newestFirst orders the report files for the scan: newest commit first, and
// files of one commit in the range's order.
func newestFirst(files []reportFile) []reportFile {
	sorted := make([]reportFile, len(files))
	copy(sorted, files)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].epoch != sorted[j].epoch {
			return sorted[i].epoch > sorted[j].epoch
		}
		return sorted[i].order < sorted[j].order
	})
	return sorted
}

// reportFiles is the report files a scan reads: the range's, or the tree's. The
// tree is only read when the report directory exists.
func reportFiles(root, since string) []reportFile {
	directory := filepath.Join(root, filepath.FromSlash(reportDir))
	if !format.IsDir(directory) {
		return nil
	}

	// The committed tree at the scanned tip is the inventory: working-tree
	// presence cannot hide or add a report from the pull.
	listing := gitOutput(root, "ls-tree", "-r", "-z", "--name-only", "HEAD", "--", reportDir)
	prefix := reportDir + "/"
	present := make(map[string]bool)
	var ordered []string
	for _, relative := range strings.Split(listing, mergedField) {
		if relative == "" || !strings.HasPrefix(relative, prefix) {
			continue
		}
		name := strings.TrimPrefix(relative, prefix)
		if name == "README.md" || name == ".gitkeep" {
			continue
		}
		if !strings.HasSuffix(name, ".md") {
			continue
		}
		if !present[relative] {
			present[relative] = true
			ordered = append(ordered, relative)
		}
	}
	if len(ordered) == 0 {
		return nil
	}

	span := "HEAD"
	if since != "" {
		span = since + "..HEAD"
	}

	// One git log pass over the report directory records the newest commit,
	// epoch and log order for every report file still present in HEAD.
	// -c includes merge commits that modified a report file (e.g. conflict resolution).
	out := gitOutput(
		root, "log", "-c", "--name-only", "-z", "--format=%x1e%H%x00%ct", span, "--", reportDir,
	)
	latest := parseReportLog(out, present)

	files := make([]reportFile, 0, len(latest))
	for _, relative := range ordered {
		if file, ok := latest[relative]; ok {
			files = append(files, file)
		}
	}
	return newestFirst(files)
}

// parseReportLog extracts the newest carrying commit per present report path
// from `git log -c --name-only -z --format=%x1e%H%x00%ct`.
func parseReportLog(out string, present map[string]bool) map[string]reportFile {
	latest := make(map[string]reportFile, len(present))
	order := 0
	for _, record := range strings.Split(out, "\x1e") {
		if record == "" {
			continue
		}
		parts := strings.Split(record, mergedField)
		if len(parts) < 3 {
			continue
		}
		commit := strings.TrimSpace(parts[0])
		if commit == "" {
			continue
		}
		epoch, err := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
		if err != nil {
			continue
		}
		commitOrder := order
		order++
		for i := 2; i < len(parts); i++ {
			relative := parts[i]
			if i == 2 {
				relative = strings.TrimPrefix(relative, "\n")
			}
			if !present[relative] {
				continue
			}
			if _, seen := latest[relative]; !seen {
				latest[relative] = reportFile{
					path:   relative,
					commit: commit,
					epoch:  epoch,
					order:  commitOrder,
				}
			}
		}
	}
	return latest
}

// scanReports is the markers from the report files this scan reads. The text is
// read from the carrying commit, not the working tree.
func scanReports(root, since string) mergedScan {
	var scan mergedScan
	for _, file := range reportFiles(root, since) {
		content := gitOutput(root, "show", file.commit+":"+file.path)
		markers, bad := marker.ScanLines(content)
		for _, line := range bad {
			scan.malformed = append(scan.malformed,
				format.Sanitize(file.path+": "+line.Text))
		}
		for _, parsed := range markers {
			scan.located = addLocated(scan.located, parsed, file.commit, file.epoch)
		}
	}
	return scan
}

func skippedJSON(items []store.MergedSkip) string {
	values := make([]string, 0, len(items))
	for _, item := range items {
		values = append(values, format.Object(
			format.Str("row", item.Row),
			format.Str("reason", item.Reason),
		))
	}
	return "[" + strings.Join(values, ",") + "]"
}

// ignoredMarkers is every marker the scan did not act on: the malformed text
// comes first, the hidden entry carries its commit.
func ignoredMarkers(outcome mergedOutcome) []string {
	items := make([]string, 0,
		len(outcome.scan.malformed)+len(outcome.hidden))
	items = append(items, outcome.scan.malformed...)
	items = append(items, outcome.hidden...)
	return items
}

func stampedMarkers(result store.MergedResult) []string {
	markers := make([]string, 0, len(result.Stamped))
	for _, item := range result.Stamped {
		markers = append(markers, item.Marker)
	}
	return markers
}

// renderMergedJSON is one shape for every path, so a `--json` caller never guesses
// keys.
func renderMergedJSON(result store.MergedResult, ignored []string, dryRun bool) string {
	return format.Object(
		format.Raw("resolved", format.JSONStrings(stampedMarkers(result))),
		format.Raw("unchanged", format.JSONStrings(result.Unchanged)),
		format.Raw("skipped", skippedJSON(result.Skipped)),
		format.Raw("ignored", format.JSONStrings(ignored)),
		format.Bool("dry_run", dryRun),
	)
}

// mergedSummary is the one stdout line a non-JSON scan prints when it stamped a
// row. Nothing to stamp means nothing to say.
func mergedSummary(result store.MergedResult, dryRun bool) string {
	if len(result.Stamped) == 0 {
		return ""
	}
	commits := make([]string, 0, len(result.Stamped))
	for _, item := range result.Stamped {
		commits = append(commits, firstNine(item.Commit))
	}
	shorts := sortedUnique(commits)
	verb := "resolved"
	if dryRun {
		verb = "would resolve"
	}
	noun := " invocation"
	if len(result.Stamped) != 1 {
		noun += "s"
	}
	return verb + " " + formatInt(int64(len(result.Stamped))) + noun +
		" (" + strings.Join(shorts, ", ") + ")"
}

type mergedOutcome struct {
	// scan is the scan whose markers were acted on: the report files in
	// artifact mode, the trailers otherwise.
	scan mergedScan
	// artifact says the checkout resolved from report files rather than trailers.
	artifact bool
	// hidden is the markers the trailer parse buried.
	hidden []string
	// staleTrailer says a trailer was found in a checkout that resolves from its
	// report files.
	staleTrailer bool
}

func mergedNotes(outcome mergedOutcome, result store.MergedResult, quiet bool) string {
	if quiet {
		return ""
	}
	var lines []string
	malformedLabel := "not a " + trailerKey + " marker (machine#row): "
	if outcome.artifact {
		malformedLabel = "not a report marker (machine#row): "
	}
	for _, value := range outcome.scan.malformed {
		lines = append(lines, malformedLabel+value)
	}
	for _, value := range outcome.hidden {
		lines = append(lines, "ignored marker — "+value)
	}
	if outcome.staleTrailer {
		lines = append(lines,
			"this repo resolves from "+reportDir+
				"; a "+trailerKey+" trailer is not read (run `skill-log report`)")
	}
	for _, item := range result.Skipped {
		lines = append(lines, item.Row+" skipped: "+item.Reason)
	}
	return prefixedNotes(lines)
}

// localHostname is this machine's hostname, or empty when it cannot be read: only
// a row written before `add` always filled the machine column needs it.
func localHostname() string {
	name, err := settings.Hostname()
	if err != nil {
		return ""
	}
	return name
}

func handleResolveMerged(args []string) Outcome {
	options, err := parseMergedOptions(args)
	if err != nil {
		return usageOutcome(err)
	}

	root := settings.GitToplevel()
	if root == "" {
		return Fail(
			"resolve-merged runs inside a git checkout", ExitFailure,
		)
	}

	// Bound the range only when git can resolve the revision: a missing reflog
	// entry is a hook's normal condition, so it falls back to a full scan.
	since := options.since
	if since != "" {
		commit := gitCommit(root, since)
		if commit != "" {
			since = commit
		} else {
			since = ""
		}
	}

	artifact := format.IsDir(filepath.Join(root, filepath.FromSlash(reportDir)))
	trailerScan := scanTrailers(root, since)
	var outcome mergedOutcome
	outcome.artifact = artifact
	outcome.hidden = trailerScan.hidden
	if artifact {
		outcome.scan = scanReports(root, since)
		// A trailer in a repo that resolves from files is stale, not malformed:
		// say it once, and read only the files.
		outcome.staleTrailer = len(trailerScan.located) > 0
	} else {
		outcome.scan = trailerScan
	}

	// The markers the scan did not act on, so `--quiet --json` still says what was
	// dropped.
	ignored := ignoredMarkers(outcome)

	var result store.MergedResult
	if len(outcome.scan.located) > 0 {
		path := settings.ResolveDB(options.db)
		// The optional policy: an absent store is nothing to do, exit 0.
		opened, failure := openStore(path, false)
		if failure != nil {
			notes := mergedNotes(outcome, result, options.quiet)
			return FailNotes(failure.Message, failure.Code, notes)
		}
		if opened != nil {
			opened.Close()
			resolved, refusal, err := store.ResolveMergedRows(
				path, outcome.scan.located, localHostname(), settings.LocalTimestamp(),
				options.dryRun,
			)
			if failure := writeOutcome(path, refusal, err); failure != nil {
				notes := mergedNotes(outcome, result, options.quiet)
				return FailNotes(failure.Message, failure.Code, notes)
			}
			result = resolved
		}
	}

	notes := mergedNotes(outcome, result, options.quiet)

	if options.json {
		return OKNotes(
			renderMergedJSON(result, ignored, options.dryRun), notes,
		)
	}
	return OKNotes(mergedSummary(result, options.dryRun), notes)
}
