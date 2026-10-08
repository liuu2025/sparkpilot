package application

import "testing"

func TestExtractRedemptionCodesFromCompleteMessage(t *testing.T) {
	first := "SPK-7K9M-H2QF-8T3R-ABCD"
	text := "这是一个30天套餐卡密：" + first + "。可以把整段说明复制到兑换框；重复写一次 " + first + " 也只兑换一张。"
	codes := ExtractRedemptionCodes(text)
	if len(codes) != 1 || codes[0] != first {
		t.Fatalf("codes=%v", codes)
	}
	withUnicodeDash := ExtractRedemptionCodes("spk—wxyz—2345—6789—qwer")
	if len(withUnicodeDash) != 1 || withUnicodeDash[0] != "SPK-WXYZ-2345-6789-QWER" {
		t.Fatalf("unicode dash=%v", withUnicodeDash)
	}
	two := ExtractRedemptionCodes(first + " 和 SPK-WXYZ-2345-6789-QWER")
	if len(two) != 2 {
		t.Fatalf("two codes=%v", two)
	}
	if invalid := ExtractRedemptionCodes(first + "X"); len(invalid) != 0 {
		t.Fatalf("accepted code with trailing character: %v", invalid)
	}
}
