package i18n

import "testing"

func TestBundlesHaveSameKeys(t *testing.T) {
	for key := range messages {
		if _, ok := vietnameseMessages[key]; !ok {
			t.Errorf("key %q missing in Vietnamese bundle", key)
		}
	}
	for key := range vietnameseMessages {
		if _, ok := messages[key]; !ok {
			t.Errorf("key %q missing in English bundle", key)
		}
	}
}
