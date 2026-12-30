package store_test

import (
	"context"
	"strings"
	"testing"

	"github.com/teamthy/edumart/api/internal/jobs"
	"github.com/teamthy/edumart/api/internal/seed"
	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/testutil"
	seeddata "github.com/teamthy/edumart/api/seed"
)

// One database, exercised in order: the schema goes up, comes all the way down, and goes up
// again; then the seed is loaded twice.
func TestMigrationsAndSeed(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, testutil.Postgres(t), 4)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	applied, err := st.Migrate(ctx)
	if err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	if applied == 0 {
		t.Fatal("no migrations were applied to an empty database")
	}
	current, latest, err := st.SchemaStatus(ctx)
	if err != nil || current != latest || latest == 0 {
		t.Fatalf("schema status after up: current=%d latest=%d err=%v", current, latest, err)
	}

	t.Run("every down migration works", func(t *testing.T) {
		if err := st.MigrateDownTo(ctx, 0); err != nil {
			t.Fatalf("migrate down: %v", err)
		}
		var n int
		if err := st.Pool().QueryRow(ctx, `SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'goose_db_version'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("%d tables left behind after rolling everything back", n)
		}
		if again, err := st.Migrate(ctx); err != nil || again != applied {
			t.Fatalf("migrate up again: applied=%d want=%d err=%v", again, applied, err)
		}
	})

	t.Run("migrating twice is a no-op", func(t *testing.T) {
		if n, err := st.Migrate(ctx); err != nil || n != 0 {
			t.Fatalf("second migrate applied %d, err=%v", n, err)
		}
	})

	t.Run("row level security covers every table", func(t *testing.T) {
		if err := jobs.MigrateQueue(ctx, st.Pool()); err != nil {
			t.Fatal(err)
		}
		// Our own tables must already be covered by their migrations...
		open, err := st.TablesWithoutRLS(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range open {
			if name != "goose_db_version" && !strings.HasPrefix(name, "river") {
				t.Errorf("table %q was created by a migration without row level security", name)
			}
		}
		// ...and the sweep must cover the tables other tools created.
		if _, err := st.EnableRLSEverywhere(ctx); err != nil {
			t.Fatal(err)
		}
		if open, err = st.TablesWithoutRLS(ctx); err != nil || len(open) != 0 {
			t.Fatalf("tables still without row level security: %v (err=%v)", open, err)
		}
	})

	t.Run("the live app's seed has subjects and topics but no questions", func(t *testing.T) {
		res, err := seed.RunCatalogue(ctx, st, seeddata.FS)
		if err != nil {
			t.Fatal(err)
		}
		var questions int
		if err := st.Pool().QueryRow(ctx, `SELECT count(*) FROM questions`).Scan(&questions); err != nil {
			t.Fatal(err)
		}
		if res.Topics < 100 || res.Subjects < 70 || res.Questions != 0 || questions != 0 {
			t.Fatalf("loaded %+v, %d questions in the database", res, questions)
		}
	})

	t.Run("seed loads and is repeatable", func(t *testing.T) {
		first, err := seed.Run(ctx, st, seeddata.FS)
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
		if first.Exams != 2 || first.Subjects < 70 {
			t.Fatalf("unexpected seed result: %+v", first)
		}
		if first.Questions != first.Subjects*10 {
			t.Fatalf("want 10 sample questions for each of %d subjects, loaded %d", first.Subjects, first.Questions)
		}
		second, err := seed.Run(ctx, st, seeddata.FS)
		if err != nil {
			t.Fatalf("seed again: %v", err)
		}
		if second != first {
			t.Fatalf("second run differs: %+v vs %+v", second, first)
		}
		checks := map[string]string{
			"questions":                   `SELECT count(*) FROM questions`,
			"questions marked as samples": `SELECT count(*) FROM questions WHERE is_sample AND source <> '' AND licence <> ''`,
			"questions with one correct":  `SELECT count(*) FROM (SELECT question_id FROM options GROUP BY 1 HAVING count(*) FILTER (WHERE is_correct) = 1 AND count(*) = 4) x`,
			"published questions":         `SELECT count(*) FROM questions WHERE status = 'published' AND topic_id IS NOT NULL AND explanation <> ''`,
		}
		for name, q := range checks {
			var n int
			if err := st.Pool().QueryRow(ctx, q).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n != first.Questions {
				t.Errorf("%s: %d, want %d", name, n, first.Questions)
			}
		}
		var subjectsShort int
		if err := st.Pool().QueryRow(ctx, `
			SELECT count(*) FROM subjects s
			WHERE (SELECT count(*) FROM questions q WHERE q.subject_id = s.id) <> 10`).Scan(&subjectsShort); err != nil {
			t.Fatal(err)
		}
		if subjectsShort != 0 {
			t.Errorf("%d subjects do not have exactly 10 sample questions", subjectsShort)
		}
	})

	t.Run("a question cannot be saved without a source and a licence", func(t *testing.T) {
		for _, tc := range []struct{ source, licence string }{{"", "ok"}, {"ok", ""}, {"  ", "ok"}} {
			_, err := st.Pool().Exec(ctx, `
				INSERT INTO questions (subject_id, stem, source, licence)
				SELECT id, 'A stem long enough', $1, $2 FROM subjects LIMIT 1`, tc.source, tc.licence)
			if err == nil {
				t.Errorf("insert with source=%q licence=%q was accepted", tc.source, tc.licence)
			}
		}
	})

	t.Run("a question cannot be published without an explanation", func(t *testing.T) {
		_, err := st.Pool().Exec(ctx, `
			INSERT INTO questions (subject_id, topic_id, stem, source, licence, status, published_at)
			SELECT subject_id, id, 'A stem long enough', 's', 'l', 'published', now() FROM topics LIMIT 1`)
		if err == nil {
			t.Error("a published question with no explanation was accepted")
		}
	})
}
