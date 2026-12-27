package events

import (
	"fmt"
	"time"

	"github.com/SSinghNet/music-ssingh-migration/internal/legacy"
	"github.com/SSinghNet/music-ssingh-migration/internal/markdown"
)

type Album struct {
	LegacyID    int64     `json:"legacy_id"`
	Name        string    `json:"name"`
	Artists     []string  `json:"artists"`
	ReleaseDate *string   `json:"release_date"`
	Score       *int64    `json:"score"`
	Review      *string   `json:"review"`
	Tags        []string  `json:"tags"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func NewAlbum(row legacy.Album) (Album, error) {
	if row.CreatedAt.IsZero() || row.UpdatedAt.IsZero() {
		return Album{}, fmt.Errorf("album %d: createdAt or updatedAt is a zero date", row.ID)
	}
	a := Album{
		LegacyID:  row.ID,
		Name:      row.Name,
		Artists:   append([]string{}, row.Artists...),
		Tags:      append([]string{}, row.Tags...),
		CreatedAt: row.CreatedAt.UTC(),
		UpdatedAt: row.UpdatedAt.UTC(),
	}
	if row.ReleaseDate.Valid && !row.ReleaseDate.Time.IsZero() {
		date := row.ReleaseDate.Time.Format(time.DateOnly)
		a.ReleaseDate = &date
	}
	if score := row.Score.Int64; row.Score.Valid && score != 0 {
		if score < 0 || score > 100 {
			return Album{}, fmt.Errorf("album %d: score %d is not between 0 and 100", row.ID, score)
		}
		a.Score = &score
	}
	if row.ReviewHTML.Valid {
		review, err := markdown.FromHTML(row.ReviewHTML.String)
		if err != nil {
			return Album{}, fmt.Errorf("album %d: the review could not be converted to Markdown", row.ID)
		}
		if review != "" {
			a.Review = &review
		}
	}
	return a, nil
}
