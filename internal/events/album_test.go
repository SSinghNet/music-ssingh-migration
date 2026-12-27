package events

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/SSinghNet/music-ssingh-migration/internal/legacy"
)

var stamp = time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)

func row() legacy.Album {
	return legacy.Album{ID: 1, Name: "A", CreatedAt: stamp, UpdatedAt: stamp}
}

func text(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }
func number(n int64) sql.NullInt64 { return sql.NullInt64{Int64: n, Valid: true} }

func TestNewAlbumFields(t *testing.T) {
	tests := []struct {
		name string
		edit func(*legacy.Album)
		want string
	}{
		{"no score", func(*legacy.Album) {}, `"score":null`},
		{"score 0", func(a *legacy.Album) { a.Score = number(0) }, `"score":null`},
		{"score 1", func(a *legacy.Album) { a.Score = number(1) }, `"score":1`},
		{"score 100", func(a *legacy.Album) { a.Score = number(100) }, `"score":100`},
		{"no review", func(*legacy.Album) {}, `"review":null`},
		{"blank review", func(a *legacy.Album) { a.ReviewHTML = text("<p> </p>") }, `"review":null`},
		{"review", func(a *legacy.Album) { a.ReviewHTML = text("<i>a</i>") }, `"review":"*a*"`},
		{"no release date", func(*legacy.Album) {}, `"release_date":null`},
		{"zero release date", func(a *legacy.Album) { a.ReleaseDate = sql.NullTime{Valid: true} }, `"release_date":null`},
		{"release date", func(a *legacy.Album) { a.ReleaseDate = sql.NullTime{Time: stamp, Valid: true} }, `"release_date":"2024-01-02"`},
		{"no artists", func(*legacy.Album) {}, `"artists":[]`},
		{"no tags", func(*legacy.Album) {}, `"tags":[]`},
		{"times in UTC", func(a *legacy.Album) { a.CreatedAt = stamp.In(time.FixedZone("", -5*3600)) }, `"created_at":"2024-01-02T03:04:05Z"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := row()
			tt.edit(&r)
			a, err := NewAlbum(r)
			if err != nil {
				t.Fatal(err)
			}
			got, err := json.Marshal(a)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(got), tt.want) {
				t.Errorf("got %s, want it to contain %s", got, tt.want)
			}
		})
	}
}

func TestNewAlbumRejectsBadRows(t *testing.T) {
	for name, edit := range map[string]func(*legacy.Album){
		"negative score": func(a *legacy.Album) { a.Score = number(-1) },
		"score over 100": func(a *legacy.Album) { a.Score = number(101) },
		"zero createdAt": func(a *legacy.Album) { a.CreatedAt = time.Time{} },
		"zero updatedAt": func(a *legacy.Album) { a.UpdatedAt = time.Time{} },
	} {
		t.Run(name, func(t *testing.T) {
			r := row()
			edit(&r)
			if _, err := NewAlbum(r); err == nil || !strings.Contains(err.Error(), "album 1") {
				t.Errorf("got error %v", err)
			}
		})
	}
}
