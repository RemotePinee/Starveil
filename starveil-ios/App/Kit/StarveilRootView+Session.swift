import FeatureHome
import FeaturePay
import FeatureUser
import SwiftUI

extension StarveilRootView {
    func refreshProfileAvatar() async {
        // 登录态以 cookie 为准（对齐安卓）：快照只是头像与资料的缓存，丢了不代表退出登录。
        guard let sessionRepository = repositories?.session,
              await sessionRepository.hasActiveSession() else {
            profileBadge = HomeProfileBadge()
            return
        }
        let cached = await sessionRepository.cachedUser()
        profileBadge = HomeProfileBadge(isLoggedIn: true, avatarURL: cached?.avatarURL ?? "")
        switch await repositories?.user.fetchDetail() {
        case let .success(live):
            profileBadge = HomeProfileBadge(isLoggedIn: true, avatarURL: live.avatarURL)
        case let .failure(error) where error.isUnauthorized:
            await repositories?.session.logout()
            profileBadge = HomeProfileBadge()
        default:
            break
        }
    }

    var searchTabDestination: some View {
        NavigationStack {
            SearchScreen(
                hotKeywords: config.searchHot,
                repository: repositories?.discovery,
                isTab: true
            ) { vodId in
                openVodDetail(vodId)
            }
        }
    }

    func payDestination(orderCode: String? = nil) -> some View {
        PayScreen(
            viewModel: repositories.map {
                PayViewModel(
                    repository: $0.pay,
                    userRepository: $0.user,
                    payments: config.payments,
                    initialOrderCode: orderCode
                )
            }
        )
    }

    var profileDestination: some View {
        UserScreen(
            repository: repositories?.user,
            sessionRepository: repositories?.session,
            featureConfig: UserFeatureConfig(
                memberEnabled: config.memberEnabled,
                shortplay: config.shortplay,
                authPolicy: config.authPolicy
            ),
            actions: UserNavigationActions(
                onOpenPay: { navContainer.homeNav.push(.pay()) },
                onSelectVod: { navContainer.homeNav.push(.detail(vodId: $0)) },
                onSelectHistory: { openHistoryItem($0) },
                onSignedOut: { profileBadge = HomeProfileBadge() }
            )
        )
    }
}
