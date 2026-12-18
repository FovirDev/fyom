package service

import (
	"encoding/json"
	"testing"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRatingsToJSON(t *testing.T) {
	got := ratingsToJSON([]model.NFORatingValue{
		{Name: "imdb", Max: 10, Value: 7.1, Votes: 111025, Default: "true"},
		{Name: "", Value: 9},
		{Name: "tmdb", Value: 0},
		{Name: "trakt", Value: 65},
	})

	var decoded []map[string]any
	require.NoError(t, json.Unmarshal([]byte(got), &decoded))
	require.Len(t, decoded, 2)
	assert.Equal(t, "imdb", decoded[0]["name"])
	assert.Equal(t, 111025.0, decoded[0]["votes"])
	assert.Equal(t, true, decoded[0]["default"])
	assert.Equal(t, "trakt", decoded[1]["name"])
	_, hasDefault := decoded[1]["default"]
	assert.False(t, hasDefault)

	assert.Equal(t, "", ratingsToJSON(nil))
}

func TestApplyMovieNFOFieldsStoresAllRatings(t *testing.T) {
	item := &model.MediaItem{}
	nfo := &model.NFOMovie{
		Title: "Example",
		Ratings: model.NFORatings{Rating: []model.NFORatingValue{
			{Name: "imdb", Max: 10, Value: 7.1, Votes: 111025, Default: "true"},
			{Name: "tmdb", Max: 10, Value: 8.2},
		}},
	}
	applyMovieNFOFields(item, nfo)

	// Primary rating is the default-marked entry (imdb, 7.1).
	assert.Equal(t, 7.1, item.Rating)

	var decoded []map[string]any
	require.NoError(t, json.Unmarshal([]byte(item.Ratings), &decoded))
	require.Len(t, decoded, 2)
	assert.Equal(t, "tmdb", decoded[1]["name"])
	assert.Equal(t, 8.2, decoded[1]["value"])
}

func TestPrimaryRatingValue(t *testing.T) {
	cases := []struct {
		name    string
		ratings []model.NFORatingValue
		want    float64
	}{
		{"nil", nil, 0},
		{"all zero", []model.NFORatingValue{{Name: "a", Value: 0}, {Name: "b", Value: -1}}, 0},
		{"first positive without default", []model.NFORatingValue{
			{Name: "imdb", Max: 10, Value: 7.1},
			{Name: "tmdb", Max: 10, Value: 8.2},
		}, 7.1},
		{"later default wins", []model.NFORatingValue{
			{Name: "tmdb", Max: 10, Value: 8.2},
			{Name: "imdb", Max: 10, Value: 7.1, Default: "true"},
		}, 7.1},
		{"zero-value default skipped", []model.NFORatingValue{
			{Name: "imdb", Max: 10, Value: 0, Default: "true"},
			{Name: "tmdb", Max: 10, Value: 8.2},
		}, 8.2},
		{"first of multiple defaults wins", []model.NFORatingValue{
			{Name: "a", Max: 10, Value: 6, Default: "true"},
			{Name: "b", Max: 10, Value: 9, Default: "true"},
		}, 6},
		{"normalize 5-scale", []model.NFORatingValue{{Name: "user", Max: 5, Value: 4}}, 8},
		{"normalize 100-scale", []model.NFORatingValue{{Name: "trakt", Max: 100, Value: 65}}, 6.5},
		{"unset max is as-is", []model.NFORatingValue{{Name: "x", Value: 8}}, 8},
		{"clamp above 10 (raw)", []model.NFORatingValue{{Name: "x", Max: 10, Value: 11}}, 10},
		{"clamp above 10 (normalized)", []model.NFORatingValue{{Name: "x", Max: 100, Value: 120}}, 10},
		{"default is normalized too", []model.NFORatingValue{
			{Name: "tmdb", Max: 10, Value: 9},
			{Name: "user", Max: 5, Value: 3.5, Default: "true"},
		}, 7},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, primaryRatingValue(tc.ratings))
		})
	}
}
