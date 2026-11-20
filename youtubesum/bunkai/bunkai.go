// Package bunkai provides Japanese sentence segmentation.
package bunkai

import (
	"regexp"
	"sort"
)

var (
	basicRuleRE = regexp.MustCompile(`[。!?.！？．]+\s*`)
	linebreakRE = regexp.MustCompile(`[\n\s]*\n[\n\s]*`)
)

var indirectRuleTargets = []string{
	"first",
	"BasicRule",
	"LinebreakAnnotator",
	"EmojiAnnotator",
	"EmotionExpressionAnnotator",
	"FaceMarkDetector",
}

var morphemeRules = [][]string{
	{"て"},
	{"の"},
	{"と"},
	{"って"},
	{"という"},
	{"に"},
	{"など"},
	{"くらい", "の"},
	{"くらい", "です"},
	{"くらい", "でし"},
	{"も", "あり"},
	{"ほど", "でし"},
}

var emotionWordsRunes [][]rune

func init() {
	words := []string{
		"笑", "泣", "汗", "涙", "怒", "嬉", "爆", "驚", "喜", "悲", "謎", "恥", "焦", "苦", "照", "憂",
		"笑い", "わら", "泣き", "怒り", "照れ",
	}
	emotionWordsRunes = make([][]rune, len(words))
	for i, w := range words {
		emotionWordsRunes[i] = []rune(w)
	}
}

type spanRecord struct {
	ruleName   string
	start      int
	end        int
	splitType  string
	splitValue string
}

type layerOutput struct {
	name  string
	spans []spanRecord
}

type pipelineState struct {
	layers      []layerOutput
	nameToIndex map[string]int
	finalIndex  int
}

func newPipelineState(charLen int) *pipelineState {
	sentinelStart := 0
	if charLen > 0 {
		sentinelStart = charLen - 1
	}
	sentinel := spanRecord{
		ruleName: "first",
		start:    sentinelStart,
		end:      charLen,
	}
	layer := layerOutput{
		name:  "first",
		spans: []spanRecord{sentinel},
	}
	return &pipelineState{
		layers:      []layerOutput{layer},
		nameToIndex: map[string]int{"first": 0},
		finalIndex:  0,
	}
}

func (ps *pipelineState) finalSpans() []spanRecord {
	return ps.layers[ps.finalIndex].spans
}

func (ps *pipelineState) getLayer(name string) ([]spanRecord, bool) {
	idx, ok := ps.nameToIndex[name]
	if !ok {
		return nil, false
	}
	return ps.layers[idx].spans, true
}

func (ps *pipelineState) addLayer(name string, spans []spanRecord) {
	idx := len(ps.layers)
	ps.layers = append(ps.layers, layerOutput{name: name, spans: spans})
	ps.nameToIndex[name] = idx
	ps.finalIndex = idx
}

func (ps *pipelineState) addForwardRule(name string, spans []spanRecord) {
	filtered := filterPreviousRuleSameSpan(spans, ps.finalSpans())
	ps.addLayer(name, filtered)
}

type textView struct {
	text       string
	chars      []rune
	charToByte []int
}

func newTextView(text string) *textView {
	runes := []rune(text)
	charToByte := make([]int, len(runes)+1)
	byteIdx := 0
	for i, r := range runes {
		charToByte[i] = byteIdx
		byteIdx += len(string(r))
	}
	charToByte[len(runes)] = byteIdx
	return &textView{
		text:       text,
		chars:      runes,
		charToByte: charToByte,
	}
}

func (tv *textView) charLen() int {
	return len(tv.chars)
}

func (tv *textView) charAt(index int) rune {
	return tv.chars[index]
}

func (tv *textView) slice(start, end int) string {
	return string(tv.chars[start:end])
}

// byteToCharIndex uses binary search for O(log n) lookup
func (tv *textView) byteToCharIndex(byteIdx int) int {
	n := len(tv.charToByte)
	i := sort.Search(n, func(i int) bool {
		return tv.charToByte[i] >= byteIdx
	})
	if i < n && tv.charToByte[i] == byteIdx {
		return i
	}
	return i
}

func (tv *textView) startsWith(index int, pattern []rune) bool {
	if index+len(pattern) > len(tv.chars) {
		return false
	}
	for i, r := range pattern {
		if tv.chars[index+i] != r {
			return false
		}
	}
	return true
}

func (tv *textView) startsWithStr(index int, pattern string) bool {
	patternRunes := []rune(pattern)
	return tv.startsWith(index, patternRunes)
}

// Inline character classification functions for hot paths
func isFaceSymbolPrefixSuffix(ch rune) bool {
	if ch == '(' || ch == ')' || ch == '（' || ch == '）' {
		return false
	}
	// Check ranges inline
	if (ch >= '!' && ch <= '/') || (ch >= ':' && ch <= '@') ||
		(ch >= '[' && ch <= '`') || (ch >= '{' && ch <= '~') ||
		(ch >= '！' && ch <= '／') || (ch >= '：' && ch <= '＠') ||
		(ch >= '［' && ch <= '｀') || (ch >= '｛' && ch <= '～') ||
		(ch >= '\u00A1' && ch <= '\u0FFF') || (ch >= '\u1000' && ch <= '\u2FFF') {
		return true
	}
	return ch == '\u4E00' || ch == '艸'
}

func isFaceSymbol2(ch rune) bool {
	return isFaceSymbolPrefixSuffix(ch)
}

func isASCIIAlnum(ch rune) bool {
	return (ch >= '0' && ch <= '9') || (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z')
}

func isFullwidthAlnum(ch rune) bool {
	return (ch >= '０' && ch <= '９') || (ch >= 'Ａ' && ch <= 'Ｚ') || (ch >= 'ａ' && ch <= 'ｚ')
}

func isFaceSymbol1(ch rune) bool {
	return isASCIIAlnum(ch) || isFullwidthAlnum(ch) || isFaceSymbol2(ch)
}

func isEmotionSymbol(ch rune) bool {
	return ch == '…' || ch == '★' || ch == '☆' || ch == '♪'
}

func isEmotionPunctuation(ch rune) bool {
	return ch == '。' || ch == '!' || ch == '?' || ch == '！' || ch == '？' || ch == '．' || ch == '.'
}

func findFaceMarks(view *textView) []spanRecord {
	spans := make([]spanRecord, 0, 8)
	length := view.charLen()
	chars := view.chars

	for idx := 0; idx < length; {
		ch := chars[idx]
		if ch != '(' && ch != '（' {
			idx++
			continue
		}

		cursor := idx + 1
		hasSymbol2 := false
		for cursor < length {
			current := chars[cursor]
			if !isFaceSymbol1(current) {
				break
			}
			if isFaceSymbol2(current) {
				hasSymbol2 = true
			}
			cursor++
		}
		if !hasSymbol2 || cursor >= length {
			idx++
			continue
		}
		closing := chars[cursor]
		if closing != ')' && closing != '）' {
			idx++
			continue
		}

		end := cursor + 1
		for end < length && isFaceSymbolPrefixSuffix(chars[end]) {
			end++
		}

		start := idx
		for start > 0 && isFaceSymbolPrefixSuffix(chars[start-1]) {
			start--
		}

		spans = append(spans, spanRecord{
			ruleName:   "FaceMarkDetector",
			start:      start,
			end:        end,
			splitType:  "facemark",
			splitValue: view.slice(start, end),
		})
		idx = end
	}

	return spans
}

func findEmotionExpressions(view *textView) []spanRecord {
	spans := make([]spanRecord, 0, 8)
	length := view.charLen()
	chars := view.chars

	for idx := 0; idx < length; idx++ {
		ch := chars[idx]
		if ch != '(' && ch != '（' {
			continue
		}
		for _, wordRunes := range emotionWordsRunes {
			wordLen := len(wordRunes)
			startWord := idx + 1
			endWord := startWord + wordLen
			if endWord >= length {
				continue
			}
			// Direct comparison without slice allocation
			match := true
			for i, r := range wordRunes {
				if chars[startWord+i] != r {
					match = false
					break
				}
			}
			if match {
				closing := chars[endWord]
				if closing == ')' || closing == '）' {
					end := endWord + 1
					spans = append(spans, spanRecord{
						ruleName:   "EmotionExpressionAnnotator",
						start:      idx,
						end:        end,
						splitType:  "EmotionExpressionAnnotator",
						splitValue: view.slice(idx, end),
					})
					break
				}
			}
		}
	}

	for idx := 0; idx < length; {
		ch := chars[idx]
		if !isEmotionSymbol(ch) {
			idx++
			continue
		}
		start := idx
		for idx < length && isEmotionSymbol(chars[idx]) {
			idx++
		}
		end := idx
		if idx < length && isEmotionPunctuation(chars[idx]) {
			idx++
			end++
		}
		spans = append(spans, spanRecord{
			ruleName:   "EmotionExpressionAnnotator",
			start:      start,
			end:        end,
			splitType:  "EmotionExpressionAnnotator",
			splitValue: view.slice(start, end),
		})
	}

	return unifySpanAnnotations(spans)
}

type emojiSpan struct {
	start      int
	end        int
	categories []string
}

func findEmojiSpans(view *textView) []emojiSpan {
	spans := make([]emojiSpan, 0, 16)
	inSpan := false
	start := 0
	categories := make([]string, 0, 8)
	chars := view.chars
	length := len(chars)

	for idx := 0; idx < length; idx++ {
		ch := chars[idx]
		category, exists := emojiData[ch]
		if !exists {
			if inSpan {
				spans = append(spans, emojiSpan{
					start:      start,
					end:        idx,
					categories: append([]string(nil), categories...),
				})
				categories = categories[:0]
				inSpan = false
			}
			continue
		}

		if !inSpan {
			inSpan = true
			start = idx
		}
		categories = append(categories, category)

		nextIsEmoji := false
		if idx+1 < length {
			_, nextIsEmoji = emojiData[chars[idx+1]]
		}
		if !nextIsEmoji {
			spans = append(spans, emojiSpan{
				start:      start,
				end:        idx + 1,
				categories: append([]string(nil), categories...),
			})
			categories = categories[:0]
			inSpan = false
		}
	}

	if inSpan {
		spans = append(spans, emojiSpan{
			start:      start,
			end:        length,
			categories: categories,
		})
	}

	return spans
}

func buildEmojiSpans(view *textView) []spanRecord {
	emojiSpans := findEmojiSpans(view)
	spans := make([]spanRecord, 0, len(emojiSpans))

	for _, es := range emojiSpans {
		if es.end <= es.start {
			continue
		}
		hasTarget := false
		for _, cat := range es.categories {
			if targetEmojiCategories[cat] {
				hasTarget = true
				break
			}
		}
		if !hasTarget {
			continue
		}
		spans = append(spans, spanRecord{
			ruleName:   "EmojiAnnotator",
			start:      es.start,
			end:        es.end,
			splitType:  "EmojiAnnotator",
			splitValue: view.slice(es.start, es.end),
		})
	}

	return spans
}

func buildSpansFromRegex(view *textView, ruleName, splitType string, re *regexp.Regexp) []spanRecord {
	matches := re.FindAllStringIndex(view.text, -1)
	spans := make([]spanRecord, 0, len(matches))
	for _, m := range matches {
		start := view.byteToCharIndex(m[0])
		end := view.byteToCharIndex(m[1])
		spans = append(spans, spanRecord{
			ruleName:   ruleName,
			start:      start,
			end:        end,
			splitType:  splitType,
			splitValue: view.slice(start, end),
		})
	}
	return spans
}

func applyIndirectQuote(view *textView, state *pipelineState) {
	collected := make([]spanRecord, 0, 32)
	for _, target := range indirectRuleTargets {
		layer, ok := state.getLayer(target)
		if !ok {
			continue
		}
		for _, span := range layer {
			if isExceptionParticle(view, span.end) {
				continue
			}
			collected = append(collected, span)
		}
	}
	unified := unifySpanAnnotations(collected)
	state.addLayer("IndirectQuoteExceptionAnnotator", unified)
}

func isExceptionParticle(view *textView, end int) bool {
	length := view.charLen()
	if end >= length {
		return false
	}
	idx := end
	chars := view.chars
	for idx < length && chars[idx] == '\n' {
		idx++
	}
	if idx >= length {
		return false
	}
	for _, rule := range morphemeRules {
		if matchesRule(view, idx, rule) {
			return true
		}
	}
	return false
}

func matchesRule(view *textView, index int, rule []string) bool {
	for _, part := range rule {
		if !view.startsWithStr(index, part) {
			return false
		}
		index += len([]rune(part))
	}
	return true
}

// spanKey is used for deduplication without string allocation
type spanKey struct {
	start int
	end   int
}

func unifySpanAnnotations(spans []spanRecord) []spanRecord {
	if len(spans) == 0 {
		return spans
	}
	seen := make(map[spanKey]int, len(spans))
	result := make([]spanRecord, 0, len(spans))

	for _, span := range spans {
		key := spanKey{span.start, span.end}
		if _, exists := seen[key]; !exists {
			seen[key] = len(result)
			result = append(result, span)
		}
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].start != result[j].start {
			return result[i].start < result[j].start
		}
		return result[i].end < result[j].end
	})
	return result
}

func applyDotException(view *textView, state *pipelineState) {
	finalSpans := state.finalSpans()
	filtered := make([]spanRecord, 0, len(finalSpans))
	for _, span := range finalSpans {
		if isExceptionNumeric(view, span.start) || isExceptionMailAddress(view, span.start) {
			continue
		}
		filtered = append(filtered, span)
	}
	state.addLayer("DotExceptionAnnotator", filtered)
}

func isExceptionNumeric(view *textView, index int) bool {
	length := view.charLen()
	if index == 0 || index+1 >= length {
		return false
	}
	ch := view.chars[index]
	if ch != '.' && ch != '．' {
		return false
	}
	return isNumericChar(view.chars[index-1]) && isNumericChar(view.chars[index+1])
}

func isNumericChar(ch rune) bool {
	switch ch {
	case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9',
		'０', '１', '２', '３', '４', '５', '６', '７', '８', '９',
		'〇', '一', '二', '三', '四', '五', '六', '七', '八', '九',
		'十', '百', '千', '万', '億', '兆', '京':
		return true
	}
	return false
}

func isExceptionMailAddress(view *textView, index int) bool {
	length := view.charLen()
	if index == 0 || index+1 >= length {
		return false
	}
	ch := view.chars[index]
	if ch != '.' && ch != '．' {
		return false
	}
	return isMailChar(view.chars[index-1]) && isMailChar(view.chars[index+1])
}

func isMailChar(ch rune) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')
}

func applyNumberException(view *textView, state *pipelineState) {
	finalSpans := state.finalSpans()
	filtered := make([]spanRecord, 0, len(finalSpans))
	for i := range finalSpans {
		if isExceptionNo(view, &finalSpans[i]) {
			continue
		}
		filtered = append(filtered, finalSpans[i])
	}
	state.addLayer("NumberExceptionAnnotator", filtered)
}

func isExceptionNo(view *textView, span *spanRecord) bool {
	if span.splitValue != "." && span.splitValue != "．" {
		return false
	}
	if span.start < 2 || span.end >= view.charLen() {
		return false
	}
	chars := view.chars
	nChar := chars[span.start-2]
	oChar := chars[span.start-1]
	if nChar != 'N' && nChar != 'n' && nChar != 'Ｎ' && nChar != 'ｎ' {
		return false
	}
	if oChar != 'O' && oChar != 'o' && oChar != 'Ｏ' && oChar != 'ｏ' {
		return false
	}
	nextChar := chars[span.end]
	return nextChar >= '0' && nextChar <= '9'
}

func applyLinebreakForce(view *textView, state *pipelineState) {
	matches := linebreakRE.FindAllStringIndex(view.text, -1)
	linebreakMap := make(map[int][2]int, len(matches))
	for _, m := range matches {
		start := view.byteToCharIndex(m[0])
		end := view.byteToCharIndex(m[1])
		linebreakMap[start] = [2]int{start, end}
	}

	finalSpans := state.finalSpans()
	result := make([]spanRecord, 0, len(finalSpans)+len(linebreakMap))
	for _, span := range finalSpans {
		if lb, ok := linebreakMap[span.end]; ok {
			delete(linebreakMap, span.end)
			result = append(result, spanRecord{
				ruleName:   "LinebreakForceAnnotator",
				start:      lb[0],
				end:        lb[1],
				splitType:  "linebreak",
				splitValue: view.slice(lb[0], lb[1]),
			})
		} else {
			result = append(result, span)
		}
	}

	for _, lb := range linebreakMap {
		result = append(result, spanRecord{
			ruleName:   "LinebreakForceAnnotator",
			start:      lb[0],
			end:        lb[1],
			splitType:  "linebreak",
			splitValue: view.slice(lb[0], lb[1]),
		})
	}

	state.addLayer("LinebreakForceAnnotator", result)
}

func filterPreviousRuleSameSpan(current, previous []spanRecord) []spanRecord {
	prevKeys := make(map[spanKey]bool, len(previous))
	for _, span := range previous {
		prevKeys[spanKey{span.start, span.end}] = true
	}

	seen := make(map[spanKey]bool, len(current))
	filtered := make([]spanRecord, 0, len(current)+len(previous))

	for _, span := range current {
		key := spanKey{span.start, span.end}
		if prevKeys[key] {
			continue
		}
		if !seen[key] {
			seen[key] = true
			filtered = append(filtered, span)
		}
	}

	filtered = append(filtered, previous...)
	return filtered
}

func segmentImpl(text string) []int {
	view := newTextView(text)
	state := newPipelineState(view.charLen())

	faceSpans := findFaceMarks(view)
	state.addForwardRule("FaceMarkDetector", faceSpans)

	emotionSpans := findEmotionExpressions(view)
	state.addForwardRule("EmotionExpressionAnnotator", emotionSpans)

	emojiSpans := buildEmojiSpans(view)
	state.addForwardRule("EmojiAnnotator", emojiSpans)

	basicRuleSpans := buildSpansFromRegex(view, "BasicRule", "BasicRule", basicRuleRE)
	state.addForwardRule("BasicRule", basicRuleSpans)

	applyIndirectQuote(view, state)
	applyDotException(view, state)
	applyNumberException(view, state)
	applyLinebreakForce(view, state)

	finalSpans := state.finalSpans()
	unique := make(map[int]struct{}, len(finalSpans))
	for _, span := range finalSpans {
		unique[span.end] = struct{}{}
	}

	boundaries := make([]int, 0, len(unique))
	for b := range unique {
		boundaries = append(boundaries, b)
	}
	sort.Ints(boundaries)
	return boundaries
}

// SegmentResult contains the segmentation result.
type SegmentResult struct {
	FinalBoundaries []int
}

// Segment segments text into sentences and returns boundary indices.
func Segment(text string) SegmentResult {
	boundaries := segmentImpl(text)
	return SegmentResult{
		FinalBoundaries: boundaries,
	}
}

// SegmentSentences segments text and returns a slice of sentences.
func SegmentSentences(text string) []string {
	result := Segment(text)
	runes := []rune(text)
	sentences := make([]string, 0, len(result.FinalBoundaries)+1)
	start := 0

	for _, endCharIdx := range result.FinalBoundaries {
		if endCharIdx > len(runes) {
			break
		}
		if start < len(runes) && endCharIdx > start {
			sentences = append(sentences, string(runes[start:endCharIdx]))
			start = endCharIdx
		}
	}

	if start < len(runes) {
		sentences = append(sentences, string(runes[start:]))
	}

	return sentences
}
