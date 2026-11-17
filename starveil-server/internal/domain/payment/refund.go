package payment

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

// 退款请求的签名与组装。
//
// 易支付没有统一的退款协议：标准版根本没有退款 API（商户后台手工退），
// 定制版才有 `api.php?act=refund`。两种版本的共同点是——**商户密钥在商户侧签**，
// 所以这里只负责"把我们认可的字段签好"，是否支持由 service 按平台回包判断。
//
// 加固沿用回调解析那一套，理由相同：签名串一旦能被字段值污染，
// 攻击者就能在不动密钥的前提下拼出另一笔退款。
//  1. 参与签名的字段走白名单，不签 act（act 是 URL 上的动作，不是业务参数）；
//  2. 值里禁 '&'、'='，长度设上限，只允许可打印 ASCII；
//  3. 字段名与 Sign 的计算口径完全一致（排序 + RFC 3986 编码 + 末尾密钥）。

// refundFieldLimit 是单个业务字段的长度上限。
//
// 与回调解析的 512 不同：退款单号与订单号都是我们自己生成的短标识，
// 给 128 已经远超实际需要；留太宽只是给注入串留地方。
const refundFieldLimit = 128

// RefundEndpoint 是调平台退款所需的商户参数。
//
// 单独定义而不是复用 service.PaymentConfig：domain 不能反向依赖 service，
// 否则包依赖成环，domain 也就不再是"没有框架的纯规则"。
type RefundEndpoint struct {
	PID string
	API string
}

// RefundSignFields 返回退款请求里参与签名的字段白名单。
//
// 导出而不是内部私有：service 拼参数、测试断言签名范围都要用它，
// 两处各写一份白名单迟早会漂移成"签了 A 字段、验了 B 字段"。
func RefundSignFields() []string {
	return []string{"money", "out_trade_no", "pid", "refund_no"}
}

// ValidateRefundRequest 在拼请求前校验业务字段。
//
// 与 BuildRefundRequest 分开：构建函数的签名是固定的（返回 url.Values），
// 没法同时返回 error；而"值里有没有 & ="这种判断必须能拒绝调用方，
// 不能悄悄改成合法值——改了就等于替调用方签了一个他没打算发的请求。
func ValidateRefundRequest(outTradeNo, refundNo string, cents int64) error {
	if err := checkRefundValue("out_trade_no", outTradeNo); err != nil {
		return err
	}
	if err := checkRefundValue("refund_no", refundNo); err != nil {
		return err
	}
	if cents <= 0 {
		// 0 或负数的退款在平台侧没有意义，多半是上游算错了；不签、不发。
		return fmt.Errorf("%w: 退款金额必须为正整数分", ErrBadAmount)
	}
	return nil
}

// checkRefundValue 校验单个字段值：非空、不过长、不含注入字符、可打印 ASCII。
//
// 只允许可打印 ASCII 是因为退款单号与订单号都由服务端生成（字母数字），
// 一旦出现换行或全角字符，平台侧可能把它当成另一个单号，而本地毫无察觉。
func checkRefundValue(name, value string) error {
	if value == "" {
		return fmt.Errorf("%w: %s 为空", ErrIllegalValue, name)
	}
	if len(value) > refundFieldLimit {
		return fmt.Errorf("%w: %s 过长", ErrIllegalValue, name)
	}
	if strings.ContainsAny(value, "&=") {
		return fmt.Errorf("%w: %s 含非法字符", ErrIllegalValue, name)
	}
	for _, c := range value {
		if c > unicode.MaxASCII || !unicode.IsPrint(c) || c == ' ' {
			return fmt.Errorf("%w: %s 含非可打印字符", ErrIllegalValue, name)
		}
	}
	return nil
}

// BuildRefundRequest 组装签名后的退款请求参数。
//
// 调用前应先用 ValidateRefundRequest 校验；这里再挡一次空值，
// 是因为空值会被 Sign 直接跳过（见 Sign 里 `v == ""` 的分支），
// 不挡的话会生成一个"少了字段却依然自洽"的签名。
func BuildRefundRequest(
	cfg RefundEndpoint, outTradeNo, refundNo string, cents int64, key string,
) url.Values {
	plain := map[string]string{
		"pid":          cfg.PID,
		"out_trade_no": outTradeNo,
		"refund_no":    refundNo,
		"money":        FormatAmount(cents),
	}
	values := url.Values{}
	for _, name := range RefundSignFields() {
		values.Set(name, plain[name])
	}
	values.Set("sign", Sign(plain, key))
	values.Set("sign_type", SignType)
	return values
}

// RefundPlain 按白名单从表单里取出参与签名的字段。
//
// 存在两个理由：测试要能独立复算出平台侧应当看到的签名；
// service 若拿到平台回包里的复签，也可以用它校验，而不必另抄一份字段表。
func RefundPlain(values url.Values) map[string]string {
	plain := make(map[string]string, len(RefundSignFields()))
	for _, name := range RefundSignFields() {
		plain[name] = values.Get(name)
	}
	return plain
}
