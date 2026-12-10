package handlers

import (
	"net/http"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// saveEncryptedKey 模型密钥与联网搜索密钥共用的写入流程：
// api_key 空/省略=不改，clear=true 清除，否则 AES-GCM 加密后落库。
//
// 两个接口只差 key 名、提示文案和保存成功后要失效的组件，所以抽到这里；
// 之前两份实现逐行重复，dupl 闸门会直接拦。
func (h *AdminHome) saveEncryptedKey(
	w http.ResponseWriter,
	r *http.Request,
	key string,
	label string,
	invalidate func(),
) {
	var in struct {
		APIKey string `json:"api_key"`
		Clear  bool   `json:"clear"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	updates := map[string]string{}
	switch {
	case in.Clear:
		updates[key] = ""
	case strings.TrimSpace(in.APIKey) != "":
		if h.llm == nil || h.llm.Secret() == nil {
			transport.FailMsg(w, apierr.ParamInvalid, "未配置 ASSISTANT_SECRET_KEY，无法保存"+label)
			return
		}
		enc, err := h.llm.Secret().Encrypt(in.APIKey)
		if err != nil {
			failInternal(w, r, label+"加密失败", err)
			return
		}
		updates[key] = enc
	default:
		transport.OKMsg(w, "未修改", map[string]int{"updated": 0})
		return
	}
	if err := h.svc.SaveSettings(r.Context(), updates); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	if invalidate != nil {
		invalidate()
	}
	h.auditSettingKeys(r, updates)
	transport.OKMsg(w, "已保存", map[string]int{"updated": 1})
}
