package chatfence

import (
	"strings"
	"testing"

	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func TestKRTTableCard_LocalizesMaterialCategoryToChinese(t *testing.T) {
	if got := localizeKRTCategoryZH("material"); got != "材料" {
		t.Fatalf("localizeKRTCategoryZH(material) = %q, want 材料", got)
	}
	if got := localizeKRTCategoryZH("materials"); got != "材料" {
		t.Fatalf("localizeKRTCategoryZH(materials) = %q, want 材料", got)
	}
	if got := localizeKRTCategoryZH("biomaterial"); got != "材料" {
		t.Fatalf("localizeKRTCategoryZH(biomaterial) = %q, want 材料", got)
	}

	body := strings.Join([]string{
		"kind: krt_table",
		"title: 关键资源表",
		"rows:",
		"  - category: material",
		"    name: GelMA-60",
		"    vendor: EFL",
		"    catalog_no: EFL-GM-60",
		"  - category: antibody",
		"    name: Anti-CD31",
		"    vendor: Abcam",
		"    catalog_no: ab28364",
		"    rrid: AB_726362",
	}, "\n")

	parsed := ParseAsterLabFence(body)
	tok := tokens.LightTokens()
	tt := ui.NewTester(func() {
		if !renderKRTTableCard(tok, parsed, Config{}) {
			t.Fatalf("renderKRTTableCard returned false")
		}
	}, 720, 420)
	defer tt.Close()
	tt.Frame()

	all := strings.Join(tt.Texts(), "\n")
	if strings.Contains(strings.ToLower(all), "material") {
		t.Fatalf("raw English 'material' leaked into KRT card UI:\n%s", all)
	}
	if !tt.HasText("材料") || !tt.HasText("抗体") {
		t.Fatalf("expected localized Chinese categories 材料 and 抗体, texts=%v", tt.Texts())
	}
}
