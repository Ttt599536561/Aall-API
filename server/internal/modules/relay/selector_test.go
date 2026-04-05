package relay

import (
	"sync"
	"testing"

	"github.com/example/aall-api/server/internal/model"
	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

func makeChannel(id uint, name string, weight int) model.Channel {
	ch := model.Channel{
		Name:     name,
		Provider: "openai",
		BaseURL:  "https://api.openai.com",
		Weight:   weight,
		Status:   model.ChannelStatusHealthy,
	}
	ch.Model = gorm.Model{ID: id}
	return ch
}

// ---------------------------------------------------------------------------
// Single channel: direct return, no fallbacks
// ---------------------------------------------------------------------------

func TestChannelSelector_SingleChannel(t *testing.T) {
	s := NewChannelSelector()
	channels := []model.Channel{makeChannel(1, "ch1", 1)}

	selected, fallbacks := s.Select(channels)
	assert.Equal(t, uint(1), selected.ID)
	assert.Empty(t, fallbacks)
}

// ---------------------------------------------------------------------------
// Two channels equal weight: alternating selection
// ---------------------------------------------------------------------------

func TestChannelSelector_EqualWeight_Alternating(t *testing.T) {
	s := NewChannelSelector()
	channels := []model.Channel{
		makeChannel(1, "A", 1),
		makeChannel(2, "B", 1),
	}

	counts := map[uint]int{}
	for i := 0; i < 10; i++ {
		selected, _ := s.Select(channels)
		counts[selected.ID]++
	}

	// Equal weight → each should be selected ~5 times
	assert.Equal(t, 5, counts[1])
	assert.Equal(t, 5, counts[2])
}

// ---------------------------------------------------------------------------
// Two channels 3:1 weight: 4 calls → 3x A, 1x B
// ---------------------------------------------------------------------------

func TestChannelSelector_WeightedSelection_3to1(t *testing.T) {
	s := NewChannelSelector()
	channels := []model.Channel{
		makeChannel(1, "A", 3),
		makeChannel(2, "B", 1),
	}

	counts := map[uint]int{}
	for i := 0; i < 4; i++ {
		selected, _ := s.Select(channels)
		counts[selected.ID]++
	}

	assert.Equal(t, 3, counts[1], "A (weight 3) should be selected 3 times out of 4")
	assert.Equal(t, 1, counts[2], "B (weight 1) should be selected 1 time out of 4")
}

// ---------------------------------------------------------------------------
// Fallbacks contain unselected channels
// ---------------------------------------------------------------------------

func TestChannelSelector_FallbacksContainOthers(t *testing.T) {
	s := NewChannelSelector()
	channels := []model.Channel{
		makeChannel(1, "A", 1),
		makeChannel(2, "B", 1),
		makeChannel(3, "C", 1),
	}

	selected, fallbacks := s.Select(channels)
	assert.Len(t, fallbacks, 2)

	// Selected should not appear in fallbacks
	for _, fb := range fallbacks {
		assert.NotEqual(t, selected.ID, fb.ID)
	}
}

// ---------------------------------------------------------------------------
// Fingerprint change resets state
// ---------------------------------------------------------------------------

func TestChannelSelector_FingerprintChange_ResetsState(t *testing.T) {
	s := NewChannelSelector()

	channels1 := []model.Channel{
		makeChannel(1, "A", 3),
		makeChannel(2, "B", 1),
	}

	// Run a few selections to build up state
	for i := 0; i < 3; i++ {
		s.Select(channels1)
	}

	// Change channels (add a new one) → state should reset
	channels2 := []model.Channel{
		makeChannel(1, "A", 3),
		makeChannel(2, "B", 1),
		makeChannel(3, "C", 2),
	}

	// Should not panic and should work correctly with new channel list
	selected, fallbacks := s.Select(channels2)
	assert.NotZero(t, selected.ID)
	assert.Len(t, fallbacks, 2)
}

func TestChannelSelector_WeightChange_ResetsState(t *testing.T) {
	s := NewChannelSelector()

	channels1 := []model.Channel{
		makeChannel(1, "A", 3),
		makeChannel(2, "B", 1),
	}

	for i := 0; i < 4; i++ {
		s.Select(channels1)
	}

	// Same channels but different weights → state should reset
	channels2 := []model.Channel{
		makeChannel(1, "A", 1),
		makeChannel(2, "B", 3),
	}

	counts := map[uint]int{}
	for i := 0; i < 4; i++ {
		selected, _ := s.Select(channels2)
		counts[selected.ID]++
	}

	// Now B has weight 3, should be selected 3 times
	assert.Equal(t, 1, counts[1], "A (now weight 1) should be selected 1 time")
	assert.Equal(t, 3, counts[2], "B (now weight 3) should be selected 3 times")
}

// ---------------------------------------------------------------------------
// Concurrent safety: multiple goroutines calling Select should not panic
// ---------------------------------------------------------------------------

func TestChannelSelector_ConcurrentSafety(t *testing.T) {
	s := NewChannelSelector()
	channels := []model.Channel{
		makeChannel(1, "A", 2),
		makeChannel(2, "B", 1),
	}

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			selected, _ := s.Select(channels)
			assert.NotZero(t, selected.ID)
		}()
	}
	wg.Wait()
}
