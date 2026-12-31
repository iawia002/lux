package qq

import (
	"testing"

	"github.com/iawia002/lux/extractors"
	"github.com/iawia002/lux/test"
)

func TestModernCKey(t *testing.T) {
	got := modernCKey(
		"h3257v4jr47",
		"https://v.qq.com/x/page/h3257v4jr47.html",
		"0123456789abcdef",
		qqModernUserAgent,
		1760000000,
	)
	want := "7C93061AC18C3D6C8D67F7DFA58CA75A910CE54CA6BA0B01841334708E5C0D37EE75C8FA46CD3809E42941BDC73D6BADB306E57B622FAC2A2995D2D64E990E6DDCA82541D56FC808E706F3EEDCED20A6F731D8C35D677EE13635D32FD27073193C85B8FCAE7DA8128D54F94A953E5A5F70656D0F0E5AEFAFBB58332438EC6B513B26D61BC8B92B3137A8B3126F3652B630C38BA375EF6A39A7B1D92E8FDFB109FA19958172BAE8C85CE893CB9208AE7BBCD1CE7AECD1C7A01276C27562BA61B9735BEA06D47FDE8737F6CC840C7699E2"
	if got != want {
		t.Fatalf("modernCKey() = %s, want %s", got, want)
	}
}

func TestDownload(t *testing.T) {
	tests := []struct {
		name string
		args test.Args
	}{
		{
			name: "normal test",
			args: test.Args{
				URL:     "https://v.qq.com/x/page/n0687peq62x.html",
				Title:   "世界杯第一期：100秒速成！“伪球迷”世界杯生存指南",
				Size:    23759683,
				Quality: "蓝光;(1080P)",
			},
		},
		// {
		// 	name: "movie and vid test",
		// 	args: test.Args{
		// 		URL:     "https://v.qq.com/x/cover/e5qmd3z5jr0uigk.html",
		// 		Title:   "赌侠（粤语版）",
		// 		Size:    1046910811,
		// 		Quality: "超清;(720P)",
		// 	},
		// },
		{
			name: "fmt ID test",
			args: test.Args{
				URL:     "https://v.qq.com/x/cover/2aya3ibdmft6vdw/e0765r4mwcr.html",
				Title:   "《卡路里》出圈！妖娆男子教学广场舞版，大妈表情亮了！",
				Size:    14112979,
				Quality: "超清;(720P)",
			},
		},
		{
			name: "signed API fallback test",
			args: test.Args{
				URL:     "https://v.qq.com/x/page/h3257v4jr47.html",
				Title:   "《局面》专访鸿茅药酒事件当事人谭秦东（上）",
				Size:    116303226,
				Quality: "准高清;(720P)",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := New().Extract(tt.args.URL, extractors.Options{})
			test.CheckError(t, err)
			test.Check(t, tt.args, data[0])
		})
	}
}
