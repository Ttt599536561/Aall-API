package relay

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/example/aall-api/server/internal/model"
)

type ChannelSelector struct {
	mu    sync.Mutex
	state map[string]*weightedGroup
}

const maxSelectorStateEntries = 100

type weightedGroup struct {
	fingerprint    string
	entries        []weightedEntry
	currentWeights []int
	lastUsed       time.Time
}

type weightedEntry struct {
	channelID uint
	weight    int
}

func NewChannelSelector() *ChannelSelector {
	return &ChannelSelector{state: make(map[string]*weightedGroup)}
}

// Select picks a channel using smooth weighted round-robin.
// Returns the selected channel and remaining fallbacks.
func (s *ChannelSelector) Select(candidates []model.Channel) (selected model.Channel, fallbacks []model.Channel) {
	if len(candidates) == 1 {
		return candidates[0], nil
	}

	fp := buildFingerprint(candidates)

	s.mu.Lock()
	defer s.mu.Unlock()

	group, exists := s.state[fp]
	if !exists {
		group = newWeightedGroup(fp, candidates)
		s.state[fp] = group
		// Evict oldest entries if map is too large
		if len(s.state) > maxSelectorStateEntries {
			s.evictOldest()
		}
	}
	group.lastUsed = time.Now()

	// Smooth weighted round-robin (Nginx algorithm)
	totalWeight := 0
	for _, e := range group.entries {
		totalWeight += e.weight
	}

	bestIdx := 0
	for i := range group.entries {
		group.currentWeights[i] += group.entries[i].weight
		if group.currentWeights[i] > group.currentWeights[bestIdx] {
			bestIdx = i
		}
	}
	group.currentWeights[bestIdx] -= totalWeight

	// Build result
	selected = findChannelByID(candidates, group.entries[bestIdx].channelID)
	for i, e := range group.entries {
		if i != bestIdx {
			fallbacks = append(fallbacks, findChannelByID(candidates, e.channelID))
		}
	}
	return
}

func newWeightedGroup(fp string, candidates []model.Channel) *weightedGroup {
	entries := make([]weightedEntry, len(candidates))
	for i, ch := range candidates {
		w := ch.Weight
		if w <= 0 {
			w = 1
		}
		entries[i] = weightedEntry{channelID: ch.ID, weight: w}
	}
	return &weightedGroup{
		fingerprint:    fp,
		entries:        entries,
		currentWeights: make([]int, len(entries)),
	}
}

func buildFingerprint(candidates []model.Channel) string {
	type pair struct {
		id     uint
		weight int
	}
	pairs := make([]pair, len(candidates))
	for i, ch := range candidates {
		pairs[i] = pair{id: ch.ID, weight: ch.Weight}
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].id < pairs[j].id })

	parts := make([]string, len(pairs))
	for i, p := range pairs {
		parts[i] = fmt.Sprintf("%d:%d", p.id, p.weight)
	}
	return strings.Join(parts, ",")
}

func findChannelByID(candidates []model.Channel, id uint) model.Channel {
	for _, ch := range candidates {
		if ch.ID == id {
			return ch
		}
	}
	return candidates[0] // should not happen
}

// evictOldest removes the least recently used entry from the state map.
// Must be called while holding s.mu.
func (s *ChannelSelector) evictOldest() {
	var oldestKey string
	var oldestTime time.Time
	first := true
	for k, v := range s.state {
		if first || v.lastUsed.Before(oldestTime) {
			oldestKey = k
			oldestTime = v.lastUsed
			first = false
		}
	}
	if oldestKey != "" {
		delete(s.state, oldestKey)
	}
}
