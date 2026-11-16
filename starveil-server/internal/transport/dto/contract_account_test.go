package dto_test

import dto "github.com/RemotePinee/starveil-server/internal/transport/dto"

// accountCases 覆盖 v1.auth 与用户资料域：登录注册、设备登录、验证码、找回密码、改昵称。
//
// 每条用例都是服务端真实下发的 data：value 是 dto 包里对应的 struct，
// probe 用于把快照反解回同一类型再序列化一次，防止 omitempty 把字段漏掉。
func accountCases() []contractCase {
	return []contractCase{
		{
			file:  "v1.auth.login",
			desc:  "登录：data 是完整资料（客户端用 JsonElement 接，回提示串也不炸）",
			value: sampleUserInfo(),
			probe: &dto.UserInfoResp{},
		},
		{
			file:  "v1.auth.register",
			desc:  "注册：刚建号未开通会员，group 为 null、user_end_time 为 0（0 = 没有到期时间）",
			value: sampleFreshUser(),
			probe: &dto.UserInfoResp{},
		},
		{
			file: "v1.auth.deviceLogin",
			desc: "设备账号登录：data.token 必须落盘，重装恢复时服务端会换发新 token",
			value: dto.DeviceLoginResp{
				Token: "8f14e45fceea167a5a36dedd4bea2543b1c2d3e4f5061728394a5b6c7d8e9f01",
			},
			probe: &dto.DeviceLoginResp{},
		},
		{
			file:  "v1.auth.registerSms",
			desc:  "注册验证码：data 为 null，客户端 ApiEnvelopeDto<String> 只读壳的 code",
			value: nil,
			probe: nil,
		},
		{
			file:  "v1.auth.findpasssms",
			desc:  "找回密码验证码：与注册验证码两条路径，响应同为空 data",
			value: nil,
			probe: nil,
		},
		{
			file:  "v1.auth.findpass",
			desc:  "找回密码：data 是空串而不是 null，客户端按 String 收",
			value: "",
			probe: new(string),
		},
		{
			file:  "v1.user.detail",
			desc:  "用户详情：19 个字段全部下发，view_seconds 与 user_end_time 必须是数字时间戳",
			value: sampleUserInfo(),
			probe: &dto.UserInfoResp{},
		},
		{
			file:  "v1.user.index",
			desc:  "改昵称：data 为 null（只按 code 判成功）",
			value: nil,
			probe: nil,
		},
	}
}
