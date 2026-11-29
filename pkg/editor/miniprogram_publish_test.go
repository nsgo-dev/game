package editor_test

import (
	"testing"

	"github.com/nsgo-dev/game/pkg/editor"
)

func TestValidateMiniProgramPreflight(t *testing.T) {
	base := editor.MiniProgramPreflight{Provider: "wechat", AppID: "wx-demo", Version: "1.2.3", UploadKey: "0123456789abcdef", RemoteIP: "192.168.1.4", IPAllowlist: []string{"192.168.1.0/24"}}
	if err := editor.ValidateMiniProgramPreflight(base); err != nil {
		t.Fatal(err)
	}
	base.RemoteIP = "10.0.0.2"
	if err := editor.ValidateMiniProgramPreflight(base); err == nil {
		t.Fatal("out-of-range source IP accepted")
	}
	base.UploadKey = "short"
	if err := editor.ValidateMiniProgramPreflight(base); err == nil {
		t.Fatal("short upload key accepted")
	}
	valid := editor.MiniProgramPreflight{Provider: "douyin", AppID: "tt-demo", Version: "1.2.3", UploadKey: "0123456789abcdef"}
	if err := editor.ValidateMiniProgramPreflight(valid); err != nil {
		t.Fatalf("preflight without an allowlist: %v", err)
	}
	for name, mutate := range map[string]func(*editor.MiniProgramPreflight){
		"unknown provider":     func(p *editor.MiniProgramPreflight) { p.Provider = "alipay" },
		"empty app id":         func(p *editor.MiniProgramPreflight) { p.AppID = " " },
		"app id with a space":  func(p *editor.MiniProgramPreflight) { p.AppID = "stored in system keychain" },
		"empty version":        func(p *editor.MiniProgramPreflight) { p.Version = "" },
		"version flag":         func(p *editor.MiniProgramPreflight) { p.Version = "-1" },
		"unparsable source IP": func(p *editor.MiniProgramPreflight) { p.RemoteIP = "not-an-ip"; p.IPAllowlist = []string{"10.0.0.0/8"} },
	} {
		p := valid
		mutate(&p)
		if err := editor.ValidateMiniProgramPreflight(p); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestMiniProgramPreviewQR(t *testing.T) {
	a, err := editor.EncodeMiniProgramPreviewQR("wechat", "wx-demo", "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	b, err := editor.EncodeMiniProgramPreviewQR("wechat", "wx-demo", "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	if a.Size != b.Size || a.Version != b.Version || a.Mask != b.Mask {
		t.Fatal("mini-program preview QR metadata is not deterministic")
	}
	for y := 0; y < a.Size; y++ {
		for x := 0; x < a.Size; x++ {
			if a.Black(x, y) != b.Black(x, y) {
				t.Fatal("mini-program preview QR matrix is not deterministic")
			}
		}
	}
}
