package main

import (
	"sync"
	"testing"
)

func TestEmojiPresentationForBMPAndTextSelector(t *testing.T) {
	segments := splitEmoji("A✅B☕C✅︎D")
	if len(segments) != 5 || !segments[1].emoji || segments[1].text != "✅" || !segments[3].emoji || segments[3].text != "☕" || segments[4].text != "C✅︎D" {
		t.Fatalf("segments: %+v", segments)
	}
}
func TestEmojiConcurrentShaping(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, cluster := range []string{"😀", "👨‍👩‍👧‍👦", "🇻🇳", "✅"} {
				glyph, err := emojiImage(cluster)
				if err != nil || len(glyph.png) == 0 {
					t.Errorf("%q: %v", cluster, err)
				}
			}
		}()
	}
	wg.Wait()
}
