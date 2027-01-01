package browser

import "testing"

func TestSplitMessageLinesPreservesBlankLines(t *testing.T) {
	got := splitMessageLines("第一行\r\n\r\n第三行")
	want := []string{"第一行", "", "第三行"}
	if len(got) != len(want) {
		t.Fatalf("split line count = %d, want %d: %#v", len(got), len(want), got)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("line %d = %q, want %q", index, got[index], want[index])
		}
	}
}

func TestMessageTextEqualNormalizesEditorArtifacts(t *testing.T) {
	actual := "第一行\u200b\r\n\r\n第\u00a0三行\ufeff"
	expected := "第一行\n\n第 三行"
	if !messageTextEqual(actual, expected) {
		t.Fatalf("expected %q and %q to be equivalent", actual, expected)
	}
}

func TestMessageTextEqualKeepsBlankLineCount(t *testing.T) {
	if messageTextEqual("第一行\n第二行", "第一行\n\n第二行") {
		t.Fatal("ordinary line break and blank line must not compare equal")
	}
}

func TestMessageTextContainsUsesTheSameNormalization(t *testing.T) {
	actual := "metadata\n测试测试\r\n\r\n111\ufeff\nother metadata"
	expected := "测试测试\n\n111"
	if !messageTextContains(actual, expected) {
		t.Fatalf("expected normalized content %q to contain %q", actual, expected)
	}
}

func TestIsMessageServerConfirmedRequiresServerTimestampAndFlightStatus(t *testing.T) {
	before := messageMarker{
		ServerID:         "100",
		Status:           "0",
		FlightStatus:     3,
		MsgStatus:        5,
		ServerCreateTime: "1798769000000",
		Content:          "old",
	}
	optimistic := messageMarker{
		ServerID:         "101",
		Status:           "0",
		FlightStatus:     1,
		MsgStatus:        1,
		ServerCreateTime: "",
		Content:          "🔥\n2027-01-01 10:05",
	}
	if isMessageServerConfirmed(before, optimistic, "🔥\n2027-01-01 10:05") {
		t.Fatal("optimistic in-flight message without server_create_time must not be treated as sent")
	}
	staleTimestamp := optimistic
	staleTimestamp.FlightStatus = 3
	staleTimestamp.ServerCreateTime = before.ServerCreateTime
	if isMessageServerConfirmed(before, staleTimestamp, "🔥\n2027-01-01 10:05") {
		t.Fatal("message reusing previous server_create_time must not be treated as sent")
	}
	confirmed := optimistic
	confirmed.FlightStatus = 3
	confirmed.MsgStatus = 5
	confirmed.ServerCreateTime = "1798769108702"
	if !isMessageServerConfirmed(before, confirmed, "🔥\n2027-01-01 10:05") {
		t.Fatal("server-confirmed message with flightStatus=3 should pass confirmation")
	}
	confirmedFour := confirmed
	confirmedFour.FlightStatus = 4
	confirmedFour.MsgStatus = -1
	if !isMessageServerConfirmed(before, confirmedFour, "🔥\n2027-01-01 10:05") {
		t.Fatal("server-confirmed message with flightStatus=4 should pass confirmation")
	}
	failedFlight := confirmed
	failedFlight.FlightStatus = 2
	if isMessageServerConfirmed(before, failedFlight, "🔥\n2027-01-01 10:05") {
		t.Fatal("failed message with flightStatus=2 must not be treated as sent")
	}
}
