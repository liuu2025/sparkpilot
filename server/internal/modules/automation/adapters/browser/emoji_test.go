package browser

import "testing"

func TestCheckEmojiMessageConfirmed(t *testing.T) {
	before := messageMarker{
		ServerID: "100", Status: "0", FlightStatus: 3, ServerCreateTime: "1000", CreatedAt: "900", Sender: "me", Type: 7, Content: "hi",
	}
	beforeIDs := map[string]struct{}{"100": {}}
	tests := []struct {
		name       string
		candidates []messageMarker
		expected   string
		sender     string
		want       emojiConfirmState
	}{
		{
			name:       "same server id stays pending",
			candidates: []messageMarker{before},
			expected:   "比心",
			sender:     "me",
			want:       emojiConfirmPending,
		},
		{
			name: "placeholder server id 0 and flightStatus 2 stays pending",
			candidates: []messageMarker{{
				ServerID: "0", Status: "0", FlightStatus: 2, CreatedAt: "1001", Sender: "me", Type: 5, DisplayName: "续火花",
			}},
			expected: "续火花",
			sender:   "me",
			want:     emojiConfirmPending,
		},
		{
			name: "missing server_create_time succeeds with real serverId and changed createdAt",
			candidates: []messageMarker{{
				ServerID: "7726111937989428773", Status: "0", FlightStatus: 3, ServerCreateTime: "", CreatedAt: "1002", Sender: "me", Type: 5, DisplayName: "嗨",
			}},
			expected: "嗨",
			sender:   "me",
			want:     emojiConfirmMatched,
		},
		{
			name: "missing both server_create_time and createdAt stays pending",
			candidates: []messageMarker{{
				ServerID: "101", Status: "0", FlightStatus: 3, ServerCreateTime: "", CreatedAt: "", Sender: "me", Type: 5, DisplayName: "比心",
			}},
			expected: "比心",
			sender:   "me",
			want:     emojiConfirmPending,
		},
		{
			name: "exact emoji match succeeds with server_create_time",
			candidates: []messageMarker{{
				ServerID: "101", Status: "0", FlightStatus: 4, ServerCreateTime: "2000", CreatedAt: "1002", Sender: "me", Type: 5, DisplayName: "比心",
			}},
			expected: "比心",
			sender:   "me",
			want:     emojiConfirmMatched,
		},
		{
			name: "type 1 system notice alone keeps polling instead of mismatch",
			candidates: []messageMarker{{
				ServerID: "102", Status: "0", FlightStatus: 3, ServerCreateTime: "2001", CreatedAt: "1003", Sender: "me", Type: 1,
			}},
			expected: "续火花",
			sender:   "me",
			want:     emojiConfirmPending,
		},
		{
			name: "emoji matched inside recent list even when lastMessage is type 1 notice",
			candidates: []messageMarker{
				{ServerID: "103", Status: "0", FlightStatus: 3, ServerCreateTime: "2002", CreatedAt: "1004", Sender: "sys", Type: 1},
				{ServerID: "102", Status: "0", FlightStatus: 3, ServerCreateTime: "2001", CreatedAt: "1003", Sender: "me", Type: 5, DisplayName: "续火花"},
			},
			expected: "续火花",
			sender:   "me",
			want:     emojiConfirmMatched,
		},
		{
			name: "emoji matched inside recent list even when lastMessage is stuck at placeholder",
			candidates: []messageMarker{
				{ServerID: "0", Status: "0", FlightStatus: 2, CreatedAt: "1003", Sender: "me", Type: 5, DisplayName: "续火花"},
				{ServerID: "104", Status: "0", FlightStatus: 3, ServerCreateTime: "", CreatedAt: "1003", Sender: "me", Type: 5, DisplayName: "续火花"},
			},
			expected: "续火花",
			sender:   "me",
			want:     emojiConfirmMatched,
		},
		{
			name: "wrong emoji name sent by self reports mismatch",
			candidates: []messageMarker{{
				ServerID: "101", Status: "0", FlightStatus: 3, ServerCreateTime: "2000", CreatedAt: "1002", Sender: "me", Type: 5, DisplayName: "点赞",
			}},
			expected: "比心",
			sender:   "me",
			want:     emojiConfirmMismatch,
		},
		{
			name: "wrong emoji name sent by other user is ignored",
			candidates: []messageMarker{{
				ServerID: "101", Status: "0", FlightStatus: 3, ServerCreateTime: "2000", CreatedAt: "1002", Sender: "friend", Type: 5, DisplayName: "点赞",
			}},
			expected: "比心",
			sender:   "me",
			want:     emojiConfirmPending,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkEmojiCandidatesConfirmed(before, beforeIDs, tc.candidates, tc.expected, tc.sender); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
