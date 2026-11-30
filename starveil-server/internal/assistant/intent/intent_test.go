package intent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
)

type fakeClient struct {
	replies []string
	calls   int
}

func (f *fakeClient) Chat(context.Context, llm.ChatRequest) (llm.Result, error) {
	f.calls++
	if len(f.replies) == 0 {
		return llm.Result{}, errors.New("no reply")
	}
	text := f.replies[0]
	f.replies = f.replies[1:]
	return llm.Result{Text: text}, nil
}

func TestParseAcceptsFencedJSON(t *testing.T) {
	in, err := Parse("```json\n{\"intent\":\"search\",\"keyword\":\" 庆余年 \",\"confidence\":1.4}\n```")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if in.Keyword != "庆余年" {
		t.Fatalf("keyword = %q", in.Keyword)
	}
	if in.Confidence != 1 {
		t.Fatalf("confidence 应夹到 1，实际 %v", in.Confidence)
	}
}

func TestParseRejectsUnknownIntentAndBadJSON(t *testing.T) {
	cases := []string{
		`{"intent":"delete_all"}`,
		`{"intent":"search"`,
		`not json`,
		`{"intent":"play","vod_id":-1}`,
	}
	for _, c := range cases {
		if _, err := Parse(c); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%q 应判非法，实际 %v", c, err)
		}
	}
}

func TestExtractRetriesOnceThenSucceeds(t *testing.T) {
	f := &fakeClient{replies: []string{`not json`, `{"intent":"search","keyword":"繁花"}`}}
	in, err := Extract(context.Background(), f, "找繁花")
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if in.Keyword != "繁花" || f.calls != 2 {
		t.Fatalf("keyword=%q calls=%d", in.Keyword, f.calls)
	}
}

func TestExtractFailsAfterTwoInvalid(t *testing.T) {
	f := &fakeClient{replies: []string{`x`, `y`}}
	_, err := Extract(context.Background(), f, "随便")
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("期望 ErrInvalid，实际 %v", err)
	}
	if f.calls != 2 {
		t.Fatalf("只应重试一次，实际调用 %d 次", f.calls)
	}
}

func TestPromptCarriesNoDatabaseShape(t *testing.T) {
	p := strings.ToLower(Prompt)
	for _, banned := range []string{"create table", "select ", "schema", "setting", "表名", "sql"} {
		if strings.Contains(p, banned) {
			t.Fatalf("prompt 不应包含 %q", banned)
		}
	}
}
