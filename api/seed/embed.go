// Package seeddata embeds the catalogue and the original sample questions.
package seeddata

import "embed"

// FS holds the catalogue and one file of sample questions per subject.
//
//go:embed catalogue.json subjects/*.json media/*
var FS embed.FS
