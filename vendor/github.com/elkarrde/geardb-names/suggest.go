// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package names

import "sort"

// closeMatches is Python's difflib.get_close_matches, ranking the keys of table
// by Ratcliff/Obershelp similarity to word. It is a faithful port, not a
// lookalike, so "did you mean" reads the same here and from the server. Keys
// here are ASCII (normalised), so it works on bytes.
func closeMatches(word string, table map[string][]hit, n int, cutoff float64) []string {
	if n <= 0 {
		return nil
	}
	m := newMatcher(word)
	type scored struct {
		score float64
		key   string
	}
	var found []scored
	for key := range table {
		if m.realQuickRatio(key) < cutoff || m.quickRatio(key) < cutoff {
			continue
		}
		if r := m.ratio(key); r >= cutoff {
			found = append(found, scored{r, key})
		}
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].score != found[j].score {
			return found[i].score > found[j].score
		}
		return found[i].key > found[j].key
	})
	if len(found) > n {
		found = found[:n]
	}
	out := make([]string, len(found))
	for i, f := range found {
		out[i] = f.key
	}
	return out
}

// matcher is difflib.SequenceMatcher(None, a, b) with b fixed, including its
// autojunk rule: in a b of 200 or more, a byte making up over 1% of it isn't
// used as an anchor.
type matcher struct {
	b      string
	b2j    map[byte][]int
	counts [256]int
	j2len  []int
	next   []int
}

func newMatcher(b string) *matcher {
	m := &matcher{b: b, b2j: map[byte][]int{}, j2len: make([]int, len(b)+1), next: make([]int, len(b)+1)}
	for j := 0; j < len(b); j++ {
		m.b2j[b[j]] = append(m.b2j[b[j]], j)
		m.counts[b[j]]++
	}
	if n := len(b); n >= 200 {
		limit := n/100 + 1
		for c, idx := range m.b2j {
			if len(idx) > limit {
				delete(m.b2j, c)
			}
		}
	}
	return m
}

func ratioOf(matches, length int) float64 {
	if length == 0 {
		return 1
	}
	return 2.0 * float64(matches) / float64(length)
}

func (m *matcher) realQuickRatio(a string) float64 {
	shorter := len(a)
	if len(m.b) < shorter {
		shorter = len(m.b)
	}
	return ratioOf(shorter, len(a)+len(m.b))
}

func (m *matcher) quickRatio(a string) float64 {
	avail := m.counts
	matches := 0
	for i := 0; i < len(a); i++ {
		if avail[a[i]] > 0 {
			matches++
		}
		avail[a[i]]--
	}
	return ratioOf(matches, len(a)+len(m.b))
}

func (m *matcher) ratio(a string) float64 {
	return ratioOf(m.matches(a, 0, len(a), 0, len(m.b)), len(a)+len(m.b))
}

// matches is the total size of get_matching_blocks: the longest common run,
// then the same on either side of it.
func (m *matcher) matches(a string, alo, ahi, blo, bhi int) int {
	i, j, k := m.longest(a, alo, ahi, blo, bhi)
	if k == 0 {
		return 0
	}
	total := k
	if alo < i && blo < j {
		total += m.matches(a, alo, i, blo, j)
	}
	if i+k < ahi && j+k < bhi {
		total += m.matches(a, i+k, ahi, j+k, bhi)
	}
	return total
}

// longest is find_longest_match: the earliest longest run in a[alo:ahi] and
// b[blo:bhi], extended over bytes autojunk removed as anchors.
func (m *matcher) longest(a string, alo, ahi, blo, bhi int) (besti, bestj, bestsize int) {
	besti, bestj = alo, blo
	// j2len[j+1] is the length of the run ending at a[i-1], b[j].
	for j := range m.j2len {
		m.j2len[j] = 0
	}
	for i := alo; i < ahi; i++ {
		for j := range m.next {
			m.next[j] = 0
		}
		for _, j := range m.b2j[a[i]] {
			if j < blo {
				continue
			}
			if j >= bhi {
				break
			}
			k := m.j2len[j] + 1
			m.next[j+1] = k
			if k > bestsize {
				besti, bestj, bestsize = i-k+1, j-k+1, k
			}
		}
		m.j2len, m.next = m.next, m.j2len
	}
	for besti > alo && bestj > blo && a[besti-1] == m.b[bestj-1] {
		besti--
		bestj--
		bestsize++
	}
	for besti+bestsize < ahi && bestj+bestsize < bhi && a[besti+bestsize] == m.b[bestj+bestsize] {
		bestsize++
	}
	return besti, bestj, bestsize
}
