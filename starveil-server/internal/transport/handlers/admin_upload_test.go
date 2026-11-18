package handlers

import "testing"

// 删除图库图片的路径校验：只放行 /uploads/YYYYMM/name.ext。
//
// 这条规则是删除功能唯一的护栏——拼错一个 ../ 就会删到 data/ 之外，
// 所以每个拒绝分支都要有用例钉住。
func TestUploadRelPath(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
		bad  bool
	}{
		{"正常图片", "/uploads/202611/abc.png", "uploads/202611/abc.png", false},
		{"允许 jpg", "/uploads/202611/abc.jpg", "uploads/202611/abc.jpg", false},
		{"拒绝目录穿越", "/uploads/../.env", "", true},
		{"拒绝嵌套目录", "/uploads/202611/sub/abc.png", "", true},
		{"拒绝非图片扩展名", "/uploads/202611/run.sh", "", true},
		{"拒绝隐藏文件", "/uploads/202611/.env", "", true},
		{"拒绝非上传前缀", "/etc/passwd", "", true},
		{"拒绝非法月份", "/uploads/26-11/abc.png", "", true},
		{"拒绝空路径", "", "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := uploadRelPath(c.in)
			if c.bad {
				if err == nil {
					t.Fatalf("应当拒绝 %q，实际返回 %q", c.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("不应报错: %v", err)
			}
			// Windows 下 filepath.Join 用反斜杠，统一成斜杠再比
			normalized := filepathSlash(got)
			if normalized != c.want {
				t.Fatalf("期望 %q，实际 %q", c.want, normalized)
			}
		})
	}
}

func filepathSlash(v string) string {
	out := make([]rune, 0, len(v))
	for _, r := range v {
		if r == '\\' {
			r = '/'
		}
		out = append(out, r)
	}
	return string(out)
}
