// Command seed loads the catalogue and the original sample questions. It is safe to re-run.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/teamthy/edumart/api/internal/config"
	"github.com/teamthy/edumart/api/internal/platform"
	"github.com/teamthy/edumart/api/internal/seed"
	"github.com/teamthy/edumart/api/internal/store"
	seeddata "github.com/teamthy/edumart/api/seed"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	log := platform.NewLogger(cfg, "seed")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	st, err := store.Open(ctx, cfg.WorkerDatabaseURL, 2)
	if err != nil {
		return err
	}
	defer st.Close()

	// Students of the live app get real questions only, unless the owner says otherwise.
	load := seed.RunCatalogue
	if cfg.SeedSamples {
		load = seed.Run
	}
	res, err := load(ctx, st, seeddata.FS)
	if err != nil {
		return err
	}
	log.Info("seed complete", "exams", res.Exams, "subjects", res.Subjects,
		"exam_subjects", res.ExamSubjects, "topics", res.Topics, "sample_questions", res.Questions)
	return nil
}
