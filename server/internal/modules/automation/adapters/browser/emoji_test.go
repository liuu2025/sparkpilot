package browser

import "testing"

func TestCheckEmojiMessageConfirmed(t *testing.T) {
	before := messageMarker{ServerID: "100", Status: "0", FlightStatus: 3, ServerCreateTime: "1000", Type: 7, Content: "hi"}
	tests := []struct {
		name     string
		after    messageMarker
		expected string
		want     emojiConfirmState
	}{
		{
			name:     "same server id stays pending",
			after:    before,
			expected: "比心",
			want:     emojiConfirmPending,
		},
		{
			name: "missing server create time stays pending",
			after: messageMarker{
				ServerID: "101", Status: "0", FlightStatus: 3, ServerCreateTime: "", Type: 5, DisplayName: "比心",
			},
			expected: "比心",
			want:     emojiConfirmPending,
		},
		{
			name: "exact emoji match succeeds",
			after: messageMarker{
				ServerID: "101", Status: "0", FlightStatus: 4, ServerCreateTime: "2000", Type: 5, DisplayName: "比心",
			},
			expected: "比心",
			want:     emojiConfirmMatched,
		},
		{
			name: "wrong emoji name reports mismatch",
			after: messageMarker{
				ServerID: "101", Status: "0", FlightStatus: 3, ServerCreateTime: "2000", Type: 5, DisplayName: "点赞",
			},
			expected: "比心",
			want:     emojiConfirmMismatch,
		},
		{
			name: "wrong message type reports mismatch",
			after: messageMarker{
				ServerID: "101", Status: "0", FlightStatus: 3, ServerCreateTime: "2000", Type: 7, DisplayName: "比心",
			},
			expected: "比心",
			want:     emojiConfirmMismatch,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkEmojiMessageConfirmed(before, tc.after, tc.expected); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
