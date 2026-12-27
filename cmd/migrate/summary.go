package main

import (
	"fmt"

	"github.com/SSinghNet/music-ssingh-migration/internal/events"
)

type summary struct {
	albums, scored, reviewOnly, noArtists, tags int
}

func summarize(albums []events.Album) summary {
	s := summary{albums: len(albums)}
	tags := map[string]bool{}
	for _, a := range albums {
		if a.Score != nil {
			s.scored++
		} else if a.Review != nil {
			s.reviewOnly++
		}
		if len(a.Artists) == 0 {
			s.noArtists++
		}
		for _, t := range a.Tags {
			tags[t] = true
		}
	}
	s.tags = len(tags)
	return s
}

func (s summary) String() string {
	return fmt.Sprintf("albums: %d\nwith a score: %d\nwith a review but no score: %d\nwithout artists: %d\ndistinct tags: %d\n",
		s.albums, s.scored, s.reviewOnly, s.noArtists, s.tags)
}
