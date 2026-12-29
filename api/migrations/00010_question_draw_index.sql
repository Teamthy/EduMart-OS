-- +goose Up
-- Drawing questions looks at every published question of a subject. With these columns in the
-- index it need not open the questions themselves, whose text makes them hundreds of times larger.
CREATE INDEX questions_pick_idx ON questions (subject_id) INCLUDE (id, topic_id, exam_id, year)
  WHERE status = 'published' AND type = 'objective';

-- +goose Down
DROP INDEX questions_pick_idx;
