# Importing questions

Editors and admins can add many questions at once by uploading a file in the admin panel
(Questions → Import). Nothing reaches students straight from a file: an import creates
**drafts**, and every draft goes through review like a question written by hand.

Start from [`questions-template.csv`](questions-template.csv). It opens in Excel, Google
Sheets and LibreOffice.

## How an import works

1. **Upload.** The file is checked. Nothing is added to the question bank yet.
2. **Preview.** Every row is shown as *valid*, *error* (with what is wrong and in which
   column) or *duplicate* (with the question it repeats). A problem in one row never rejects
   the other rows.
3. **Commit.** The valid rows become draft questions, written by you. Rows with errors are
   left out. Duplicates are left out unless you choose to include them.
4. **Review.** Send the drafts for review. A reviewer publishes them.

Committing twice does nothing the second time. A batch you do not want can be discarded
until it is committed. Only the person who uploaded a batch, or an admin, can commit or
discard it.

## Limits

- At most **2000 questions** and **2 MB** per file. Split larger files.
- The file must be saved as **UTF-8** (in Excel: *Save as → CSV UTF-8*). A file in another
  encoding is refused, so letters with tone marks and Arabic text are never silently damaged.
- Objective (multiple choice) questions only, with two to five options.
- No images yet. Write formulas in LaTeX (see below).

## Columns

The first row names the columns. They may be in any order, and capital letters do not
matter. A column the importer does not know is refused by name, so a typing mistake in a
header cannot quietly drop a column.

| Column | Required | What goes in it |
|---|---|---|
| `subject` | yes | The subject's short name as in the app's address bar: `mathematics`, `english-language`, `yoruba`, `arabic`, … |
| `topic` | yes | The topic's short name within that subject: `algebraic-processes`, `comprehension`, `tone`, … |
| `exam` | no | `utme` or `wassce` if the question belongs to one exam only. Leave empty for a question that suits every exam the subject is in. |
| `year` | no | The year of the paper, for a past question: 1970 to 2100. |
| `stem` | yes | The question itself. |
| `option_a`, `option_b` | yes | The first two choices. |
| `option_c`, `option_d`, `option_e` | no | More choices. Do not leave a gap: there can be no `option_d` without `option_c`. |
| `answer` | yes | The letter of the correct choice: `A` to `E`. It must point at a choice that is filled in. |
| `explanation` | yes | Why the answer is right. Students see it after they answer. |
| `difficulty` | no | `1` easy, `2` medium, `3` hard. Empty means `2`. |
| `source` | yes | Where the question comes from: "JAMB UTME 2019", "Written by …". |
| `licence` | yes | The right we have to use it: "Original work", "Used with permission of …". |
| `lang` | no | The language of the text, as a code: `en`, `yo`, `ig`, `ha`, `ar`, `fr`. Empty means the subject's own language. |
| `dir` | no | `ltr` or `rtl`. Empty means the subject's own direction (Arabic is `rtl`). |
| `passage_title` | no | The title of a reading passage. Needs `passage`. |
| `passage` | no | The text of a passage the question is about. Rows with the same passage text in the same subject share one passage. |

The short names of subjects and topics are the ones in the web address of a subject page,
for example `/exams/utme/subjects/mathematics`. An unknown subject, topic or exam is a row
error that names it.

## Rules for the text

- **Text is stored exactly as you typed it.** Tone marks (`ẹ̀`, `ọ́`), Igbo and Hausa letters
  (`ị`, `ƙ`, `ɗ`) and Arabic with its vowel marks are not changed in any way. Only spaces at
  the two ends of a cell are removed.
- **A cell may hold several lines** (Alt+Enter in Excel). Spreadsheets save such a cell in
  quotation marks; that is expected.
- **Formulas** are written in LaTeX between dollar signs: `$x^2$` inside a sentence,
  `$$\frac{a}{b}$$` on a line of its own. Type the backslashes as they are.
- A cell that contains a comma, a quotation mark or a line break must be in quotation marks,
  with every quotation mark inside it doubled. Spreadsheets do this for you; it only matters
  if you edit the file as plain text.
- Files separated by semicolons or tabs (some spreadsheet settings save these) are accepted.

## Duplicates

A row is marked **duplicate** when its question text matches

- an earlier row in the same file, in the same subject, or
- a question already in the bank, in the same subject (in any status, retired included),

either exactly or closely (at least 60% similar). Capital letters, punctuation and spacing
are ignored for the comparison. Within one file only exact repeats are caught; close ones
are caught against the bank. The preview shows what each duplicate matches so you can
decide: leave them out (the default) or commit with "include duplicates".

## Example

The template holds four rows: a mathematics question with LaTeX, a Yoruba question, and two
English comprehension questions that share one passage.

```csv
subject,topic,exam,year,stem,option_a,option_b,option_c,option_d,option_e,answer,explanation,difficulty,source,licence,lang,dir,passage_title,passage
mathematics,algebraic-processes,utme,2019,"Solve for $x$: $$\frac{x}{2} + \frac{3}{4} = 4$$",$\frac{13}{2}$,$\frac{5}{2}$,$\frac{19}{4}$,$13$,,A,"Subtract $\frac{3}{4}$ from both sides: $\frac{x}{2} = \frac{13}{4}$, so $x = \frac{13}{2}$.",2,Written by the Edumart content team,Original work,,,,
yoruba,tone,,,"Àmì ohùn wo ni ó wà lórí fáwẹ̀lì «á»?",Àmì ohùn òkè,Àmì ohùn ìsàlẹ̀,Àmì ohùn àárín,Kò sí àmì kankan,,A,"Àmì tí ó wà lórí «á» ni àmì ohùn òkè (mí).",1,Written by the Edumart content team,Original work,,,,
```

The Yoruba row leaves `lang` and `dir` empty, so it takes Yoruba's own (`yo`, `ltr`).

## JSON instead of CSV

The same questions can be uploaded as a JSON array. The names are the same, except that the
choices are a list and the two passage fields are `passageTitle` and `passage`:

```json
[
  {
    "subject": "mathematics",
    "topic": "algebraic-processes",
    "exam": "utme",
    "year": 2019,
    "stem": "Solve for $x$: $$\\frac{x}{2} + \\frac{3}{4} = 4$$",
    "options": [
      { "label": "A", "body": "$\\frac{13}{2}$" },
      { "label": "B", "body": "$\\frac{5}{2}$" }
    ],
    "answer": "A",
    "explanation": "Subtract $\\frac{3}{4}$ from both sides.",
    "difficulty": 2,
    "source": "Written by the Edumart content team",
    "licence": "Original work"
  }
]
```

In JSON a backslash is written twice. Row numbers in the preview count the items from 1; in
a CSV file they are the spreadsheet's own row numbers, so the first question is row 2.
