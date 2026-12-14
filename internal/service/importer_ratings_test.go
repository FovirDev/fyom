package service

import (
	"encoding/json"
	"testing"

	"github.com/fyom/fyom/internal/model"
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

	// Primary rating remains the first positive value (unchanged behavior).
	assert.Equal(t, 7.1, item.Rating)

	var decoded []map[string]any
	require.NoError(t, json.Unmarshal([]byte(item.Ratings), &decoded))
	require.Len(t, decoded, 2)
	assert.Equal(t, "tmdb", decoded[1]["name"])
	assert.Equal(t, 8.2, decoded[1]["value"])
}
