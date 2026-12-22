package content

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MaxImportRows is the most questions one file may carry.
const MaxImportRows = 2000

// Limits on the text of one imported question.
const (
	maxStemRunes   = 20000
	maxOptionRunes = 4000
	maxNoteRunes   = 500
)

// FieldError says what is wrong with one field of one row.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// FileError is a problem with the file as a whole. Nothing is imported from such a file.
type FileError struct{ Message string }

func (e *FileError) Error() string { return e.Message }

func fileErrorf(format string, args ...any) *FileError {
	return &FileError{Message: fmt.Sprintf(format, args...)}
}

// ImportOption is one answer option of an imported question.
type ImportOption struct {
	Label string `json:"label"`
	Body  string `json:"body"`
}

// ImportQuestion is one row of a file after parsing. Text is kept exactly as it was written,
// apart from the spaces around each value: diacritics and right-to-left text are not
// normalised. Subject, Topic and Exam are slugs and codes still to be checked against the
// catalogue. An empty Lang or Dir means "the subject's own".
type ImportQuestion struct {
	Subject      string         `json:"subject"`
	Topic        string         `json:"topic"`
	Exam         string         `json:"exam,omitempty"`
	Year         *int           `json:"year,omitempty"`
	Stem         string         `json:"stem"`
	Options      []ImportOption `json:"options"`
	Answer       string         `json:"answer"`
	Explanation  string         `json:"explanation"`
	Difficulty   int            `json:"difficulty"`
	Source       string         `json:"source"`
	Licence      string         `json:"licence"`
	Lang         string         `json:"lang,omitempty"`
	Dir          string         `json:"dir,omitempty"`
	PassageTitle string         `json:"passageTitle,omitempty"`
	Passage      string         `json:"passage,omitempty"`
}

// ImportRow is one question of a file: where it was, what was read, and what is wrong with it.
type ImportRow struct {
	// Number is the row as a spreadsheet shows it (the header is row 1) or, for JSON, the
	// position in the array starting at 1.
	Number   int
	Raw      json.RawMessage
	Question ImportQuestion
	Errors   []FieldError
}

// The columns of the CSV format, in the order the template lists them.
var (
	csvColumns = []string{
		"subject", "topic", "exam", "year", "stem", "option_a", "option_b", "option_c", "option_d", "option_e",
		"answer", "explanation", "difficulty", "source", "licence", "lang", "dir", "passage_title", "passage",
	}
	csvRequired  = []string{"subject", "topic", "stem", "option_a", "option_b", "answer", "explanation", "source", "licence"}
	optionLabels = []string{"A", "B", "C", "D", "E"}

	slugRe     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	examCodeRe = regexp.MustCompile(`^[a-z0-9-]+$`)
	langRe     = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
)

// CSVColumns lists the columns the CSV format accepts.
func CSVColumns() []string { return append([]string(nil), csvColumns...) }

func optionColumn(label string) string { return "option_" + strings.ToLower(label) }

// ParseCSV reads the CSV import format. The first record is the header; column names are
// matched without regard to case and may come in any order. A byte order mark, Windows line
// endings and quoted values that span lines are all accepted. A problem with one row is
// recorded on that row; only a problem with the file itself is returned as an error.
func ParseCSV(text string) ([]ImportRow, error) {
	if !utf8.ValidString(text) {
		return nil, fileErrorf("The file is not UTF-8 text. Save it as \"CSV UTF-8\" and upload it again.")
	}
	text = strings.TrimPrefix(text, "\uFEFF")
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord = -1
	r.Comma = sniffDelimiter(text)

	header, err := r.Read()
	if errors.Is(err, io.EOF) {
		return nil, fileErrorf("The file is empty.")
	}
	if err != nil {
		return nil, csvError(err)
	}
	columns, err := readHeader(header)
	if err != nil {
		return nil, err
	}

	var rows []ImportRow
	for number := 2; ; number++ {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, csvError(err)
		}
		fields := make(map[string]string, len(columns))
		blank := true
		for i, value := range record {
			value = strings.TrimSpace(value)
			if value != "" {
				blank = false
			}
			if i < len(columns) {
				fields[columns[i]] = value
			}
		}
		if blank {
			// Spreadsheets often export empty rows after the last question.
			continue
		}
		if len(rows) == MaxImportRows {
			return nil, tooManyRows()
		}
		var pre []FieldError
		if len(record) > len(columns) {
			pre = append(pre, FieldError{"row", "This row has more values than the header has columns. Check for a stray comma or a missing quotation mark."})
		}
		raw, err := json.Marshal(fields)
		if err != nil {
			return nil, fmt.Errorf("encode row %d: %w", number, err)
		}
		rows = append(rows, build(number, raw, fields, pre, func(column string) string { return column }))
	}
	if len(rows) == 0 {
		return nil, fileErrorf("The file has a header but no questions.")
	}
	return rows, nil
}

// sniffDelimiter accepts files a spreadsheet saved with semicolons or tabs, as some regional
// settings do, by looking at which separator the header line uses most.
func sniffDelimiter(text string) rune {
	line, _, _ := strings.Cut(text, "\n")
	best, bestCount := ',', strings.Count(line, ",")
	for _, d := range []rune{';', '\t'} {
		if n := strings.Count(line, string(d)); n > bestCount {
			best, bestCount = d, n
		}
	}
	return best
}

func csvError(err error) error {
	var pe *csv.ParseError
	if errors.As(err, &pe) {
		return fileErrorf("Line %d could not be read: check its quotation marks. A value that contains a comma, a quotation mark or a line break must be wrapped in quotation marks.", pe.Line)
	}
	return fileErrorf("The file could not be read as CSV.")
}

func tooManyRows() *FileError {
	return fileErrorf("The file has more than %d questions. Split it into smaller files.", MaxImportRows)
}

func readHeader(header []string) ([]string, error) {
	known := make(map[string]bool, len(csvColumns))
	for _, c := range csvColumns {
		known[c] = true
	}
	columns := make([]string, len(header))
	seen := map[string]bool{}
	var unknown, repeated []string
	for i, h := range header {
		name := strings.ToLower(strings.TrimSpace(h))
		columns[i] = name
		switch {
		case !known[name]:
			unknown = append(unknown, strconv.Quote(strings.TrimSpace(h)))
		case seen[name]:
			repeated = append(repeated, name)
		}
		seen[name] = true
	}
	if len(unknown) > 0 {
		return nil, fileErrorf("The header has columns that are not part of the format: %s. The columns are: %s.",
			strings.Join(unknown, ", "), strings.Join(csvColumns, ", "))
	}
	if len(repeated) > 0 {
		return nil, fileErrorf("The header repeats a column: %s.", strings.Join(repeated, ", "))
	}
	var missing []string
	for _, c := range csvRequired {
		if !seen[c] {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		return nil, fileErrorf("The header is missing required columns: %s.", strings.Join(missing, ", "))
	}
	return columns, nil
}

// The keys of the JSON format and the CSV column each one corresponds to.
var jsonKeys = map[string]string{
	"subject": "subject", "topic": "topic", "exam": "exam", "year": "year", "stem": "stem", "answer": "answer",
	"explanation": "explanation", "difficulty": "difficulty", "source": "source", "licence": "licence",
	"lang": "lang", "dir": "dir", "passageTitle": "passage_title", "passage": "passage",
}

// jsonField names a field the way the JSON format spells it.
func jsonField(column string) string {
	if strings.HasPrefix(column, "option_") {
		return "options"
	}
	if column == "passage_title" {
		return "passageTitle"
	}
	return column
}

// ParseJSON reads the JSON import format: an array of objects with the keys subject, topic,
// exam, year, stem, options, answer, explanation, difficulty, source, licence, lang, dir,
// passageTitle and passage, where options is an array of {"label": "A".."E", "body": "..."}.
// year and difficulty may be numbers or text. As with ParseCSV, row problems are recorded on
// the row and only a problem with the file itself is returned.
func ParseJSON(text string) ([]ImportRow, error) {
	if !utf8.ValidString(text) {
		return nil, fileErrorf("The file is not UTF-8 text.")
	}
	text = strings.TrimPrefix(text, "\uFEFF")
	dec := json.NewDecoder(strings.NewReader(text))
	var items []json.RawMessage
	if err := dec.Decode(&items); err != nil {
		return nil, fileErrorf("The file is not a JSON array of questions.")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fileErrorf("The file has text after the end of the JSON array.")
	}
	if len(items) == 0 {
		return nil, fileErrorf("The file has no questions.")
	}
	if len(items) > MaxImportRows {
		return nil, tooManyRows()
	}
	rows := make([]ImportRow, 0, len(items))
	for i, item := range items {
		fields, pre := readJSONItem(item)
		rows = append(rows, build(i+1, compact(item), fields, pre, jsonField))
	}
	return rows, nil
}

func compact(raw json.RawMessage) json.RawMessage {
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		return raw
	}
	return b.Bytes()
}

// readJSONItem flattens one JSON object into the same column → value map a CSV row gives.
func readJSONItem(item json.RawMessage) (map[string]string, []FieldError) {
	fields := map[string]string{}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(item, &obj); err != nil || obj == nil {
		return fields, []FieldError{{"row", "Each question must be a JSON object."}}
	}
	var errs []FieldError
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := obj[key]
		if key == "options" {
			errs = append(errs, readJSONOptions(value, fields)...)
			continue
		}
		column, ok := jsonKeys[key]
		if !ok {
			errs = append(errs, FieldError{key, "This field is not part of the format."})
			continue
		}
		text, ok := scalarText(value)
		if !ok {
			errs = append(errs, FieldError{key, "This must be text or a number."})
			continue
		}
		fields[column] = strings.TrimSpace(text)
	}
	return fields, errs
}

func readJSONOptions(value json.RawMessage, fields map[string]string) []FieldError {
	var options []struct {
		Label *string `json:"label"`
		Body  *string `json:"body"`
	}
	if err := json.Unmarshal(value, &options); err != nil {
		return []FieldError{{"options", `Options must be a list like [{"label": "A", "body": "..."}].`}}
	}
	var errs []FieldError
	for _, o := range options {
		if o.Label == nil || o.Body == nil {
			errs = append(errs, FieldError{"options", "Every option needs a label and a body."})
			continue
		}
		label := strings.ToUpper(strings.TrimSpace(*o.Label))
		if !isOptionLabel(label) {
			errs = append(errs, FieldError{"options", fmt.Sprintf("%q is not an option label. Use A, B, C, D or E.", *o.Label)})
			continue
		}
		if _, dup := fields[optionColumn(label)]; dup {
			errs = append(errs, FieldError{"options", fmt.Sprintf("Option %s appears twice.", label)})
			continue
		}
		fields[optionColumn(label)] = strings.TrimSpace(*o.Body)
	}
	return errs
}

// scalarText reads a JSON string or number as text. null counts as empty.
func scalarText(value json.RawMessage) (string, bool) {
	var s string
	if err := json.Unmarshal(value, &s); err == nil {
		return s, true
	}
	var n json.Number
	if err := json.Unmarshal(value, &n); err == nil {
		return n.String(), true
	}
	return "", string(bytes.TrimSpace(value)) == "null"
}

func isOptionLabel(s string) bool {
	for _, l := range optionLabels {
		if s == l {
			return true
		}
	}
	return false
}

// build checks one row's values and turns them into a question. name spells a column the way
// the file's own format does, so an error points at something the author can find.
func build(number int, raw json.RawMessage, f map[string]string, errs []FieldError, name func(string) string) ImportRow {
	bad := func(column, message string) { errs = append(errs, FieldError{name(column), message}) }
	required := func(column, what string) string {
		v := f[column]
		if v == "" {
			bad(column, what+" is required.")
		}
		return v
	}

	q := ImportQuestion{Difficulty: 2}

	q.Subject = strings.ToLower(required("subject", "The subject"))
	if q.Subject != "" && !slugRe.MatchString(q.Subject) {
		bad("subject", "Use the subject's short name, such as mathematics or english-language.")
	}
	q.Topic = strings.ToLower(required("topic", "The topic"))
	if q.Topic != "" && !slugRe.MatchString(q.Topic) {
		bad("topic", "Use the topic's short name, such as algebra.")
	}
	q.Exam = strings.ToLower(f["exam"])
	if q.Exam != "" && !examCodeRe.MatchString(q.Exam) {
		bad("exam", "Use the exam's code, such as utme or wassce.")
	}
	if v := f["year"]; v != "" {
		year, err := strconv.Atoi(v)
		if err != nil || year < 1970 || year > 2100 {
			bad("year", "Enter the year as four digits, such as 2019.")
		} else {
			q.Year = &year
		}
	}

	q.Stem = required("stem", "The question")
	if utf8.RuneCountInString(q.Stem) > maxStemRunes {
		bad("stem", fmt.Sprintf("The question is longer than %d characters.", maxStemRunes))
	}

	present := map[string]bool{}
	gap := ""
	for _, label := range optionLabels {
		body := f[optionColumn(label)]
		if body == "" {
			if gap == "" {
				gap = label
			}
			if label == "A" || label == "B" {
				bad(optionColumn(label), "Option "+label+" is required.")
			}
			continue
		}
		if gap != "" && gap != "A" && gap != "B" {
			bad(optionColumn(label), fmt.Sprintf("Option %s is filled in but option %s is empty. Fill the options in order.", label, gap))
		}
		if utf8.RuneCountInString(body) > maxOptionRunes {
			bad(optionColumn(label), fmt.Sprintf("Option %s is longer than %d characters.", label, maxOptionRunes))
		}
		for _, earlier := range q.Options {
			if earlier.Body == body {
				bad(optionColumn(label), fmt.Sprintf("Options %s and %s are the same.", earlier.Label, label))
			}
		}
		present[label] = true
		q.Options = append(q.Options, ImportOption{Label: label, Body: body})
	}
	if q.Options == nil {
		q.Options = []ImportOption{}
	}

	q.Answer = strings.ToUpper(required("answer", "The answer"))
	switch {
	case q.Answer == "":
	case !isOptionLabel(q.Answer):
		bad("answer", "The answer must be one letter: A, B, C, D or E.")
	case !present[q.Answer]:
		bad("answer", fmt.Sprintf("The answer is %s but option %s is empty.", q.Answer, q.Answer))
	}

	q.Explanation = required("explanation", "The explanation")
	if utf8.RuneCountInString(q.Explanation) > maxStemRunes {
		bad("explanation", fmt.Sprintf("The explanation is longer than %d characters.", maxStemRunes))
	}
	if v := f["difficulty"]; v != "" {
		d, err := strconv.Atoi(v)
		if err != nil || d < 1 || d > 3 {
			bad("difficulty", "Difficulty is 1 (easy), 2 (medium) or 3 (hard).")
		} else {
			q.Difficulty = d
		}
	}
	q.Source = required("source", "The source")
	if utf8.RuneCountInString(q.Source) > maxNoteRunes {
		bad("source", fmt.Sprintf("The source is longer than %d characters.", maxNoteRunes))
	}
	q.Licence = required("licence", "The licence")
	if utf8.RuneCountInString(q.Licence) > maxNoteRunes {
		bad("licence", fmt.Sprintf("The licence is longer than %d characters.", maxNoteRunes))
	}

	q.Lang = f["lang"]
	if q.Lang != "" && !langRe.MatchString(q.Lang) {
		bad("lang", "Use a language code such as en, yo, ig, ha, fr or ar.")
	}
	q.Dir = strings.ToLower(f["dir"])
	if q.Dir != "" && q.Dir != "ltr" && q.Dir != "rtl" {
		bad("dir", "Direction is ltr or rtl.")
	}

	q.Passage = f["passage"]
	q.PassageTitle = f["passage_title"]
	if q.PassageTitle != "" && q.Passage == "" {
		bad("passage_title", "There is a passage title but no passage.")
	}
	if utf8.RuneCountInString(q.Passage) > 5*maxStemRunes {
		bad("passage", fmt.Sprintf("The passage is longer than %d characters.", 5*maxStemRunes))
	}

	if errs == nil {
		errs = []FieldError{}
	}
	return ImportRow{Number: number, Raw: raw, Question: q, Errors: errs}
}

// Excerpt shortens text for a list: white space is collapsed and the cut falls between
// characters, never inside one.
func Excerpt(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:limit])) + "…"
}
