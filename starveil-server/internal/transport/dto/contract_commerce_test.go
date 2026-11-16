package dto_test

import (
	dto "github.com/RemotePinee/starveil-server/internal/transport/dto"
	"github.com/RemotePinee/starveil-server/internal/transport/handlers"
)

// payRedirect 是 v1.user/pay 的真实响应形状：302 + Location，没有 JSON body。
//
// dto 描述的是 `data` 体，这个接口改成跳收银台之后已经没有 data 了，所以用局部
// struct 把"跳到哪里"钉住：收银台地址的参数名、编码顺序、签名串全部进快照。
type payRedirect struct {
	Status   int    `json:"status"`
	Location string `json:"location"`
}

// sampleCashierRequest 是构造收银台地址的样本输入；金额单位是分（30.00 元 = 3000），
// 与支付回调比对用的口径一致。Key 换真值只会改变 sign，不影响其它参数。
func sampleCashierRequest() handlers.CashierRequest {
	return handlers.CashierRequest{
		PID:       "1001",
		Key:       "tenant-demo-key",
		API:       "https://pay.example.com",
		NotifyURL: "https://api.example.com/icciu_api.php/v1.Payment/notify",
		ReturnURL: "https://api.example.com/icciu_api.php/v1.Payment/return",
		SiteName:  "Starveil",
		OrderNo:   "SF1763318400A1B2C3",
		PayType:   "alipay",
		Subject:   "会员开通",
		Cents:     3000,
	}
}

// commerceCases 覆盖交易与广告域：价目表、会员升级、卡密、订单、支付提示、上传、激励视频。
//
// 每条用例都是服务端真实下发的 data：value 是 dto 包里对应的 struct，
// probe 用于把快照反解回同一类型再序列化一次，防止 omitempty 把字段漏掉。
func commerceCases() []contractCase {
	return []contractCase{
		{
			file: "v1.user.groups",
			desc: "会员价目表：list 是对象不是数组，键是组 id 的字符串，客户端只读键 3",
			value: dto.MemberGroupCatalogResp{
				List: map[string]dto.MemberGroupResp{
					"3": {
						GroupID:          3,
						GroupName:        "年度会员",
						GroupStatus:      1,
						GroupPointsDay:   30,
						GroupPointsWeek:  150,
						GroupPointsMonth: 500,
						GroupPointsYear:  1800,
					},
					"4": {
						GroupID:          4,
						GroupName:        "月度会员",
						GroupStatus:      1,
						GroupPointsDay:   5,
						GroupPointsWeek:  25,
						GroupPointsMonth: 90,
						GroupPointsYear:  800,
					},
				},
			},
			probe: &dto.MemberGroupCatalogResp{},
		},
		{
			file: "v1.user.group",
			desc: "会员兑换/升级：data 只有 msg，客户端只读它",
			value: dto.GroupUpgradeResp{
				Msg: "开通成功",
			},
			probe: &dto.GroupUpgradeResp{},
		},
		{
			file: "v1.user.buy",
			desc: "卡密兑换：msg 是老后端唯一的提示位，新版追加核销字段不能顶掉它",
			value: dto.BuyCardResp{
				Msg:           "充值成功，会员延长 30 天",
				CardType:      "group",
				CardValue:     30,
				GroupID:       3,
				MembershipEnd: 1763404800,
			},
			probe: &dto.BuyCardResp{},
		},
		{
			file: "v1.user.order.post",
			desc: "创建订单：只有下单字段，没有 order_status（那是查询接口才有）",
			value: dto.OrderCreateResp{
				UserID:      10086,
				OrderCode:   "SP202611160001",
				OrderPrice:  "30.00",
				OrderTime:   1763318400,
				OrderPoints: 300,
			},
			probe: &dto.OrderCreateResp{},
		},
		{
			file: "v1.user.order.get",
			desc: "查询订单：order_status 为 0 即未支付，order_price 是字符串",
			value: dto.OrderStatusResp{
				OrderID:      5001,
				UserID:       10086,
				OrderStatus:  1,
				OrderCode:    "SP202611160001",
				OrderPrice:   "30.00",
				OrderTime:    1763318400,
				OrderPoints:  300,
				OrderPayType: "alipay",
				OrderPayTime: 1763318520,
				OrderRemarks: "",
			},
			probe: &dto.OrderStatusResp{},
		},
		{
			file: "v1.user.pay",
			desc: "支付页：客户端把本接口 URL 直接交给系统浏览器，响应是 302 跳收银台，没有 JSON body",
			value: payRedirect{
				Status:   302,
				Location: handlers.CashierURL(sampleCashierRequest()),
			},
			probe: &payRedirect{},
		},
		{
			file: "v1.user.payTip",
			desc: "在线充值提示：data 只有 url，那句提示在响应壳的 msg 上",
			value: dto.PayTipResp{
				URL: "https://pay.example.com/index",
			},
			probe: &dto.PayTipResp{},
		},
		{
			file: "v1.user.goldTip",
			desc: "金币提现提示：msg/info 是中文散文，客户端用正则抠数字",
			value: dto.GoldTipResp{
				Msg:  "最低提现10元",
				Info: "100金币=1元",
			},
			probe: &dto.GoldTipResp{},
		},
		{
			file: "v1.user.goldWithdrawApply",
			desc: "提现申请：成功只表示已提交，审核结果不在响应里",
			value: dto.WithdrawApplyResp{
				Info: "提交成功",
			},
			probe: &dto.WithdrawApplyResp{},
		},
		{
			file:  "v1.user.buypopedom",
			desc:  "单集/会员购买：data 是裸字符串，出对象会让客户端解析失败",
			value: "开通成功",
			probe: new(string),
		},
		{
			file: "v1.upload.user",
			desc: "头像上传：data.file 是站内相对路径，空串会被客户端当上传失败",
			value: dto.UploadFileResp{
				File: "/upload/avatar/10086_1763318400.jpg",
			},
			probe: &dto.UploadFileResp{},
		},
		{
			file: "v1.upload.withdraw",
			desc: "提现收款码上传：与头像同构，前缀必须是 /upload/withdraw/",
			value: dto.UploadFileResp{
				File: "/upload/withdraw/10086_1763318400.jpg",
			},
			probe: &dto.UploadFileResp{},
		},
		{
			file: "v1.ad.session",
			desc: "激励视频会话：video_url 取后台激励片源（未配置时为空串，客户端回落自有广告）",
			value: dto.AdSessionResp{
				Token:    "ad_7c9e2f5a1b3d4e6f80912a3b4c5d6e7f",
				Seconds:  15,
				VideoURL: "https://cdn.example.com/ad/reward-15s.mp4",
			},
			probe: &dto.AdSessionResp{},
		},
		{
			file: "v1.ad.progress",
			desc: "广告进度：ok 是 Int（1/0），出 null 会让客户端 requireData 判成业务失败",
			value: dto.AdProgressResp{
				OK: 1,
			},
			probe: &dto.AdProgressResp{},
		},
		{
			file: "v1.ad.complete",
			desc: "广告完成：unlocked == 1 才是服务端真写了本集解锁记录",
			value: dto.AdCompleteResp{
				Unlocked: 1,
			},
			probe: &dto.AdCompleteResp{},
		},
	}
}
