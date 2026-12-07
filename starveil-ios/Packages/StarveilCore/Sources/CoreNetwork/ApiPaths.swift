import Foundation

/// 后端路径常量：点号与大小写必须与 Go 服务端逐字一致。
public enum ApiPaths {
    public static let prefix = "api/"

    // 启动与配置
    public static let startup = "v1.main/startup"
    public static let category = "v1.main/category"
    public static let banner = "v1.main/banner"
    public static let links = "v1.main/links"
    public static let featured = "v1.main/featured"
    public static let hot = "v1.main/hot"
    public static let guess = "v1.main/guess"
    public static let push = "v1.main/push"
    public static let messages = "v1.main/messages"
    public static let messageRead = "v1.main/messageRead"
    public static let version = "v1.main/version"

    // 影片与详情
    public static let vodList = "v1.vod"
    public static let vodTypes = "v1.vod/types"
    public static let vodDetail = "v1.vod/detail"
    public static let vodRankAll = "v1.vod/vodPhbAll"
    public static let vodRank = "v1.vod/vodphb"
    public static let vodProgress = "v1.vod/videoProgress"
    public static let vodPlay = "v1.vod/play"

    // 专题与直播
    public static let topicList = "v1.topic/topicList"
    public static let topicDetail = "v1.topic/topicDetail"
    public static let liveList = "v1.zhibo"

    // 账号与登录
    public static let login = "v1.auth/login"
    public static let qrConfirm = "v1.auth/qrConfirm"
    public static let register = "v1.auth/register"
    public static let registerSMS = "v1.auth/registerSms"
    public static let deviceLogin = "v1.auth/deviceLogin"
    public static let findPassSMS = "v1.auth/findpasssms"
    public static let findPass = "v1.auth/findpass"
    public static let sign = "v1.user/sign"
    public static let userDetail = "v1.user/detail"
    public static let userProfile = "v1.user/index"
    public static let userAvatar = "v1.upload/user"
    public static let withdrawQRCode = "v1.upload/withdraw"

    // AI 助手与埋点
    public static let assistantChat = "v1.assistant/chat"
    public static let assistantWishlist = "v1.assistant/wishlist"
    public static let clientEvent = "v1.client/event"

    // 会员、订单与支付
    public static let buyCard = "v1.user/buy"
    public static let redeemPlan = "v1.user/redeemPlan"
    public static let groupScores = "v1.user/groups"
    public static let payChannels = "v1.user/payChannels"
    public static let order = "v1.user/order"
    public static let pay = "v1.user/pay"
    public static let payTip = "v1.user/payTip"
    public static let goldTip = "v1.user/goldTip"
    public static let goldWithdraw = "v1.user/goldWithdrawApply"
    public static let taskList = "v1.user/task"
    public static let shareScore = "v1.user/shareScore"
    public static let shareInfo = "v1.user/shareInfo"

    // 观影记录、收藏、试看与社区弹幕
    public static let viewSeconds = "v1.user/viewSeconds"
    public static let videoProgressList = "v1.user/videoProgressList"
    public static let favs = "v1.user/favs"
    public static let ulog = "v1.user/ulog"
    public static let checkVodTrySee = "v1.user/checkVodTrySee"
    public static let unlockEpisode = "v1.shortPlay/unlock"
    public static let adSession = "v1.ad/session"
    public static let adProgress = "v1.ad/progress"
    public static let adComplete = "v1.ad/complete"
    public static let comment = "v1.comment"
    public static let danmu = "v1.danmu"
    public static let danmuAdd = "v1.danmu/add"
    public static let feedback = "v1.gbook"
}
