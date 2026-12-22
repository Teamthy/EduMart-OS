package content

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

const header = "subject,topic,exam,year,stem,option_a,option_b,option_c,option_d,option_e,answer,explanation,difficulty,source,licence,lang,dir,passage_title,passage\n"

func fieldsOf(errs []FieldError) string {
	names := make([]string, 0, len(errs))
	for _, e := range errs {
		names = append(names, e.Field)
	}
	return strings.Join(names, ",")
}

func mustParseCSV(t *testing.T, text string) []ImportRow {
	t.Helper()
	rows, err := ParseCSV(text)
	if err != nil {
		t.Fatalf("ParseCSV: %v", err)
	}
	return rows
}

func TestParseCSVReadsACompleteRow(t *testing.T) {
	rows := mustParseCSV(t, header+
		`mathematics,algebra,utme,2019,"Solve $x^2 - 5x + 6 = 0$.","$x = 2$ or $x = 3$","$x = -2$ or $x = -3$",$x = 1$ or $x = 6$,$x = 6$,,a,"Factorise: $(x-2)(x-3)=0$.",3,Edumart original,Written for Edumart,en,ltr,,`+"\n")
	if len(rows) != 1 {
		t.Fatalf("got %d rows", len(rows))
	}
	r := rows[0]
	if len(r.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", r.Errors)
	}
	q := r.Question
	if r.Number != 2 || q.Subject != "mathematics" || q.Topic != "algebra" || q.Exam != "utme" || q.Year == nil || *q.Year != 2019 {
		t.Fatalf("row: %+v", r)
	}
	if q.Stem != "Solve $x^2 - 5x + 6 = 0$." || q.Answer != "A" || q.Difficulty != 3 || len(q.Options) != 4 {
		t.Fatalf("question: %+v", q)
	}
	if q.Options[0] != (ImportOption{"A", "$x = 2$ or $x = 3$"}) || q.Options[3] != (ImportOption{"D", "$x = 6$"}) {
		t.Fatalf("options: %+v", q.Options)
	}
	if !strings.Contains(string(r.Raw), `"option_a":"$x = 2$ or $x = 3$"`) {
		t.Fatalf("raw row was not kept: %s", r.Raw)
	}
}

func TestParseCSVDefaultsAndOptionalColumns(t *testing.T) {
	// Only the required columns, in another order and another case.
	rows := mustParseCSV(t, "Stem,SUBJECT,Topic,Option_B,Option_A,Answer,Explanation,Source,Licence\n"+
		"What is 2 + 2?,Mathematics,Number-Bases,5,4,b,Because.,S,L\n")
	q := rows[0].Question
	if len(rows[0].Errors) != 0 {
		t.Fatalf("errors: %+v", rows[0].Errors)
	}
	if q.Subject != "mathematics" || q.Topic != "number-bases" || q.Difficulty != 2 || q.Lang != "" || q.Dir != "" || q.Year != nil || q.Exam != "" {
		t.Fatalf("defaults: %+v", q)
	}
	if q.Answer != "B" || q.Options[0].Body != "4" || q.Options[1].Body != "5" {
		t.Fatalf("columns were not matched by name: %+v", q)
	}
}

func TestParseCSVAcceptsWhatSpreadsheetsProduce(t *testing.T) {
	row := `mathematics,algebra,,,"Read this:
line two, with a comma and a ""quote""",1,2,,,,A,Because.,,S,L,,,,`
	tests := []struct {
		name string
		text string
	}{
		{"byte order mark", "\uFEFF" + header + row + "\n"},
		{"windows line endings", strings.ReplaceAll(header+row+"\n", "\n", "\r\n")},
		{"no final newline", header + row},
		{"trailing empty rows", header + row + "\n,,,,,,,,,,,,,,,,,,\n\n"},
		{"semicolons", strings.ReplaceAll(header, ",", ";") +
			"mathematics;algebra;;;\"Read this:\nline two, with a comma and a \"\"quote\"\"\";1;2;;;;A;Because.;;S;L;;;;\n"},
	}
	want := "Read this:\nline two, with a comma and a \"quote\""
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := mustParseCSV(t, tt.text)
			if len(rows) != 1 || len(rows[0].Errors) != 0 {
				t.Fatalf("rows: %+v", rows)
			}
			if got := rows[0].Question.Stem; got != want {
				t.Fatalf("stem = %q, want %q", got, want)
			}
		})
	}
}

func TestParseCSVKeepsTextExactly(t *testing.T) {
	// Yoruba with precomposed and with combining marks, Igbo, Hausa hooked letters, Arabic with
	// vowel marks, and French. None of it may be re-composed, lower-cased or reordered.
	texts := []string{
		"Kí ni orúkọ ọmọ náà? Ẹ̀kọ́ dára",
		"Ki\u0301 ni oru\u0301ko\u0323 o\u0323mo\u0323 na\u0300a\u0300?",
		"Gịnị bụ aha gị? Ọ dị mma, ṅụọ mmiri",
		"Ɗan Adam yana da ƙafa biyu; ʼyaʼya da ɓera",
		"مَا هُوَ جَمْعُ كَلِمَةِ «كِتَاب»؟",
		"Où est l’école française ? Ça dépend…",
	}
	for _, text := range texts {
		csv := header + fmt.Sprintf("yoruba,grammar,,,\"%s\",\"%s\",b,,,,A,\"%s\",,S,L,yo,ltr,,\n", text, text, text)
		rows := mustParseCSV(t, csv)
		q := rows[0].Question
		if len(rows[0].Errors) != 0 {
			t.Fatalf("%q: errors %+v", text, rows[0].Errors)
		}
		if q.Stem != text || q.Options[0].Body != text || q.Explanation != text {
			t.Fatalf("text changed:\n got %x\nwant %x", q.Stem, text)
		}
	}

	rows := mustParseCSV(t, header+"arabic,grammar,,,\"مَا هُوَ؟\",كِتَاب,قَلَم,,,,B,شرح,,S,L,ar,RTL,,\n")
	if q := rows[0].Question; q.Dir != "rtl" || q.Lang != "ar" || q.Options[1].Body != "قَلَم" {
		t.Fatalf("arabic row: %+v %+v", q, rows[0].Errors)
	}
}

func TestParseCSVRowErrors(t *testing.T) {
	base := map[string]string{
		"subject": "mathematics", "topic": "algebra", "stem": "What is 2 + 2?", "option_a": "4", "option_b": "5",
		"answer": "A", "explanation": "Because.", "source": "S", "licence": "L",
	}
	tests := []struct {
		name   string
		change map[string]string
		want   string // the fields in error, in order
	}{
		{"complete", nil, ""},
		{"missing answer", map[string]string{"answer": ""}, "answer"},
		{"answer is not a letter", map[string]string{"answer": "4"}, "answer"},
		{"answer points at an empty option", map[string]string{"answer": "D"}, "answer"},
		{"missing subject and topic", map[string]string{"subject": "", "topic": ""}, "subject,topic"},
		{"subject is a name, not a slug", map[string]string{"subject": "Further Maths"}, "subject"},
		{"missing stem", map[string]string{"stem": "  "}, "stem"},
		{"only one option", map[string]string{"option_b": ""}, "option_b"},
		{"gap in the options", map[string]string{"option_d": "7"}, "option_d"},
		{"two options the same", map[string]string{"option_c": "4"}, "option_c"},
		{"bad year", map[string]string{"year": "19"}, "year"},
		{"year is not a number", map[string]string{"year": "last year"}, "year"},
		{"bad difficulty", map[string]string{"difficulty": "5"}, "difficulty"},
		{"missing explanation, source and licence", map[string]string{"explanation": "", "source": "", "licence": ""}, "explanation,source,licence"},
		{"bad language and direction", map[string]string{"lang": "yoruba language", "dir": "up"}, "lang,dir"},
		{"passage title without a passage", map[string]string{"passage_title": "The River"}, "passage_title"},
		{"bad exam code", map[string]string{"exam": "UTME 2019"}, "exam"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var cells []string
			for _, col := range csvColumns {
				v := base[col]
				if c, ok := tt.change[col]; ok {
					v = c
				}
				cells = append(cells, `"`+v+`"`)
			}
			rows := mustParseCSV(t, header+strings.Join(cells, ",")+"\n")
			if got := fieldsOf(rows[0].Errors); got != tt.want {
				t.Fatalf("fields in error = %q, want %q (%+v)", got, tt.want, rows[0].Errors)
			}
		})
	}

	t.Run("a row with too many values", func(t *testing.T) {
		rows := mustParseCSV(t, "subject,topic,stem,option_a,option_b,answer,explanation,source,licence\n"+
			"mathematics,algebra,What is 2 + 2?,4,5,A,Because.,S,L,extra\n")
		if got := fieldsOf(rows[0].Errors); got != "row" {
			t.Fatalf("fields in error = %q", got)
		}
	})

	t.Run("one bad row does not spoil the others", func(t *testing.T) {
		rows := mustParseCSV(t, "subject,topic,stem,option_a,option_b,answer,explanation,source,licence\n"+
			"mathematics,algebra,One?,4,5,A,Because.,S,L\n"+
			"mathematics,algebra,Two?,4,5,,Because.,S,L\n"+
			"mathematics,algebra,Three?,4,5,B,Because.,S,L\n")
		if len(rows) != 3 || len(rows[0].Errors) != 0 || len(rows[1].Errors) != 1 || len(rows[2].Errors) != 0 {
			t.Fatalf("rows: %+v", rows)
		}
		if rows[0].Number != 2 || rows[1].Number != 3 || rows[2].Number != 4 {
			t.Fatalf("row numbers: %d %d %d", rows[0].Number, rows[1].Number, rows[2].Number)
		}
	})
}

func TestParseCSVFileErrors(t *testing.T) {
	good := "mathematics,algebra,What?,4,5,A,Because.,S,L\n"
	required := "subject,topic,stem,option_a,option_b,answer,explanation,source,licence\n"
	tests := []struct {
		name string
		text string
		want string
	}{
		{"empty", "", "empty"},
		{"only a byte order mark", "\uFEFF", "empty"},
		{"header only", required, "no questions"},
		{"unknown columns are named", "subject,topic,stem,option_a,option_b,answer,explanation,source,licence,Marks,hint\n" + good, `"Marks", "hint"`},
		{"missing columns are named", "subject,topic,stem,option_a,option_b\n", "answer, explanation, source, licence"},
		{"repeated column", required[:len(required)-1] + ",stem\n", "repeats a column: stem"},
		{"unbalanced quotation mark", required + "mathematics,algebra,\"What?,4,5,A,Because.,S,L\n", "quotation marks"},
		{"not UTF-8", required + "mathematics,algebra,Caf\xe9?,4,5,A,Because.,S,L\n", "UTF-8"},
		{"too many rows", required + strings.Repeat(good, MaxImportRows+1), "more than 2000"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseCSV(tt.text)
			var fe *FileError
			if !errors.As(err, &fe) || !strings.Contains(fe.Message, tt.want) {
				t.Fatalf("error = %v, want a file error containing %q", err, tt.want)
			}
		})
	}

	t.Run("exactly the maximum is accepted", func(t *testing.T) {
		rows := mustParseCSV(t, required+strings.Repeat(good, MaxImportRows))
		if len(rows) != MaxImportRows {
			t.Fatalf("got %d rows", len(rows))
		}
	})
}

func TestParseJSON(t *testing.T) {
	rows, err := ParseJSON(`[
	  {"subject": "yoruba", "topic": "grammar", "exam": "wassce", "year": 2020, "stem": "Kí ni orúkọ ọmọ náà?",
	   "options": [{"label": "a", "body": "Adé"}, {"label": "B", "body": "Ọlá"}, {"label": "C", "body": "Bọ́lá"}],
	   "answer": "c", "explanation": "Nítorí pé…", "difficulty": "1", "source": "S", "licence": "L", "lang": "yo",
	   "passageTitle": "Ìtàn", "passage": "Ní ọjọ́ kan…"},
	  {"subject": "mathematics", "topic": "algebra", "stem": "What is 2 + 2?", "marks": 2,
	   "options": [{"label": "A", "body": "4"}, {"label": "F", "body": "5"}], "answer": "A",
	   "explanation": "Because.", "source": "S", "licence": "L"},
	  "not an object",
	  {"subject": "mathematics", "topic": "algebra", "stem": ["x"], "options": "A, B",
	   "answer": "A", "explanation": "Because.", "source": "S", "licence": "L", "year": null}
	]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("got %d rows", len(rows))
	}
	q := rows[0].Question
	if len(rows[0].Errors) != 0 || rows[0].Number != 1 {
		t.Fatalf("first row: %+v", rows[0])
	}
	if q.Subject != "yoruba" || q.Answer != "C" || q.Difficulty != 1 || *q.Year != 2020 || len(q.Options) != 3 ||
		q.Options[2] != (ImportOption{"C", "Bọ́lá"}) || q.PassageTitle != "Ìtàn" || q.Passage != "Ní ọjọ́ kan…" || q.Lang != "yo" {
		t.Fatalf("first question: %+v", q)
	}
	if got := fieldsOf(rows[1].Errors); got != "marks,options,options" {
		t.Fatalf("second row errors = %q (%+v)", got, rows[1].Errors)
	}
	if got := fieldsOf(rows[2].Errors); !strings.HasPrefix(got, "row,") {
		t.Fatalf("third row errors = %q", got)
	}
	if got := fieldsOf(rows[3].Errors); got != "options,stem,stem,options,options,answer" {
		t.Fatalf("fourth row errors = %q (%+v)", got, rows[3].Errors)
	}

	fileErrors := []struct{ name, text, want string }{
		{"not JSON", "subject,topic", "not a JSON array"},
		{"an object, not an array", `{"subject": "x"}`, "not a JSON array"},
		{"empty array", `[]`, "no questions"},
		{"text after the array", `[{}] []`, "after the end"},
		{"too many", "[" + strings.Repeat("{},", MaxImportRows) + "{}]", "more than 2000"},
	}
	for _, tt := range fileErrors {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseJSON(tt.text)
			var fe *FileError
			if !errors.As(err, &fe) || !strings.Contains(fe.Message, tt.want) {
				t.Fatalf("error = %v, want a file error containing %q", err, tt.want)
			}
		})
	}
}

func TestExcerpt(t *testing.T) {
	tests := []struct {
		in    string
		limit int
		want  string
	}{
		{"short", 10, "short"},
		{"  spaced\n\tout  text ", 20, "spaced out text"},
		{"Kí ni orúkọ ọmọ náà?", 6, "Kí ni…"},
		{"مَا هُوَ جَمْعُ", 3, "مَا…"},
	}
	for _, tt := range tests {
		if got := Excerpt(tt.in, tt.limit); got != tt.want {
			t.Errorf("Excerpt(%q, %d) = %q, want %q", tt.in, tt.limit, got, tt.want)
		}
	}
}
