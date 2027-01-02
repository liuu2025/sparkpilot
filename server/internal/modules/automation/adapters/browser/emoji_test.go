package browser

import (
	"testing"
	"time"
)

func TestCheckEmojiMessageConfirmed(t *testing.T) {
	const baseMS int64 = 1_798_900_000_000
	before := messageMarker{
		ServerID: "100", Status: "0", FlightStatus: 3, ServerCreateTime: "1798899900000", CreatedAt: "1798899900000", Sender: "me", Type: 7, Content: "hi",
	}
	beforeIDs := map[string]struct{}{"100": {}}
	beforeMaxTS := maxMarkerTimestampMS(before, nil)
	clickStartedMS := baseMS

	tests := []struct {
		name        string
		beforeMaxTS int64
		candidates  []messageMarker
		expected    string
		sender      string
		want        emojiConfirmState
	}{
		{
			name:        "same server id stays pending",
			beforeMaxTS: beforeMaxTS,
			candidates:  []messageMarker{before},
			expected:    "比心",
			sender:      "me",
			want:        emojiConfirmPending,
		},
		{
			name:        "placeholder server id 0 and flightStatus 2 stays pending",
			beforeMaxTS: beforeMaxTS,
			candidates: []messageMarker{{
				ServerID: "0", Status: "0", FlightStatus: 2, CreatedAt: "1798900001000", Sender: "me", Type: 5, DisplayName: "续火花",
			}},
			expected: "续火花",
			sender:   "me",
			want:     emojiConfirmPending,
		},
		{
			name:        "historical old emoji loaded asynchronously is ignored even if not in beforeIDs",
			beforeMaxTS: beforeMaxTS,
			candidates: []messageMarker{{
				ServerID: "999", Status: "0", FlightStatus: 3, ServerCreateTime: "1798800000000", CreatedAt: "1798800000000", Sender: "me", Type: 5, DisplayName: "打铁花",
			}},
			expected: "早点睡",
			sender:   "me",
			want:     emojiConfirmPending,
		},
		{
			name:        "historical old emoji is ignored even when beforeMaxTS is 0",
			beforeMaxTS: 0,
			candidates: []messageMarker{{
				ServerID: "998", Status: "0", FlightStatus: 3, ServerCreateTime: "1798800000000", CreatedAt: "1798800000000", Sender: "me", Type: 5, DisplayName: "打铁花",
			}},
			expected: "早点睡",
			sender:   "me",
			want:     emojiConfirmPending,
		},
		{
			name:        "message with older or equal timestamp than beforeMaxTS is ignored",
			beforeMaxTS: beforeMaxTS,
			candidates: []messageMarker{{
				ServerID: "997", Status: "0", FlightStatus: 3, ServerCreateTime: "1798899900000", CreatedAt: "1798899900000", Sender: "me", Type: 5, DisplayName: "打铁花",
			}},
			expected: "早点睡",
			sender:   "me",
			want:     emojiConfirmPending,
		},
		{
			name:        "missing server_create_time succeeds with real serverId and newer createdAt",
			beforeMaxTS: beforeMaxTS,
			candidates: []messageMarker{{
				ServerID: "7726111937989428773", Status: "0", FlightStatus: 3, ServerCreateTime: "", CreatedAt: "1798900002000", Sender: "me", Type: 5, DisplayName: "嗨",
			}},
			expected: "嗨",
			sender:   "me",
			want:     emojiConfirmMatched,
		},
		{
			name:        "missing both server_create_time and createdAt stays pending",
			beforeMaxTS: beforeMaxTS,
			candidates: []messageMarker{{
				ServerID: "101", Status: "0", FlightStatus: 3, ServerCreateTime: "", CreatedAt: "", Sender: "me", Type: 5, DisplayName: "比心",
			}},
			expected: "比心",
			sender:   "me",
			want:     emojiConfirmPending,
		},
		{
			name:        "minor 30s clock skew still matches brand new emoji",
			beforeMaxTS: beforeMaxTS,
			candidates: []messageMarker{{
				ServerID: "101", Status: "0", FlightStatus: 4, ServerCreateTime: "1798899970000", CreatedAt: "1798899970000", Sender: "me", Type: 5, DisplayName: "比心",
			}},
			expected: "比心",
			sender:   "me",
			want:     emojiConfirmMatched,
		},
		{
			name:        "seconds timestamp format is normalized and matched",
			beforeMaxTS: beforeMaxTS,
			candidates: []messageMarker{{
				ServerID: "105", Status: "0", FlightStatus: 3, ServerCreateTime: "", CreatedAt: "1798900003", Sender: "me", Type: 5, DisplayName: "比心",
			}},
			expected: "比心",
			sender:   "me",
			want:     emojiConfirmMatched,
		},
		{
			name:        "microseconds timestamp format is normalized and matched",
			beforeMaxTS: beforeMaxTS,
			candidates: []messageMarker{{
				ServerID: "106", Status: "0", FlightStatus: 3, ServerCreateTime: "", CreatedAt: "1798900003000000", Sender: "me", Type: 5, DisplayName: "比心",
			}},
			expected: "比心",
			sender:   "me",
			want:     emojiConfirmMatched,
		},
		{
			name:        "RFC3339 timestamp format is normalized and matched",
			beforeMaxTS: beforeMaxTS,
			candidates: []messageMarker{{
				ServerID: "107", Status: "0", FlightStatus: 3, ServerCreateTime: "", CreatedAt: time.UnixMilli(baseMS + 2000).UTC().Format(time.RFC3339Nano), Sender: "me", Type: 5, DisplayName: "比心",
			}},
			expected: "比心",
			sender:   "me",
			want:     emojiConfirmMatched,
		},
		{
			name:        "JS Date.toString format is normalized and matched",
			beforeMaxTS: beforeMaxTS,
			candidates: []messageMarker{{
				ServerID: "108", Status: "0", FlightStatus: 3, ServerCreateTime: "", CreatedAt: time.UnixMilli(baseMS + 2000).In(time.FixedZone("CST", 8*3600)).Format("Mon Jan 02 2006 15:04:05 GMT-0700") + " (China Standard Time)", Sender: "me", Type: 5, DisplayName: "比心",
			}},
			expected: "比心",
			sender:   "me",
			want:     emojiConfirmMatched,
		},
		{
			name:        "type 1 system notice alone keeps polling instead of mismatch",
			beforeMaxTS: beforeMaxTS,
			candidates: []messageMarker{{
				ServerID: "102", Status: "0", FlightStatus: 3, ServerCreateTime: "1798900002000", CreatedAt: "1798900002000", Sender: "me", Type: 1,
			}},
			expected: "续火花",
			sender:   "me",
			want:     emojiConfirmPending,
		},
		{
			name:        "emoji matched inside recent list even when lastMessage is type 1 notice",
			beforeMaxTS: beforeMaxTS,
			candidates: []messageMarker{
				{ServerID: "103", Status: "0", FlightStatus: 3, ServerCreateTime: "1798900003000", CreatedAt: "1798900003000", Sender: "sys", Type: 1},
				{ServerID: "102", Status: "0", FlightStatus: 3, ServerCreateTime: "1798900002000", CreatedAt: "1798900002000", Sender: "me", Type: 5, DisplayName: "续火花"},
			},
			expected: "续火花",
			sender:   "me",
			want:     emojiConfirmMatched,
		},
		{
			name:        "emoji matched inside recent list even when lastMessage is stuck at placeholder",
			beforeMaxTS: beforeMaxTS,
			candidates: []messageMarker{
				{ServerID: "0", Status: "0", FlightStatus: 2, CreatedAt: "1798900003000", Sender: "me", Type: 5, DisplayName: "续火花"},
				{ServerID: "104", Status: "0", FlightStatus: 3, ServerCreateTime: "", CreatedAt: "1798900003000", Sender: "me", Type: 5, DisplayName: "续火花"},
			},
			expected: "续火花",
			sender:   "me",
			want:     emojiConfirmMatched,
		},
		{
			name:        "brand new wrong emoji sent by self reports mismatch",
			beforeMaxTS: beforeMaxTS,
			candidates: []messageMarker{{
				ServerID: "101", Status: "0", FlightStatus: 3, ServerCreateTime: "1798900002000", CreatedAt: "1798900002000", Sender: "me", Type: 5, DisplayName: "点赞",
			}},
			expected: "比心",
			sender:   "me",
			want:     emojiConfirmMismatch,
		},
		{
			name:        "wrong emoji name sent by other user is ignored",
			beforeMaxTS: beforeMaxTS,
			candidates: []messageMarker{{
				ServerID: "101", Status: "0", FlightStatus: 3, ServerCreateTime: "1798900002000", CreatedAt: "1798900002000", Sender: "friend", Type: 5, DisplayName: "点赞",
			}},
			expected: "比心",
			sender:   "me",
			want:     emojiConfirmPending,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkEmojiCandidatesConfirmed(before, beforeIDs, tc.beforeMaxTS, clickStartedMS, tc.candidates, tc.expected, tc.sender); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
