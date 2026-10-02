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
