package runtime

import "testing"

// TestProgressLabel exposes only recognized milestones and never forwards arbitrary worker text.
func TestProgressLabel(t *testing.T) {
	cases := []struct{ kind, detail, want string }{
		{"created", "Task created", "已接收任务"},
		{"skill_activated", "Skill activated: screenplay", "剧本创作已开始"},
		{"model_attempt", "Model call 2 started", "正在生成内容"},
		{"story_progress", "12", ""},
		{"story_progress", "untrusted", ""},
		{"output_invalid", "secret provider payload", "内容校验未通过，正在重新生成"},
		{"state", "Task completed", "内容校验通过"},
		{"model_error", "secret provider payload", ""},
	}
	for _, test := range cases {
		if got := progressLabel(test.kind, test.detail); got != test.want {
			t.Errorf("%s: got %q, want %q", test.kind, got, test.want)
		}
	}
}

// TestProgressFailure keeps provider details out of visible terminal status.
func TestProgressFailure(t *testing.T) {
	if got := progressFailure("职责判断服务暂不可用，请重试"); got != "职责判断服务暂不可用，请重试" {
		t.Fatalf("route failure label = %q", got)
	}
	if got := progressFailure("chat completion stream read failed: context deadline exceeded"); got != "模型响应超时" {
		t.Fatalf("timeout label = %q", got)
	}
	if got := progressFailure("invalid chat completion stream"); got != "模型响应中断" {
		t.Fatalf("stream label = %q", got)
	}
	if got := progressFailure("provider secret payload"); got != "生成未完成，请重试" {
		t.Fatalf("private error escaped: %q", got)
	}
}
